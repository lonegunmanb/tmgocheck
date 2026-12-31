// Package unbounded_make_cap defines an analyzer that reports make([]T, len[, cap])
// calls whose length or capacity comes from an unclamped function parameter or a
// struct field of a function parameter.
package unbounded_make_cap

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"math/big"
	"math/bits"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports make([]T, len[, cap]) calls whose length or capacity is
// derived from an unclamped function parameter, which can allow an
// attacker-controlled allocation.
var Analyzer = &analysis.Analyzer{
	Name: "unbounded_make_cap",
	Doc: "reports make([]T, len[, cap]) calls whose length or capacity is derived from an unclamped " +
		"function parameter or parameter struct field, which can trigger unbounded allocations",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

const (
	maxSafeAllocation         = int64(1) << 20
	maxLoopIterations         = 64
	maxWidenedLoopIterations  = 256
	maxLabelPasses            = 16
	maxCopyDepth              = 8
	maxObjectVersions         = 4
	maxClosureEntriesPerEntry = 512
	maxClosureCacheEntries    = 4096

	negInf = math.MinInt64
	posInf = math.MaxInt64
)

type value struct {
	tainted bool
	lo      int64
	hi      int64
}

func unboundedValue(tainted bool) value {
	return value{tainted: tainted, lo: negInf, hi: posInf}
}

func boundedValue(n int64) value {
	if n <= negInf {
		n = negInf + 1
	}
	if n >= posInf {
		n = posInf - 1
	}
	return value{lo: n, hi: n}
}

func (v value) unsafe() bool {
	if !v.tainted {
		return false
	}
	return v.hi == posInf || v.hi > maxSafeAllocation
}

type flowState struct {
	vars   map[types.Object]value
	fields map[string]value
	ptrs   map[types.Object]map[string]bool
	facts  map[string]value
	alloc  map[string]*allocSiteState
}

type allocSiteState struct {
	next int
}

type flowResult struct {
	state  *flowState
	exits  bool
	breaks map[string]*flowState
	conts  map[string]*flowState
}

func (c *checker) mergeEdgeMap(dst, src map[string]*flowState, params map[types.Object]bool) map[string]*flowState {
	if len(src) == 0 {
		return dst
	}
	if dst == nil {
		dst = make(map[string]*flowState, len(src))
	}
	for k, v := range src {
		if v == nil {
			continue
		}
		if cur, ok := dst[k]; ok && cur != nil {
			dst[k] = c.joinStates(cur, v, params)
		} else {
			dst[k] = v.clone()
		}
	}
	return dst
}

func takeEdge(m map[string]*flowState, key string) (*flowState, map[string]*flowState) {
	if len(m) == 0 || key == "" {
		return nil, m
	}
	v, ok := m[key]
	if !ok {
		return nil, m
	}
	out := make(map[string]*flowState, len(m))
	for k, s := range m {
		if k != key {
			out[k] = s
		}
	}
	if len(out) == 0 {
		out = nil
	}
	return v, out
}

func singleEdge(key string, st *flowState) map[string]*flowState {
	if key == "" || st == nil {
		return nil
	}
	return map[string]*flowState{key: st.clone()}
}

type closureInfo struct {
	lit    *ast.FuncLit
	called bool
}

type deferredCall struct {
	lit  *ast.FuncLit
	args []value
}

type labelInfo struct {
	incoming *flowState
}

type checker struct {
	pass            *analysis.Pass
	reported        map[token.Pos]bool
	keyRoots        map[string]types.Object
	factDeps        map[string]map[string]bool
	closures        map[types.Object]*closureInfo
	closureList     []*closureInfo
	closureActive   map[*ast.FuncLit]bool
	closureCache    map[string]*flowState
	coarseCache     map[string]*flowState
	closureFree     map[*ast.FuncLit]map[types.Object]bool
	closureFreeBusy map[*ast.FuncLit]bool
	closureEntries  int
	labels          map[string]*labelInfo
	labelChanged    bool
	targetStack     []string
	loopTargets     []string
	labelTargets    map[string]string
	pendingLabel    string
	defers          []deferredCall
	returnStates    []*flowState
}

func run(pass *analysis.Pass) (any, error) {
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	c := &checker{
		pass:            pass,
		reported:        make(map[token.Pos]bool),
		keyRoots:        make(map[string]types.Object),
		factDeps:        make(map[string]map[string]bool),
		closures:        make(map[types.Object]*closureInfo),
		closureActive:   make(map[*ast.FuncLit]bool),
		closureCache:    make(map[string]*flowState),
		coarseCache:     make(map[string]*flowState),
		closureFree:     make(map[*ast.FuncLit]map[types.Object]bool),
		closureFreeBusy: make(map[*ast.FuncLit]bool),
	}
	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil || c.skipFile(file) {
			return
		}
		c.checkFile(file)
	})
	return nil, nil
}

func (c *checker) skipFile(file *ast.File) bool {
	if file == nil || ast.IsGenerated(file) {
		return true
	}
	if c.pass == nil || c.pass.Fset == nil {
		return false
	}
	return strings.HasSuffix(c.pass.Fset.PositionFor(file.Pos(), false).Filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			c.checkFuncDecl(typed)
		case *ast.GenDecl:
			if typed != nil && typed.Tok == token.VAR {
				c.checkVarDecl(typed)
			}
		}
	}
}

func (c *checker) checkVarDecl(decl *ast.GenDecl) {
	if decl == nil {
		return
	}
	c.withEntryContext(func() {
		st := newFlowState()
		params := map[types.Object]bool{}
		for _, spec := range decl.Specs {
			if vs, ok := spec.(*ast.ValueSpec); ok && vs != nil {
				c.walkExprList(vs.Values, st, params)
			}
		}
		c.analyzePendingClosures(st, params)
	})
}

func (c *checker) checkFuncDecl(decl *ast.FuncDecl) {
	if decl == nil || decl.Body == nil {
		return
	}
	params := make(map[types.Object]bool)
	initial := newFlowState()
	c.addFieldList(decl.Recv, params, initial)
	if decl.Type != nil {
		c.addFieldList(decl.Type.Params, params, initial)
	}

	c.withEntryContext(func() {
		var final flowResult
		for pass := 0; pass < maxLabelPasses; pass++ {
			c.labelChanged = false
			c.defers = nil
			c.returnStates = nil
			st := initial.clone()
			final = c.walkBlock(decl.Body.List, st, params)
			if !c.labelChanged {
				break
			}
		}
		finalState := final.state
		if finalState == nil {
			finalState = initial.clone()
		}
		c.analyzePendingClosures(finalState, params)
	})
}

func (c *checker) withEntryContext(fn func()) {
	if fn == nil {
		return
	}
	oldClosures := c.closures
	oldClosureList := c.closureList
	oldClosureCache := c.closureCache
	oldCoarseCache := c.coarseCache
	oldClosureFree := c.closureFree
	oldClosureFreeBusy := c.closureFreeBusy
	oldClosureEntries := c.closureEntries
	oldLabels := c.labels
	oldChanged := c.labelChanged
	oldTargetStack := c.targetStack
	oldLoopTargets := c.loopTargets
	oldLabelTargets := c.labelTargets
	oldPendingLabel := c.pendingLabel
	oldDefers := c.defers
	oldReturnStates := c.returnStates
	defer func() {
		c.closures = oldClosures
		c.closureList = oldClosureList
		c.closureCache = oldClosureCache
		c.coarseCache = oldCoarseCache
		c.closureFree = oldClosureFree
		c.closureFreeBusy = oldClosureFreeBusy
		c.closureEntries = oldClosureEntries
		c.labels = oldLabels
		c.labelChanged = oldChanged
		c.targetStack = oldTargetStack
		c.loopTargets = oldLoopTargets
		c.labelTargets = oldLabelTargets
		c.pendingLabel = oldPendingLabel
		c.defers = oldDefers
		c.returnStates = oldReturnStates
	}()
	c.closures = make(map[types.Object]*closureInfo)
	c.closureList = nil
	c.closureCache = make(map[string]*flowState)
	c.coarseCache = make(map[string]*flowState)
	c.closureFree = make(map[*ast.FuncLit]map[types.Object]bool)
	c.closureFreeBusy = make(map[*ast.FuncLit]bool)
	c.closureEntries = 0
	c.labels = make(map[string]*labelInfo)
	c.labelChanged = false
	c.targetStack = nil
	c.loopTargets = nil
	c.labelTargets = make(map[string]string)
	c.pendingLabel = ""
	c.defers = nil
	c.returnStates = nil
	fn()
}

func (c *checker) analyzePendingClosures(finalState *flowState, params map[types.Object]bool) {
	seen := make(map[*ast.FuncLit]bool)
	for _, info := range c.closureList {
		if info == nil || info.lit == nil || info.called || seen[info.lit] {
			continue
		}
		seen[info.lit] = true
		c.analyzeClosure(info.lit, finalState.clone(), params, nil, false)
	}
	for _, def := range c.defers {
		if def.lit != nil && !seen[def.lit] {
			seen[def.lit] = true
			c.analyzeClosure(def.lit, finalState.clone(), params, def.args, false)
		}
	}
}

func (c *checker) addFieldList(list *ast.FieldList, params map[types.Object]bool, st *flowState) {
	if list == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	for _, field := range list.List {
		if field == nil {
			continue
		}
		for _, name := range field.Names {
			if name == nil || name.Name == "_" {
				continue
			}
			obj := c.pass.TypesInfo.Defs[name]
			if obj == nil {
				obj = c.pass.TypesInfo.Uses[name]
			}
			if obj == nil {
				continue
			}
			params[obj] = true
			if st != nil {
				st.vars[obj] = c.paramInitialValue(obj.Type())
			}
		}
	}
}

func (c *checker) registerAnonymousClosure(lit *ast.FuncLit) *closureInfo {
	if lit == nil {
		return nil
	}
	info := &closureInfo{lit: lit}
	c.closureList = append(c.closureList, info)
	return info
}

func (c *checker) pushTarget(stmt ast.Stmt, loop bool) string {
	key := ""
	if stmt != nil {
		key = fmt.Sprintf("t:%d", int(stmt.Pos()))
	}
	if c.pendingLabel != "" && key != "" {
		if c.labelTargets == nil {
			c.labelTargets = make(map[string]string)
		}
		c.labelTargets[c.pendingLabel] = key
		c.pendingLabel = ""
	}
	c.targetStack = append(c.targetStack, key)
	if loop {
		c.loopTargets = append(c.loopTargets, key)
	}
	return key
}

func (c *checker) popTarget(loop bool) {
	if len(c.targetStack) > 0 {
		c.targetStack = c.targetStack[:len(c.targetStack)-1]
	}
	if loop && len(c.loopTargets) > 0 {
		c.loopTargets = c.loopTargets[:len(c.loopTargets)-1]
	}
}

func (c *checker) topTarget() string {
	if len(c.targetStack) == 0 {
		return ""
	}
	return c.targetStack[len(c.targetStack)-1]
}

func (c *checker) topLoopTarget() string {
	if len(c.loopTargets) == 0 {
		return ""
	}
	return c.loopTargets[len(c.loopTargets)-1]
}

func (c *checker) registerClosure(obj types.Object, lit *ast.FuncLit) *closureInfo {
	if c.closures == nil {
		c.closures = make(map[types.Object]*closureInfo)
	}
	if info, ok := c.closures[obj]; ok && info != nil {
		info.lit = lit
		return info
	}
	info := &closureInfo{lit: lit}
	c.closures[obj] = info
	c.closureList = append(c.closureList, info)
	return info
}

func (c *checker) analyzeClosure(lit *ast.FuncLit, caller *flowState, callerParams map[types.Object]bool, argValues []value, mergeBack bool) {
	if lit == nil || lit.Body == nil || caller == nil || c.closureActive[lit] {
		return
	}
	c.closureActive[lit] = true
	defer delete(c.closureActive, lit)

	coarse := c.closureEntries >= maxClosureEntriesPerEntry
	effectiveCaller := caller
	effectiveArgs := argValues
	var cacheKey string
	var coarseKey string
	if coarse {
		effectiveCaller = c.overApproximateState(caller)
		effectiveArgs = widenArgs(argValues)
		coarseKey = c.coarseClosureKey(lit, effectiveArgs)
		if c.coarseCache != nil {
			if cached, ok := c.coarseCache[coarseKey]; ok && cached != nil {
				if mergeBack {
					c.mergeClosureEffects(caller, cached.clone(), callerParams)
				}
				return
			}
		}
	} else {
		cacheKey = c.closureStateKey(lit, effectiveCaller, callerParams, argValues)
		if c.closureCache != nil {
			if cached, ok := c.closureCache[cacheKey]; ok && cached != nil {
				if mergeBack {
					c.mergeClosureEffects(caller, cached.clone(), callerParams)
				}
				return
			}
		}
	}
	c.closureEntries++

	child := effectiveCaller.clone()
	childParams := cloneParams(callerParams)
	paramIdx := 0
	if lit.Type != nil && lit.Type.Params != nil {
		for _, field := range lit.Type.Params.List {
			if field == nil {
				continue
			}
			if len(field.Names) == 0 {
				paramIdx++
				continue
			}
			for _, name := range field.Names {
				if name != nil {
					obj := c.pass.TypesInfo.Defs[name]
					if obj == nil {
						obj = c.pass.TypesInfo.Uses[name]
					}
					if obj != nil {
						childParams[obj] = true
						val := c.paramInitialValue(obj.Type())
						if paramIdx < len(effectiveArgs) {
							val = effectiveArgs[paramIdx]
						}
						child.vars[obj] = val
					}
				}
				paramIdx++
			}
		}
	}

	oldLabels := c.labels
	oldChanged := c.labelChanged
	oldTargetStack := c.targetStack
	oldLoopTargets := c.loopTargets
	oldLabelTargets := c.labelTargets
	oldPendingLabel := c.pendingLabel
	oldDefers := c.defers
	oldReturns := c.returnStates
	c.labels = make(map[string]*labelInfo)
	c.labelChanged = false
	c.targetStack = nil
	c.loopTargets = nil
	c.labelTargets = make(map[string]string)
	c.pendingLabel = ""
	c.defers = nil
	c.returnStates = nil
	bodyRes := c.walkBlock(lit.Body.List, child, childParams)
	mergedExit := bodyRes.state
	if bodyRes.exits && len(c.returnStates) == 0 {
		mergedExit = nil
	}
	for _, rs := range c.returnStates {
		if rs == nil {
			continue
		}
		if mergedExit == nil {
			mergedExit = rs.clone()
		} else {
			mergedExit = c.joinStates(mergedExit, rs, childParams)
		}
	}
	if mergedExit == nil {
		mergedExit = child.clone()
	}
	if coarse {
		if c.coarseCache != nil && len(c.coarseCache) < maxClosureCacheEntries {
			c.coarseCache[coarseKey] = mergedExit.clone()
		}
	} else if c.closureCache != nil && len(c.closureCache) < maxClosureCacheEntries {
		c.closureCache[cacheKey] = mergedExit.clone()
	}
	childDefers := c.defers
	c.returnStates = oldReturns
	c.defers = oldDefers
	for _, def := range childDefers {
		if def.lit != nil {
			c.analyzeClosure(def.lit, mergedExit.clone(), childParams, def.args, false)
		}
	}
	c.labels = oldLabels
	c.labelChanged = oldChanged
	c.targetStack = oldTargetStack
	c.loopTargets = oldLoopTargets
	c.labelTargets = oldLabelTargets
	c.pendingLabel = oldPendingLabel

	if mergeBack {
		c.mergeClosureEffects(caller, mergedExit, callerParams)
	}
}

func (c *checker) mergeClosureEffects(caller, mergedExit *flowState, callerParams map[types.Object]bool) {
	if caller == nil || mergedExit == nil {
		return
	}
	captured := make(map[types.Object]bool)
	for obj := range caller.vars {
		captured[obj] = true
	}
	for obj := range callerParams {
		captured[obj] = true
	}

	c.invalidateClosureFactEffects(caller, mergedExit, captured)

	for obj := range captured {
		if val, ok := mergedExit.vars[obj]; ok {
			caller.vars[obj] = val
		}
	}
	for key := range caller.fields {
		if root := c.keyRoots[key]; root != nil && captured[root] {
			delete(caller.fields, key)
		}
	}
	for key, val := range mergedExit.fields {
		if root := c.keyRoots[key]; root != nil && captured[root] {
			caller.fields[key] = val
		}
	}
	for obj := range caller.ptrs {
		if captured[obj] {
			delete(caller.ptrs, obj)
		}
	}
	for obj, targets := range mergedExit.ptrs {
		if captured[obj] {
			caller.ptrs[obj] = clonePtrTargets(targets)
		}
	}
	if caller.alloc == nil {
		caller.alloc = make(map[string]*allocSiteState)
	}
	for base, site := range mergedExit.alloc {
		root := c.keyRoots[base]
		if root == nil || !captured[root] || site == nil {
			continue
		}
		caller.alloc[base] = &allocSiteState{next: site.next}
	}
}

func (c *checker) invalidateClosureFactEffects(caller, mergedExit *flowState, captured map[types.Object]bool) {
	if caller == nil || mergedExit == nil {
		return
	}
	for obj := range captured {
		va, oka := caller.vars[obj]
		vb, okb := mergedExit.vars[obj]
		if oka != okb || (oka && !valuesEqual(va, vb)) {
			c.invalidateFactsKey(caller, varKey(obj))
		}
	}
	seenFields := make(map[string]bool, len(caller.fields)+len(mergedExit.fields))
	for key := range caller.fields {
		seenFields[key] = true
	}
	for key := range mergedExit.fields {
		seenFields[key] = true
	}
	for key := range seenFields {
		va, oka := caller.fields[key]
		vb, okb := mergedExit.fields[key]
		if oka != okb || (oka && !valuesEqual(va, vb)) {
			c.invalidateFactsKey(caller, key)
		}
	}
	seenPtrs := make(map[types.Object]bool)
	for obj := range caller.ptrs {
		if captured[obj] {
			seenPtrs[obj] = true
		}
	}
	for obj := range mergedExit.ptrs {
		if captured[obj] {
			seenPtrs[obj] = true
		}
	}
	for obj := range seenPtrs {
		ta, oka := caller.ptrs[obj]
		tb, okb := mergedExit.ptrs[obj]
		if oka != okb || !ptrTargetsEqual(ta, tb) {
			c.invalidateFactsKey(caller, varKey(obj))
			for target := range ta {
				c.invalidateFactsKey(caller, target)
			}
			for target := range tb {
				c.invalidateFactsKey(caller, target)
			}
		}
	}
	seenSites := make(map[string]bool)
	for base := range caller.alloc {
		seenSites[base] = true
	}
	for base := range mergedExit.alloc {
		seenSites[base] = true
	}
	for base := range seenSites {
		root := c.keyRoots[base]
		if root != nil && !captured[root] {
			continue
		}
		sa, oka := caller.alloc[base]
		sb, okb := mergedExit.alloc[base]
		if oka != okb || (oka && sa != nil && sb != nil && sa.next != sb.next) {
			c.invalidateFactsKey(caller, base)
			for i := 0; i < maxObjectVersions; i++ {
				c.invalidateFactsKey(caller, fmt.Sprintf("%s#%d", base, i))
			}
			c.invalidateFactsKey(caller, base+"#old")
		}
	}
}

func (c *checker) overApproximateState(st *flowState) *flowState {
	out := st.clone()
	for obj, v := range out.vars {
		out.vars[obj] = value{tainted: v.tainted, lo: negInf, hi: posInf}
	}
	for key, v := range out.fields {
		out.fields[key] = value{tainted: v.tainted, lo: negInf, hi: posInf}
	}
	out.facts = make(map[string]value)
	return out
}

func (c *checker) closureFreeVars(lit *ast.FuncLit) map[types.Object]bool {
	if lit == nil {
		return nil
	}
	if c.closureFree == nil {
		c.closureFree = make(map[*ast.FuncLit]map[types.Object]bool)
	}
	if vars, ok := c.closureFree[lit]; ok {
		return vars
	}
	if c.closureFreeBusy == nil {
		c.closureFreeBusy = make(map[*ast.FuncLit]bool)
	}
	if c.closureFreeBusy[lit] {
		return nil
	}
	c.closureFreeBusy[lit] = true
	defer delete(c.closureFreeBusy, lit)

	vars := make(map[types.Object]bool)
	if lit.Body != nil {
		ast.Inspect(lit.Body, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.Ident:
				obj := c.objectForIdent(typed)
				if obj == nil {
					return true
				}
				if v, ok := obj.(*types.Var); ok && v != nil && (v.Pos() < lit.Pos() || v.Pos() > lit.End()) {
					vars[v] = true
				}
				if info, ok := c.closures[obj]; ok && info != nil && info.lit != nil && info.lit != lit {
					for free := range c.closureFreeVars(info.lit) {
						vars[free] = true
					}
				}
			case *ast.FuncLit:
				if typed != lit {
					for free := range c.closureFreeVars(typed) {
						vars[free] = true
					}
					return false
				}
			}
			return true
		})
	}
	c.closureFree[lit] = vars
	return vars
}

func (c *checker) closureStateKey(lit *ast.FuncLit, st *flowState, params map[types.Object]bool, args []value) string {
	free := c.closureFreeVars(lit)
	var b strings.Builder
	fmt.Fprintf(&b, "lit=%p|", lit)
	b.WriteString("args=")
	for _, v := range args {
		appendValueSignature(&b, v)
		b.WriteByte(',')
	}
	b.WriteString("|params=")
	paramIDs := make([]string, 0, len(params))
	for obj, ok := range params {
		if ok && obj != nil && free[obj] {
			paramIDs = append(paramIDs, objectSignatureID(obj))
		}
	}
	sort.Strings(paramIDs)
	for _, id := range paramIDs {
		b.WriteString(id)
		b.WriteByte(',')
	}
	b.WriteString("|closures=")
	closureIDs := make([]string, 0, len(c.closures))
	for obj, info := range c.closures {
		if obj == nil || info == nil || info.lit == nil {
			continue
		}
		closureIDs = append(closureIDs, fmt.Sprintf("%p=%p", obj, info.lit))
	}
	sort.Strings(closureIDs)
	for _, id := range closureIDs {
		b.WriteString(id)
		b.WriteByte(',')
	}
	if st == nil {
		return b.String()
	}
	type objValue struct {
		id string
		v  value
	}
	relevantTargets := make(map[string]bool)
	for obj := range free {
		for target := range st.ptrs[obj] {
			relevantTargets[target] = true
		}
	}
	b.WriteString("|vars=")
	vars := make([]objValue, 0, len(st.vars))
	for obj, v := range st.vars {
		if obj == nil || !free[obj] {
			continue
		}
		vars = append(vars, objValue{id: objectSignatureID(obj), v: v})
	}
	sort.Slice(vars, func(i, j int) bool { return vars[i].id < vars[j].id })
	for _, ov := range vars {
		b.WriteString(ov.id)
		b.WriteByte('=')
		appendValueSignature(&b, ov.v)
		b.WriteByte(',')
	}
	b.WriteString("|fields=")
	fieldKeys := make([]string, 0, len(st.fields))
	for key := range st.fields {
		if root := c.keyRoots[key]; root != nil && free[root] {
			fieldKeys = append(fieldKeys, key)
			continue
		}
		for target := range relevantTargets {
			if keyHasPrefix(key, target) {
				fieldKeys = append(fieldKeys, key)
				break
			}
		}
	}
	sort.Strings(fieldKeys)
	for _, key := range fieldKeys {
		b.WriteString(key)
		b.WriteByte('=')
		appendValueSignature(&b, st.fields[key])
		b.WriteByte(',')
	}
	b.WriteString("|ptrs=")
	ptrObjs := make([]types.Object, 0, len(st.ptrs))
	for obj := range st.ptrs {
		if obj != nil && free[obj] {
			ptrObjs = append(ptrObjs, obj)
		}
	}
	sort.Slice(ptrObjs, func(i, j int) bool {
		return objectSignatureID(ptrObjs[i]) < objectSignatureID(ptrObjs[j])
	})
	for _, obj := range ptrObjs {
		targets := st.ptrs[obj]
		targetList := make([]string, 0, len(targets))
		for target := range targets {
			targetList = append(targetList, target)
		}
		sort.Strings(targetList)
		b.WriteString(objectSignatureID(obj))
		b.WriteByte(':')
		for _, target := range targetList {
			b.WriteString(target)
			b.WriteByte(',')
		}
		b.WriteByte(';')
	}
	b.WriteString("|facts=")
	factKeys := make([]string, 0, len(st.facts))
	for key := range st.facts {
		relevant := false
		for dep := range c.factDeps[key] {
			if root := c.keyRoots[dep]; root != nil && free[root] {
				relevant = true
				break
			}
			for obj := range free {
				if keyHasPrefix(dep, varKey(obj)) {
					relevant = true
					break
				}
			}
			if relevant {
				break
			}
			for target := range relevantTargets {
				if keyHasPrefix(dep, target) {
					relevant = true
					break
				}
			}
			if relevant {
				break
			}
		}
		if relevant {
			factKeys = append(factKeys, key)
		}
	}
	sort.Strings(factKeys)
	for _, key := range factKeys {
		b.WriteString(key)
		b.WriteByte('=')
		appendValueSignature(&b, st.facts[key])
		b.WriteByte(',')
	}
	b.WriteString("|alloc=")
	allocBases := make([]string, 0, len(st.alloc))
	for base := range st.alloc {
		if root := c.keyRoots[base]; root != nil && free[root] {
			allocBases = append(allocBases, base)
		}
	}
	sort.Strings(allocBases)
	for _, base := range allocBases {
		next := 0
		if site := st.alloc[base]; site != nil {
			next = site.next
		}
		fmt.Fprintf(&b, "%s:%d,", base, next)
	}
	return b.String()
}

func (c *checker) coarseClosureKey(lit *ast.FuncLit, args []value) string {
	var b strings.Builder
	fmt.Fprintf(&b, "lit=%p|args=", lit)
	for _, v := range args {
		appendValueSignature(&b, v)
		b.WriteByte(',')
	}
	return b.String()
}

func widenArgs(args []value) []value {
	if len(args) == 0 {
		return nil
	}
	out := make([]value, len(args))
	for i, v := range args {
		out[i] = value{tainted: v.tainted, lo: negInf, hi: posInf}
	}
	return out
}

func objectSignatureID(obj types.Object) string {
	if obj == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%p", obj)
}

func appendValueSignature(b *strings.Builder, v value) {
	if v.tainted {
		b.WriteByte('t')
	} else {
		b.WriteByte('u')
	}
	fmt.Fprintf(b, ":%d:%d", v.lo, v.hi)
}

func newFlowState() *flowState {
	return &flowState{
		vars:   make(map[types.Object]value),
		fields: make(map[string]value),
		ptrs:   make(map[types.Object]map[string]bool),
		facts:  make(map[string]value),
		alloc:  make(map[string]*allocSiteState),
	}
}

func clonePtrTargets(targets map[string]bool) map[string]bool {
	if len(targets) == 0 {
		return nil
	}
	out := make(map[string]bool, len(targets))
	for target := range targets {
		out[target] = true
	}
	return out
}

func joinPtrTargets(a, b map[string]bool) map[string]bool {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := make(map[string]bool, len(a)+len(b))
	for target := range a {
		out[target] = true
	}
	for target := range b {
		out[target] = true
	}
	return out
}

func ptrTargetsEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for target := range a {
		if !b[target] {
			return false
		}
	}
	return true
}

func cloneParams(params map[types.Object]bool) map[types.Object]bool {
	out := make(map[types.Object]bool, len(params))
	for obj, ok := range params {
		if ok {
			out[obj] = true
		}
	}
	return out
}

func (st *flowState) clone() *flowState {
	out := newFlowState()
	if st == nil {
		return out
	}
	for obj, v := range st.vars {
		out.vars[obj] = v
	}
	for key, v := range st.fields {
		out.fields[key] = v
	}
	for obj, targets := range st.ptrs {
		out.ptrs[obj] = clonePtrTargets(targets)
	}
	for key, v := range st.facts {
		out.facts[key] = v
	}
	for base, site := range st.alloc {
		if site == nil {
			continue
		}
		out.alloc[base] = &allocSiteState{next: site.next}
	}
	return out
}

func (c *checker) joinStates(a, b *flowState, params map[types.Object]bool) *flowState {
	if a == nil {
		return b.clone()
	}
	if b == nil {
		return a.clone()
	}
	out := newFlowState()
	seenVars := make(map[types.Object]bool)
	for obj := range a.vars {
		seenVars[obj] = true
	}
	for obj := range b.vars {
		seenVars[obj] = true
	}
	for obj := range seenVars {
		va := c.stateVarValue(a, obj, params)
		vb := c.stateVarValue(b, obj, params)
		out.vars[obj] = joinValue(va, vb)
	}
	seenFields := make(map[string]bool)
	for key := range a.fields {
		seenFields[key] = true
	}
	for key := range b.fields {
		seenFields[key] = true
	}
	for key := range seenFields {
		va := c.stateFieldValue(a, key, params)
		vb := c.stateFieldValue(b, key, params)
		out.fields[key] = joinValue(va, vb)
	}
	for obj, ta := range a.ptrs {
		joined := joinPtrTargets(ta, b.ptrs[obj])
		if len(joined) > 0 {
			out.ptrs[obj] = joined
		}
	}
	for obj, tb := range b.ptrs {
		if _, ok := a.ptrs[obj]; ok {
			continue
		}
		if joined := clonePtrTargets(tb); len(joined) > 0 {
			out.ptrs[obj] = joined
		}
	}
	for key, va := range a.facts {
		if vb, ok := b.facts[key]; ok {
			out.facts[key] = joinValue(va, vb)
		}
	}
	for base, sa := range a.alloc {
		if sb, ok := b.alloc[base]; ok {
			next := sa.next
			if sb != nil && (sa == nil || sb.next > next) {
				next = sb.next
			}
			out.alloc[base] = &allocSiteState{next: next}
		} else if sa != nil {
			out.alloc[base] = &allocSiteState{next: sa.next}
		}
	}
	for base, sb := range b.alloc {
		if _, ok := a.alloc[base]; ok {
			continue
		}
		if sb != nil {
			out.alloc[base] = &allocSiteState{next: sb.next}
		}
	}
	return out
}

func (c *checker) stateVarValue(st *flowState, obj types.Object, params map[types.Object]bool) value {
	if st != nil {
		if v, ok := st.vars[obj]; ok {
			return v
		}
	}
	if params[obj] {
		return c.paramInitialValue(obj.Type())
	}
	return value{}
}

func (c *checker) stateFieldValue(st *flowState, key string, params map[types.Object]bool) value {
	if st != nil {
		if v, ok := st.fields[key]; ok {
			return v
		}
	}
	return c.defaultStorageValue(st, c.keyRoots[key], params)
}

func (c *checker) joinOptional(a, b *flowState, params map[types.Object]bool) *flowState {
	if a == nil {
		if b == nil {
			return nil
		}
		return b.clone()
	}
	if b == nil {
		return a.clone()
	}
	return c.joinStates(a, b, params)
}

func joinValue(a, b value) value {
	return value{
		tainted: a.tainted || b.tainted,
		lo:      minEndpoint(a.lo, b.lo),
		hi:      maxEndpoint(a.hi, b.hi),
	}
}

func minEndpoint(a, b int64) int64 {
	if a == negInf || b == negInf {
		return negInf
	}
	if a < b {
		return a
	}
	return b
}

func maxEndpoint(a, b int64) int64 {
	if a == posInf || b == posInf {
		return posInf
	}
	if a > b {
		return a
	}
	return b
}

func valuesEqual(a, b value) bool {
	return a.tainted == b.tainted && a.lo == b.lo && a.hi == b.hi
}

func statesEqual(a, b *flowState) bool {
	if a == nil || b == nil {
		return a == b
	}
	if len(a.vars) != len(b.vars) || len(a.fields) != len(b.fields) ||
		len(a.ptrs) != len(b.ptrs) || len(a.facts) != len(b.facts) ||
		len(a.alloc) != len(b.alloc) {
		return false
	}
	for obj, va := range a.vars {
		vb, ok := b.vars[obj]
		if !ok || !valuesEqual(va, vb) {
			return false
		}
	}
	for key, va := range a.fields {
		vb, ok := b.fields[key]
		if !ok || !valuesEqual(va, vb) {
			return false
		}
	}
	for obj, ta := range a.ptrs {
		tb, ok := b.ptrs[obj]
		if !ok || !ptrTargetsEqual(ta, tb) {
			return false
		}
	}
	for key, va := range a.facts {
		vb, ok := b.facts[key]
		if !ok || !valuesEqual(va, vb) {
			return false
		}
	}
	for base := range a.alloc {
		if _, ok := b.alloc[base]; !ok {
			return false
		}
	}
	return true
}

func (c *checker) paramInitialValue(t types.Type) value {
	v := unboundedValue(true)
	basic, ok := c.basicType(t)
	if !ok {
		return v
	}
	switch basic.Kind() {
	case types.Int8:
		v.lo, v.hi = -128, 127
	case types.Uint8:
		v.lo, v.hi = 0, 255
	case types.Int16:
		v.lo, v.hi = -32768, 32767
	case types.Uint16:
		v.lo, v.hi = 0, 65535
	case types.Int32:
		v.lo, v.hi = -2147483648, 2147483647
	case types.Uint32:
		v.lo, v.hi = 0, 4294967295
	case types.Uint, types.Uintptr, types.Uint64:
		v.lo = 0
		v.hi = posInf
	}
	return v
}

func (c *checker) basicType(t types.Type) (*types.Basic, bool) {
	if t == nil {
		return nil, false
	}
	b, ok := types.Unalias(t).Underlying().(*types.Basic)
	return b, ok
}

func (c *checker) applyTypeBounds(v value, t types.Type) value {
	b, ok := c.basicType(t)
	if !ok {
		return v
	}
	switch b.Kind() {
	case types.Int8:
		return clampToBounds(v, -128, 127)
	case types.Uint8:
		return clampToBounds(v, 0, 255)
	case types.Int16:
		return clampToBounds(v, -32768, 32767)
	case types.Uint16:
		return clampToBounds(v, 0, 65535)
	case types.Int32:
		return clampToBounds(v, -2147483648, 2147483647)
	case types.Uint32:
		return clampToBounds(v, 0, 4294967295)
	case types.Uint, types.Uintptr, types.Uint64:
		if v.lo < 0 || v.lo > v.hi {
			return value{tainted: v.tainted, lo: 0, hi: posInf}
		}
	}
	return v
}

func clampToBounds(v value, lo, hi int64) value {
	// Go integer arithmetic wraps modulo the concrete type width. If the
	// mathematical interval can leave the target range, the wrapped result can
	// occupy the full type range, so widen instead of clipping the endpoint.
	if v.lo < lo || v.hi > hi || v.lo > hi || v.hi < lo || v.lo > v.hi {
		return value{tainted: v.tainted, lo: lo, hi: hi}
	}
	return v
}

func (c *checker) registerKey(key string, root types.Object) {
	if key == "" || root == nil {
		return
	}
	if c.keyRoots == nil {
		c.keyRoots = make(map[string]types.Object)
	}
	c.keyRoots[key] = root
}

func varKey(obj types.Object) string {
	return fmt.Sprintf("v:%p", obj)
}

func fieldID(field *types.Var) string {
	return fmt.Sprintf("f:%p", field)
}

func (c *checker) defaultStorageValue(st *flowState, root types.Object, params map[types.Object]bool) value {
	if root == nil {
		return value{}
	}
	if params[root] {
		return unboundedValue(true)
	}
	if st != nil {
		if v, ok := st.vars[root]; ok && v.tainted {
			return unboundedValue(true)
		}
	}
	return value{}
}

func (c *checker) lookupStorage(st *flowState, key string, root types.Object, t types.Type, params map[types.Object]bool) value {
	var v value
	if root != nil && key == varKey(root) {
		if stored, ok := st.vars[root]; ok {
			v = stored
		} else {
			v = c.defaultStorageValue(st, root, params)
		}
	} else if stored, ok := st.fields[key]; ok {
		v = stored
	} else {
		v = c.defaultStorageValue(st, root, params)
	}
	return c.applyTypeBounds(v, t)
}

func (c *checker) setStorageNoInvalidate(st *flowState, key string, root types.Object, t types.Type, v value) {
	v = c.applyTypeBounds(v, t)
	if root != nil && key == varKey(root) {
		st.vars[root] = v
	} else {
		st.fields[key] = v
	}
}

func (c *checker) storeStorage(st *flowState, key string, root types.Object, t types.Type, v value) {
	c.invalidateFactsKey(st, key)
	c.setStorageNoInvalidate(st, key, root, t, v)
}

func (c *checker) invalidateFactsKey(st *flowState, changed string) {
	if st == nil || changed == "" {
		return
	}
	for factKey := range st.facts {
		deps := c.factDeps[factKey]
		for dep := range deps {
			if depMatchesChange(dep, changed) {
				delete(st.facts, factKey)
				break
			}
		}
	}
}

func depMatchesChange(dep, changed string) bool {
	return keyHasPrefix(dep, changed)
}

func keyHasPrefix(key, prefix string) bool {
	if key == prefix {
		return true
	}
	return strings.HasPrefix(key, prefix+".") ||
		strings.HasPrefix(key, prefix+"[") ||
		strings.HasPrefix(key, prefix+":")
}

func (c *checker) resetFieldsPrefix(st *flowState, prefix string, root types.Object) {
	if st == nil {
		return
	}
	var removed []string
	for key := range st.fields {
		if keyHasPrefix(key, prefix) {
			delete(st.fields, key)
			removed = append(removed, key)
		}
	}
	for _, key := range removed {
		c.invalidateFactsKey(st, key)
	}
	c.invalidateFactsKey(st, prefix)
	c.registerKey(prefix, root)
}

func (c *checker) allocateObjectKey(st *flowState, obj types.Object, site token.Pos) string {
	base := fmt.Sprintf("new:%p:%d", obj, site)
	c.registerKey(base, obj)
	if st.alloc == nil {
		st.alloc = make(map[string]*allocSiteState)
	}
	siteState := st.alloc[base]
	if siteState == nil {
		siteState = &allocSiteState{}
		st.alloc[base] = siteState
	}
	if siteState.next < 0 || siteState.next >= maxObjectVersions {
		siteState.next = 0
	}
	slot := fmt.Sprintf("%s#%d", base, siteState.next)
	siteState.next = (siteState.next + 1) % maxObjectVersions
	c.registerKey(slot, obj)
	c.evictObjectSlotIfAliased(st, slot, base+"#old", obj)
	c.invalidateFactsKey(st, slot)
	return slot
}

func (c *checker) evictObjectSlotIfAliased(st *flowState, slot, summary string, root types.Object) {
	aliased := false
	for _, targets := range st.ptrs {
		if targets[slot] {
			aliased = true
			break
		}
	}
	if !aliased {
		var removed []string
		for key := range st.fields {
			if keyHasPrefix(key, slot) {
				delete(st.fields, key)
				removed = append(removed, key)
			}
		}
		for _, key := range removed {
			c.invalidateFactsKey(st, key)
		}
		c.invalidateFactsKey(st, slot)
		return
	}
	c.registerKey(summary, root)
	for _, targets := range st.ptrs {
		if targets[slot] {
			delete(targets, slot)
			targets[summary] = true
		}
	}
	var moved []string
	for key := range st.fields {
		if keyHasPrefix(key, slot) {
			moved = append(moved, key)
		}
	}
	for _, key := range moved {
		val := st.fields[key]
		delete(st.fields, key)
		newKey := summary + strings.TrimPrefix(key, slot)
		c.registerKey(newKey, root)
		if existing, ok := st.fields[newKey]; ok {
			st.fields[newKey] = joinValue(existing, val)
		} else {
			st.fields[newKey] = val
		}
		c.invalidateFactsKey(st, key)
	}
	c.invalidateFactsKey(st, slot)
	c.invalidateFactsKey(st, summary)
}

func (c *checker) ptrTargetKey(obj types.Object, st *flowState) (string, types.Object, bool) {
	if st != nil {
		if targets, ok := st.ptrs[obj]; ok {
			if len(targets) != 1 {
				return "", nil, false
			}
			for target := range targets {
				root := c.keyRoots[target]
				if root == nil {
					root = obj
				}
				return target, root, true
			}
		}
	}
	c.registerKey(varKey(obj), obj)
	return varKey(obj), obj, true
}

func (c *checker) constantIntExpr(expr ast.Expr) (int64, bool) {
	expr = unwrapParens(expr)
	if expr == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return 0, false
	}
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil {
		if tv.Value.Kind() == constant.Int {
			if n, ok := constant.Int64Val(tv.Value); ok {
				return n, true
			}
		}
	}
	if id, ok := expr.(*ast.Ident); ok {
		if con, ok := c.objectForIdent(id).(*types.Const); ok && con != nil && con.Val() != nil && con.Val().Kind() == constant.Int {
			if n, ok := constant.Int64Val(con.Val()); ok {
				return n, true
			}
		}
	}
	return 0, false
}

func (c *checker) indexAccessKey(baseKey string, index ast.Expr) (string, bool) {
	if n, ok := c.constantIntExpr(index); ok {
		return fmt.Sprintf("%s[%d]", baseKey, n), true
	}
	return baseKey + "[]", false
}

func (c *checker) exprLocKey(expr ast.Expr, st *flowState, params map[types.Object]bool) (string, types.Object, bool) {
	expr = unwrapParens(expr)
	switch e := expr.(type) {
	case *ast.Ident:
		obj := c.objectForIdent(e)
		v, ok := obj.(*types.Var)
		if !ok || v == nil {
			return "", nil, false
		}
		return c.ptrTargetKey(v, st)
	case *ast.SelectorExpr:
		return c.selectorKey(e, st, params)
	case *ast.IndexExpr:
		baseKey, root, ok := c.exprLocKey(e.X, st, params)
		if !ok {
			return "", nil, false
		}
		key, _ := c.indexAccessKey(baseKey, e.Index)
		c.registerKey(key, root)
		return key, root, true
	case *ast.StarExpr:
		return c.starKey(e, st, params)
	}
	return "", nil, false
}

func (c *checker) selectorKey(sel *ast.SelectorExpr, st *flowState, params map[types.Object]bool) (string, types.Object, bool) {
	if sel == nil || sel.Sel == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return "", nil, false
	}
	selection := c.pass.TypesInfo.Selections[sel]
	if selection == nil || selection.Kind() != types.FieldVal {
		return "", nil, false
	}
	baseKey, root, ok := c.exprLocKey(sel.X, st, params)
	if !ok {
		return "", nil, false
	}
	baseType := c.pass.TypesInfo.TypeOf(sel.X)
	fields, ok := c.fieldPathByIndex(baseType, selection.Index())
	if !ok {
		if field, ok := selection.Obj().(*types.Var); ok {
			fields = []*types.Var{field}
		} else {
			return "", nil, false
		}
	}
	key := baseKey
	for _, field := range fields {
		key += "." + fieldID(field)
	}
	c.registerKey(key, root)
	return key, root, true
}

func (c *checker) starTargetKeys(star *ast.StarExpr, st *flowState, params map[types.Object]bool) ([]string, types.Object, bool) {
	if star == nil {
		return nil, nil, false
	}
	x := unwrapParens(star.X)
	if id, ok := x.(*ast.Ident); ok {
		if obj := c.objectForIdent(id); obj != nil && st != nil {
			if targets, ok := st.ptrs[obj]; ok && len(targets) > 0 {
				keys := make([]string, 0, len(targets))
				for target := range targets {
					keys = append(keys, target)
				}
				root := c.keyRoots[keys[0]]
				if root == nil {
					root = obj
				}
				return keys, root, true
			}
		}
	}
	key, root, ok := c.exprLocKey(x, st, params)
	if !ok {
		return nil, nil, false
	}
	c.registerKey(key, root)
	return []string{key}, root, true
}

func (c *checker) starKey(star *ast.StarExpr, st *flowState, params map[types.Object]bool) (string, types.Object, bool) {
	keys, root, ok := c.starTargetKeys(star, st, params)
	if !ok || len(keys) != 1 {
		return "", nil, false
	}
	return keys[0], root, true
}

func (c *checker) keyRoot(key string, fallback types.Object) types.Object {
	if root := c.keyRoots[key]; root != nil {
		return root
	}
	return fallback
}

func (c *checker) fieldPathByIndex(t types.Type, index []int) ([]*types.Var, bool) {
	if t == nil || len(index) == 0 {
		return nil, false
	}
	cur := c.derefType(types.Unalias(t))
	out := make([]*types.Var, 0, len(index))
	for _, idx := range index {
		st := structUnderlying(cur)
		if st == nil || idx < 0 || idx >= st.NumFields() {
			return nil, false
		}
		field := st.Field(idx)
		out = append(out, field)
		cur = c.derefType(types.Unalias(field.Type()))
	}
	return out, true
}

func (c *checker) derefType(t types.Type) types.Type {
	if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
		return types.Unalias(ptr.Elem())
	}
	return types.Unalias(t)
}

func structUnderlying(t types.Type) *types.Struct {
	if t == nil {
		return nil
	}
	st, _ := types.Unalias(t).Underlying().(*types.Struct)
	return st
}

func (c *checker) objectForIdent(id *ast.Ident) types.Object {
	if id == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Uses[id]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Defs[id]
}

func (c *checker) walkBlock(stmts []ast.Stmt, st *flowState, params map[types.Object]bool) flowResult {
	cur := st
	if cur == nil {
		cur = newFlowState()
	}
	var breaks, conts map[string]*flowState
	exited := false
	for _, stmt := range stmts {
		if exited {
			labeled, ok := stmt.(*ast.LabeledStmt)
			if !ok || labeled == nil || labeled.Label == nil || c.labels == nil {
				continue
			}
			info := c.labels[labeled.Label.Name]
			if info == nil || info.incoming == nil {
				continue
			}
			res := c.walkStmt(labeled, info.incoming.clone(), params)
			breaks = c.mergeEdgeMap(breaks, res.breaks, params)
			conts = c.mergeEdgeMap(conts, res.conts, params)
			if res.exits {
				cur = res.state
				continue
			}
			cur = res.state
			exited = false
			continue
		}
		res := c.walkStmt(stmt, cur, params)
		breaks = c.mergeEdgeMap(breaks, res.breaks, params)
		conts = c.mergeEdgeMap(conts, res.conts, params)
		if res.exits {
			exited = true
			cur = res.state
			continue
		}
		cur = res.state
	}
	if exited {
		return flowResult{state: cur, exits: true, breaks: breaks, conts: conts}
	}
	return flowResult{state: cur, breaks: breaks, conts: conts}
}

func (c *checker) walkStmt(stmt ast.Stmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil {
		return flowResult{state: st}
	}
	switch typed := stmt.(type) {
	case *ast.AssignStmt:
		return flowResult{state: c.walkAssign(typed, st, params)}
	case *ast.DeclStmt:
		return flowResult{state: c.walkDeclStmt(typed, st, params)}
	case *ast.ExprStmt:
		c.walkExpr(typed.X, st, params)
		if isPanicCall(c.pass, typed.X) {
			return flowResult{state: st, exits: true}
		}
		return flowResult{state: st}
	case *ast.ReturnStmt:
		for _, result := range typed.Results {
			c.analyzeReturnedClosure(result, st, params)
			c.walkExpr(result, st, params)
		}
		c.returnStates = append(c.returnStates, st.clone())
		return flowResult{state: st, exits: true}
	case *ast.BranchStmt:
		return c.walkBranch(typed, st, params)
	case *ast.BlockStmt:
		return c.walkBlock(typed.List, st, params)
	case *ast.IfStmt:
		return c.walkIf(typed, st, params)
	case *ast.ForStmt:
		return c.walkFor(typed, st, params)
	case *ast.RangeStmt:
		return c.walkRange(typed, st, params)
	case *ast.SwitchStmt:
		return c.walkSwitch(typed, st, params)
	case *ast.TypeSwitchStmt:
		return c.walkTypeSwitch(typed, st, params)
	case *ast.SelectStmt:
		return c.walkSelect(typed, st, params)
	case *ast.DeferStmt:
		if !c.walkDeferCall(typed.Call, st, params) {
			c.walkExpr(typed.Call, st, params)
		}
		return flowResult{state: st}
	case *ast.GoStmt:
		c.walkExpr(typed.Call, st, params)
		return flowResult{state: st}
	case *ast.SendStmt:
		c.walkExpr(typed.Chan, st, params)
		c.walkExpr(typed.Value, st, params)
		return flowResult{state: st}
	case *ast.IncDecStmt:
		c.walkExpr(typed.X, st, params)
		return flowResult{state: st}
	case *ast.LabeledStmt:
		return c.walkLabeled(typed, st, params)
	default:
		return flowResult{state: st}
	}
}

func (c *checker) analyzeReturnedClosure(expr ast.Expr, st *flowState, params map[types.Object]bool) {
	expr = unwrapParens(expr)
	if lit, ok := expr.(*ast.FuncLit); ok && lit != nil {
		c.analyzeClosure(lit, st.clone(), params, nil, false)
		return
	}
	if id, ok := expr.(*ast.Ident); ok {
		if obj := c.objectForIdent(id); obj != nil {
			if info, ok := c.closures[obj]; ok && info != nil && info.lit != nil {
				info.called = true
				c.analyzeClosure(info.lit, st.clone(), params, nil, false)
			}
		}
	}
}

func (c *checker) walkBranch(stmt *ast.BranchStmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil || stmt.Tok == token.FALLTHROUGH {
		return flowResult{state: st}
	}
	switch stmt.Tok {
	case token.BREAK:
		key := c.topTarget()
		if stmt.Label != nil && c.labelTargets != nil {
			if k, ok := c.labelTargets[stmt.Label.Name]; ok {
				key = k
			}
		}
		return flowResult{state: st, exits: true, breaks: singleEdge(key, st)}
	case token.CONTINUE:
		key := c.topLoopTarget()
		if stmt.Label != nil && c.labelTargets != nil {
			if k, ok := c.labelTargets[stmt.Label.Name]; ok {
				key = k
			}
		}
		return flowResult{state: st, exits: true, conts: singleEdge(key, st)}
	case token.GOTO:
		if stmt.Label != nil {
			c.updateLabelIncoming(stmt.Label.Name, st, params)
		}
		return flowResult{state: st, exits: true}
	default:
		return flowResult{state: st, exits: true}
	}
}

func (c *checker) updateLabelIncoming(name string, st *flowState, params map[types.Object]bool) {
	if name == "" || st == nil {
		return
	}
	if c.labels == nil {
		c.labels = make(map[string]*labelInfo)
	}
	info := c.labels[name]
	if info == nil {
		info = &labelInfo{}
		c.labels[name] = info
	}
	if info.incoming == nil {
		info.incoming = st.clone()
		c.labelChanged = true
		return
	}
	joined := c.joinStates(info.incoming, st, params)
	if !statesEqual(joined, info.incoming) {
		info.incoming = joined
		c.labelChanged = true
	}
}

func (c *checker) walkLabeled(stmt *ast.LabeledStmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil {
		return flowResult{state: st}
	}
	entry := st.clone()
	if stmt.Label != nil && c.labels != nil {
		if info := c.labels[stmt.Label.Name]; info != nil && info.incoming != nil {
			entry = c.joinStates(entry, info.incoming, params)
		}
	}
	oldPending := c.pendingLabel
	if stmt.Label != nil {
		c.pendingLabel = stmt.Label.Name
	}
	res := c.walkStmt(stmt.Stmt, entry, params)
	c.pendingLabel = oldPending
	return res
}

func (c *checker) walkExprList(exprs []ast.Expr, st *flowState, params map[types.Object]bool) {
	for _, expr := range exprs {
		c.walkExpr(expr, st, params)
	}
}

func (c *checker) walkAssign(stmt *ast.AssignStmt, st *flowState, params map[types.Object]bool) *flowState {
	if stmt == nil {
		return st
	}
	for _, lhs := range stmt.Lhs {
		if _, ok := lhs.(*ast.Ident); !ok {
			c.walkExpr(lhs, st, params)
		}
	}
	if stmt.Tok == token.DEFINE || stmt.Tok == token.ASSIGN {
		if len(stmt.Lhs) == len(stmt.Rhs) {
			values := make([]value, len(stmt.Rhs))
			isSpecial := make([]bool, len(stmt.Rhs))
			for i, rhs := range stmt.Rhs {
				values[i], isSpecial[i] = c.walkAssignRHS(rhs, stmt.Lhs[i], st, params)
			}
			for i, lhs := range stmt.Lhs {
				if isSpecial[i] {
					continue
				}
				c.assignValueToTarget(lhs, values[i], st, params)
			}
			return st
		}
		if len(stmt.Lhs) == 2 && len(stmt.Rhs) == 1 {
			rhs := stmt.Rhs[0]
			c.walkExpr(rhs, st, params)
			val := c.classify(rhs, st, params)
			c.assignValueToTarget(stmt.Lhs[0], val, st, params)
			c.assignValueToTarget(stmt.Lhs[1], value{}, st, params)
			return st
		}
		for i, rhs := range stmt.Rhs {
			c.walkExpr(rhs, st, params)
			val := c.classify(rhs, st, params)
			if i < len(stmt.Lhs) {
				c.assignValueToTarget(stmt.Lhs[i], val, st, params)
			}
		}
		return st
	}
	for _, rhs := range stmt.Rhs {
		c.walkExpr(rhs, st, params)
	}
	if len(stmt.Lhs) != len(stmt.Rhs) {
		for _, lhs := range stmt.Lhs {
			c.assignValueToTarget(lhs, value{}, st, params)
		}
		return st
	}
	for i := range stmt.Lhs {
		lhsVal := c.classify(stmt.Lhs[i], st, params)
		rhsVal := c.classify(stmt.Rhs[i], st, params)
		out := c.applyBinaryOp(compoundBinaryOp(stmt.Tok), lhsVal, rhsVal)
		c.assignValueToTarget(stmt.Lhs[i], out, st, params)
	}
	return st
}

func compoundBinaryOp(tok token.Token) token.Token {
	switch tok {
	case token.ADD_ASSIGN:
		return token.ADD
	case token.SUB_ASSIGN:
		return token.SUB
	case token.MUL_ASSIGN:
		return token.MUL
	case token.QUO_ASSIGN:
		return token.QUO
	case token.REM_ASSIGN:
		return token.REM
	case token.AND_ASSIGN:
		return token.AND
	case token.OR_ASSIGN:
		return token.OR
	case token.XOR_ASSIGN:
		return token.XOR
	case token.SHL_ASSIGN:
		return token.SHL
	case token.SHR_ASSIGN:
		return token.SHR
	case token.AND_NOT_ASSIGN:
		return token.AND_NOT
	default:
		return token.ILLEGAL
	}
}

// walkAssignRHS evaluates an assignment RHS and handles closure/pointer/struct
// special targets. It returns true when the target was fully handled here.
func (c *checker) walkAssignRHS(rhs ast.Expr, lhs ast.Expr, st *flowState, params map[types.Object]bool) (value, bool) {
	rhs = unwrapParens(rhs)
	lhsObj := c.identVar(lhs)
	if lit, ok := rhs.(*ast.FuncLit); ok {
		if lhsObj != nil {
			c.registerClosure(lhsObj, lit)
			delete(st.ptrs, lhsObj)
			st.vars[lhsObj] = value{}
			c.invalidateFactsKey(st, varKey(lhsObj))
			return value{}, true
		}
		c.registerAnonymousClosure(lit)
		return value{}, false
	}
	if lhsObj != nil {
		if isPointerType(lhsObj.Type()) {
			c.walkExpr(rhs, st, params)
			c.assignPointerVar(lhsObj, rhs, st, params)
			return value{}, true
		}
		if lit, ok := compositeExpr(rhs); ok && structUnderlying(compositeType(c.pass, lit)) != nil {
			c.walkCompositeElements(lit, st, params)
			c.assignStructComposite(lhsObj, lit, st, params)
			return value{}, true
		}
		if structUnderlying(lhsObj.Type()) != nil {
			if srcKey, srcRoot, ok := c.structSourceKey(rhs, st, params); ok {
				c.walkExpr(rhs, st, params)
				c.assignStructCopy(lhsObj, srcKey, srcRoot, st, params)
				return value{}, true
			}
		}
	}
	if _, ok := lhs.(*ast.SelectorExpr); ok {
		if lit, ok := compositeExpr(rhs); ok && structUnderlying(compositeType(c.pass, lit)) != nil {
			c.walkCompositeElements(lit, st, params)
			if key, root, ok := c.selectorKey(lhs.(*ast.SelectorExpr), st, params); ok {
				c.resetFieldsPrefix(st, key, root)
				c.invalidateFactsKey(st, key)
				c.initCompositeLiteral(key, root, lit, st, params)
				return value{}, true
			}
		}
	}
	c.walkExpr(rhs, st, params)
	return c.classify(rhs, st, params), false
}

func (c *checker) identVar(expr ast.Expr) *types.Var {
	expr = unwrapParens(expr)
	id, ok := expr.(*ast.Ident)
	if !ok || id == nil {
		return nil
	}
	obj := c.objectForIdent(id)
	v, _ := obj.(*types.Var)
	if v == nil || v.Name() == "_" {
		return nil
	}
	return v
}

func isPointerType(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := types.Unalias(t).Underlying().(*types.Pointer)
	return ok
}

func compositeExpr(expr ast.Expr) (*ast.CompositeLit, bool) {
	expr = unwrapParens(expr)
	switch e := expr.(type) {
	case *ast.CompositeLit:
		return e, true
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			if lit, ok := unwrapParens(e.X).(*ast.CompositeLit); ok {
				return lit, true
			}
		}
	}
	return nil, false
}

func compositeType(pass *analysis.Pass, lit *ast.CompositeLit) types.Type {
	if pass == nil || pass.TypesInfo == nil || lit == nil {
		return nil
	}
	return pass.TypesInfo.TypeOf(lit)
}

func (c *checker) walkCompositeElements(lit *ast.CompositeLit, st *flowState, params map[types.Object]bool) {
	if lit == nil {
		return
	}
	for _, elt := range lit.Elts {
		switch e := elt.(type) {
		case *ast.KeyValueExpr:
			if e != nil {
				if _, ok := e.Key.(*ast.Ident); !ok {
					c.walkExpr(e.Key, st, params)
				}
				c.walkExpr(e.Value, st, params)
			}
		default:
			c.walkExpr(e, st, params)
		}
	}
}

func (c *checker) assignPointerVar(obj *types.Var, rhs ast.Expr, st *flowState, params map[types.Object]bool) {
	rhs = unwrapParens(rhs)
	if lit, ok := compositeExpr(rhs); ok {
		newKey := c.allocateObjectKey(st, obj, lit.Pos())
		c.resetFieldsPrefix(st, newKey, obj)
		st.ptrs[obj] = map[string]bool{newKey: true}
		st.vars[obj] = value{}
		c.invalidateFactsKey(st, varKey(obj))
		c.invalidateFactsKey(st, newKey)
		c.initCompositeLiteral(newKey, obj, lit, st, params)
		return
	}
	if targets, root, ok := c.pointerTargetsFromExpr(rhs, st, params); ok && len(targets) > 0 {
		set := make(map[string]bool, len(targets))
		for _, target := range targets {
			set[target] = true
			c.registerKey(target, root)
		}
		st.ptrs[obj] = set
		st.vars[obj] = value{}
		c.invalidateFactsKey(st, varKey(obj))
		return
	}
	delete(st.ptrs, obj)
	c.resetFieldsPrefix(st, varKey(obj), obj)
	st.vars[obj] = value{}
	c.invalidateFactsKey(st, varKey(obj))
}

func (c *checker) pointerTargetsFromExpr(expr ast.Expr, st *flowState, params map[types.Object]bool) ([]string, types.Object, bool) {
	expr = unwrapParens(expr)
	if un, ok := expr.(*ast.UnaryExpr); ok && un.Op == token.AND {
		key, root, ok := c.exprLocKey(un.X, st, params)
		if !ok {
			return nil, nil, false
		}
		return []string{key}, root, true
	}
	if id, ok := expr.(*ast.Ident); ok {
		obj := c.objectForIdent(id)
		if v, ok := obj.(*types.Var); ok && v != nil {
			if st != nil {
				if targets, ok := st.ptrs[v]; ok && len(targets) > 0 {
					keys := make([]string, 0, len(targets))
					for target := range targets {
						keys = append(keys, target)
					}
					root := c.keyRoot(keys[0], v)
					return keys, root, true
				}
			}
			key, root, ok := c.ptrTargetKey(v, st)
			if ok {
				return []string{key}, root, true
			}
		}
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok {
		key, root, ok := c.selectorKey(sel, st, params)
		if ok {
			return []string{key}, root, true
		}
	}
	return nil, nil, false
}

func (c *checker) structSourceKey(expr ast.Expr, st *flowState, params map[types.Object]bool) (string, types.Object, bool) {
	expr = unwrapParens(expr)
	if un, ok := expr.(*ast.UnaryExpr); ok && un.Op == token.AND {
		return "", nil, false
	}
	if star, ok := expr.(*ast.StarExpr); ok {
		return c.starKey(star, st, params)
	}
	if id, ok := expr.(*ast.Ident); ok {
		obj := c.objectForIdent(id)
		if v, ok := obj.(*types.Var); ok && v != nil && structUnderlying(v.Type()) != nil {
			c.registerKey(varKey(v), v)
			return varKey(v), v, true
		}
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok {
		if c.pass.TypesInfo != nil && structUnderlying(c.pass.TypesInfo.TypeOf(sel)) != nil {
			return c.selectorKey(sel, st, params)
		}
	}
	return "", nil, false
}

func (c *checker) assignStructComposite(obj *types.Var, lit *ast.CompositeLit, st *flowState, params map[types.Object]bool) {
	targetKey := varKey(obj)
	c.registerKey(targetKey, obj)
	c.resetFieldsPrefix(st, targetKey, obj)
	delete(st.ptrs, obj)
	st.vars[obj] = value{}
	c.invalidateFactsKey(st, targetKey)
	c.initCompositeLiteral(targetKey, obj, lit, st, params)
}

func (c *checker) assignStructCopy(obj *types.Var, srcKey string, srcRoot types.Object, st *flowState, params map[types.Object]bool) {
	targetKey := varKey(obj)
	c.registerKey(targetKey, obj)
	c.resetFieldsPrefix(st, targetKey, obj)
	delete(st.ptrs, obj)
	st.vars[obj] = value{}
	c.invalidateFactsKey(st, targetKey)
	c.copyStructFields(srcKey, srcRoot, obj.Type(), targetKey, obj, obj.Type(), st, params, 0)
}

func (c *checker) copyStructFields(srcKey string, srcRoot types.Object, srcType types.Type, dstKey string, dstRoot types.Object, dstType types.Type, st *flowState, params map[types.Object]bool, depth int) {
	stStruct := structUnderlying(srcType)
	if stStruct == nil || depth > maxCopyDepth {
		return
	}
	for i := 0; i < stStruct.NumFields(); i++ {
		f := stStruct.Field(i)
		srcFieldKey := srcKey + "." + fieldID(f)
		dstFieldKey := dstKey + "." + fieldID(f)
		c.registerKey(srcFieldKey, srcRoot)
		c.registerKey(dstFieldKey, dstRoot)
		var val value
		if stored, ok := st.fields[srcFieldKey]; ok {
			val = stored
		} else {
			val = c.defaultStorageValue(st, srcRoot, params)
		}
		val = c.applyTypeBounds(val, f.Type())
		st.fields[dstFieldKey] = val
		if structUnderlying(f.Type()) != nil {
			c.copyStructFields(srcFieldKey, srcRoot, f.Type(), dstFieldKey, dstRoot, f.Type(), st, params, depth+1)
		}
	}
}

func (c *checker) initCompositeLiteral(targetKey string, root types.Object, lit *ast.CompositeLit, st *flowState, params map[types.Object]bool) {
	if lit == nil {
		return
	}
	structType := structUnderlying(compositeType(c.pass, lit))
	if structType == nil {
		return
	}
	specified := make(map[string]ast.Expr)
	var unkeyed []ast.Expr
	for _, elt := range lit.Elts {
		switch e := elt.(type) {
		case *ast.KeyValueExpr:
			if e == nil {
				continue
			}
			if id, ok := e.Key.(*ast.Ident); ok {
				specified[id.Name] = e.Value
			}
		default:
			unkeyed = append(unkeyed, e)
		}
	}
	unkeyedIdx := 0
	for i := 0; i < structType.NumFields(); i++ {
		f := structType.Field(i)
		childKey := targetKey + "." + fieldID(f)
		c.registerKey(childKey, root)
		if expr, ok := specified[f.Name()]; ok {
			c.initFieldFromExpr(childKey, root, f.Type(), expr, st, params, 0)
			continue
		}
		if len(specified) == 0 && unkeyedIdx < len(unkeyed) {
			c.initFieldFromExpr(childKey, root, f.Type(), unkeyed[unkeyedIdx], st, params, 0)
			unkeyedIdx++
			continue
		}
		c.initZeroField(childKey, root, f.Type(), st, 0)
	}
}

func (c *checker) initFieldFromExpr(targetKey string, root types.Object, fieldType types.Type, expr ast.Expr, st *flowState, params map[types.Object]bool, depth int) {
	if depth > maxCopyDepth {
		return
	}
	expr = unwrapParens(expr)
	if lit, ok := compositeExpr(expr); ok && structUnderlying(compositeType(c.pass, lit)) != nil {
		c.resetFieldsPrefix(st, targetKey, root)
		c.initCompositeLiteral(targetKey, root, lit, st, params)
		return
	}
	if structUnderlying(fieldType) != nil {
		if srcKey, srcRoot, ok := c.structSourceKey(expr, st, params); ok {
			c.resetFieldsPrefix(st, targetKey, root)
			c.copyStructFields(srcKey, srcRoot, fieldType, targetKey, root, fieldType, st, params, depth+1)
			return
		}
	}
	val := c.classify(expr, st, params)
	c.storeStorage(st, targetKey, root, fieldType, val)
}

func (c *checker) initZeroField(targetKey string, root types.Object, fieldType types.Type, st *flowState, depth int) {
	if depth > maxCopyDepth {
		return
	}
	if structType := structUnderlying(fieldType); structType != nil {
		for i := 0; i < structType.NumFields(); i++ {
			f := structType.Field(i)
			childKey := targetKey + "." + fieldID(f)
			c.registerKey(childKey, root)
			c.initZeroField(childKey, root, f.Type(), st, depth+1)
		}
		return
	}
	if _, ok := c.basicType(fieldType); ok {
		c.setStorageNoInvalidate(st, targetKey, root, fieldType, boundedValue(0))
		return
	}
	c.setStorageNoInvalidate(st, targetKey, root, fieldType, value{})
}

func (c *checker) finishAssignRHS(rhs ast.Expr, st *flowState, params map[types.Object]bool) value {
	c.walkExpr(rhs, st, params)
	return c.classify(rhs, st, params)
}

func (c *checker) assignValueToTarget(lhs ast.Expr, val value, st *flowState, params map[types.Object]bool) {
	lhs = unwrapParens(lhs)
	switch target := lhs.(type) {
	case *ast.Ident:
		obj := c.objectForIdent(target)
		v, ok := obj.(*types.Var)
		if !ok || v == nil || v.Name() == "_" {
			return
		}
		delete(st.ptrs, v)
		c.invalidateFactsKey(st, varKey(v))
		c.resetFieldsPrefix(st, varKey(v), v)
		st.vars[v] = c.applyTypeBounds(val, v.Type())
	case *ast.SelectorExpr:
		key, root, ok := c.selectorKey(target, st, params)
		if !ok {
			return
		}
		c.invalidateFactsKey(st, key)
		c.resetFieldsPrefix(st, key, root)
		fieldType := types.Type(nil)
		if c.pass.TypesInfo != nil {
			fieldType = c.pass.TypesInfo.TypeOf(target)
		}
		c.storeStorage(st, key, root, fieldType, val)
	case *ast.StarExpr:
		keys, root, ok := c.starTargetKeys(target, st, params)
		if !ok || len(keys) == 0 {
			return
		}
		fieldType := types.Type(nil)
		if c.pass.TypesInfo != nil {
			fieldType = c.pass.TypesInfo.TypeOf(target)
		}
		if len(keys) == 1 {
			c.storeStorage(st, keys[0], c.keyRoot(keys[0], root), fieldType, val)
			return
		}
		for _, key := range keys {
			targetRoot := c.keyRoot(key, root)
			existing := c.lookupStorage(st, key, targetRoot, fieldType, params)
			weak := joinValue(existing, c.applyTypeBounds(val, fieldType))
			c.storeStorage(st, key, targetRoot, fieldType, weak)
		}
	case *ast.IndexExpr:
		baseKey, root, ok := c.exprLocKey(target.X, st, params)
		if !ok {
			return
		}
		key, _ := c.indexAccessKey(baseKey, target.Index)
		c.registerKey(key, root)
		c.storeStorage(st, key, root, c.pass.TypesInfo.TypeOf(target), val)
	}
}

func (c *checker) walkDeclStmt(stmt *ast.DeclStmt, st *flowState, params map[types.Object]bool) *flowState {
	if stmt == nil {
		return st
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return st
	}
	for _, spec := range gen.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || vs == nil {
			continue
		}
		if len(vs.Values) == 0 {
			for _, name := range vs.Names {
				c.initVarZero(name, st)
			}
			continue
		}
		if len(vs.Names) == len(vs.Values) {
			for i, name := range vs.Names {
				val, special := c.walkAssignRHS(vs.Values[i], name, st, params)
				if !special {
					c.assignValueToTarget(name, val, st, params)
				}
			}
			continue
		}
		for i, value := range vs.Values {
			val := c.finishAssignRHS(value, st, params)
			if i < len(vs.Names) {
				c.assignValueToTarget(vs.Names[i], val, st, params)
			}
		}
	}
	return st
}

func (c *checker) initVarZero(name *ast.Ident, st *flowState) {
	if name == nil {
		return
	}
	obj := c.objectForIdent(name)
	v, ok := obj.(*types.Var)
	if !ok || v == nil || v.Name() == "_" {
		return
	}
	delete(st.ptrs, v)
	c.invalidateFactsKey(st, varKey(v))
	c.resetFieldsPrefix(st, varKey(v), v)
	if structUnderlying(v.Type()) != nil {
		st.vars[v] = value{}
		return
	}
	if _, ok := c.basicType(v.Type()); ok {
		st.vars[v] = c.applyTypeBounds(boundedValue(0), v.Type())
		return
	}
	st.vars[v] = value{}
}

func (c *checker) walkIf(stmt *ast.IfStmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil {
		return flowResult{state: st}
	}
	if stmt.Init != nil {
		res := c.walkStmt(stmt.Init, st, params)
		if res.exits {
			return res
		}
		st = res.state
	}
	c.walkExpr(stmt.Cond, st, params)
	trueSt, falseSt := c.condStates(stmt.Cond, st, params)
	bodyRes := flowResult{state: trueSt}
	if stmt.Body != nil {
		bodyRes = c.walkBlock(stmt.Body.List, trueSt, params)
	}
	elseRes := flowResult{state: falseSt}
	if stmt.Else != nil {
		elseRes = c.walkStmt(stmt.Else, falseSt, params)
	}
	breaks := c.mergeEdgeMap(nil, bodyRes.breaks, params)
	breaks = c.mergeEdgeMap(breaks, elseRes.breaks, params)
	conts := c.mergeEdgeMap(nil, bodyRes.conts, params)
	conts = c.mergeEdgeMap(conts, elseRes.conts, params)
	if bodyRes.exits && elseRes.exits {
		return flowResult{state: st, exits: true, breaks: breaks, conts: conts}
	}
	if bodyRes.exits {
		return flowResult{state: elseRes.state, breaks: breaks, conts: conts}
	}
	if elseRes.exits {
		return flowResult{state: bodyRes.state, breaks: breaks, conts: conts}
	}
	return flowResult{
		state:  c.joinStates(bodyRes.state, elseRes.state, params),
		breaks: breaks,
		conts:  conts,
	}
}

func (c *checker) condStates(cond ast.Expr, st *flowState, params map[types.Object]bool) (*flowState, *flowState) {
	cond = unwrapParens(cond)
	if cond == nil || st == nil {
		return st.clone(), st.clone()
	}
	switch typed := cond.(type) {
	case *ast.UnaryExpr:
		if typed.Op == token.NOT {
			t, f := c.condStates(typed.X, st, params)
			return f, t
		}
	case *ast.BinaryExpr:
		switch typed.Op {
		case token.LAND:
			t1, f1 := c.condStates(typed.X, st, params)
			t2, f2 := c.condStates(typed.Y, t1, params)
			return t2, c.joinStates(f1, f2, params)
		case token.LOR:
			t1, f1 := c.condStates(typed.X, st, params)
			t2, f2 := c.condStates(typed.Y, f1, params)
			return c.joinStates(t1, t2, params), f2
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			return c.compareFacts(typed, st, params)
		}
	}
	return st.clone(), st.clone()
}

func (c *checker) compareFacts(bin *ast.BinaryExpr, st *flowState, params map[types.Object]bool) (*flowState, *flowState) {
	trueSt := st.clone()
	falseSt := st.clone()
	if bin == nil {
		return trueSt, falseSt
	}
	left := unwrapParens(bin.X)
	right := unwrapParens(bin.Y)
	lv := c.classify(left, st, params)
	rv := c.classify(right, st, params)
	op := bin.Op

	leftRef := c.isRefinable(left)
	rightRef := c.isRefinable(right)
	leftBound := hasEndpoint(lv)
	rightBound := hasEndpoint(rv)

	var subject ast.Expr
	var bound value
	switch {
	case leftRef && (rightBound || !rightRef):
		subject, bound = left, rv
	case rightRef && (leftBound || !leftRef):
		subject, bound = right, lv
		op = flipCmp(op)
	default:
		return trueSt, falseSt
	}
	if !hasEndpoint(bound) {
		return trueSt, falseSt
	}

	if signedExpr, targetOK := c.unsignedGuardSubject(subject); targetOK {
		c.applyUnsignedGuard(signedExpr, op, bound, trueSt, true, params)
		c.applyUnsignedGuard(signedExpr, op, bound, falseSt, false, params)
		base := c.classify(subject, st, params)
		c.applySubjectRefinement(trueSt, subject, refineValue(base, op, bound, true), st, params)
		c.applySubjectRefinement(falseSt, subject, refineValue(base, op, bound, false), st, params)
		return trueSt, falseSt
	}

	base := c.classify(subject, st, params)
	c.applySubjectRefinement(trueSt, subject, refineValue(base, op, bound, true), st, params)
	c.applySubjectRefinement(falseSt, subject, refineValue(base, op, bound, false), st, params)
	return trueSt, falseSt
}

func hasEndpoint(v value) bool {
	return v.lo != negInf || v.hi != posInf
}

func (c *checker) isRefinable(expr ast.Expr) bool {
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		_, ok := c.objectForIdent(typed).(*types.Var)
		return ok
	case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
		return true
	case *ast.BinaryExpr:
		_, _, ok := c.exprFactKey(expr, nil, nil)
		return ok
	case *ast.CallExpr:
		return c.pass != nil && c.pass.TypesInfo != nil && c.pass.TypesInfo.Types[unwrapParens(typed.Fun)].IsType() && len(typed.Args) == 1
	case *ast.UnaryExpr:
		return typed.Op != token.AND && typed.Op != token.ARROW
	}
	return false
}

func (c *checker) isPureFactExpr(expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	expr = unwrapParens(expr)
	switch e := expr.(type) {
	case *ast.Ident, *ast.BasicLit:
		return true
	case *ast.SelectorExpr:
		return c.isPureFactExpr(e.X)
	case *ast.IndexExpr:
		return c.isPureFactExpr(e.X) && c.isPureFactExpr(e.Index)
	case *ast.StarExpr:
		return c.isPureFactExpr(e.X)
	case *ast.SliceExpr:
		return c.isPureFactExpr(e.X)
	case *ast.BinaryExpr:
		return c.isPureFactExpr(e.X) && c.isPureFactExpr(e.Y)
	case *ast.UnaryExpr:
		if e.Op == token.ARROW || e.Op == token.AND {
			return false
		}
		return c.isPureFactExpr(e.X)
	case *ast.CallExpr:
		if len(e.Args) != 1 || e.Ellipsis.IsValid() {
			return false
		}
		if c.pass == nil || c.pass.TypesInfo == nil {
			return false
		}
		fun := unwrapParens(e.Fun)
		tv, ok := c.pass.TypesInfo.Types[fun]
		if !ok || !tv.IsType() {
			return false
		}
		return c.isPureFactExpr(e.Args[0])
	}
	return false
}

func (c *checker) unsignedGuardSubject(expr ast.Expr) (ast.Expr, bool) {
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil || len(call.Args) != 1 || call.Ellipsis.IsValid() || c.pass == nil || c.pass.TypesInfo == nil {
		return nil, false
	}
	fun := unwrapParens(call.Fun)
	if tv, ok := c.pass.TypesInfo.Types[fun]; !ok || !tv.IsType() {
		return nil, false
	}
	targetBasic, ok := c.basicType(c.pass.TypesInfo.TypeOf(call))
	if !ok || targetBasic.Info()&types.IsUnsigned == 0 {
		return nil, false
	}
	arg := call.Args[0]
	srcBasic, ok := c.basicType(c.pass.TypesInfo.TypeOf(arg))
	if !ok || srcBasic.Info()&types.IsInteger == 0 || srcBasic.Info()&types.IsUnsigned != 0 {
		return nil, false
	}
	if !sameWidthSignedUnsigned(srcBasic.Kind(), targetBasic.Kind()) {
		return nil, false
	}
	return arg, true
}

func sameWidthSignedUnsigned(signed, unsigned types.BasicKind) bool {
	switch signed {
	case types.Int:
		return unsigned == types.Uint
	case types.Int8:
		return unsigned == types.Uint8
	case types.Int16:
		return unsigned == types.Uint16
	case types.Int32:
		return unsigned == types.Uint32
	case types.Int64:
		return unsigned == types.Uint64
	}
	return false
}

func (c *checker) applyUnsignedGuard(signedExpr ast.Expr, op token.Token, bound value, st *flowState, truth bool, params map[types.Object]bool) {
	if st == nil || bound.hi == posInf || bound.hi < 0 {
		return
	}
	var upper int64
	switch op {
	case token.GTR:
		if truth {
			return
		}
		upper = bound.hi
	case token.GEQ:
		if truth {
			return
		}
		upper = safeSubOne(bound.hi)
	case token.LSS:
		if !truth {
			return
		}
		upper = safeSubOne(bound.hi)
	case token.LEQ:
		if !truth {
			return
		}
		upper = bound.hi
	default:
		return
	}
	base := c.classify(signedExpr, st, params)
	refined := base
	refined.lo = maxEndpoint(refined.lo, 0)
	refined.hi = minEndpoint(refined.hi, upper)
	if refined.lo > refined.hi {
		return
	}
	c.applySubjectRefinement(st, signedExpr, refined, st, params)
}

func (c *checker) applySubjectRefinement(st *flowState, subject ast.Expr, refined value, baseState *flowState, params map[types.Object]bool) {
	if st == nil || subject == nil {
		return
	}
	subject = unwrapParens(subject)
	if key, root, t, ok := c.storageSubject(subject, st, params); ok {
		c.setStorageNoInvalidate(st, key, root, t, refined)
		return
	}
	base := baseState
	if base == nil {
		base = st
	}
	classifySt := base
	if v, ok := c.classifyForRefinement(subject, base, params); ok {
		refined = refineFromClassified(refined, v)
	}
	if key, deps, ok := c.exprFactKey(subject, classifySt, params); ok {
		st.facts[key] = refined
		c.factDeps[key] = deps
	}
}

func (c *checker) classifyForRefinement(subject ast.Expr, st *flowState, params map[types.Object]bool) (value, bool) {
	return c.classify(subject, st, params), true
}

func refineFromClassified(refined, original value) value {
	// Keep refinement within the original provenance/taint, but allow refined bounds.
	refined.tainted = refined.tainted || original.tainted
	return refined
}

func (c *checker) storageSubject(subject ast.Expr, st *flowState, params map[types.Object]bool) (string, types.Object, types.Type, bool) {
	switch e := subject.(type) {
	case *ast.Ident:
		obj := c.objectForIdent(e)
		v, ok := obj.(*types.Var)
		if !ok || v == nil {
			return "", nil, nil, false
		}
		c.registerKey(varKey(v), v)
		return varKey(v), v, v.Type(), true
	case *ast.SelectorExpr:
		key, root, ok := c.selectorKey(e, st, params)
		if !ok {
			return "", nil, nil, false
		}
		var t types.Type
		if c.pass != nil && c.pass.TypesInfo != nil {
			t = c.pass.TypesInfo.TypeOf(e)
		}
		return key, root, t, true
	case *ast.StarExpr:
		key, root, ok := c.starKey(e, st, params)
		if !ok {
			return "", nil, nil, false
		}
		var t types.Type
		if c.pass != nil && c.pass.TypesInfo != nil {
			t = c.pass.TypesInfo.TypeOf(e)
		}
		return key, root, t, true
	case *ast.IndexExpr:
		baseKey, root, ok := c.exprLocKey(e.X, st, params)
		if !ok {
			return "", nil, nil, false
		}
		key, stable := c.indexAccessKey(baseKey, e.Index)
		if !stable {
			return "", nil, nil, false
		}
		c.registerKey(key, root)
		var t types.Type
		if c.pass != nil && c.pass.TypesInfo != nil {
			t = c.pass.TypesInfo.TypeOf(e)
		}
		return key, root, t, true
	}
	return "", nil, nil, false
}

func refineValue(v value, op token.Token, bound value, truth bool) value {
	switch op {
	case token.GTR:
		if truth {
			if bound.lo != negInf {
				v.lo = maxEndpoint(v.lo, safeAddOne(bound.lo))
			}
		} else if bound.hi != posInf {
			v.hi = minEndpoint(v.hi, bound.hi)
		}
	case token.GEQ:
		if truth {
			if bound.lo != negInf {
				v.lo = maxEndpoint(v.lo, bound.lo)
			}
		} else if bound.hi != posInf {
			v.hi = minEndpoint(v.hi, safeSubOne(bound.hi))
		}
	case token.LSS:
		if truth {
			if bound.hi != posInf {
				v.hi = minEndpoint(v.hi, safeSubOne(bound.hi))
			}
		} else if bound.lo != negInf {
			v.lo = maxEndpoint(v.lo, bound.lo)
		}
	case token.LEQ:
		if truth {
			if bound.hi != posInf {
				v.hi = minEndpoint(v.hi, bound.hi)
			}
		} else if bound.lo != negInf {
			v.lo = maxEndpoint(v.lo, safeAddOne(bound.lo))
		}
	case token.EQL:
		if truth {
			if bound.lo != negInf {
				v.lo = maxEndpoint(v.lo, bound.lo)
			}
			if bound.hi != posInf {
				v.hi = minEndpoint(v.hi, bound.hi)
			}
		} else if bound.lo == bound.hi {
			if v.lo == bound.lo && v.lo != negInf {
				v.lo = safeAddOne(v.lo)
			}
			if v.hi == bound.hi && v.hi != posInf {
				v.hi = safeSubOne(v.hi)
			}
		}
	case token.NEQ:
		if !truth {
			if bound.lo != negInf {
				v.lo = maxEndpoint(v.lo, bound.lo)
			}
			if bound.hi != posInf {
				v.hi = minEndpoint(v.hi, bound.hi)
			}
		} else if bound.lo == bound.hi {
			if v.lo == bound.lo && v.lo != negInf {
				v.lo = safeAddOne(v.lo)
			}
			if v.hi == bound.hi && v.hi != posInf {
				v.hi = safeSubOne(v.hi)
			}
		}
	}
	return v
}

func safeAddOne(x int64) int64 {
	if x == posInf {
		return posInf
	}
	if x == negInf {
		return negInf
	}
	if x == posInf-1 {
		return posInf
	}
	return x + 1
}

func safeSubOne(x int64) int64 {
	if x == negInf {
		return negInf
	}
	if x == posInf {
		return posInf
	}
	if x == negInf+1 {
		return negInf
	}
	return x - 1
}

func flipCmp(op token.Token) token.Token {
	switch op {
	case token.GTR:
		return token.LSS
	case token.GEQ:
		return token.LEQ
	case token.LSS:
		return token.GTR
	case token.LEQ:
		return token.GEQ
	default:
		return op
	}
}

func (c *checker) walkFor(stmt *ast.ForStmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil {
		return flowResult{state: st}
	}
	if stmt.Init != nil {
		res := c.walkStmt(stmt.Init, st, params)
		if res.exits {
			return res
		}
		st = res.state
	}
	target := c.pushTarget(stmt, true)
	defer c.popTarget(true)
	header := st.clone()
	var ownBreak *flowState
	var propBreaks, conts map[string]*flowState
	runPass := func() *flowState {
		condSt := header.clone()
		c.walkExpr(stmt.Cond, condSt, params)
		var trueSt *flowState
		if stmt.Cond == nil {
			trueSt = header.clone()
		} else {
			trueSt, _ = c.condStates(stmt.Cond, condSt, params)
		}
		back, breakState, otherBreaks, otherConts := c.walkLoopBody(stmt.Body, stmt.Post, trueSt, params, target)
		ownBreak = c.joinOptional(ownBreak, breakState, params)
		propBreaks = c.mergeEdgeMap(propBreaks, otherBreaks, params)
		conts = c.mergeEdgeMap(conts, otherConts, params)
		return back
	}
	converged := false
	for iter := 0; iter < maxLoopIterations; iter++ {
		back := runPass()
		newHeader := c.loopHeaderJoin(header, back, params, iter)
		if statesEqual(newHeader, header) {
			header = newHeader
			converged = true
			break
		}
		header = newHeader
	}
	if !converged {
		header = widenStateFully(header)
		for extra := 0; extra < maxWidenedLoopIterations; extra++ {
			back := runPass()
			newHeader := c.loopHeaderJoin(header, back, params, 1)
			newHeader = widenStateFully(newHeader)
			if statesEqual(newHeader, header) {
				header = newHeader
				break
			}
			header = newHeader
		}
	}
	var falseSt *flowState
	if stmt.Cond != nil {
		finalCond := header.clone()
		c.walkExpr(stmt.Cond, finalCond, params)
		_, falseSt = c.condStates(stmt.Cond, finalCond, params)
	}
	after := falseSt
	if ownBreak != nil {
		after = c.joinOptional(after, ownBreak, params)
	}
	if after == nil {
		return flowResult{state: header.clone(), exits: true, breaks: propBreaks, conts: conts}
	}
	return flowResult{state: after, breaks: propBreaks, conts: conts}
}

func (c *checker) walkLoopBody(body *ast.BlockStmt, post ast.Stmt, start *flowState, params map[types.Object]bool, target string) (back, ownBreak *flowState, otherBreaks, otherConts map[string]*flowState) {
	bodyRes := flowResult{state: start}
	if body != nil {
		bodyRes = c.walkBlock(body.List, start.clone(), params)
	}
	ownBreak, otherBreaks = takeEdge(bodyRes.breaks, target)
	ownCont, restConts := takeEdge(bodyRes.conts, target)
	otherConts = restConts
	if !bodyRes.exits {
		back = bodyRes.state
	}
	if ownCont != nil {
		back = c.joinOptional(back, ownCont, params)
	}
	if back != nil && post != nil {
		postRes := c.walkStmt(post, back, params)
		pBreak, pOtherBreak := takeEdge(postRes.breaks, target)
		pCont, pOtherCont := takeEdge(postRes.conts, target)
		ownBreak = c.joinOptional(ownBreak, pBreak, params)
		otherBreaks = c.mergeEdgeMap(otherBreaks, pOtherBreak, params)
		otherConts = c.mergeEdgeMap(otherConts, pOtherCont, params)
		if postRes.exits {
			back = nil
		} else {
			back = postRes.state
		}
		if pCont != nil {
			back = c.joinOptional(back, pCont, params)
		}
	}
	return back, ownBreak, otherBreaks, otherConts
}

func (c *checker) walkRange(stmt *ast.RangeStmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil {
		return flowResult{state: st}
	}
	c.walkExpr(stmt.X, st, params)
	keyVal, valVal := c.rangeValues(stmt.X, st, params)
	target := c.pushTarget(stmt, true)
	defer c.popTarget(true)
	header := st.clone()
	var ownBreak *flowState
	var propBreaks, conts map[string]*flowState
	runPass := func() *flowState {
		iterSt := header.clone()
		c.assignValueToTarget(stmt.Key, keyVal, iterSt, params)
		c.assignValueToTarget(stmt.Value, valVal, iterSt, params)
		back, breakState, otherBreaks, otherConts := c.walkRangeBody(stmt.Body, iterSt, params, target)
		ownBreak = c.joinOptional(ownBreak, breakState, params)
		propBreaks = c.mergeEdgeMap(propBreaks, otherBreaks, params)
		conts = c.mergeEdgeMap(conts, otherConts, params)
		return back
	}
	converged := false
	for iter := 0; iter < maxLoopIterations; iter++ {
		back := runPass()
		newHeader := c.loopHeaderJoin(header, back, params, iter)
		if statesEqual(newHeader, header) {
			header = newHeader
			converged = true
			break
		}
		header = newHeader
	}
	if !converged {
		header = widenStateFully(header)
		for extra := 0; extra < maxWidenedLoopIterations; extra++ {
			back := runPass()
			newHeader := c.loopHeaderJoin(header, back, params, 1)
			newHeader = widenStateFully(newHeader)
			if statesEqual(newHeader, header) {
				header = newHeader
				break
			}
			header = newHeader
		}
	}
	after := header
	if ownBreak != nil {
		after = c.joinOptional(after, ownBreak, params)
	}
	return flowResult{state: after, breaks: propBreaks, conts: conts}
}

func (c *checker) loopHeaderJoin(header, back *flowState, params map[types.Object]bool, iter int) *flowState {
	if back == nil {
		return header.clone()
	}
	joined := c.joinStates(header, back, params)
	if iter >= 1 {
		joined = widenFlowState(header, joined)
	}
	return joined
}

func widenValue(old, joined value) value {
	if joined.hi > old.hi {
		joined.hi = posInf
	}
	if joined.lo < old.lo {
		joined.lo = negInf
	}
	return joined
}

func widenFlowState(old, joined *flowState) *flowState {
	if old == nil || joined == nil {
		return joined
	}
	for obj, v := range joined.vars {
		if ov, ok := old.vars[obj]; ok {
			joined.vars[obj] = widenValue(ov, v)
		}
	}
	for key, v := range joined.fields {
		if ov, ok := old.fields[key]; ok {
			joined.fields[key] = widenValue(ov, v)
		}
	}
	for key, v := range joined.facts {
		if ov, ok := old.facts[key]; ok {
			joined.facts[key] = widenValue(ov, v)
		}
	}
	return joined
}

func widenStateFully(st *flowState) *flowState {
	if st == nil {
		return nil
	}
	out := st.clone()
	for obj, v := range out.vars {
		out.vars[obj] = value{tainted: v.tainted, lo: negInf, hi: posInf}
	}
	for key, v := range out.fields {
		out.fields[key] = value{tainted: v.tainted, lo: negInf, hi: posInf}
	}
	for key, v := range out.facts {
		out.facts[key] = value{tainted: v.tainted, lo: negInf, hi: posInf}
	}
	return out
}

func (c *checker) walkRangeBody(body *ast.BlockStmt, start *flowState, params map[types.Object]bool, target string) (back, ownBreak *flowState, otherBreaks, otherConts map[string]*flowState) {
	if body == nil {
		return start, nil, nil, nil
	}
	spin := c.walkBlock(body.List, start.clone(), params)
	ownBreak, otherBreaks = takeEdge(spin.breaks, target)
	ownCont, restConts := takeEdge(spin.conts, target)
	otherConts = restConts
	if !spin.exits {
		back = spin.state
	}
	if ownCont != nil {
		back = c.joinOptional(back, ownCont, params)
	}
	return back, ownBreak, otherBreaks, otherConts
}

func (c *checker) rangeValues(x ast.Expr, st *flowState, params map[types.Object]bool) (value, value) {
	xVal := c.classify(x, st, params)
	keyVal := value{}
	valVal := value{}
	t := types.Type(nil)
	if c.pass != nil && c.pass.TypesInfo != nil {
		t = c.pass.TypesInfo.TypeOf(x)
	}
	if t != nil {
		if basic, ok := types.Unalias(t).Underlying().(*types.Basic); ok && basic.Info()&types.IsInteger != 0 {
			keyVal = xVal
			return keyVal, valVal
		}
		if _, ok := types.Unalias(t).Underlying().(*types.Map); ok {
			keyVal = xVal
			if xVal.tainted {
				valVal = unboundedValue(true)
			}
			return keyVal, valVal
		}
	}
	if xVal.tainted {
		valVal = unboundedValue(true)
	}
	return keyVal, valVal
}

func (c *checker) caseListStates(exprs []ast.Expr, st *flowState, params map[types.Object]bool) (*flowState, *flowState) {
	remaining := st.clone()
	var trueState *flowState
	for _, expr := range exprs {
		c.walkExpr(expr, remaining, params)
		t, f := c.condStates(expr, remaining, params)
		trueState = c.joinOptional(trueState, t, params)
		remaining = f
	}
	if trueState == nil {
		trueState = st.clone()
	}
	return trueState, remaining
}

func endedWithFallthrough(stmts []ast.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	branch, ok := stmts[len(stmts)-1].(*ast.BranchStmt)
	return ok && branch != nil && branch.Tok == token.FALLTHROUGH
}

func (c *checker) walkSwitch(stmt *ast.SwitchStmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil {
		return flowResult{state: st}
	}
	if stmt.Init != nil {
		res := c.walkStmt(stmt.Init, st, params)
		if res.exits {
			return res
		}
		st = res.state
	}
	c.walkExpr(stmt.Tag, st, params)
	base := st.clone()
	target := c.pushTarget(stmt, false)
	defer c.popTarget(false)
	tagless := stmt.Tag == nil
	remaining := base.clone()
	var after *flowState
	var propBreaks, conts map[string]*flowState
	var pendingFall *flowState
	hasDefault := false
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			clause, ok := item.(*ast.CaseClause)
			if !ok || clause == nil {
				continue
			}
			var bodyEntry *flowState
			switch {
			case clause.List == nil:
				hasDefault = true
				if tagless {
					bodyEntry = remaining.clone()
				} else {
					bodyEntry = base.clone()
				}
			case tagless:
				trueState, falseState := c.caseListStates(clause.List, remaining, params)
				bodyEntry = trueState
				remaining = falseState
			default:
				exprBase := base.clone()
				for _, expr := range clause.List {
					c.walkExpr(expr, exprBase, params)
				}
				bodyEntry = exprBase
			}
			if pendingFall != nil {
				bodyEntry = c.joinStates(bodyEntry, pendingFall, params)
				pendingFall = nil
			}
			res := c.walkBlock(clause.Body, bodyEntry, params)
			ownBreak, restBreaks := takeEdge(res.breaks, target)
			propBreaks = c.mergeEdgeMap(propBreaks, restBreaks, params)
			conts = c.mergeEdgeMap(conts, res.conts, params)
			after = c.joinOptional(after, ownBreak, params)
			if endedWithFallthrough(clause.Body) {
				pendingFall = res.state
				continue
			}
			if !res.exits {
				after = c.joinOptional(after, res.state, params)
			}
		}
	}
	if !hasDefault {
		after = c.joinOptional(after, remaining, params)
	}
	if after == nil {
		return flowResult{state: base.clone(), exits: true, breaks: propBreaks, conts: conts}
	}
	return flowResult{state: after, breaks: propBreaks, conts: conts}
}

func (c *checker) typeSwitchAssertTainted(assign ast.Stmt, st *flowState, params map[types.Object]bool) bool {
	as, ok := assign.(*ast.AssignStmt)
	if !ok || as == nil || len(as.Rhs) != 1 {
		return false
	}
	if ta, ok := unwrapParens(as.Rhs[0]).(*ast.TypeAssertExpr); ok && ta != nil {
		return c.classify(ta.X, st, params).tainted
	}
	return false
}

func (c *checker) typeSwitchBindingName(assign ast.Stmt) string {
	as, ok := assign.(*ast.AssignStmt)
	if !ok || as == nil || len(as.Lhs) != 1 {
		return ""
	}
	id, ok := unwrapParens(as.Lhs[0]).(*ast.Ident)
	if !ok || id == nil {
		return ""
	}
	return id.Name
}

func (c *checker) typeSwitchClauseVar(clause *ast.CaseClause, name string) *types.Var {
	if clause == nil || name == "" {
		return nil
	}
	if c.pass.TypesInfo.Implicits != nil {
		if v, ok := c.pass.TypesInfo.Implicits[clause].(*types.Var); ok && v != nil {
			return v
		}
	}
	var found *types.Var
	for _, stmt := range clause.Body {
		if found != nil {
			break
		}
		ast.Inspect(stmt, func(n ast.Node) bool {
			if found != nil {
				return false
			}
			id, ok := n.(*ast.Ident)
			if !ok || id == nil || id.Name != name {
				return true
			}
			if v, ok := c.objectForIdent(id).(*types.Var); ok && v != nil {
				found = v
				return false
			}
			return true
		})
	}
	return found
}

func (c *checker) walkTypeSwitch(stmt *ast.TypeSwitchStmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil {
		return flowResult{state: st}
	}
	if stmt.Init != nil {
		res := c.walkStmt(stmt.Init, st, params)
		if res.exits {
			return res
		}
		st = res.state
	}
	assertTainted := c.typeSwitchAssertTainted(stmt.Assign, st, params)
	bindingName := c.typeSwitchBindingName(stmt.Assign)
	if stmt.Assign != nil {
		c.walkStmt(stmt.Assign, st, params)
	}
	base := st.clone()
	target := c.pushTarget(stmt, false)
	defer c.popTarget(false)
	var after *flowState
	var propBreaks, conts map[string]*flowState
	hasDefault := false
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			clause, ok := item.(*ast.CaseClause)
			if !ok || clause == nil {
				continue
			}
			entry := base.clone()
			clauseVar := c.typeSwitchClauseVar(clause, bindingName)
			if clause.List == nil {
				hasDefault = true
				if clauseVar != nil {
					entry.vars[clauseVar] = unboundedValue(assertTainted)
				}
			} else if clauseVar != nil {
				var joined *value
				for _, typeExpr := range clause.List {
					t := c.typeOf(typeExpr)
					if t == nil {
						continue
					}
					v := c.applyTypeBounds(unboundedValue(assertTainted), t)
					if joined == nil {
						copyV := v
						joined = &copyV
					} else {
						joined.tainted = joined.tainted || v.tainted
						joined.lo = minEndpoint(joined.lo, v.lo)
						joined.hi = maxEndpoint(joined.hi, v.hi)
					}
				}
				if joined == nil {
					v := c.applyTypeBounds(unboundedValue(assertTainted), clauseVar.Type())
					joined = &v
				}
				entry.vars[clauseVar] = *joined
			}
			res := c.walkBlock(clause.Body, entry, params)
			ownBreak, restBreaks := takeEdge(res.breaks, target)
			propBreaks = c.mergeEdgeMap(propBreaks, restBreaks, params)
			conts = c.mergeEdgeMap(conts, res.conts, params)
			after = c.joinOptional(after, ownBreak, params)
			if !res.exits {
				after = c.joinOptional(after, res.state, params)
			}
		}
	}
	if !hasDefault {
		after = c.joinOptional(after, base, params)
	}
	if after == nil {
		return flowResult{state: base.clone(), exits: true, breaks: propBreaks, conts: conts}
	}
	return flowResult{state: after, breaks: propBreaks, conts: conts}
}

func (c *checker) walkSelect(stmt *ast.SelectStmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil {
		return flowResult{state: st}
	}
	base := st.clone()
	target := c.pushTarget(stmt, false)
	defer c.popTarget(false)
	var after *flowState
	var propBreaks, conts map[string]*flowState
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			clause, ok := item.(*ast.CommClause)
			if !ok || clause == nil {
				continue
			}
			arm := base.clone()
			if clause.Comm != nil {
				c.walkStmt(clause.Comm, arm, params)
			}
			res := c.walkBlock(clause.Body, arm, params)
			ownBreak, restBreaks := takeEdge(res.breaks, target)
			propBreaks = c.mergeEdgeMap(propBreaks, restBreaks, params)
			conts = c.mergeEdgeMap(conts, res.conts, params)
			after = c.joinOptional(after, ownBreak, params)
			if !res.exits {
				after = c.joinOptional(after, res.state, params)
			}
		}
	}
	if after == nil {
		return flowResult{state: base.clone(), exits: true, breaks: propBreaks, conts: conts}
	}
	return flowResult{state: after, breaks: propBreaks, conts: conts}
}

func (c *checker) walkExpr(expr ast.Expr, st *flowState, params map[types.Object]bool) {
	if expr == nil || st == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.ParenExpr:
		c.walkExpr(e.X, st, params)
	case *ast.Ident, *ast.BasicLit:
		return
	case *ast.FuncLit:
		c.registerAnonymousClosure(e)
	case *ast.SelectorExpr:
		c.walkExpr(e.X, st, params)
	case *ast.StarExpr:
		c.walkExpr(e.X, st, params)
	case *ast.UnaryExpr:
		c.walkExpr(e.X, st, params)
	case *ast.BinaryExpr:
		switch e.Op {
		case token.LAND:
			c.walkExpr(e.X, st, params)
			trueSt, _ := c.condStates(e.X, st, params)
			c.walkExpr(e.Y, trueSt, params)
		case token.LOR:
			c.walkExpr(e.X, st, params)
			_, falseSt := c.condStates(e.X, st, params)
			c.walkExpr(e.Y, falseSt, params)
		default:
			c.walkExpr(e.X, st, params)
			c.walkExpr(e.Y, st, params)
		}
	case *ast.CallExpr:
		c.walkCallExpr(e, st, params)
	case *ast.IndexExpr:
		c.walkExpr(e.X, st, params)
		c.walkExpr(e.Index, st, params)
	case *ast.IndexListExpr:
		c.walkExpr(e.X, st, params)
		for _, idx := range e.Indices {
			c.walkExpr(idx, st, params)
		}
	case *ast.SliceExpr:
		c.walkExpr(e.X, st, params)
		c.walkExpr(e.Low, st, params)
		c.walkExpr(e.High, st, params)
		c.walkExpr(e.Max, st, params)
	case *ast.TypeAssertExpr:
		c.walkExpr(e.X, st, params)
	case *ast.CompositeLit:
		c.walkCompositeElements(e, st, params)
	case *ast.KeyValueExpr:
		if e != nil {
			if _, ok := e.Key.(*ast.Ident); !ok {
				c.walkExpr(e.Key, st, params)
			}
			c.walkExpr(e.Value, st, params)
		}
	}
}

func (c *checker) walkCallExpr(call *ast.CallExpr, st *flowState, params map[types.Object]bool) {
	if call == nil || st == nil {
		return
	}
	fun := unwrapParens(call.Fun)
	var lit *ast.FuncLit
	var closureObj types.Object
	if l, ok := fun.(*ast.FuncLit); ok {
		lit = l
	} else if id, ok := fun.(*ast.Ident); ok {
		if obj := c.objectForIdent(id); obj != nil {
			if info, ok := c.closures[obj]; ok && info != nil && info.lit != nil {
				lit = info.lit
				closureObj = obj
			}
		}
	}
	if lit != nil {
		if closureObj != nil {
			if info, ok := c.closures[closureObj]; ok && info != nil {
				info.called = true
			}
		}
		args := make([]value, 0, len(call.Args))
		for _, arg := range call.Args {
			c.walkExpr(arg, st, params)
			args = append(args, c.classify(arg, st, params))
		}
		c.analyzeClosure(lit, st, params, args, true)
		return
	}
	c.walkExpr(call.Fun, st, params)
	for _, arg := range call.Args {
		c.walkExpr(arg, st, params)
	}
	c.checkMake(call, st, params)
}

func (c *checker) walkDeferCall(call *ast.CallExpr, st *flowState, params map[types.Object]bool) bool {
	if call == nil || st == nil {
		return false
	}
	fun := unwrapParens(call.Fun)
	var lit *ast.FuncLit
	var info *closureInfo
	if l, ok := fun.(*ast.FuncLit); ok {
		lit = l
	} else if id, ok := fun.(*ast.Ident); ok {
		if obj := c.objectForIdent(id); obj != nil {
			if ci, ok := c.closures[obj]; ok && ci != nil && ci.lit != nil {
				lit = ci.lit
				info = ci
			}
		}
	}
	if lit == nil {
		return false
	}
	args := make([]value, 0, len(call.Args))
	for _, arg := range call.Args {
		c.walkExpr(arg, st, params)
		args = append(args, c.classify(arg, st, params))
	}
	if info != nil {
		info.called = true
	}
	c.defers = append(c.defers, deferredCall{lit: lit, args: args})
	return true
}

func (c *checker) checkMake(call *ast.CallExpr, st *flowState, params map[types.Object]bool) {
	if call == nil || call.Fun == nil || call.Ellipsis.IsValid() || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	ident, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || ident == nil || ident.Name != "make" {
		return
	}
	builtin, ok := c.pass.TypesInfo.Uses[ident].(*types.Builtin)
	if !ok || builtin == nil || builtin.Name() != "make" {
		return
	}
	if len(call.Args) < 2 || len(call.Args) > 3 {
		return
	}
	resultType := c.pass.TypesInfo.TypeOf(call)
	if resultType == nil || !c.isSliceAllocationType(resultType) {
		return
	}
	var parts []string
	if c.classify(call.Args[1], st, params).unsafe() {
		parts = append(parts, "length "+types.ExprString(call.Args[1]))
	}
	if len(call.Args) == 3 && c.classify(call.Args[2], st, params).unsafe() {
		parts = append(parts, "capacity "+types.ExprString(call.Args[2]))
	}
	if len(parts) == 0 {
		return
	}
	c.report(call, strings.Join(parts, " and "))
}

func (c *checker) isSliceAllocationType(t types.Type) bool {
	if t == nil {
		return false
	}
	if _, ok := types.Unalias(t).Underlying().(*types.Slice); ok {
		return true
	}
	if tp, ok := types.Unalias(t).(*types.TypeParam); ok {
		return c.typeParamHasUnderlying(tp, func(u types.Type) bool {
			_, ok := u.(*types.Slice)
			return ok
		})
	}
	return false
}

func (c *checker) report(call *ast.CallExpr, detail string) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(
		call.Pos(),
		"make allocates slice with unbounded %s from an unclamped parameter; "+
			"clamp it to an upper bound with min(..., maxCap) or validate it before allocating",
		detail,
	)
}

func (c *checker) classify(expr ast.Expr, st *flowState, params map[types.Object]bool) value {
	if expr == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return value{}
	}
	expr = unwrapParens(expr)
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil {
		return constantValue(tv.Value)
	}
	if key, _, ok := c.exprFactKey(expr, st, params); ok && st != nil {
		if fact, exists := st.facts[key]; exists {
			return fact
		}
	}
	switch typed := expr.(type) {
	case *ast.Ident:
		return c.classifyIdent(typed, st, params)
	case *ast.SelectorExpr:
		return c.classifySelector(typed, st, params)
	case *ast.IndexExpr:
		return c.classifyIndex(typed, st, params)
	case *ast.SliceExpr:
		return c.classifySliceExpr(typed, st, params)
	case *ast.StarExpr:
		return c.classifyStar(typed, st, params)
	case *ast.UnaryExpr:
		return c.classifyUnary(typed, st, params)
	case *ast.BinaryExpr:
		return c.classifyBinary(typed, st, params)
	case *ast.CallExpr:
		return c.classifyCall(typed, st, params)
	case *ast.TypeAssertExpr:
		return c.classifyTypeAssert(typed, st, params)
	case *ast.CompositeLit:
		return c.classifyComposite(typed, st, params)
	}
	return value{}
}

func constantValue(v constant.Value) value {
	if v == nil {
		return value{}
	}
	if v.Kind() == constant.Int {
		if n, ok := constant.Int64Val(v); ok {
			return boundedValue(n)
		}
		if constant.Sign(v) < 0 {
			return value{lo: negInf, hi: negInf + 1}
		}
		return value{lo: posInf - 1, hi: posInf}
	}
	if v.Kind() == constant.Float {
		if f, ok := constant.Float64Val(v); ok && f == 0 {
			return boundedValue(0)
		}
		return unboundedValue(false)
	}
	return value{}
}

func (c *checker) classifyIdent(id *ast.Ident, st *flowState, params map[types.Object]bool) value {
	if id == nil {
		return value{}
	}
	obj := c.objectForIdent(id)
	if obj == nil {
		return value{}
	}
	if con, ok := obj.(*types.Const); ok && con != nil {
		return constantValue(con.Val())
	}
	v, ok := obj.(*types.Var)
	if !ok || v == nil {
		return value{}
	}
	base := value{}
	if st != nil {
		if stored, ok := st.vars[v]; ok {
			base = stored
		} else if params[v] {
			base = c.paramInitialValue(v.Type())
		}
	} else if params[v] {
		base = c.paramInitialValue(v.Type())
	}
	return c.applyTypeBounds(base, v.Type())
}

func (c *checker) classifySelector(sel *ast.SelectorExpr, st *flowState, params map[types.Object]bool) value {
	if sel == nil {
		return value{}
	}
	if lit, ok := unwrapParens(sel.X).(*ast.CompositeLit); ok {
		if expr, found := c.compositeFieldExpr(lit, sel); found {
			return c.applyTypeBounds(c.classify(expr, st, params), c.typeOf(sel))
		}
		return c.applyTypeBounds(value{}, c.typeOf(sel))
	}
	key, root, ok := c.selectorKey(sel, st, params)
	if !ok {
		return value{}
	}
	val := c.lookupStorage(st, key, root, c.typeOf(sel), params)
	return c.applyTypeBounds(val, c.typeOf(sel))
}

func (c *checker) compositeFieldExpr(lit *ast.CompositeLit, sel *ast.SelectorExpr) (ast.Expr, bool) {
	if lit == nil || sel == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil, false
	}
	fieldName := ""
	if selection := c.pass.TypesInfo.Selections[sel]; selection != nil {
		if obj, ok := selection.Obj().(*types.Var); ok {
			fieldName = obj.Name()
		}
	}
	if fieldName == "" {
		fieldName = sel.Sel.Name
	}
	unkeyedIdx := 0
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok && kv != nil {
			if id, ok := kv.Key.(*ast.Ident); ok && id.Name == fieldName {
				return kv.Value, true
			}
			continue
		}
		unkeyedIdx++
	}
	if st := structUnderlying(compositeType(c.pass, lit)); st != nil {
		for i := 0; i < st.NumFields(); i++ {
			if st.Field(i).Name() != fieldName {
				continue
			}
			idx := 0
			for _, elt := range lit.Elts {
				if _, ok := elt.(*ast.KeyValueExpr); ok {
					break
				}
				if idx == i {
					return elt, true
				}
				idx++
			}
			return nil, false
		}
	}
	_ = unkeyedIdx
	return nil, false
}

func (c *checker) classifyIndex(expr *ast.IndexExpr, st *flowState, params map[types.Object]bool) value {
	if expr == nil {
		return value{}
	}
	baseKey, root, ok := c.exprLocKey(expr.X, st, params)
	if !ok {
		return value{}
	}
	key, _ := c.indexAccessKey(baseKey, expr.Index)
	c.registerKey(key, root)
	val := c.lookupStorage(st, key, root, c.typeOf(expr), params)
	return c.applyTypeBounds(val, c.typeOf(expr))
}

func (c *checker) classifySliceExpr(expr *ast.SliceExpr, st *flowState, params map[types.Object]bool) value {
	if expr == nil {
		return value{}
	}
	base := c.classify(expr.X, st, params)
	if base.tainted {
		return unboundedValue(true)
	}
	return value{}
}

func (c *checker) classifyStar(expr *ast.StarExpr, st *flowState, params map[types.Object]bool) value {
	if expr == nil {
		return value{}
	}
	keys, root, ok := c.starTargetKeys(expr, st, params)
	if !ok || len(keys) == 0 {
		return c.applyTypeBounds(value{}, c.typeOf(expr))
	}
	if len(keys) == 1 {
		val := c.lookupStorage(st, keys[0], c.keyRoot(keys[0], root), c.typeOf(expr), params)
		return c.applyTypeBounds(val, c.typeOf(expr))
	}
	var joined value
	first := true
	for _, key := range keys {
		val := c.lookupStorage(st, key, c.keyRoot(key, root), c.typeOf(expr), params)
		if first {
			joined = val
			first = false
		} else {
			joined = joinValue(joined, val)
		}
	}
	return c.applyTypeBounds(joined, c.typeOf(expr))
}

func (c *checker) classifyUnary(expr *ast.UnaryExpr, st *flowState, params map[types.Object]bool) value {
	if expr == nil {
		return value{}
	}
	switch expr.Op {
	case token.ADD:
		return c.classify(expr.X, st, params)
	case token.SUB:
		return c.applyTypeBounds(negateValue(c.classify(expr.X, st, params)), c.typeOf(expr))
	case token.XOR:
		return c.applyTypeBounds(bitNotValue(c.classify(expr.X, st, params)), c.typeOf(expr))
	case token.ARROW:
		x := c.classify(expr.X, st, params)
		if x.tainted {
			return c.applyTypeBounds(unboundedValue(true), c.typeOf(expr))
		}
		return c.applyTypeBounds(value{}, c.typeOf(expr))
	}
	return value{}
}

func negateValue(v value) value {
	nv := value{tainted: v.tainted}
	switch v.hi {
	case posInf:
		nv.lo = negInf
	case negInf:
		nv.lo = posInf
	default:
		nv.lo = clampBig(new(big.Int).Neg(big.NewInt(v.hi)))
	}
	switch v.lo {
	case negInf:
		nv.hi = posInf
	case posInf:
		nv.hi = negInf
	default:
		nv.hi = clampBig(new(big.Int).Neg(big.NewInt(v.lo)))
	}
	return nv
}

func bitNotValue(v value) value {
	n := value{tainted: v.tainted}
	switch v.hi {
	case posInf:
		n.lo = negInf
	default:
		n.lo = clampBig(new(big.Int).Neg(new(big.Int).Add(big.NewInt(v.hi), big.NewInt(1))))
	}
	switch v.lo {
	case negInf:
		n.hi = posInf
	default:
		n.hi = clampBig(new(big.Int).Neg(new(big.Int).Add(big.NewInt(v.lo), big.NewInt(1))))
	}
	return n
}

func (c *checker) classifyBinary(bin *ast.BinaryExpr, st *flowState, params map[types.Object]bool) value {
	if bin == nil {
		return value{}
	}
	switch bin.Op {
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ, token.LAND, token.LOR:
		return value{}
	}
	l := c.classify(bin.X, st, params)
	r := c.classify(bin.Y, st, params)
	out := c.applyBinaryOp(bin.Op, l, r)
	return c.applyTypeBounds(out, c.typeOf(bin))
}

func (c *checker) applyBinaryOp(op token.Token, l, r value) value {
	switch op {
	case token.ADD:
		return addValues(l, r)
	case token.SUB:
		return subValues(l, r)
	case token.MUL:
		return mulValues(l, r)
	case token.QUO:
		return divValues(l, r)
	case token.REM:
		return remValues(l, r)
	case token.AND:
		return andValues(l, r)
	case token.OR:
		return orValues(l, r)
	case token.XOR:
		return xorValues(l, r)
	case token.AND_NOT:
		return andNotValues(l, r)
	case token.SHL:
		return shlValues(l, r)
	case token.SHR:
		return shrValues(l, r)
	default:
		return unboundedValue(l.tainted || r.tainted)
	}
}

func clampBig(x *big.Int) int64 {
	if x == nil {
		return 0
	}
	if x.IsInt64() {
		return x.Int64()
	}
	if x.Sign() < 0 {
		return negInf
	}
	return posInf
}

func endpointSign(x int64) int {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	default:
		return 0
	}
}

func addEndpointChecked(a, b int64) (int64, bool) {
	if a == negInf {
		if b == negInf || b < 0 {
			return negInf, true
		}
		if b == posInf {
			return 0, false
		}
		return negInf, false
	}
	if b == negInf {
		if a < 0 {
			return negInf, true
		}
		if a == posInf {
			return 0, false
		}
		return negInf, false
	}
	if a == posInf {
		if b == posInf || b > 0 {
			return posInf, true
		}
		return posInf, false
	}
	if b == posInf {
		if a > 0 {
			return posInf, true
		}
		return posInf, false
	}
	sum := new(big.Int).Add(big.NewInt(a), big.NewInt(b))
	if !sum.IsInt64() {
		if sum.Sign() < 0 {
			return negInf, true
		}
		return posInf, true
	}
	return sum.Int64(), false
}

func addValues(a, b value) value {
	taint := a.tainted || b.tainted
	lo, loWrap := addEndpointChecked(a.lo, b.lo)
	hi, hiWrap := addEndpointChecked(a.hi, b.hi)
	if loWrap || hiWrap {
		return unboundedValue(taint)
	}
	return value{
		tainted: taint,
		lo:      lo,
		hi:      hi,
	}
}

func subValues(a, b value) value {
	nb := negateValue(b)
	nb.tainted = b.tainted
	return addValues(a, nb)
}

func isExactZero(v value) bool {
	return v.lo == 0 && v.hi == 0
}

func mulEndpointChecked(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, false
	}
	if a == posInf || a == negInf || b == posInf || b == negInf {
		if a == 1 {
			return b, false
		}
		if b == 1 {
			return a, false
		}
		sa := endpointSign(a)
		sb := endpointSign(b)
		if sa*sb >= 0 {
			return posInf, true
		}
		return negInf, true
	}
	prod := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	if !prod.IsInt64() {
		if prod.Sign() < 0 {
			return negInf, true
		}
		return posInf, true
	}
	return prod.Int64(), false
}

func mulValues(a, b value) value {
	if isExactZero(a) || isExactZero(b) {
		return value{tainted: a.tainted || b.tainted, lo: 0, hi: 0}
	}
	p1, w1 := mulEndpointChecked(a.lo, b.lo)
	p2, w2 := mulEndpointChecked(a.lo, b.hi)
	p3, w3 := mulEndpointChecked(a.hi, b.lo)
	p4, w4 := mulEndpointChecked(a.hi, b.hi)
	if w1 || w2 || w3 || w4 {
		return unboundedValue(a.tainted || b.tainted)
	}
	lo := minEndpoint(minEndpoint(p1, p2), minEndpoint(p3, p4))
	hi := maxEndpoint(maxEndpoint(p1, p2), maxEndpoint(p3, p4))
	return value{tainted: a.tainted || b.tainted, lo: lo, hi: hi}
}

func divValues(a, b value) value {
	taint := a.tainted || b.tainted
	if isExactZero(b) {
		return unboundedValue(taint)
	}
	if a.hi == posInf || a.lo == negInf || b.hi == posInf {
		return unboundedValue(taint)
	}
	if b.lo <= 0 && b.hi >= 0 {
		maxAbs := maxEndpoint(absEndpoint(a.lo), absEndpoint(a.hi))
		if maxAbs == posInf {
			return unboundedValue(taint)
		}
		return value{tainted: taint, lo: -maxAbs, hi: maxAbs}
	}
	corners := []int64{a.lo, a.hi}
	qs := []int64{b.lo, b.hi}
	var lo, hi int64
	first := true
	for _, x := range corners {
		for _, y := range qs {
			if y == 0 {
				continue
			}
			var q int64
			if x != negInf && x != posInf && y != negInf && y != posInf {
				q = clampBig(new(big.Int).Quo(big.NewInt(x), big.NewInt(y)))
			} else {
				return unboundedValue(taint)
			}
			if first {
				lo, hi = q, q
				first = false
			} else {
				lo = minEndpoint(lo, q)
				hi = maxEndpoint(hi, q)
			}
		}
	}
	if first {
		return unboundedValue(taint)
	}
	return value{tainted: taint, lo: lo, hi: hi}
}

func remValues(a, b value) value {
	taint := a.tainted || b.tainted
	if b.lo != negInf && b.hi != posInf {
		maxAbs := maxEndpoint(absEndpoint(b.lo), absEndpoint(b.hi))
		if maxAbs != posInf {
			m := maxAbs - 1
			if m < 0 {
				m = 0
			}
			return value{tainted: taint, lo: -m, hi: m}
		}
	}
	if a.lo != negInf && a.hi != posInf {
		maxAbs := maxEndpoint(absEndpoint(a.lo), absEndpoint(a.hi))
		if maxAbs != posInf {
			return value{tainted: taint, lo: -maxAbs, hi: maxAbs}
		}
	}
	return unboundedValue(taint)
}

func absEndpoint(x int64) int64 {
	if x == negInf || x == posInf {
		return posInf
	}
	if x < 0 {
		return -x
	}
	return x
}

func andValues(a, b value) value {
	taint := a.tainted || b.tainted
	if a.lo >= 0 && a.hi != posInf {
		return value{tainted: taint, lo: 0, hi: minEndpoint(a.hi, positiveMaskBound(b))}
	}
	if b.lo >= 0 && b.hi != posInf {
		return value{tainted: taint, lo: 0, hi: minEndpoint(b.hi, positiveMaskBound(a))}
	}
	return unboundedValue(taint)
}

func positiveMaskBound(v value) int64 {
	if v.lo >= 0 && v.hi != posInf {
		return v.hi
	}
	return posInf
}

func andNotValues(a, b value) value {
	return andValues(a, b)
}

func orValues(a, b value) value {
	taint := a.tainted || b.tainted
	if a.lo >= 0 && b.lo >= 0 && a.hi != posInf && b.hi != posInf {
		maxHi := maxEndpoint(a.hi, b.hi)
		return value{tainted: taint, lo: 0, hi: bitMaskUpper(maxHi)}
	}
	return unboundedValue(taint)
}

func xorValues(a, b value) value {
	return orValues(a, b)
}

func bitMaskUpper(maxHi int64) int64 {
	if maxHi <= 0 {
		return 0
	}
	n := bits.Len64(uint64(maxHi))
	if n >= 63 {
		return posInf
	}
	return (int64(1) << uint(n)) - 1
}

func shlValues(a, b value) value {
	taint := a.tainted || b.tainted
	if isExactZero(a) {
		return boundedValue(0)
	}
	if b.hi == posInf {
		return unboundedValue(taint)
	}
	k := b.hi
	if k < 0 {
		k = 0
	}
	if k >= 62 {
		return unboundedValue(taint)
	}
	shift := uint(k)
	scale := big.NewInt(1)
	scale.Lsh(scale, shift)
	if a.lo == negInf || a.lo == posInf || a.hi == negInf || a.hi == posInf {
		return unboundedValue(taint)
	}
	loBig := new(big.Int).Mul(big.NewInt(a.lo), scale)
	hiBig := new(big.Int).Mul(big.NewInt(a.hi), scale)
	if !loBig.IsInt64() || !hiBig.IsInt64() {
		return unboundedValue(taint)
	}
	return value{tainted: taint, lo: loBig.Int64(), hi: hiBig.Int64()}
}

func shrValues(a, b value) value {
	taint := a.tainted || b.tainted
	if a.hi == posInf {
		return value{tainted: taint, lo: negInf, hi: posInf}
	}
	return value{tainted: taint, lo: a.lo, hi: a.hi}
}

func (c *checker) classifyCall(call *ast.CallExpr, st *flowState, params map[types.Object]bool) value {
	if call == nil || call.Fun == nil || call.Ellipsis.IsValid() || c.pass == nil || c.pass.TypesInfo == nil {
		return value{}
	}
	fun := unwrapParens(call.Fun)
	if id, ok := fun.(*ast.Ident); ok && id != nil {
		if obj := c.pass.TypesInfo.Uses[id]; obj != nil {
			if builtin, ok := obj.(*types.Builtin); ok && builtin != nil {
				switch builtin.Name() {
				case "len", "cap":
					return value{lo: 0, hi: maxSafeAllocation}
				case "min":
					return c.classifyMin(call.Args, st, params)
				case "max":
					return c.classifyMax(call.Args, st, params)
				default:
					return value{}
				}
			}
		}
	}
	if tv, ok := c.pass.TypesInfo.Types[fun]; ok && tv.IsType() {
		return c.classifyConversion(call, st, params)
	}
	return value{}
}

func (c *checker) classifyConversion(call *ast.CallExpr, st *flowState, params map[types.Object]bool) value {
	if call == nil || len(call.Args) != 1 {
		return value{}
	}
	srcVal := c.classify(call.Args[0], st, params)
	target := c.typeOf(call)
	if target == nil {
		return value{}
	}
	if tp, ok := types.Unalias(target).(*types.TypeParam); ok {
		terms, ok := c.constraintTerms(tp)
		if !ok || len(terms) == 0 {
			return srcVal
		}
		var joined value
		first := true
		for _, term := range terms {
			b, ok := types.Unalias(term).Underlying().(*types.Basic)
			if !ok || b.Info()&types.IsInteger == 0 {
				return unboundedValue(srcVal.tainted)
			}
			v := c.convertValueToBasic(srcVal, b)
			if first {
				joined = v
				first = false
			} else {
				joined = joinValue(joined, v)
			}
		}
		if first {
			return unboundedValue(srcVal.tainted)
		}
		return joined
	}
	basic, ok := c.basicType(target)
	if !ok {
		return srcVal
	}
	if basic.Info()&types.IsInteger == 0 {
		return c.applyTypeBounds(srcVal, target)
	}
	return c.convertValueToBasic(srcVal, basic)
}

func (c *checker) convertValueToBasic(src value, b *types.Basic) value {
	if b == nil || b.Info()&types.IsInteger == 0 {
		return src
	}
	taint := src.tainted
	switch b.Kind() {
	case types.Int8, types.Int16, types.Int32:
		lo, hi, _ := basicBounds(b.Kind())
		if src.lo < lo || src.hi > hi || src.lo > src.hi {
			return value{tainted: taint, lo: lo, hi: hi}
		}
		return value{tainted: taint, lo: src.lo, hi: src.hi}
	case types.Uint8, types.Uint16, types.Uint32:
		lo, hi, _ := basicBounds(b.Kind())
		if src.lo < lo || src.hi > hi || src.lo > src.hi {
			return value{tainted: taint, lo: lo, hi: hi}
		}
		return value{tainted: taint, lo: src.lo, hi: src.hi}
	case types.Int, types.Int64:
		return value{tainted: taint, lo: src.lo, hi: src.hi}
	case types.Uint, types.Uintptr, types.Uint64:
		if src.lo < 0 || src.lo > src.hi {
			return value{tainted: taint, lo: 0, hi: posInf}
		}
		return value{tainted: taint, lo: src.lo, hi: src.hi}
	}
	return value{tainted: taint, lo: src.lo, hi: src.hi}
}

func (c *checker) classifyMin(args []ast.Expr, st *flowState, params map[types.Object]bool) value {
	if len(args) == 0 {
		return value{}
	}
	vals := make([]value, len(args))
	for i, arg := range args {
		vals[i] = c.classify(arg, st, params)
	}
	out := vals[0]
	for _, v := range vals[1:] {
		out.tainted = out.tainted || v.tainted
		out.lo = minEndpoint(out.lo, v.lo)
		out.hi = minEndpoint(out.hi, v.hi)
	}
	return out
}

func (c *checker) classifyMax(args []ast.Expr, st *flowState, params map[types.Object]bool) value {
	if len(args) == 0 {
		return value{}
	}
	vals := make([]value, len(args))
	for i, arg := range args {
		vals[i] = c.classify(arg, st, params)
	}
	out := vals[0]
	for _, v := range vals[1:] {
		out.tainted = out.tainted || v.tainted
		out.lo = maxEndpoint(out.lo, v.lo)
		out.hi = maxEndpoint(out.hi, v.hi)
	}
	return out
}

func (c *checker) classifyTypeAssert(expr *ast.TypeAssertExpr, st *flowState, params map[types.Object]bool) value {
	if expr == nil {
		return value{}
	}
	x := c.classify(expr.X, st, params)
	out := unboundedValue(x.tainted)
	if expr.Type != nil {
		if t := c.typeOf(expr); t != nil {
			out = c.applyTypeBounds(out, t)
		}
	}
	return out
}

func (c *checker) classifyComposite(lit *ast.CompositeLit, st *flowState, params map[types.Object]bool) value {
	if lit == nil {
		return value{}
	}
	tainted := false
	for _, elt := range lit.Elts {
		var expr ast.Expr
		if kv, ok := elt.(*ast.KeyValueExpr); ok && kv != nil {
			expr = kv.Value
		} else {
			expr = elt
		}
		if expr != nil && c.classify(expr, st, params).tainted {
			tainted = true
		}
	}
	return unboundedValue(tainted)
}

func (c *checker) typeOf(expr ast.Expr) types.Type {
	if expr == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	return c.pass.TypesInfo.TypeOf(expr)
}

func (c *checker) exprFactKey(expr ast.Expr, st *flowState, params map[types.Object]bool) (string, map[string]bool, bool) {
	if expr == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return "", nil, false
	}
	expr = unwrapParens(expr)
	if !c.isPureFactExpr(expr) {
		return "", nil, false
	}
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil {
		return "const:" + tv.Value.ExactString(), map[string]bool{}, true
	}
	switch e := expr.(type) {
	case *ast.Ident:
		obj := c.objectForIdent(e)
		if _, ok := obj.(*types.Var); !ok {
			return "", nil, false
		}
		key := varKey(obj)
		return "e:" + key, map[string]bool{key: true}, true
	case *ast.SelectorExpr:
		key, _, ok := c.selectorKey(e, st, params)
		if !ok {
			return "", nil, false
		}
		return "e:" + key, map[string]bool{key: true}, true
	case *ast.IndexExpr:
		baseKey, _, ok := c.exprLocKey(e.X, st, params)
		if !ok {
			return "", nil, false
		}
		key, stable := c.indexAccessKey(baseKey, e.Index)
		if !stable {
			return "", nil, false
		}
		return "e:" + key, map[string]bool{key: true}, true
	case *ast.StarExpr:
		key, _, ok := c.starKey(e, st, params)
		if !ok {
			return "", nil, false
		}
		return "e:" + key, map[string]bool{key: true}, true
	case *ast.BinaryExpr:
		switch e.Op {
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ, token.LAND, token.LOR:
			return "", nil, false
		}
		lk, ld, ok := c.exprFactKey(e.X, st, params)
		if !ok {
			return "", nil, false
		}
		rk, rd, ok := c.exprFactKey(e.Y, st, params)
		if !ok {
			return "", nil, false
		}
		key := "e:(" + lk + e.Op.String() + rk + ")"
		deps := mergeDeps(ld, rd)
		c.factDeps[key] = deps
		return key, deps, true
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			return "", nil, false
		}
		xk, xd, ok := c.exprFactKey(e.X, st, params)
		if !ok {
			return "", nil, false
		}
		key := "e:(" + e.Op.String() + xk + ")"
		c.factDeps[key] = xd
		return key, xd, true
	case *ast.CallExpr:
		if len(e.Args) != 1 || e.Ellipsis.IsValid() {
			return "", nil, false
		}
		fun := unwrapParens(e.Fun)
		tv, ok := c.pass.TypesInfo.Types[fun]
		if !ok || !tv.IsType() {
			return "", nil, false
		}
		ak, ad, ok := c.exprFactKey(e.Args[0], st, params)
		if !ok {
			return "", nil, false
		}
		key := "e:conv(" + types.TypeString(c.typeOf(e), nil) + "):" + ak
		c.factDeps[key] = ad
		return key, ad, true
	}
	return "", nil, false
}

func mergeDeps(a, b map[string]bool) map[string]bool {
	out := make(map[string]bool, len(a)+len(b))
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

func (c *checker) typeParamHasUnderlying(tp *types.TypeParam, pred func(types.Type) bool) bool {
	terms, ok := c.constraintTerms(tp)
	if !ok || len(terms) == 0 {
		return false
	}
	for _, term := range terms {
		u := types.Unalias(term).Underlying()
		if !pred(u) {
			return false
		}
	}
	return true
}

func basicBounds(kind types.BasicKind) (int64, int64, bool) {
	switch kind {
	case types.Int8:
		return -128, 127, true
	case types.Uint8:
		return 0, 255, true
	case types.Int16:
		return -32768, 32767, true
	case types.Uint16:
		return 0, 65535, true
	case types.Int32:
		return -2147483648, 2147483647, true
	case types.Uint32:
		return 0, 4294967295, true
	default:
		return 0, 0, false
	}
}

func (c *checker) constraintTerms(tp *types.TypeParam) ([]types.Type, bool) {
	if tp == nil || tp.Constraint() == nil {
		return nil, false
	}
	var terms []types.Type
	var walk func(types.Type, int) bool
	walk = func(t types.Type, depth int) bool {
		if t == nil || depth > 16 {
			return false
		}
		u := types.Unalias(t)
		if named, ok := u.(*types.Named); ok {
			u = types.Unalias(named.Underlying())
		}
		switch x := u.(type) {
		case *types.Union:
			if x.Len() == 0 {
				return false
			}
			for i := 0; i < x.Len(); i++ {
				term := x.Term(i)
				if term == nil || !walk(term.Type(), depth+1) {
					return false
				}
			}
			return true
		case *types.Interface:
			x.Complete()
			if x.NumEmbeddeds() == 0 {
				return false
			}
			for i := 0; i < x.NumEmbeddeds(); i++ {
				et := x.EmbeddedType(i)
				eu := types.Unalias(et)
				if named, ok := eu.(*types.Named); ok {
					eu = types.Unalias(named.Underlying())
				}
				switch et.(type) {
				case *types.Union:
					if !walk(et, depth+1) {
						return false
					}
				default:
					if _, ok := eu.(*types.Interface); ok {
						if !walk(eu, depth+1) {
							return false
						}
					} else {
						terms = append(terms, et)
					}
				}
			}
			return len(terms) > 0
		default:
			terms = append(terms, x)
			return true
		}
	}
	if !walk(tp.Constraint(), 0) || len(terms) == 0 {
		return nil, false
	}
	return terms, true
}

func unwrapParens(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok || paren == nil {
			return expr
		}
		expr = paren.X
	}
}

func isPanicCall(pass *analysis.Pass, expr ast.Expr) bool {
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil || pass == nil || pass.TypesInfo == nil {
		return false
	}
	id, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || id == nil || id.Name != "panic" {
		return false
	}
	builtin, ok := pass.TypesInfo.Uses[id].(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == "panic"
}
