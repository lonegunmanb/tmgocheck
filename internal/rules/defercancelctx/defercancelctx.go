// Package defercancelctx defines a go/analysis rule that flags deferred
// cleanup calls that reuse a cancelable context instead of a detached one.
package defercancelctx

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports deferred cleanup calls that receive a cancelable context.
var Analyzer = &analysis.Analyzer{
	Name:     "defercancelctx",
	Doc:      "defercancelctx reports deferred cleanup calls that reuse a cancelable context instead of a detached context",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type ctxState int

const (
	ctxUnknown ctxState = iota
	ctxCancelable
	ctxSafe
)

type ctxEnv struct {
	vars map[types.Object]ctxState
	lits map[types.Object]*ast.FuncLit
}

func newCtxEnv() *ctxEnv {
	return &ctxEnv{
		vars: make(map[types.Object]ctxState),
		lits: make(map[types.Object]*ast.FuncLit),
	}
}

func (e *ctxEnv) clone() *ctxEnv {
	clone := newCtxEnv()
	if e == nil {
		return clone
	}
	for obj, state := range e.vars {
		clone.vars[obj] = state
	}
	for obj, lit := range e.lits {
		clone.lits[obj] = lit
	}
	return clone
}

func (e *ctxEnv) set(obj types.Object, state ctxState) {
	if e == nil || obj == nil {
		return
	}
	if state == ctxUnknown {
		delete(e.vars, obj)
		return
	}
	e.vars[obj] = state
}

func (e *ctxEnv) lookup(obj types.Object) ctxState {
	if e == nil || obj == nil {
		return ctxUnknown
	}
	state, ok := e.vars[obj]
	if !ok {
		return ctxUnknown
	}
	return state
}

func (e *ctxEnv) setLit(obj types.Object, lit *ast.FuncLit) {
	if e == nil || obj == nil {
		return
	}
	if lit == nil {
		delete(e.lits, obj)
		return
	}
	e.lits[obj] = lit
}

func (e *ctxEnv) lookupLit(obj types.Object) *ast.FuncLit {
	if e == nil || obj == nil {
		return nil
	}
	return e.lits[obj]
}

func (e *ctxEnv) deleteLit(obj types.Object) {
	if e == nil || obj == nil {
		return
	}
	delete(e.lits, obj)
}

func (e *ctxEnv) equal(other *ctxEnv) bool {
	if e == nil || other == nil {
		return e == other
	}
	if len(e.vars) != len(other.vars) || len(e.lits) != len(other.lits) {
		return false
	}
	for obj, state := range e.vars {
		if other.vars[obj] != state {
			return false
		}
	}
	for obj, lit := range e.lits {
		if other.lits[obj] != lit {
			return false
		}
	}
	return true
}

func mergeEnvs(envs []*ctxEnv) *ctxEnv {
	out := newCtxEnv()
	if len(envs) == 0 {
		return out
	}

	varKeys := make(map[types.Object]bool)
	litKeys := make(map[types.Object]bool)
	for _, env := range envs {
		if env == nil {
			continue
		}
		for obj := range env.vars {
			varKeys[obj] = true
		}
		for obj := range env.lits {
			litKeys[obj] = true
		}
	}

	for obj := range varKeys {
		if state := mergeVarState(envs, obj); state != ctxUnknown {
			out.vars[obj] = state
		}
	}
	for obj := range litKeys {
		if lit := mergeLit(envs, obj); lit != nil {
			out.lits[obj] = lit
		}
	}
	return out
}

func mergeVarState(envs []*ctxEnv, obj types.Object) ctxState {
	anyCancelable := false
	allSafe := true
	for _, env := range envs {
		if env == nil {
			allSafe = false
			continue
		}
		state, ok := env.vars[obj]
		if !ok {
			allSafe = false
			continue
		}
		switch state {
		case ctxCancelable:
			anyCancelable = true
			allSafe = false
		case ctxSafe:
		default:
			allSafe = false
		}
	}
	switch {
	case anyCancelable:
		return ctxCancelable
	case allSafe:
		return ctxSafe
	default:
		return ctxUnknown
	}
}

func mergeLit(envs []*ctxEnv, obj types.Object) *ast.FuncLit {
	var chosen *ast.FuncLit
	for i, env := range envs {
		var lit *ast.FuncLit
		if env != nil {
			lit = env.lits[obj]
		}
		if lit == nil {
			return nil
		}
		if i == 0 {
			chosen = lit
		} else if lit != chosen {
			return nil
		}
	}
	return chosen
}

type deferredClosure struct {
	lit    *ast.FuncLit
	params map[types.Object]ctxState
}

type pendingLit struct {
	lit    *ast.FuncLit
	params map[types.Object]ctxState
}

type flowState struct {
	env     *ctxEnv
	defers  []*deferredClosure
	pending []*pendingLit
}

func newFlowState(env *ctxEnv) *flowState {
	if env == nil {
		env = newCtxEnv()
	}
	return &flowState{env: env}
}

func (s *flowState) clone() *flowState {
	if s == nil {
		return newFlowState(nil)
	}
	clone := &flowState{env: s.env.clone()}
	if len(s.defers) > 0 {
		clone.defers = append([]*deferredClosure(nil), s.defers...)
	}
	if len(s.pending) > 0 {
		clone.pending = append([]*pendingLit(nil), s.pending...)
	}
	return clone
}

func (s *flowState) addDefer(dc *deferredClosure) {
	if s == nil || dc == nil {
		return
	}
	s.defers = append(append([]*deferredClosure(nil), s.defers...), dc)
}

func paramsEqual(a, b map[types.Object]ctxState) bool {
	if len(a) != len(b) {
		return false
	}
	for obj, state := range a {
		if other, ok := b[obj]; !ok || other != state {
			return false
		}
	}
	return true
}

func (s *flowState) addPending(p *pendingLit) {
	if s == nil || p == nil || p.lit == nil {
		return
	}
	for _, existing := range s.pending {
		if existing != nil && existing.lit == p.lit && paramsEqual(existing.params, p.params) {
			return
		}
	}
	s.pending = append(append([]*pendingLit(nil), s.pending...), p)
}

func sameAttachments(a, b *flowState) bool {
	if a == nil || b == nil {
		return a == b
	}
	if len(a.defers) != len(b.defers) || len(a.pending) != len(b.pending) {
		return false
	}
	for i := range a.defers {
		if a.defers[i] != b.defers[i] {
			return false
		}
	}
	for i := range a.pending {
		if a.pending[i] != b.pending[i] {
			return false
		}
	}
	return true
}

func sameLitBindings(a, b *ctxEnv) bool {
	if a == nil || b == nil {
		return a == b
	}
	if len(a.lits) != len(b.lits) {
		return false
	}
	for obj, lit := range a.lits {
		other, ok := b.lits[obj]
		if !ok || other != lit {
			return false
		}
	}
	return true
}

func joinStates(states []*flowState) []*flowState {
	if len(states) == 0 {
		return nil
	}
	if len(states) == 1 {
		return states
	}

	type group struct {
		sample *flowState
		envs   []*ctxEnv
	}
	var groups []*group
	for _, st := range states {
		if st == nil {
			continue
		}
		if st.env == nil {
			st.env = newCtxEnv()
		}
		found := -1
		for i, g := range groups {
			if sameAttachments(g.sample, st) && sameLitBindings(g.sample.env, st.env) {
				found = i
				break
			}
		}
		if found >= 0 {
			groups[found].envs = append(groups[found].envs, st.env)
			continue
		}
		groups = append(groups, &group{sample: st, envs: []*ctxEnv{st.env}})
	}
	if len(groups) == 0 {
		return nil
	}
	out := make([]*flowState, 0, len(groups))
	for _, g := range groups {
		env := g.envs[0]
		if len(g.envs) > 1 {
			env = mergeEnvs(g.envs)
		}
		out = append(out, &flowState{
			env:     env,
			defers:  append([]*deferredClosure(nil), g.sample.defers...),
			pending: append([]*pendingLit(nil), g.sample.pending...),
		})
	}
	return out
}

func cloneStates(states []*flowState) []*flowState {
	out := make([]*flowState, 0, len(states))
	for _, st := range states {
		out = append(out, st.clone())
	}
	return out
}

func statesEquivalent(a, b []*flowState) bool {
	if len(a) != len(b) {
		return false
	}
	used := make([]bool, len(b))
	for _, left := range a {
		matched := false
		for j, right := range b {
			if used[j] {
				continue
			}
			if sameAttachments(left, right) && left.env.equal(right.env) {
				used[j] = true
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

type paramBinding struct {
	obj      types.Object
	typ      types.Type
	variadic bool
}

type exitRecord struct {
	env     *ctxEnv
	results []ctxState
}

type checker struct {
	pass       *analysis.Pass
	ctxIface   *types.Interface
	reported   map[token.Pos]bool
	activeLits map[*ast.FuncLit]int
	ownedCache map[*ast.FuncLit]map[types.Object]bool
}

type walker struct {
	checker        *checker
	deferredCalls  bool
	funcType       *ast.FuncType
	resultBindings []paramBinding
	exits          []exitRecord
	targets        []*flowTarget
	gotos          map[string][]*flowState
}

type flowTarget struct {
	label     string
	isLoop    bool
	breaks    []*flowState
	continues []*flowState
}

const maxLoopIterations = 4

func run(pass *analysis.Pass) (any, error) {
	inspector, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || inspector == nil || pass.TypesInfo == nil {
		return nil, nil
	}

	c := &checker{
		pass:       pass,
		ctxIface:   findContextInterface(pass),
		reported:   make(map[token.Pos]bool),
		activeLits: make(map[*ast.FuncLit]int),
		ownedCache: make(map[*ast.FuncLit]map[types.Object]bool),
	}

	inspector.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil || ast.IsGenerated(file) {
			return
		}
		c.checkFile(file)
	})

	return nil, nil
}

func (c *checker) checkFile(file *ast.File) {
	if file == nil {
		return
	}
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			if typed == nil || typed.Body == nil {
				continue
			}
			c.analyzeFuncDecl(typed.Type, typed.Body)
		case *ast.GenDecl:
			if typed == nil || typed.Tok != token.VAR {
				continue
			}
			for _, spec := range typed.Specs {
				valueSpec, ok := spec.(*ast.ValueSpec)
				if !ok || valueSpec == nil {
					continue
				}
				for _, value := range valueSpec.Values {
					c.analyzeTopLevelExpr(value)
				}
			}
		}
	}
}

func (c *checker) analyzeTopLevelExpr(expr ast.Expr) {
	if expr == nil {
		return
	}
	w := c.newWalker(nil, false)
	root := []*flowState{newFlowState(newCtxEnv())}
	for _, path := range w.evalExpr(root, expr) {
		if path.state == nil {
			continue
		}
		w.analyzePending(path.state.pending, path.state.env)
		if path.lit != nil {
			c.analyzeNestedLiteral(path.lit, path.state.env, nil, true)
		}
	}
}

func (c *checker) newWalker(funcType *ast.FuncType, deferredCalls bool) *walker {
	return &walker{
		checker:        c,
		deferredCalls:  deferredCalls,
		funcType:       funcType,
		resultBindings: c.fieldBindings(funcType),
		gotos:          make(map[string][]*flowState),
	}
}

func (c *checker) analyzeFuncDecl(funcType *ast.FuncType, body *ast.BlockStmt) {
	if body == nil {
		return
	}
	w := c.newWalker(funcType, false)
	env := newCtxEnv()
	c.applyParams(env, funcType, nil, true)
	w.runBody(body, []*flowState{newFlowState(env)})
}

func (c *checker) fieldBindings(funcType *ast.FuncType) []paramBinding {
	if funcType == nil {
		return nil
	}
	return c.fieldListBindings(funcType.Results)
}

func (c *checker) paramBindings(funcType *ast.FuncType) []paramBinding {
	if funcType == nil {
		return nil
	}
	return c.fieldListBindings(funcType.Params)
}

func (c *checker) fieldListBindings(list *ast.FieldList) []paramBinding {
	if list == nil {
		return nil
	}
	var bindings []paramBinding
	for _, field := range list.List {
		if field == nil {
			continue
		}
		fieldType := c.typeOf(field.Type)
		variadic := false
		if _, ok := field.Type.(*ast.Ellipsis); ok {
			variadic = true
		}
		if len(field.Names) == 0 {
			bindings = append(bindings, paramBinding{typ: fieldType, variadic: variadic})
			continue
		}
		for _, name := range field.Names {
			var obj types.Object
			if name != nil && c.pass != nil && c.pass.TypesInfo != nil {
				obj = c.pass.TypesInfo.Defs[name]
				if obj == nil {
					obj = c.pass.TypesInfo.Uses[name]
				}
			}
			bindings = append(bindings, paramBinding{obj: obj, typ: fieldType, variadic: variadic})
		}
	}
	return bindings
}

func (c *checker) applyParams(env *ctxEnv, funcType *ast.FuncType, overrides map[types.Object]ctxState, defaultCancelable bool) {
	if env == nil {
		return
	}
	for _, param := range c.paramBindings(funcType) {
		if param.obj == nil || !c.isContextType(param.typ) {
			continue
		}
		state := ctxUnknown
		if overrides != nil {
			if bound, ok := overrides[param.obj]; ok {
				state = bound
			}
		} else if defaultCancelable {
			state = ctxCancelable
		}
		env.set(param.obj, state)
	}
}

func (c *checker) bindCallParams(funcType *ast.FuncType, args []ctxState) map[types.Object]ctxState {
	result := make(map[types.Object]ctxState)
	params := c.paramBindings(funcType)
	for i, param := range params {
		if param.obj == nil || !c.isContextType(param.typ) {
			continue
		}
		state := ctxUnknown
		if i < len(args) {
			state = args[i]
		}
		result[param.obj] = state
	}
	return result
}

func (w *walker) runBody(body *ast.BlockStmt, input []*flowState) []exitRecord {
	if body == nil {
		return w.exits
	}
	out := w.execBlock(input, body)
	for _, st := range out {
		w.emitExit(st, w.defaultResultValues(st.env))
	}
	return w.exits
}

func (w *walker) defaultResultValues(env *ctxEnv) []ctxState {
	vals := make([]ctxState, len(w.resultBindings))
	for i, binding := range w.resultBindings {
		if binding.obj != nil && w.checker.isContextType(binding.typ) {
			vals[i] = env.lookup(binding.obj)
		}
	}
	return vals
}

func (w *walker) emitExit(state *flowState, values []ctxState) {
	if state == nil {
		return
	}
	count := len(w.resultBindings)
	baseValues := make([]ctxState, count)
	for i := 0; i < count && i < len(values); i++ {
		baseValues[i] = values[i]
	}

	envs := []*ctxEnv{state.env.clone()}
	for i := len(state.defers) - 1; i >= 0; i-- {
		dc := state.defers[i]
		var next []*ctxEnv
		for _, env := range envs {
			next = append(next, w.runDeferredClosure(dc, env)...)
		}
		envs = next
		if len(envs) == 0 {
			break
		}
	}

	for _, env := range envs {
		w.analyzePending(state.pending, env)
		finalVals := append([]ctxState(nil), baseValues...)
		for i, binding := range w.resultBindings {
			if binding.obj != nil && w.checker.isContextType(binding.typ) {
				finalVals[i] = env.lookup(binding.obj)
			}
		}
		w.exits = append(w.exits, exitRecord{env: env.clone(), results: finalVals})
	}
}

func (w *walker) runDeferredClosure(dc *deferredClosure, env *ctxEnv) []*ctxEnv {
	if dc == nil || dc.lit == nil {
		return []*ctxEnv{env.clone()}
	}
	if w.checker.activeLits[dc.lit] > 0 {
		return []*ctxEnv{env.clone()}
	}
	w.checker.activeLits[dc.lit]++
	defer func() { w.checker.activeLits[dc.lit]-- }()

	child := w.checker.newWalker(dc.lit.Type, true)
	childEnv := env.clone()
	w.checker.applyParams(childEnv, dc.lit.Type, dc.params, false)
	records := child.runBody(dc.lit.Body, []*flowState{newFlowState(childEnv)})
	out := make([]*ctxEnv, 0, len(records))
	for _, record := range records {
		if record.env != nil {
			out = append(out, record.env)
		}
	}
	return out
}

func (c *checker) analyzeNestedLiteral(lit *ast.FuncLit, env *ctxEnv, params map[types.Object]ctxState, defaultCancelable bool) {
	if lit == nil || lit.Body == nil {
		return
	}
	if c.activeLits[lit] > 0 {
		return
	}
	c.activeLits[lit]++
	defer func() { c.activeLits[lit]-- }()

	w := c.newWalker(lit.Type, false)
	childEnv := env.clone()
	c.applyParams(childEnv, lit.Type, params, defaultCancelable)
	w.runBody(lit.Body, []*flowState{newFlowState(childEnv)})
}

func (w *walker) analyzePending(pending []*pendingLit, env *ctxEnv) {
	for _, p := range pending {
		if p == nil || p.lit == nil {
			continue
		}
		w.checker.analyzeNestedLiteral(p.lit, env, p.params, p.params == nil)
	}
}

func (w *walker) execBlock(states []*flowState, block *ast.BlockStmt) []*flowState {
	if block == nil {
		return states
	}
	current := states
	for _, stmt := range block.List {
		current = w.execStmt(current, stmt)
	}
	return current
}

func (w *walker) execStmt(states []*flowState, stmt ast.Stmt) []*flowState {
	if stmt == nil {
		return states
	}
	if len(states) == 0 && w.shouldSkipEmptyExec(stmt) {
		return states
	}
	switch typed := stmt.(type) {
	case *ast.BlockStmt:
		out := w.execBlock(states, typed)
		return joinStates(out)
	case *ast.LabeledStmt:
		return w.execLabeled(states, typed)
	case *ast.ExprStmt:
		return w.evalToStates(states, typed.X)
	case *ast.AssignStmt:
		return w.handleAssign(states, typed)
	case *ast.DeclStmt:
		return w.handleDecl(states, typed)
	case *ast.DeferStmt:
		return w.handleDefer(states, typed)
	case *ast.GoStmt:
		return w.handleGo(states, typed)
	case *ast.ReturnStmt:
		w.handleReturn(states, typed)
		return nil
	case *ast.IfStmt:
		return w.handleIf(states, typed, "")
	case *ast.SwitchStmt:
		return w.handleSwitch(states, typed, "")
	case *ast.TypeSwitchStmt:
		return w.handleTypeSwitch(states, typed, "")
	case *ast.SelectStmt:
		return w.handleSelect(states, typed, "")
	case *ast.ForStmt:
		return w.handleFor(states, typed, "")
	case *ast.RangeStmt:
		return w.handleRange(states, typed, "")
	case *ast.BranchStmt:
		w.routeBranch(states, typed)
		return nil
	case *ast.IncDecStmt:
		return w.handleIncDec(states, typed)
	case *ast.SendStmt:
		return w.handleSend(states, typed)
	case *ast.EmptyStmt:
		return states
	default:
		return states
	}
}

func (w *walker) shouldSkipEmptyExec(stmt ast.Stmt) bool {
	switch typed := stmt.(type) {
	case *ast.LabeledStmt:
		return typed == nil || typed.Label == nil || len(w.gotos[typed.Label.Name]) == 0
	case *ast.BlockStmt:
		return len(w.gotos) == 0
	default:
		return true
	}
}

func (w *walker) handleIncDec(states []*flowState, stmt *ast.IncDecStmt) []*flowState {
	return outcomesToStates(w.evalExpr(states, stmt.X))
}

func (w *walker) handleSend(states []*flowState, stmt *ast.SendStmt) []*flowState {
	paths := w.evalExpr(states, stmt.Chan)
	paths = w.evalExprFromPaths(paths, stmt.Value)
	addPathPending(paths)
	return outcomesToStates(paths)
}

func outcomesToStates(paths []evalPath) []*flowState {
	out := make([]*flowState, 0, len(paths))
	for _, path := range paths {
		if path.state != nil {
			out = append(out, path.state)
		}
	}
	return joinStates(out)
}

func (w *walker) evalToStates(states []*flowState, expr ast.Expr) []*flowState {
	if expr == nil {
		return states
	}
	paths := w.evalExpr(states, expr)
	out := outcomesToStates(paths)
	return out
}

func (w *walker) execLabeled(states []*flowState, stmt *ast.LabeledStmt) []*flowState {
	if stmt == nil || stmt.Stmt == nil {
		return states
	}
	label := ""
	if stmt.Label != nil {
		label = stmt.Label.Name
	}
	incoming := cloneStates(states)
	if label != "" {
		if pending := w.gotos[label]; len(pending) > 0 {
			incoming = append(incoming, cloneStates(pending)...)
			delete(w.gotos, label)
		}
	}
	incoming = joinStates(incoming)
	if len(incoming) == 0 {
		return nil
	}
	switch inner := stmt.Stmt.(type) {
	case *ast.ForStmt:
		return w.handleFor(incoming, inner, label)
	case *ast.RangeStmt:
		return w.handleRange(incoming, inner, label)
	case *ast.SwitchStmt:
		return w.handleSwitch(incoming, inner, label)
	case *ast.TypeSwitchStmt:
		return w.handleTypeSwitch(incoming, inner, label)
	case *ast.SelectStmt:
		return w.handleSelect(incoming, inner, label)
	default:
		target := &flowTarget{label: label}
		w.targets = append(w.targets, target)
		out := w.execStmt(incoming, stmt.Stmt)
		w.targets = w.targets[:len(w.targets)-1]
		out = append(out, target.breaks...)
		return joinStates(out)
	}
}

func (w *walker) findTarget(label string, wantLoop bool) *flowTarget {
	for i := len(w.targets) - 1; i >= 0; i-- {
		target := w.targets[i]
		if target == nil {
			continue
		}
		if label != "" {
			if target.label == label && (!wantLoop || target.isLoop) {
				return target
			}
			continue
		}
		if wantLoop {
			if target.isLoop {
				return target
			}
			continue
		}
		return target
	}
	return nil
}

func (w *walker) routeBranch(states []*flowState, branch *ast.BranchStmt) {
	if branch == nil || len(states) == 0 {
		return
	}
	label := ""
	if branch.Label != nil {
		label = branch.Label.Name
	}
	switch branch.Tok {
	case token.BREAK:
		target := w.findTarget(label, false)
		if target != nil {
			for _, st := range states {
				target.breaks = append(target.breaks, st.clone())
			}
		}
	case token.CONTINUE:
		target := w.findTarget(label, true)
		if target != nil {
			for _, st := range states {
				target.continues = append(target.continues, st.clone())
			}
		}
	case token.FALLTHROUGH:
		// Fallthrough is handled by switch clause control flow.
	case token.GOTO:
		if label != "" {
			if w.gotos == nil {
				w.gotos = make(map[string][]*flowState)
			}
			for _, st := range states {
				w.gotos[label] = append(w.gotos[label], st.clone())
			}
		}
	}
}

func (w *walker) splitCondition(states []*flowState, cond ast.Expr) ([]*flowState, []*flowState) {
	return w.evalCondition(states, cond)
}

func (w *walker) evalCondition(states []*flowState, cond ast.Expr) ([]*flowState, []*flowState) {
	if len(states) == 0 {
		return nil, nil
	}
	if cond == nil {
		return cloneStates(states), nil
	}
	switch typed := cond.(type) {
	case *ast.ParenExpr:
		return w.evalCondition(states, typed.X)
	case *ast.UnaryExpr:
		if typed.Op == token.NOT {
			trueStates, falseStates := w.evalCondition(states, typed.X)
			return falseStates, trueStates
		}
	case *ast.BinaryExpr:
		switch typed.Op {
		case token.LAND:
			leftTrue, leftFalse := w.evalCondition(states, typed.X)
			rightTrue, rightFalse := w.evalCondition(leftTrue, typed.Y)
			return joinStates(rightTrue), joinStates(append(leftFalse, rightFalse...))
		case token.LOR:
			leftTrue, leftFalse := w.evalCondition(states, typed.X)
			rightTrue, rightFalse := w.evalCondition(leftFalse, typed.Y)
			return joinStates(append(leftTrue, rightTrue...)), joinStates(rightFalse)
		}
	}
	all := outcomesToStates(w.evalExpr(states, cond))
	if len(all) == 0 {
		return nil, nil
	}
	return cloneStates(all), cloneStates(all)
}

func (w *walker) handleIf(states []*flowState, stmt *ast.IfStmt, label string) []*flowState {
	current := states
	if stmt.Init != nil {
		current = w.execStmt(current, stmt.Init)
	}
	trueStates, falseStates := w.splitCondition(current, stmt.Cond)
	var out []*flowState
	if stmt.Body != nil {
		out = append(out, w.execBlock(trueStates, stmt.Body)...)
	}
	if stmt.Else != nil {
		out = append(out, w.execStmt(falseStates, stmt.Else)...)
	} else {
		out = append(out, falseStates...)
	}
	return joinStates(out)
}

func (w *walker) handleSwitch(states []*flowState, stmt *ast.SwitchStmt, label string) []*flowState {
	current := states
	if stmt.Init != nil {
		current = w.execStmt(current, stmt.Init)
	}
	if stmt.Tag != nil {
		current = w.evalToStates(current, stmt.Tag)
	}
	base := cloneStates(current)
	if len(base) == 0 {
		return nil
	}

	target := &flowTarget{label: label}
	w.targets = append(w.targets, target)
	defer func() { w.targets = w.targets[:len(w.targets)-1] }()

	clauses := switchClauses(stmt.Body)
	matchedInputs, cursor, hasDefault := w.matchSwitchInputs(base, clauses)

	var out []*flowState
	var carry []*flowState
	for i, clause := range clauses {
		input := switchClauseInput(clause, matchedInputs[i], cursor)
		if len(carry) > 0 {
			input = append(input, cloneStates(carry)...)
			carry = nil
		}
		if len(input) == 0 {
			continue
		}
		clauseOut, clauseCarry := w.execSwitchClause(input, clause)
		out = append(out, clauseOut...)
		carry = clauseCarry
	}
	if len(carry) > 0 {
		out = append(out, carry...)
	}
	if !hasDefault {
		out = append(out, cloneStates(cursor)...)
	}
	out = append(out, target.breaks...)
	return joinStates(out)
}

func switchClauses(body *ast.BlockStmt) []*ast.CaseClause {
	if body == nil {
		return nil
	}
	var clauses []*ast.CaseClause
	for _, item := range body.List {
		clause, ok := item.(*ast.CaseClause)
		if ok && clause != nil {
			clauses = append(clauses, clause)
		}
	}
	return clauses
}

func (w *walker) matchSwitchInputs(base []*flowState, clauses []*ast.CaseClause) ([][]*flowState, []*flowState, bool) {
	matchedInputs := make([][]*flowState, len(clauses))
	cursor := cloneStates(base)
	hasDefault := false
	for i, clause := range clauses {
		if clause.List == nil {
			hasDefault = true
			continue
		}
		matched := cloneStates(cursor)
		for _, expr := range clause.List {
			matched = w.evalToStates(matched, expr)
		}
		matchedInputs[i] = matched
		cursor = cloneStates(matched)
	}
	return matchedInputs, cursor, hasDefault
}

func switchClauseInput(clause *ast.CaseClause, matched, cursor []*flowState) []*flowState {
	if clause.List == nil {
		return cloneStates(cursor)
	}
	return cloneStates(matched)
}

func (w *walker) execSwitchClause(input []*flowState, clause *ast.CaseClause) ([]*flowState, []*flowState) {
	if len(clause.Body) == 0 {
		return input, nil
	}
	last := clause.Body[len(clause.Body)-1]
	if fb, ok := last.(*ast.BranchStmt); ok && fb != nil && fb.Tok == token.FALLTHROUGH {
		bodyStates := w.execBlock(input, &ast.BlockStmt{List: clause.Body[:len(clause.Body)-1]})
		return nil, cloneStates(bodyStates)
	}
	return w.execBlock(input, &ast.BlockStmt{List: clause.Body}), nil
}

func (w *walker) handleTypeSwitch(states []*flowState, stmt *ast.TypeSwitchStmt, label string) []*flowState {
	current := states
	if stmt.Init != nil {
		current = w.execStmt(current, stmt.Init)
	}
	if stmt.Assign != nil {
		current = w.execStmt(current, stmt.Assign)
	}
	base := cloneStates(current)
	if len(base) == 0 {
		return nil
	}

	target := &flowTarget{label: label}
	w.targets = append(w.targets, target)
	defer func() { w.targets = w.targets[:len(w.targets)-1] }()

	var out []*flowState
	hasDefault := false
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			clause, ok := item.(*ast.CaseClause)
			if !ok || clause == nil {
				continue
			}
			if clause.List == nil {
				hasDefault = true
			}
			var bodyStates []*flowState
			if len(clause.Body) > 0 {
				bodyStates = w.execBlock(cloneStates(base), &ast.BlockStmt{List: clause.Body})
			} else {
				bodyStates = cloneStates(base)
			}
			out = append(out, bodyStates...)
		}
	}
	if !hasDefault {
		out = append(out, cloneStates(base)...)
	}
	out = append(out, target.breaks...)
	return joinStates(out)
}

func (w *walker) handleSelect(states []*flowState, stmt *ast.SelectStmt, label string) []*flowState {
	if len(states) == 0 || stmt == nil || stmt.Body == nil || len(stmt.Body.List) == 0 {
		return nil
	}
	target := &flowTarget{label: label}
	w.targets = append(w.targets, target)
	defer func() { w.targets = w.targets[:len(w.targets)-1] }()

	var clauses []*ast.CommClause
	entry := cloneStates(states)
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		clauses = append(clauses, clause)
		if clause.Comm != nil {
			entry = w.evalSelectEntry(entry, clause.Comm)
		}
	}
	if len(clauses) == 0 || len(entry) == 0 {
		return nil
	}

	var out []*flowState
	for _, clause := range clauses {
		input := cloneStates(entry)
		if clause.Comm != nil {
			input = w.applySelectComm(input, clause.Comm)
		}
		if len(input) == 0 {
			continue
		}
		if len(clause.Body) > 0 {
			input = w.execBlock(input, &ast.BlockStmt{List: clause.Body})
		}
		out = append(out, input...)
	}
	out = append(out, target.breaks...)
	return joinStates(out)
}

func (w *walker) evalSelectEntry(states []*flowState, comm ast.Stmt) []*flowState {
	if comm == nil || len(states) == 0 {
		return states
	}
	switch typed := comm.(type) {
	case *ast.SendStmt:
		states = w.evalEscapingStates(states, typed.Chan)
		return w.evalEscapingStates(states, typed.Value)
	case *ast.ExprStmt:
		return w.evalEscapingStates(states, typed.X)
	case *ast.AssignStmt:
		for _, rhs := range typed.Rhs {
			states = w.evalEscapingStates(states, rhs)
		}
		return states
	default:
		return w.execStmt(states, comm)
	}
}

func (w *walker) evalEscapingStates(states []*flowState, expr ast.Expr) []*flowState {
	if expr == nil || len(states) == 0 {
		return states
	}
	paths := w.evalExpr(states, expr)
	for _, path := range paths {
		if path.state != nil && path.lit != nil {
			path.state.addPending(&pendingLit{lit: path.lit, params: nil})
		}
	}
	return outcomesToStates(paths)
}

func (w *walker) applySelectComm(states []*flowState, comm ast.Stmt) []*flowState {
	assign, ok := comm.(*ast.AssignStmt)
	if !ok || assign == nil || len(states) == 0 {
		return states
	}
	afterLHS := w.evalLHSExprList(states, assign.Lhs)
	for _, st := range afterLHS {
		for _, lhs := range assign.Lhs {
			obj := w.objectForLHS(lhs)
			if obj == nil || obj.Name() == "_" {
				continue
			}
			st.env.set(obj, ctxUnknown)
			st.env.deleteLit(obj)
		}
	}
	return joinStates(afterLHS)
}

func (w *walker) handleFor(states []*flowState, stmt *ast.ForStmt, label string) []*flowState {
	current := cloneStates(states)
	if stmt.Init != nil {
		current = w.execStmt(current, stmt.Init)
	}
	if len(current) == 0 {
		return nil
	}

	target := &flowTarget{label: label, isLoop: true}
	w.targets = append(w.targets, target)
	defer func() { w.targets = w.targets[:len(w.targets)-1] }()

	var exits []*flowState
	bodyInput := cloneStates(current)
	for iter := 0; iter < maxLoopIterations && len(bodyInput) > 0; iter++ {
		var trueStates []*flowState
		if stmt.Cond != nil {
			var falseStates []*flowState
			trueStates, falseStates = w.splitCondition(bodyInput, stmt.Cond)
			exits = append(exits, falseStates...)
		} else {
			trueStates = cloneStates(bodyInput)
		}
		if len(trueStates) == 0 {
			break
		}
		afterBody := w.execBlock(trueStates, stmt.Body)
		if len(target.continues) > 0 {
			afterBody = append(afterBody, target.continues...)
			target.continues = nil
		}
		var next []*flowState
		if stmt.Post != nil {
			next = w.execStmt(afterBody, stmt.Post)
		} else {
			next = afterBody
		}
		next = joinStates(next)
		if len(next) == 0 {
			break
		}
		if statesEquivalent(next, bodyInput) {
			break
		}
		bodyInput = next
		if iter == maxLoopIterations-1 && stmt.Cond != nil {
			exits = append(exits, cloneStates(next)...)
		}
	}
	exits = append(exits, target.breaks...)
	if stmt.Cond == nil && len(target.breaks) == 0 {
		// An infinite loop without any observed break has no normal fallthrough.
		return joinStates(exits)
	}
	return joinStates(exits)
}

func (w *walker) handleRange(states []*flowState, stmt *ast.RangeStmt, label string) []*flowState {
	current := w.evalToStates(cloneStates(states), stmt.X)
	if len(current) == 0 {
		return nil
	}

	target := &flowTarget{label: label, isLoop: true}
	w.targets = append(w.targets, target)
	defer func() { w.targets = w.targets[:len(w.targets)-1] }()

	exits := cloneStates(current)
	iterInput := cloneStates(current)
	for iter := 0; iter < maxLoopIterations && len(iterInput) > 0; iter++ {
		bodyStates := cloneStates(iterInput)
		if stmt.Tok == token.ASSIGN && (stmt.Key != nil || stmt.Value != nil) {
			var lhs []ast.Expr
			if stmt.Key != nil {
				lhs = append(lhs, stmt.Key)
			}
			if stmt.Value != nil {
				lhs = append(lhs, stmt.Value)
			}
			bodyStates = w.evalLHSExprList(bodyStates, lhs)
			if len(bodyStates) == 0 {
				break
			}
		}
		if stmt.Key != nil || stmt.Value != nil {
			// Range iteration variables are assigned per iteration; retain prior state if an ident is reused.
			bodyStates = w.assignRangeVars(bodyStates, stmt)
		}
		afterBody := w.execBlock(bodyStates, stmt.Body)
		if len(target.continues) > 0 {
			afterBody = append(afterBody, target.continues...)
			target.continues = nil
		}
		afterBody = joinStates(afterBody)
		if len(afterBody) == 0 {
			break
		}
		// A range loop may finish naturally after any iteration.
		exits = append(exits, cloneStates(afterBody)...)
		if statesEquivalent(afterBody, iterInput) {
			break
		}
		iterInput = afterBody
	}
	exits = append(exits, target.breaks...)
	return joinStates(exits)
}

func (w *walker) assignRangeVars(states []*flowState, stmt *ast.RangeStmt) []*flowState {
	var keyObj, valObj types.Object
	if stmt.Tok == token.ASSIGN || stmt.Tok == token.DEFINE {
		keyObj = w.objectForLHS(stmt.Key)
		valObj = w.objectForLHS(stmt.Value)
	}
	out := make([]*flowState, 0, len(states))
	for _, st := range states {
		clone := st.clone()
		if keyObj != nil && keyObj.Name() != "_" {
			clone.env.set(keyObj, ctxUnknown)
		}
		if valObj != nil && valObj.Name() != "_" {
			clone.env.set(valObj, ctxUnknown)
		}
		out = append(out, clone)
	}
	return out
}

func (w *walker) objectForLHS(expr ast.Expr) types.Object {
	if expr == nil || w.checker.pass == nil || w.checker.pass.TypesInfo == nil {
		return nil
	}
	ident, ok := expr.(*ast.Ident)
	if !ok || ident == nil {
		return nil
	}
	if obj := w.checker.pass.TypesInfo.Defs[ident]; obj != nil {
		return obj
	}
	return w.checker.pass.TypesInfo.Uses[ident]
}

func (w *walker) handleReturn(states []*flowState, stmt *ast.ReturnStmt) {
	if len(states) == 0 {
		return
	}
	if len(stmt.Results) == 0 {
		for _, st := range states {
			vals := w.defaultResultValues(st.env)
			w.emitExit(st, vals)
		}
		return
	}

	paths := w.evalExprList(states, stmt.Results)
	for _, path := range paths {
		if path.state == nil {
			continue
		}
		st := path.state
		w.registerEscapingLits(st, path.items)
		flat := flattenValues(path.items)
		aligned := make([]ctxState, len(w.resultBindings))
		for i := 0; i < len(w.resultBindings); i++ {
			if i < len(flat) {
				aligned[i] = flat[i]
			}
		}
		for i, binding := range w.resultBindings {
			if binding.obj != nil && w.checker.isContextType(binding.typ) {
				st.env.set(binding.obj, aligned[i])
			}
		}
		w.emitExit(st, aligned)
	}
}

type evalPath struct {
	state *flowState
	vals  []ctxState
	lit   *ast.FuncLit
}

type evalListPath struct {
	state *flowState
	items []evalPath
}

func flattenValues(items []evalPath) []ctxState {
	var out []ctxState
	for _, item := range items {
		if len(item.vals) == 0 {
			out = append(out, ctxUnknown)
			continue
		}
		out = append(out, item.vals...)
	}
	return out
}

func flattenLits(items []evalPath) []*ast.FuncLit {
	var out []*ast.FuncLit
	for _, item := range items {
		count := len(item.vals)
		if count <= 1 {
			out = append(out, item.lit)
			continue
		}
		for i := 0; i < count; i++ {
			if i == 0 {
				out = append(out, item.lit)
			} else {
				out = append(out, nil)
			}
		}
	}
	return out
}

func argStates(items []evalPath) []ctxState {
	if len(items) == 1 && len(items[0].vals) > 1 {
		return append([]ctxState(nil), items[0].vals...)
	}
	out := make([]ctxState, len(items))
	for i, item := range items {
		if len(item.vals) > 0 {
			out[i] = item.vals[0]
		}
	}
	return out
}

func (w *walker) evalExprList(states []*flowState, exprs []ast.Expr) []evalListPath {
	current := make([]evalListPath, 0, len(states))
	for _, st := range states {
		current = append(current, evalListPath{state: st})
	}
	for _, expr := range exprs {
		var next []evalListPath
		for _, path := range current {
			if path.state == nil {
				continue
			}
			outs := w.evalExpr([]*flowState{path.state}, expr)
			for _, out := range outs {
				if out.state == nil {
					continue
				}
				items := make([]evalPath, 0, len(path.items)+1)
				items = append(items, path.items...)
				items = append(items, out)
				next = append(next, evalListPath{state: out.state, items: items})
			}
		}
		current = next
		if len(current) == 0 {
			break
		}
	}
	return current
}

func (w *walker) evalExprFromPaths(paths []evalPath, expr ast.Expr) []evalPath {
	if len(paths) == 0 || expr == nil {
		return paths
	}
	var out []evalPath
	for _, path := range paths {
		if path.state == nil {
			continue
		}
		outs := w.evalExpr([]*flowState{path.state}, expr)
		out = append(out, outs...)
	}
	return out
}

func (w *walker) evalExpr(states []*flowState, expr ast.Expr) []evalPath {
	if expr == nil {
		return unknownExprPaths(states)
	}
	switch typed := expr.(type) {
	case *ast.ParenExpr:
		return w.evalExpr(states, typed.X)
	case *ast.Ident:
		return w.evalIdent(states, typed)
	case *ast.FuncLit:
		return evalFuncLit(states, typed)
	case *ast.BasicLit:
		return unknownExprPaths(states)
	case *ast.SelectorExpr:
		return w.evalUnaryChild(states, typed.X)
	case *ast.StarExpr:
		return w.evalUnaryChild(states, typed.X)
	case *ast.UnaryExpr:
		return w.evalUnaryChild(states, typed.X)
	case *ast.BinaryExpr:
		return w.evalBinaryExpr(states, typed)
	case *ast.IndexExpr:
		paths := w.evalExpr(states, typed.X)
		paths = w.evalExprFromPaths(paths, typed.Index)
		return unknownValues(paths)
	case *ast.IndexListExpr:
		return w.evalIndexListExpr(states, typed)
	case *ast.SliceExpr:
		return w.evalSliceExpr(states, typed)
	case *ast.TypeAssertExpr:
		return w.evalUnaryChild(states, typed.X)
	case *ast.CompositeLit:
		return w.evalCompositeLit(states, typed)
	case *ast.KeyValueExpr:
		return w.evalKeyValueExpr(states, typed)
	case *ast.CallExpr:
		return w.evalCall(states, typed)
	case *ast.ArrayType, *ast.StructType, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.InterfaceType:
		return unknownExprPaths(states)
	default:
		return unknownExprPaths(states)
	}
}

func unknownExprPaths(states []*flowState) []evalPath {
	out := make([]evalPath, 0, len(states))
	for _, st := range states {
		out = append(out, evalPath{state: st, vals: []ctxState{ctxUnknown}})
	}
	return out
}

func (w *walker) evalIdent(states []*flowState, ident *ast.Ident) []evalPath {
	out := make([]evalPath, 0, len(states))
	for _, st := range states {
		if st == nil {
			continue
		}
		var obj types.Object
		if w.checker.pass.TypesInfo != nil {
			obj = w.checker.pass.TypesInfo.Uses[ident]
			if obj == nil {
				obj = w.checker.pass.TypesInfo.Defs[ident]
			}
		}
		lit := st.env.lookupLit(obj)
		state := st.env.lookup(obj)
		out = append(out, evalPath{state: st, vals: []ctxState{state}, lit: lit})
	}
	return out
}

func evalFuncLit(states []*flowState, lit *ast.FuncLit) []evalPath {
	out := make([]evalPath, 0, len(states))
	for _, st := range states {
		out = append(out, evalPath{state: st, vals: []ctxState{ctxUnknown}, lit: lit})
	}
	return out
}

func (w *walker) evalUnaryChild(states []*flowState, expr ast.Expr) []evalPath {
	return unknownValues(w.evalExpr(states, expr))
}

func (w *walker) evalBinaryExpr(states []*flowState, expr *ast.BinaryExpr) []evalPath {
	if expr.Op == token.LAND || expr.Op == token.LOR {
		trueStates, falseStates := w.evalCondition(states, expr)
		all := joinStates(append(trueStates, falseStates...))
		return unknownExprPaths(all)
	}
	paths := w.evalExpr(states, expr.X)
	paths = w.evalExprFromPaths(paths, expr.Y)
	return unknownValues(paths)
}

func (w *walker) evalIndexListExpr(states []*flowState, expr *ast.IndexListExpr) []evalPath {
	paths := w.evalExpr(states, expr.X)
	for _, index := range expr.Indices {
		paths = w.evalExprFromPaths(paths, index)
	}
	return unknownValues(paths)
}

func (w *walker) evalSliceExpr(states []*flowState, expr *ast.SliceExpr) []evalPath {
	paths := w.evalExpr(states, expr.X)
	paths = w.evalExprFromPaths(paths, expr.Low)
	paths = w.evalExprFromPaths(paths, expr.High)
	paths = w.evalExprFromPaths(paths, expr.Max)
	return unknownValues(paths)
}

func (w *walker) evalCompositeLit(states []*flowState, lit *ast.CompositeLit) []evalPath {
	paths := unknownExprPaths(states)
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok && kv != nil {
			keyPaths := w.evalExprFromPaths(paths, kv.Key)
			valuePaths := w.evalExprFromPaths(keyPaths, kv.Value)
			addPathPending(keyPaths)
			addPathPending(valuePaths)
			paths = unknownValues(valuePaths)
			continue
		}
		next := w.evalExprFromPaths(paths, elt)
		addPathPending(next)
		paths = unknownValues(next)
	}
	return unknownValues(paths)
}

func (w *walker) evalKeyValueExpr(states []*flowState, expr *ast.KeyValueExpr) []evalPath {
	paths := w.evalExpr(states, expr.Key)
	paths = w.evalExprFromPaths(paths, expr.Value)
	return unknownValues(paths)
}

func addPathPending(paths []evalPath) {
	for _, path := range paths {
		if path.lit != nil {
			path.state.addPending(&pendingLit{lit: path.lit, params: nil})
		}
	}
}

func unknownValues(paths []evalPath) []evalPath {
	out := make([]evalPath, 0, len(paths))
	for _, path := range paths {
		out = append(out, evalPath{state: path.state, vals: []ctxState{ctxUnknown}})
	}
	return out
}

func calledFunc(pass *analysis.Pass, fun ast.Expr) *types.Func {
	if pass == nil || pass.TypesInfo == nil || fun == nil {
		return nil
	}
	fun = unwrapParens(fun)
	var obj types.Object
	switch typed := fun.(type) {
	case *ast.Ident:
		obj = pass.TypesInfo.Uses[typed]
	case *ast.SelectorExpr:
		obj = pass.TypesInfo.Uses[typed.Sel]
	case *ast.IndexExpr:
		obj = pass.TypesInfo.Uses[indexBaseIdent(typed.X)]
		if obj == nil {
			obj = pass.TypesInfo.Uses[indexBaseSelector(typed.X)]
		}
		if obj == nil {
			obj = calledFunc(pass, typed.X)
		}
	case *ast.IndexListExpr:
		obj = pass.TypesInfo.Uses[indexBaseIdent(typed.X)]
		if obj == nil {
			obj = pass.TypesInfo.Uses[indexBaseSelector(typed.X)]
		}
		if obj == nil {
			obj = calledFunc(pass, typed.X)
		}
	}
	if fn, ok := obj.(*types.Func); ok {
		return fn
	}
	return nil
}

func indexBaseIdent(expr ast.Expr) *ast.Ident {
	expr = unwrapParens(expr)
	if selector, ok := expr.(*ast.SelectorExpr); ok {
		return selector.Sel
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident
	}
	return nil
}

func indexBaseSelector(expr ast.Expr) *ast.Ident {
	expr = unwrapParens(expr)
	if selector, ok := expr.(*ast.SelectorExpr); ok {
		return selector.Sel
	}
	return nil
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

func isBuiltinPanicCall(pass *analysis.Pass, call *ast.CallExpr) bool {
	if pass == nil || pass.TypesInfo == nil || call == nil {
		return false
	}
	ident, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || ident == nil || ident.Name != "panic" {
		return false
	}
	builtin, ok := pass.TypesInfo.Uses[ident].(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == "panic"
}

func (w *walker) evalCall(states []*flowState, call *ast.CallExpr) []evalPath {
	if call == nil {
		return unknownValues(make([]evalPath, 0, len(states)))
	}
	funPaths := w.evalExpr(states, call.Fun)
	var out []evalPath
	for _, funPath := range funPaths {
		if funPath.state == nil {
			continue
		}
		argLists := w.evalExprList([]*flowState{funPath.state}, call.Args)
		for _, argPath := range argLists {
			if argPath.state == nil {
				continue
			}
			args := argStates(argPath.items)
			if isBuiltinPanicCall(w.checker.pass, call) {
				w.emitExit(argPath.state, w.defaultResultValues(argPath.state.env))
				continue
			}
			lit := funPath.lit
			if lit == nil {
				if direct, ok := unwrapParens(call.Fun).(*ast.FuncLit); ok {
					lit = direct
				}
			}
			w.registerEscapingLits(argPath.state, argPath.items)
			if lit != nil {
				out = append(out, w.invokeSyncLit(lit, argPath.state, args)...)
				continue
			}
			if w.deferredCalls {
				w.checker.checkCleanupCall(call, args)
			}
			vals := w.callResultValues(call, args)
			out = append(out, evalPath{state: argPath.state, vals: vals})
		}
	}
	return out
}

func (w *walker) callResultValues(call *ast.CallExpr, args []ctxState) []ctxState {
	fn := calledFunc(w.checker.pass, call.Fun)
	resultCount := 1
	if fn != nil && fn.Type() != nil {
		if sig, ok := fn.Type().(*types.Signature); ok && sig.Results() != nil {
			resultCount = sig.Results().Len()
		}
	}
	if resultCount == 0 {
		return nil
	}

	if fn != nil {
		if fn.Pkg() != nil && fn.Pkg().Path() == "context" {
			switch fn.Name() {
			case "Background", "TODO", "WithoutCancel":
				vals := make([]ctxState, resultCount)
				vals[0] = ctxSafe
				return vals
			case "WithCancel", "WithCancelCause", "WithTimeout", "WithTimeoutCause", "WithDeadline", "WithDeadlineCause", "WithValue":
				vals := make([]ctxState, resultCount)
				if len(args) > 0 {
					vals[0] = args[0]
				}
				return vals
			}
		}
		if fn.Name() == "Context" && len(call.Args) == 0 {
			if sig, ok := fn.Type().(*types.Signature); ok && sig.Results() != nil && sig.Results().Len() > 0 {
				if w.checker.isContextType(sig.Results().At(0).Type()) {
					vals := make([]ctxState, resultCount)
					vals[0] = ctxCancelable
					return vals
				}
			}
		}
	}

	vals := make([]ctxState, resultCount)
	return vals
}

func (w *walker) registerEscapingLits(state *flowState, items []evalPath) {
	if state == nil {
		return
	}
	for _, item := range items {
		if item.lit != nil {
			state.addPending(&pendingLit{lit: item.lit, params: nil})
		}
	}
}

func (w *walker) invokeSyncLit(lit *ast.FuncLit, callerState *flowState, args []ctxState) []evalPath {
	if lit == nil || lit.Body == nil || callerState == nil || w.checker.activeLits[lit] > 0 {
		vals := w.unknownResultValues(lit)
		return []evalPath{{state: callerState, vals: vals}}
	}
	w.checker.activeLits[lit]++
	defer func() { w.checker.activeLits[lit]-- }()

	child := w.checker.newWalker(lit.Type, w.deferredCalls)
	childEnv := callerState.env.clone()
	overrides := w.checker.bindCallParams(lit.Type, args)
	w.checker.applyParams(childEnv, lit.Type, overrides, false)
	records := child.runBody(lit.Body, []*flowState{newFlowState(childEnv)})

	owned := w.checker.ownedObjects(lit)
	out := make([]evalPath, 0, len(records))
	for _, record := range records {
		if record.env == nil {
			continue
		}
		nextCaller := callerState.clone()
		propagateCaptures(nextCaller.env, callerState.env, record.env, owned)
		vals := w.resultValuesFromRecord(lit, record.results)
		out = append(out, evalPath{state: nextCaller, vals: vals})
	}
	return out
}

func (w *walker) unknownResultValues(lit *ast.FuncLit) []ctxState {
	if lit == nil || lit.Type == nil {
		return []ctxState{ctxUnknown}
	}
	count := len(w.checker.fieldBindings(lit.Type))
	if count == 0 {
		return nil
	}
	return make([]ctxState, count)
}

func (w *walker) resultValuesFromRecord(lit *ast.FuncLit, recordResults []ctxState) []ctxState {
	bindings := w.checker.fieldBindings(lit.Type)
	if len(bindings) == 0 {
		return nil
	}
	vals := make([]ctxState, len(bindings))
	for i, binding := range bindings {
		if i < len(recordResults) && w.checker.isContextType(binding.typ) {
			vals[i] = recordResults[i]
		}
	}
	return vals
}

func propagateCaptures(dst, original, childExit *ctxEnv, owned map[types.Object]bool) {
	if dst == nil || childExit == nil {
		return
	}
	if original != nil {
		for obj := range original.vars {
			if owned[obj] {
				continue
			}
			dst.set(obj, childExit.lookup(obj))
		}
		for obj := range original.lits {
			if owned[obj] {
				continue
			}
			dst.setLit(obj, childExit.lookupLit(obj))
		}
	}
	for obj, state := range childExit.vars {
		if owned[obj] {
			continue
		}
		if original != nil {
			if _, existed := original.vars[obj]; existed {
				continue
			}
		}
		dst.set(obj, state)
	}
	for obj, lit := range childExit.lits {
		if owned[obj] {
			continue
		}
		if original != nil {
			if _, existed := original.lits[obj]; existed {
				continue
			}
		}
		dst.setLit(obj, lit)
	}
}

func (c *checker) ownedObjects(lit *ast.FuncLit) map[types.Object]bool {
	if lit == nil {
		return nil
	}
	if cached, ok := c.ownedCache[lit]; ok {
		return cached
	}
	owned := make(map[types.Object]bool)
	if c.pass != nil && c.pass.TypesInfo != nil {
		ast.Inspect(lit, func(node ast.Node) bool {
			ident, ok := node.(*ast.Ident)
			if !ok || ident == nil {
				return true
			}
			if obj := c.pass.TypesInfo.Defs[ident]; obj != nil {
				owned[obj] = true
			}
			return true
		})
	}
	c.ownedCache[lit] = owned
	return owned
}

func (w *walker) evalLHSExprList(states []*flowState, lhs []ast.Expr) []*flowState {
	current := cloneStates(states)
	for _, expr := range lhs {
		if len(current) == 0 {
			break
		}
		current = w.evalLHSExpr(current, expr)
	}
	return joinStates(current)
}

func (w *walker) evalLHSExpr(states []*flowState, expr ast.Expr) []*flowState {
	if expr == nil || len(states) == 0 {
		return states
	}
	switch typed := expr.(type) {
	case *ast.Ident:
		return states
	case *ast.ParenExpr:
		return w.evalLHSExpr(states, typed.X)
	case *ast.SelectorExpr:
		return outcomesToStates(w.evalExpr(states, typed.X))
	case *ast.IndexExpr:
		paths := w.evalExpr(states, typed.X)
		paths = w.evalExprFromPaths(paths, typed.Index)
		return outcomesToStates(paths)
	case *ast.StarExpr:
		return outcomesToStates(w.evalExpr(states, typed.X))
	default:
		return outcomesToStates(w.evalExpr(states, expr))
	}
}

func (w *walker) handleAssign(states []*flowState, stmt *ast.AssignStmt) []*flowState {
	if stmt == nil {
		return states
	}
	afterLHS := w.evalLHSExprList(states, stmt.Lhs)
	if len(afterLHS) == 0 {
		return nil
	}
	paths := w.evalExprList(afterLHS, stmt.Rhs)
	if len(paths) == 0 {
		return nil
	}
	var out []*flowState
	for _, path := range paths {
		if path.state == nil {
			continue
		}
		st := path.state
		flat := flattenValues(path.items)
		lits := flattenLits(path.items)
		for i, lhs := range stmt.Lhs {
			val := ctxUnknown
			if i < len(flat) {
				val = flat[i]
			}
			var rhsLit *ast.FuncLit
			if i < len(lits) {
				rhsLit = lits[i]
			}
			w.assignTarget(st, lhs, val, rhsLit)
		}
		out = append(out, st)
	}
	return joinStates(out)
}

func (w *walker) assignTarget(st *flowState, lhs ast.Expr, val ctxState, lit *ast.FuncLit) {
	if st == nil {
		return
	}
	lhs = unwrapParens(lhs)
	ident, ok := lhs.(*ast.Ident)
	if !ok || ident == nil {
		if lit != nil {
			st.addPending(&pendingLit{lit: lit, params: nil})
		}
		return
	}
	obj := w.objectForLHS(ident)
	if obj == nil || obj.Name() == "_" {
		if lit != nil {
			st.addPending(&pendingLit{lit: lit, params: nil})
		}
		return
	}
	if lit != nil {
		st.env.set(obj, ctxUnknown)
		st.env.setLit(obj, lit)
		return
	}
	st.env.set(obj, val)
	st.env.deleteLit(obj)
}

func (w *walker) handleDecl(states []*flowState, stmt *ast.DeclStmt) []*flowState {
	if stmt == nil {
		return states
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return states
	}
	current := cloneStates(states)
	for _, rawSpec := range gen.Specs {
		spec, ok := rawSpec.(*ast.ValueSpec)
		if !ok || spec == nil {
			continue
		}
		if len(spec.Values) == 0 {
			w.resetSpecVars(current, spec)
			continue
		}
		current = w.evalDeclSpec(current, spec)
		if len(current) == 0 {
			break
		}
	}
	return current
}

func (w *walker) resetSpecVars(states []*flowState, spec *ast.ValueSpec) {
	for _, name := range spec.Names {
		obj := w.objectForLHS(name)
		if obj == nil || obj.Name() == "_" {
			continue
		}
		for _, st := range states {
			st.env.set(obj, ctxUnknown)
			st.env.deleteLit(obj)
		}
	}
}

func (w *walker) evalDeclSpec(states []*flowState, spec *ast.ValueSpec) []*flowState {
	paths := w.evalExprList(states, spec.Values)
	var next []*flowState
	for _, path := range paths {
		if path.state == nil {
			continue
		}
		w.applyDeclPath(path.state, spec, path.items)
		next = append(next, path.state)
	}
	return joinStates(next)
}

func (w *walker) applyDeclPath(st *flowState, spec *ast.ValueSpec, items []evalPath) {
	flat := flattenValues(items)
	lits := flattenLits(items)
	for i, name := range spec.Names {
		val := ctxUnknown
		if i < len(flat) {
			val = flat[i]
		}
		var rhsLit *ast.FuncLit
		if i < len(lits) {
			rhsLit = lits[i]
		}
		obj := w.objectForLHS(name)
		if obj == nil || obj.Name() == "_" {
			if rhsLit != nil {
				st.addPending(&pendingLit{lit: rhsLit, params: nil})
			}
			continue
		}
		if rhsLit != nil {
			st.env.set(obj, ctxUnknown)
			st.env.setLit(obj, rhsLit)
		} else {
			st.env.set(obj, val)
			st.env.deleteLit(obj)
		}
	}
}

func (w *walker) handleDefer(states []*flowState, stmt *ast.DeferStmt) []*flowState {
	if stmt == nil || stmt.Call == nil || len(states) == 0 {
		return states
	}
	call := stmt.Call
	funPaths := w.evalExpr(states, call.Fun)
	var out []*flowState
	for _, funPath := range funPaths {
		if funPath.state == nil {
			continue
		}
		argLists := w.evalExprList([]*flowState{funPath.state}, call.Args)
		for _, argPath := range argLists {
			if argPath.state == nil {
				continue
			}
			st := argPath.state
			args := argStates(argPath.items)
			w.registerEscapingLits(st, argPath.items)
			lit := funPath.lit
			if lit == nil {
				if direct, ok := unwrapParens(call.Fun).(*ast.FuncLit); ok {
					lit = direct
				}
			}
			if lit != nil {
				params := w.checker.bindCallParams(lit.Type, args)
				st.addDefer(&deferredClosure{lit: lit, params: params})
			} else {
				w.checker.checkCleanupCall(call, args)
			}
			out = append(out, st)
		}
	}
	return joinStates(out)
}

func (w *walker) handleGo(states []*flowState, stmt *ast.GoStmt) []*flowState {
	if stmt == nil || stmt.Call == nil || len(states) == 0 {
		return states
	}
	call := stmt.Call
	funPaths := w.evalExpr(states, call.Fun)
	var out []*flowState
	for _, funPath := range funPaths {
		if funPath.state == nil {
			continue
		}
		argLists := w.evalExprList([]*flowState{funPath.state}, call.Args)
		for _, argPath := range argLists {
			if argPath.state == nil {
				continue
			}
			st := argPath.state
			args := argStates(argPath.items)
			w.registerEscapingLits(st, argPath.items)
			lit := funPath.lit
			if lit == nil {
				if direct, ok := unwrapParens(call.Fun).(*ast.FuncLit); ok {
					lit = direct
				}
			}
			if lit != nil {
				params := w.checker.bindCallParams(lit.Type, args)
				w.checker.analyzeNestedLiteral(lit, st.env, params, false)
			}
			out = append(out, st)
		}
	}
	return joinStates(out)
}

func findContextInterface(pass *analysis.Pass) *types.Interface {
	if pass == nil || pass.Pkg == nil {
		return nil
	}
	seen := make(map[*types.Package]bool)
	queue := append([]*types.Package(nil), pass.Pkg.Imports()...)
	for len(queue) > 0 {
		imported := queue[0]
		queue = queue[1:]
		if imported == nil || seen[imported] {
			continue
		}
		seen[imported] = true
		if imported.Path() == "context" {
			obj := imported.Scope().Lookup("Context")
			typeName, ok := obj.(*types.TypeName)
			if !ok || typeName == nil {
				return nil
			}
			named, ok := types.Unalias(typeName.Type()).(*types.Named)
			if !ok || named == nil {
				return nil
			}
			iface, ok := named.Underlying().(*types.Interface)
			if !ok {
				return nil
			}
			return iface
		}
		queue = append(queue, imported.Imports()...)
	}
	return nil
}

func (c *checker) isContextType(t types.Type) bool {
	if t == nil || c == nil || c.ctxIface == nil {
		return false
	}
	t = types.Unalias(t)
	if _, ok := t.(*types.TypeParam); ok {
		return false
	}
	if named, ok := t.(*types.Named); ok && named.Obj() != nil {
		obj := named.Obj()
		if obj.Pkg() != nil && obj.Pkg().Path() == "context" && obj.Name() == "Context" {
			return true
		}
	}
	return types.Implements(t, c.ctxIface)
}

func (c *checker) typeOf(expr ast.Expr) types.Type {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return nil
	}
	return c.pass.TypesInfo.TypeOf(expr)
}

func (c *checker) checkCleanupCall(call *ast.CallExpr, args []ctxState) {
	if c == nil || call == nil {
		return
	}
	name, pkgPath, fn, ok := c.calleeInfo(call.Fun)
	if !ok || name == "" {
		return
	}
	if pkgPath == "context" {
		return
	}
	if fn != nil && fn.Pkg() != nil {
		pkgPath = fn.Pkg().Path()
	} else {
		pkgPath = ""
	}
	if isLoggingOrMetrics(pkgPath) {
		return
	}
	if !isCleanupName(name) {
		return
	}

	contextArgs := c.contextArgMask(call, len(args))
	for i, state := range args {
		if i >= len(contextArgs) || !contextArgs[i] {
			continue
		}
		if state == ctxCancelable {
			c.reportCleanup(call, name)
			return
		}
	}
}

func (c *checker) contextArgMask(call *ast.CallExpr, argCount int) []bool {
	if c == nil || call == nil {
		return nil
	}
	mask := c.aggregateArgContextMask(call, argCount)
	if len(mask) != argCount {
		if fallback, ok := c.callParamContextMask(call, argCount); ok {
			mask = fallback
		}
	}
	return mask
}

func (c *checker) aggregateArgContextMask(call *ast.CallExpr, argCount int) []bool {
	mask := make([]bool, 0, argCount)
	for _, arg := range call.Args {
		if arg == nil {
			mask = append(mask, false)
			continue
		}
		if tuple, ok := c.typeOf(arg).(*types.Tuple); ok && tuple != nil {
			for i := 0; i < tuple.Len(); i++ {
				mask = append(mask, c.isContextType(tuple.At(i).Type()))
			}
			continue
		}
		mask = append(mask, c.isContextType(c.typeOf(arg)))
	}
	return mask
}

func (c *checker) callParamContextMask(call *ast.CallExpr, argCount int) ([]bool, bool) {
	fn := calledFunc(c.pass, call.Fun)
	if fn == nil {
		return nil, false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil {
		return nil, false
	}
	mask := make([]bool, 0, argCount)
	for i := 0; i < argCount; i++ {
		mask = append(mask, c.isContextType(callParamType(sig, i)))
	}
	return mask, true
}

func callParamType(sig *types.Signature, index int) types.Type {
	if sig == nil || index >= sig.Params().Len() {
		return nil
	}
	paramType := sig.Params().At(index).Type()
	if sig.Variadic() && index >= sig.Params().Len()-1 {
		if slice, ok := types.Unalias(paramType).(*types.Slice); ok {
			return slice.Elem()
		}
	}
	return paramType
}

func (c *checker) reportCleanup(call *ast.CallExpr, name string) {
	if c == nil || c.pass == nil || call == nil {
		return
	}
	if c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(call.Pos(), "deferred cleanup call %s reuses cancelable context; detach with context.WithoutCancel(...) (and a timeout) so cleanup runs after cancellation", name)
}

func (c *checker) calleeInfo(fun ast.Expr) (name string, pkgPath string, fn *types.Func, ok bool) {
	if c == nil || fun == nil {
		return "", "", nil, false
	}
	fun = unwrapParens(fun)
	switch typed := fun.(type) {
	case *ast.Ident:
		if typed == nil {
			return "", "", nil, false
		}
		name = typed.Name
		if c.pass != nil && c.pass.TypesInfo != nil {
			if found, ok := c.pass.TypesInfo.Uses[typed].(*types.Func); ok {
				fn = found
			}
		}
		if fn != nil && fn.Pkg() != nil {
			pkgPath = fn.Pkg().Path()
		}
		return name, pkgPath, fn, true
	case *ast.SelectorExpr:
		if typed.Sel == nil {
			return "", "", nil, false
		}
		name = typed.Sel.Name
		if c.pass != nil && c.pass.TypesInfo != nil {
			if found, ok := c.pass.TypesInfo.Uses[typed.Sel].(*types.Func); ok {
				fn = found
			}
		}
		if fn != nil && fn.Pkg() != nil {
			pkgPath = fn.Pkg().Path()
		}
		return name, pkgPath, fn, true
	case *ast.IndexExpr:
		if !c.isGenericInstantiationBase(typed.X) {
			return "", "", nil, false
		}
		return c.calleeInfo(typed.X)
	case *ast.IndexListExpr:
		if !c.isGenericInstantiationBase(typed.X) {
			return "", "", nil, false
		}
		return c.calleeInfo(typed.X)
	default:
		return "", "", nil, false
	}
}

func (c *checker) isGenericInstantiationBase(base ast.Expr) bool {
	if c == nil || base == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	base = unwrapParens(base)
	ident := expressionBaseIdent(base)
	if ident != nil && c.pass.TypesInfo.Instances != nil {
		if inst, ok := c.pass.TypesInfo.Instances[ident]; ok {
			if _, isSig := inst.Type.(*types.Signature); isSig {
				return true
			}
		}
	}
	var obj types.Object
	switch typed := base.(type) {
	case *ast.Ident:
		obj = c.pass.TypesInfo.Uses[typed]
	case *ast.SelectorExpr:
		obj = c.pass.TypesInfo.Uses[typed.Sel]
	}
	if fn, ok := obj.(*types.Func); ok {
		if sig, ok := fn.Type().(*types.Signature); ok && sig.TypeParams() != nil && sig.TypeParams().Len() > 0 {
			return true
		}
	}
	return false
}

func expressionBaseIdent(base ast.Expr) *ast.Ident {
	switch typed := unwrapParens(base).(type) {
	case *ast.Ident:
		return typed
	case *ast.SelectorExpr:
		return typed.Sel
	default:
		return nil
	}
}

func isCleanupName(name string) bool {
	words := identifierWords(name)
	if len(words) == 0 {
		return false
	}
	if isCleanupWord(words[0]) || isCleanupWord(words[len(words)-1]) {
		return true
	}
	return len(words) > 1 && isActionAuxiliary(words[0]) && isCleanupWord(words[1])
}

func isCleanupWord(word string) bool {
	switch word {
	case "abort", "cancel", "clean", "cleanup", "close", "delete", "destroy",
		"disconnect", "drain", "drop", "end", "evict", "finish", "flush",
		"kill", "release", "remove", "reset", "revert", "rollback", "shutdown",
		"stop", "teardown", "terminate", "unlock", "unregister":
		return true
	}
	return false
}

func isActionAuxiliary(word string) bool {
	switch word {
	case "do", "defer", "exec", "execute", "maybe", "perform", "run", "schedule", "try":
		return true
	}
	return false
}

func identifierWords(name string) []string {
	var words []string
	runes := []rune(name)
	var current []rune
	flush := func() {
		if len(current) > 0 {
			words = append(words, strings.ToLower(string(current)))
			current = current[:0]
		}
	}
	for i, r := range runes {
		if !isIdentifierWordRune(r) {
			flush()
			continue
		}
		if len(current) > 0 && isUpper(r) {
			prev := current[len(current)-1]
			if isLower(prev) || isDigit(prev) {
				flush()
			} else if isUpper(prev) && i+1 < len(runes) && isLower(runes[i+1]) {
				flush()
			}
		}
		current = append(current, r)
	}
	flush()
	return words
}

func isIdentifierWordRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func isUpper(r rune) bool {
	return r >= 'A' && r <= 'Z'
}

func isLower(r rune) bool {
	return r >= 'a' && r <= 'z'
}

func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

func isLoggingOrMetrics(pkgPath string) bool {
	if pkgPath == "" {
		return false
	}
	switch pkgPath {
	case "log", "log/slog", "log/syslog", "expvar", "runtime/metrics",
		"go.uber.org/zap",
		"github.com/sirupsen/logrus",
		"github.com/rs/zerolog",
		"github.com/rs/zerolog/log",
		"github.com/go-kit/log",
		"github.com/go-kit/kit/log",
		"github.com/hashicorp/go-hclog",
		"github.com/prometheus/client_golang/prometheus":
		return true
	}
	prefixes := []string{
		"go.opentelemetry.io/otel",
		"github.com/prometheus/",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(pkgPath, prefix) {
			return true
		}
	}
	return false
}
