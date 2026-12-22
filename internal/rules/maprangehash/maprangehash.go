// Package maprangehash defines a go/analysis rule that flags writes to a
// shared hash.Hash while ranging over a map.
package maprangehash

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/astutil"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports writes to a shared hash.Hash inside a range over a map.
var Analyzer = &analysis.Analyzer{
	Name:     "maprangehash",
	Doc:      "maprangehash reports writes to a shared hash.Hash inside a range over a map, which mixes map entries in nondeterministic iteration order",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

// hashHashInterface mirrors the method set of the standard library hash.Hash
// interface so detection also works when the analyzed package never imports
// "hash" directly (for example when it only imports crypto/sha256).
var hashHashInterface = newHashHashInterface()

func newHashHashInterface() *types.Interface {
	byteSlice := types.NewSlice(types.Typ[types.Byte])
	intType := types.Typ[types.Int]
	errType := types.Universe.Lookup("error").Type()

	writeSig := types.NewSignatureType(
		nil, nil, nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "p", byteSlice)),
		types.NewTuple(
			types.NewVar(token.NoPos, nil, "n", intType),
			types.NewVar(token.NoPos, nil, "err", errType),
		),
		false,
	)
	sumSig := types.NewSignatureType(
		nil, nil, nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "b", byteSlice)),
		types.NewTuple(types.NewVar(token.NoPos, nil, "", byteSlice)),
		false,
	)
	resetSig := types.NewSignatureType(nil, nil, nil, types.NewTuple(), types.NewTuple(), false)
	sizeSig := types.NewSignatureType(
		nil, nil, nil,
		types.NewTuple(),
		types.NewTuple(types.NewVar(token.NoPos, nil, "", intType)),
		false,
	)

	methods := []*types.Func{
		types.NewFunc(token.NoPos, nil, "Write", writeSig),
		types.NewFunc(token.NoPos, nil, "Sum", sumSig),
		types.NewFunc(token.NoPos, nil, "Reset", resetSig),
		types.NewFunc(token.NoPos, nil, "Size", sizeSig),
		types.NewFunc(token.NoPos, nil, "BlockSize", sizeSig),
	}
	iface := types.NewInterfaceType(methods, nil)
	iface.Complete()

	return iface
}

type checker struct {
	pass      *analysis.Pass
	reported  map[token.Pos]bool
	funcDecls map[*types.Func]*ast.FuncDecl
}

type rangeContext struct {
	stmt     *ast.RangeStmt
	body     *ast.BlockStmt
	keyObj   types.Object
	valueObj types.Object
}

type tokenID int

const noToken tokenID = 0

type tokenInfo struct {
	pos              token.Pos
	fresh            bool // explicitly fresh for the current loop iteration
	hash             bool // represents a hash.Hash-capable instance
	delegate         tokenID
	delegateEmbedded bool
	ptr              tokenID
	hasMap           bool
	mapVals          []tokenID
}

type fieldKey struct {
	base  tokenID
	field *types.Var
}

type elemKey struct {
	base tokenID
	key  string
	elem string
}

type state struct {
	env      map[types.Object]tokenID
	closures map[types.Object]*closureInfo
	fields   map[fieldKey]tokenID
	elems    map[elemKey]tokenID
	scalars  map[types.Object]string
	versions map[types.Object]int
	safe     map[tokenID]bool
}

func newState() *state {
	return &state{
		env:      make(map[types.Object]tokenID),
		closures: make(map[types.Object]*closureInfo),
		fields:   make(map[fieldKey]tokenID),
		elems:    make(map[elemKey]tokenID),
		scalars:  make(map[types.Object]string),
		versions: make(map[types.Object]int),
		safe:     make(map[tokenID]bool),
	}
}

func (s *state) clone() *state {
	if s == nil {
		return nil
	}
	out := newState()
	for k, v := range s.env {
		out.env[k] = v
	}
	for k, v := range s.closures {
		out.closures[k] = v
	}
	for k, v := range s.fields {
		out.fields[k] = v
	}
	for k, v := range s.elems {
		out.elems[k] = v
	}
	for k, v := range s.scalars {
		out.scalars[k] = v
	}
	for k, v := range s.versions {
		out.versions[k] = v
	}
	for k, v := range s.safe {
		out.safe[k] = v
	}
	return out
}

type flow struct {
	normal *state
	brk    *state
	cont   *state
	ret    *state
	fall   *state
}

type value struct {
	tok tokenID
	cl  *closureInfo
}

type closureInfo struct {
	lit *ast.FuncLit
}

type callMode int

const (
	callNormal callMode = iota
	callDeferred
)

type flowAnalysis struct {
	c               *checker
	ctx             *rangeContext
	tokens          []tokenInfo
	varDefaults     map[types.Object]tokenID
	fieldDefaults   map[fieldKey]tokenID
	elemDefaults    map[elemKey]tokenID
	mergeCache      map[[2]tokenID]tokenID
	creationFresh   bool
	suppress        bool
	callDepth       int
	activeClosures  map[*ast.FuncLit]bool
	captureReturns  bool
	capturedReturns []tokenID
}

func run(pass *analysis.Pass) (any, error) {
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}

	c := &checker{
		pass:      pass,
		reported:  make(map[token.Pos]bool),
		funcDecls: make(map[*types.Func]*ast.FuncDecl),
	}
	for _, file := range pass.Files {
		if file == nil {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			decl, ok := node.(*ast.FuncDecl)
			if !ok || decl == nil || decl.Name == nil {
				return true
			}
			if fn, ok := pass.TypesInfo.Defs[decl.Name].(*types.Func); ok && fn != nil {
				c.funcDecls[fn] = decl
			}
			return true
		})
	}

	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil || ast.IsGenerated(file) {
			return
		}
		c.checkFile(file)
	})

	return nil, nil
}

func (c *checker) checkFile(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		stmt, ok := node.(*ast.RangeStmt)
		if !ok || stmt == nil {
			return true
		}
		if c.isMapRange(stmt) {
			c.checkRange(file, stmt)
		}
		return true
	})
}

func (c *checker) isMapRange(stmt *ast.RangeStmt) bool {
	if stmt == nil || stmt.X == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	typ := types.Unalias(c.pass.TypesInfo.TypeOf(stmt.X))
	_, ok := typeMapCore(typ)
	return ok
}

func typeMapCore(typ types.Type) (*types.Map, bool) {
	if typ == nil {
		return nil, false
	}
	typ = types.Unalias(typ)
	if typ == nil {
		return nil, false
	}
	if m, ok := typ.Underlying().(*types.Map); ok {
		return m, true
	}
	if tp, ok := typ.(*types.TypeParam); ok {
		return typeParamMap(tp)
	}
	return nil, false
}

func typeParamMap(tp *types.TypeParam) (*types.Map, bool) {
	if tp == nil {
		return nil, false
	}
	constraint := tp.Constraint()
	if constraint == nil {
		return nil, false
	}
	iface, ok := constraint.Underlying().(*types.Interface)
	if !ok || iface == nil {
		return nil, false
	}
	iface.Complete()
	terms := collectInterfaceTerms(iface, make(map[*types.Interface]bool))
	if len(terms) == 0 {
		return nil, false
	}
	var result *types.Map
	for _, term := range terms {
		if term == nil {
			return nil, false
		}
		tt := types.Unalias(term)
		if tt == nil {
			return nil, false
		}
		m, ok := tt.Underlying().(*types.Map)
		if !ok {
			return nil, false
		}
		if result == nil {
			result = m
		}
	}
	return result, result != nil
}

func collectInterfaceTerms(iface *types.Interface, seen map[*types.Interface]bool) []types.Type {
	if iface == nil || seen[iface] {
		return nil
	}
	seen[iface] = true
	var out []types.Type
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		et := types.Unalias(iface.EmbeddedType(i))
		if et == nil {
			continue
		}
		switch u := et.(type) {
		case *types.Union:
			for j := 0; j < u.Len(); j++ {
				term := u.Term(j)
				if term == nil || term.Type() == nil {
					out = append(out, nil)
					continue
				}
				out = append(out, term.Type())
			}
		case *types.Interface:
			out = append(out, collectInterfaceTerms(u, seen)...)
		default:
			under := et.Underlying()
			if subIface, ok := under.(*types.Interface); ok {
				out = append(out, collectInterfaceTerms(subIface, seen)...)
			} else {
				out = append(out, et)
			}
		}
	}
	return out
}

func (c *checker) checkRange(file *ast.File, stmt *ast.RangeStmt) {
	if stmt == nil || stmt.Body == nil {
		return
	}
	a := &flowAnalysis{
		c:             c,
		ctx:           &rangeContext{stmt: stmt, body: stmt.Body, keyObj: c.rangeVarObject(stmt.Key), valueObj: c.rangeVarObject(stmt.Value)},
		tokens:        make([]tokenInfo, 1),
		varDefaults:   make(map[types.Object]tokenID),
		fieldDefaults: make(map[fieldKey]tokenID),
		elemDefaults:  make(map[elemKey]tokenID),
		mergeCache:    make(map[[2]tokenID]tokenID),
	}
	st := a.buildInitialState(file, stmt)
	a.creationFresh = true
	a.suppress = false
	defer func() { a.creationFresh = false }()
	a.execRange(stmt, st)
}

func (c *checker) rangeVarObject(expr ast.Expr) types.Object {
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Defs[ident]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Uses[ident]
}

func (a *flowAnalysis) buildInitialState(file *ast.File, target *ast.RangeStmt) *state {
	st := newState()
	if file == nil || target == nil || a.c == nil || a.c.pass == nil || a.c.pass.Fset == nil {
		return st
	}
	path, _ := astutil.PathEnclosingInterval(file, target.Pos(), target.End())
	var fnBody *ast.BlockStmt
	for _, node := range path {
		switch fn := node.(type) {
		case *ast.FuncDecl:
			if fn != nil && fn.Body != nil {
				fnBody = fn.Body
			}
		case *ast.FuncLit:
			if fn != nil && fn.Body != nil {
				fnBody = fn.Body
			}
		}
		if fnBody != nil {
			break
		}
	}
	if fnBody == nil {
		return st
	}
	a.creationFresh = false
	a.suppress = true
	st = a.prefixStatements(fnBody.List, target, st)
	a.suppress = false
	// Resets before the loop do not carry into each iteration.
	st.safe = make(map[tokenID]bool)
	return st
}

func (a *flowAnalysis) prefixStatements(list []ast.Stmt, target ast.Node, st *state) *state {
	for _, stmt := range list {
		if stmt == nil {
			continue
		}
		if stmt == target {
			return st
		}
		if containsNode(stmt, target) {
			return a.prefixInto(stmt, target, st)
		}
		f := a.execStmt(stmt, st)
		if f.normal == nil {
			return st
		}
		st = f.normal
	}
	return st
}

func containsNode(parent, child ast.Node) bool {
	if parent == nil || child == nil {
		return false
	}
	return child.Pos() >= parent.Pos() && child.End() <= parent.End()
}

func (a *flowAnalysis) prefixInto(stmt ast.Stmt, target ast.Node, st *state) *state {
	switch typed := stmt.(type) {
	case *ast.BlockStmt:
		return a.prefixStatements(typed.List, target, st)
	case *ast.IfStmt:
		if typed.Init != nil {
			if f := a.execStmt(typed.Init, st); f.normal != nil {
				st = f.normal
			}
		}
		if typed.Cond != nil {
			_, st = a.evalExpr(typed.Cond, st)
		}
		if typed.Body != nil && containsNode(typed.Body, target) {
			return a.prefixStatements(typed.Body.List, target, st.clone())
		}
		if typed.Else != nil && containsNode(typed.Else, target) {
			return a.prefixInto(typed.Else, target, st.clone())
		}
		return st
	case *ast.ForStmt:
		if typed.Init != nil {
			if f := a.execStmt(typed.Init, st); f.normal != nil {
				st = f.normal
			}
		}
		if typed.Cond != nil {
			_, st = a.evalExpr(typed.Cond, st)
		}
		if typed.Body != nil && containsNode(typed.Body, target) {
			return a.prefixStatements(typed.Body.List, target, st.clone())
		}
		return st
	case *ast.RangeStmt:
		val, st2 := a.evalExpr(typed.X, st)
		st = st2
		// Enclosing loop variables are shared across the target loop's iterations.
		_ = val
		if obj := a.c.rangeVarObject(typed.Value); obj != nil {
			tok := a.defaultVarToken(obj)
			st.env[obj] = tok
		}
		if obj := a.c.rangeVarObject(typed.Key); obj != nil {
			tok := a.defaultVarToken(obj)
			st.env[obj] = tok
		}
		if typed.Body != nil && containsNode(typed.Body, target) {
			return a.prefixStatements(typed.Body.List, target, st.clone())
		}
		return st
	case *ast.SwitchStmt:
		if typed.Init != nil {
			if f := a.execStmt(typed.Init, st); f.normal != nil {
				st = f.normal
			}
		}
		if typed.Tag != nil {
			_, st = a.evalExpr(typed.Tag, st)
		}
		if typed.Body != nil {
			for _, item := range typed.Body.List {
				clause, ok := item.(*ast.CaseClause)
				if !ok || clause == nil {
					continue
				}
				if containsNode(clause, target) {
					return a.prefixStatements(clause.Body, target, st.clone())
				}
			}
		}
		return st
	case *ast.TypeSwitchStmt:
		if typed.Init != nil {
			if f := a.execStmt(typed.Init, st); f.normal != nil {
				st = f.normal
			}
		}
		if typed.Assign != nil {
			if f := a.execStmt(typed.Assign, st); f.normal != nil {
				st = f.normal
			}
		}
		if typed.Body != nil {
			for _, item := range typed.Body.List {
				clause, ok := item.(*ast.CaseClause)
				if !ok || clause == nil {
					continue
				}
				if containsNode(clause, target) {
					return a.prefixStatements(clause.Body, target, st.clone())
				}
			}
		}
		return st
	case *ast.SelectStmt:
		if typed.Body != nil {
			for _, item := range typed.Body.List {
				clause, ok := item.(*ast.CommClause)
				if !ok || clause == nil {
					continue
				}
				if containsNode(clause, target) {
					if clause.Comm != nil {
						if f := a.execStmt(clause.Comm, st); f.normal != nil {
							st = f.normal
						}
					}
					return a.prefixStatements(clause.Body, target, st.clone())
				}
			}
		}
		return st
	case *ast.LabeledStmt:
		return a.prefixInto(typed.Stmt, target, st)
	}
	return st
}

// ---------------------------------------------------------------------------
// Token management
// ---------------------------------------------------------------------------

func (a *flowAnalysis) addToken(info tokenInfo) tokenID {
	a.tokens = append(a.tokens, info)
	return tokenID(len(a.tokens) - 1)
}

func (a *flowAnalysis) newToken(pos token.Pos, fresh, hash bool) tokenID {
	return a.addToken(tokenInfo{pos: pos, fresh: fresh, hash: hash})
}

func (a *flowAnalysis) tokHash(t tokenID) bool {
	return t != noToken && a.tokens[t].hash
}

func (a *flowAnalysis) isFreshToken(t tokenID) bool {
	if t == noToken {
		return false
	}
	info := &a.tokens[t]
	if info.fresh {
		return true
	}
	if info.pos.IsValid() && a.ctx != nil && a.ctx.body != nil {
		return info.pos >= a.ctx.body.Pos() && info.pos <= a.ctx.body.End()
	}
	return false
}

func (a *flowAnalysis) effectiveToken(t tokenID) tokenID {
	for i := 0; i < 32; i++ {
		if t == noToken {
			return noToken
		}
		next := a.tokens[t].delegate
		if next == noToken || next == t {
			return t
		}
		t = next
	}
	return t
}

func (a *flowAnalysis) ptrToken(t tokenID) tokenID {
	if t == noToken {
		return noToken
	}
	if a.tokens[t].hash {
		return t
	}
	if existing := a.tokens[t].ptr; existing != noToken {
		return existing
	}
	fresh := a.isFreshToken(t)
	info := tokenInfo{pos: a.tokens[t].pos, fresh: fresh, hash: true}
	id := a.addToken(info)
	a.tokens[t].ptr = id
	return id
}

func (a *flowAnalysis) defaultVarToken(obj types.Object) tokenID {
	if obj == nil {
		return noToken
	}
	if tok, ok := a.varDefaults[obj]; ok {
		return tok
	}
	hash := typeImplementsHash(obj.Type())
	tok := a.addToken(tokenInfo{pos: obj.Pos(), hash: hash})
	a.varDefaults[obj] = tok
	return tok
}

func (a *flowAnalysis) defaultFieldToken(base tokenID, field *types.Var) tokenID {
	if base == noToken || field == nil {
		return noToken
	}
	key := fieldKey{base: base, field: field}
	if tok, ok := a.fieldDefaults[key]; ok {
		return tok
	}
	fresh := a.isFreshToken(base)
	pos := token.NoPos
	if !fresh && base != noToken {
		pos = a.tokens[base].pos
	}
	hash := typeImplementsHash(field.Type())
	tok := a.addToken(tokenInfo{pos: pos, fresh: fresh, hash: hash})
	a.fieldDefaults[key] = tok
	return tok
}

func (a *flowAnalysis) defaultElemToken(base tokenID, ek elemKey, elemType types.Type) tokenID {
	if base == noToken {
		return noToken
	}
	if tok, ok := a.elemDefaults[ek]; ok {
		return tok
	}
	fresh := a.isFreshToken(base)
	pos := token.NoPos
	if !fresh && base != noToken {
		pos = a.tokens[base].pos
	}
	hash := typeImplementsHash(elemType)
	tok := a.addToken(tokenInfo{pos: pos, fresh: fresh, hash: hash})
	a.elemDefaults[ek] = tok
	return tok
}

func (a *flowAnalysis) mergeTokens(t1, t2 tokenID) tokenID {
	if t1 == noToken {
		return t2
	}
	if t2 == noToken {
		return t1
	}
	if t1 == t2 {
		return t1
	}
	lo, hi := t1, t2
	if lo > hi {
		lo, hi = hi, lo
	}
	key := [2]tokenID{lo, hi}
	if tok, ok := a.mergeCache[key]; ok {
		return tok
	}
	i1 := &a.tokens[t1]
	i2 := &a.tokens[t2]
	fresh := a.isFreshToken(t1) && a.isFreshToken(t2)
	hash := i1.hash || i2.hash
	e1 := a.effectiveToken(t1)
	e2 := a.effectiveToken(t2)
	var delegate tokenID
	if e1 != t1 || e2 != t2 {
		if e1 == e2 {
			delegate = e1
		} else {
			delegate = a.mergeTokens(e1, e2)
		}
	}
	var mapVals []tokenID
	hasMap := i1.hasMap && i2.hasMap && len(i1.mapVals) == len(i2.mapVals)
	if hasMap {
		mapVals = make([]tokenID, len(i1.mapVals))
		for i := range mapVals {
			mapVals[i] = a.mergeTokens(i1.mapVals[i], i2.mapVals[i])
		}
	}
	embedded := delegate != noToken && i1.delegateEmbedded && i2.delegateEmbedded
	id := a.addToken(tokenInfo{fresh: fresh, hash: hash, delegate: delegate, delegateEmbedded: embedded, hasMap: hasMap, mapVals: mapVals})
	a.mergeCache[key] = id
	return id
}

// ---------------------------------------------------------------------------
// State joining and helpers
// ---------------------------------------------------------------------------

func (a *flowAnalysis) joinOptional(x, y *state) *state {
	if x == nil {
		return y.clone()
	}
	if y == nil {
		return x.clone()
	}
	return a.joinStates(x, y)
}

func (a *flowAnalysis) joinStates(x, y *state) *state {
	if x == nil {
		return y.clone()
	}
	if y == nil {
		return x.clone()
	}
	out := newState()

	// Safe targets survive only if safe on every path.
	for tok := range x.safe {
		if y.safe[tok] {
			out.safe[tok] = true
		}
	}

	// Environment.
	seenVars := make(map[types.Object]bool, len(x.env)+len(y.env))
	for k := range x.env {
		seenVars[k] = true
	}
	for k := range y.env {
		seenVars[k] = true
	}
	for obj := range seenVars {
		tx, okx := x.env[obj]
		if !okx {
			tx = a.defaultVarToken(obj)
		}
		ty, oky := y.env[obj]
		if !oky {
			ty = a.defaultVarToken(obj)
		}
		if tx == ty {
			out.env[obj] = tx
		} else {
			out.env[obj] = a.mergeTokens(tx, ty)
		}
	}

	// Closures remain only when identical on both paths.
	for obj, cx := range x.closures {
		if cy, ok := y.closures[obj]; ok && cx == cy {
			out.closures[obj] = cx
		}
	}

	// Scalars remain only when identical; versions take the maximum.
	for obj, vx := range x.scalars {
		if vy, ok := y.scalars[obj]; ok && vx == vy {
			out.scalars[obj] = vx
		}
	}
	for obj, vx := range x.versions {
		out.versions[obj] = vx
	}
	for obj, vy := range y.versions {
		if vy > out.versions[obj] {
			out.versions[obj] = vy
		}
	}

	// Fields.
	seenFields := make(map[fieldKey]bool, len(x.fields)+len(y.fields))
	for k := range x.fields {
		seenFields[k] = true
	}
	for k := range y.fields {
		seenFields[k] = true
	}
	for k := range seenFields {
		tx, okx := x.fields[k]
		if !okx {
			tx = a.defaultFieldToken(k.base, k.field)
		}
		ty, oky := y.fields[k]
		if !oky {
			ty = a.defaultFieldToken(k.base, k.field)
		}
		if tx == ty {
			out.fields[k] = tx
		} else {
			out.fields[k] = a.mergeTokens(tx, ty)
		}
	}

	// Indexed elements.
	seenElems := make(map[elemKey]bool, len(x.elems)+len(y.elems))
	for k := range x.elems {
		seenElems[k] = true
	}
	for k := range y.elems {
		seenElems[k] = true
	}
	for k := range seenElems {
		tx, okx := x.elems[k]
		if !okx {
			tx = a.defaultElemToken(k.base, k, nil)
		}
		ty, oky := y.elems[k]
		if !oky {
			ty = a.defaultElemToken(k.base, k, nil)
		}
		if tx == ty {
			out.elems[k] = tx
		} else {
			out.elems[k] = a.mergeTokens(tx, ty)
		}
	}

	return out
}

func statesEqual(x, y *state) bool {
	if x == nil || y == nil {
		return x == y
	}
	if len(x.env) != len(y.env) || len(x.closures) != len(y.closures) ||
		len(x.fields) != len(y.fields) || len(x.elems) != len(y.elems) ||
		len(x.scalars) != len(y.scalars) || len(x.versions) != len(y.versions) ||
		len(x.safe) != len(y.safe) {
		return false
	}
	for k, v := range x.env {
		if yv, ok := y.env[k]; !ok || yv != v {
			return false
		}
	}
	for k, v := range x.closures {
		if yv, ok := y.closures[k]; !ok || yv != v {
			return false
		}
	}
	for k, v := range x.fields {
		if yv, ok := y.fields[k]; !ok || yv != v {
			return false
		}
	}
	for k, v := range x.elems {
		if yv, ok := y.elems[k]; !ok || yv != v {
			return false
		}
	}
	for k, v := range x.scalars {
		if yv, ok := y.scalars[k]; !ok || yv != v {
			return false
		}
	}
	for k, v := range x.versions {
		if yv, ok := y.versions[k]; !ok || yv != v {
			return false
		}
	}
	for k, v := range x.safe {
		if yv, ok := y.safe[k]; !ok || yv != v || !v {
			return false
		}
	}
	return true
}

func mergeFlow(acc, f flow) flow {
	out := flow{
		normal: f.normal,
		brk:    acc.brk,
		cont:   acc.cont,
		ret:    acc.ret,
		fall:   acc.fall,
	}
	if f.brk != nil {
		if out.brk == nil {
			out.brk = f.brk.clone()
		} else {
			out.brk = mergeTwoStates(out.brk, f.brk)
		}
	}
	if f.cont != nil {
		if out.cont == nil {
			out.cont = f.cont.clone()
		} else {
			out.cont = mergeTwoStates(out.cont, f.cont)
		}
	}
	if f.ret != nil {
		if out.ret == nil {
			out.ret = f.ret.clone()
		} else {
			out.ret = mergeTwoStates(out.ret, f.ret)
		}
	}
	if f.fall != nil {
		if out.fall == nil {
			out.fall = f.fall.clone()
		} else {
			out.fall = mergeTwoStates(out.fall, f.fall)
		}
	}
	return out
}

// mergeTwoStates merges states without a token context; the caller's analysis
// performs the actual merge via joinStates in exec methods.
func mergeTwoStates(x, y *state) *state {
	if x == nil {
		return y.clone()
	}
	if y == nil {
		return x.clone()
	}
	// Conservative merge: keep common safe facts and common env entries.
	out := newState()
	for k, v := range x.env {
		if yv, ok := y.env[k]; ok && yv == v {
			out.env[k] = v
		} else if ok {
			out.env[k] = 0
		}
	}
	for k, v := range x.closures {
		if yv, ok := y.closures[k]; ok && yv == v {
			out.closures[k] = v
		}
	}
	for k, v := range x.fields {
		if yv, ok := y.fields[k]; ok && yv == v {
			out.fields[k] = v
		}
	}
	for k, v := range x.elems {
		if yv, ok := y.elems[k]; ok && yv == v {
			out.elems[k] = v
		}
	}
	for k, v := range x.scalars {
		if yv, ok := y.scalars[k]; ok && yv == v {
			out.scalars[k] = v
		}
	}
	for k, v := range x.versions {
		if yv, ok := y.versions[k]; ok {
			if yv > v {
				out.versions[k] = yv
			} else {
				out.versions[k] = v
			}
		}
	}
	for k := range x.safe {
		if y.safe[k] {
			out.safe[k] = true
		}
	}
	return out
}

func (a *flowAnalysis) joinStatesChecked(x, y *state) *state {
	return a.joinStates(x, y)
}

func (a *flowAnalysis) mergeFlowStates(acc, f flow) flow {
	out := flow{
		normal: f.normal,
		brk:    a.joinOptional(acc.brk, f.brk),
		cont:   a.joinOptional(acc.cont, f.cont),
		ret:    a.joinOptional(acc.ret, f.ret),
		fall:   a.joinOptional(acc.fall, f.fall),
	}
	return out
}

// ---------------------------------------------------------------------------
// Statement execution
// ---------------------------------------------------------------------------

func (a *flowAnalysis) execBlock(list []ast.Stmt, st *state) flow {
	res := flow{normal: st}
	for _, stmt := range list {
		if res.normal == nil {
			break
		}
		f := a.execStmt(stmt, res.normal)
		res = a.mergeFlowStates(res, f)
	}
	return res
}

func (a *flowAnalysis) execStmt(stmt ast.Stmt, st *state) flow {
	if stmt == nil {
		return flow{normal: st}
	}
	switch typed := stmt.(type) {
	case *ast.AssignStmt:
		return flow{normal: a.execAssign(typed, st)}
	case *ast.DeclStmt:
		return flow{normal: a.execDecl(typed, st)}
	case *ast.ExprStmt:
		_, st2 := a.evalExpr(typed.X, st)
		return flow{normal: st2}
	case *ast.BlockStmt:
		return a.execBlock(typed.List, st)
	case *ast.IfStmt:
		return a.execIf(typed, st)
	case *ast.ForStmt:
		return a.execFor(typed, st)
	case *ast.RangeStmt:
		return a.execRange(typed, st)
	case *ast.SwitchStmt:
		return a.execSwitch(typed, st)
	case *ast.TypeSwitchStmt:
		return a.execTypeSwitch(typed, st)
	case *ast.SelectStmt:
		return a.execSelect(typed, st)
	case *ast.DeferStmt:
		if typed.Call != nil {
			_, st = a.evalCall(typed.Call, st, callDeferred)
		}
		return flow{normal: st}
	case *ast.GoStmt:
		if typed.Call != nil {
			_, st = a.evalCall(typed.Call, st, callDeferred)
		}
		return flow{normal: st}
	case *ast.ReturnStmt:
		var firstTok tokenID
		for i, result := range typed.Results {
			v, st2 := a.evalExpr(result, st)
			st = st2
			if i == 0 {
				firstTok = v.tok
			}
			if v.cl != nil {
				a.analyzeEscapedClosure(v.cl, st)
			}
		}
		if a.captureReturns && len(typed.Results) > 0 && firstTok != noToken {
			a.capturedReturns = append(a.capturedReturns, firstTok)
		}
		return flow{ret: st}
	case *ast.BranchStmt:
		switch typed.Tok {
		case token.BREAK:
			return flow{brk: st}
		case token.CONTINUE:
			return flow{cont: st}
		case token.FALLTHROUGH:
			return flow{fall: st}
		default:
			return flow{normal: st}
		}
	case *ast.SendStmt:
		_, st = a.evalExpr(typed.Chan, st)
		_, st = a.evalExpr(typed.Value, st)
		return flow{normal: st}
	case *ast.IncDecStmt:
		_, st = a.evalExpr(typed.X, st)
		a.bumpExprVersions(typed.X, st)
		return flow{normal: st}
	case *ast.LabeledStmt:
		return a.execStmt(typed.Stmt, st)
	default:
		return flow{normal: st}
	}
}

func (a *flowAnalysis) bumpExprVersions(expr ast.Expr, st *state) {
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if obj := a.c.objectForIdent(typed); obj != nil {
			a.bumpVersion(st, obj)
		}
	case *ast.IndexExpr:
		a.bumpExprVersions(typed.X, st)
		a.bumpExprVersions(typed.Index, st)
	case *ast.SelectorExpr:
		a.bumpExprVersions(typed.X, st)
	}
}

func (a *flowAnalysis) bumpVersion(st *state, obj types.Object) {
	if obj == nil || st == nil {
		return
	}
	st.versions[obj] = st.versions[obj] + 1
	delete(st.scalars, obj)
}

func (a *flowAnalysis) execAssign(stmt *ast.AssignStmt, st *state) *state {
	if stmt == nil {
		return st
	}
	if stmt.Tok != token.ASSIGN && stmt.Tok != token.DEFINE {
		for _, rhs := range stmt.Rhs {
			_, st = a.evalExpr(rhs, st)
		}
		return st
	}
	if len(stmt.Lhs) != len(stmt.Rhs) {
		// Multi-result assignment (tuple-returning call, comma-ok, etc.).
		if len(stmt.Lhs) == 2 && len(stmt.Rhs) == 1 {
			if ta, ok := unwrapParens(stmt.Rhs[0]).(*ast.TypeAssertExpr); ok && ta != nil {
				if typeImplementsHash(a.typeAssertType(ta)) {
					v, st2 := a.evalExpr(stmt.Rhs[0], st)
					st = st2
					st = a.assignTargetWithValue(stmt.Lhs[0], v, st)
					if !isBlankIdent(stmt.Lhs[1]) {
						st = a.invalidateTarget(stmt.Lhs[1], st)
					}
					return st
				}
			}
		}
		for _, rhs := range stmt.Rhs {
			_, st = a.evalExpr(rhs, st)
		}
		for _, lhs := range stmt.Lhs {
			st = a.invalidateTarget(lhs, st)
		}
		return st
	}
	vals := make([]value, len(stmt.Rhs))
	for i, rhs := range stmt.Rhs {
		vals[i], st = a.evalExpr(rhs, st)
	}
	// Capture scalar values before applying assignments.
	type scalarVal struct {
		val string
		ok  bool
	}
	scalars := make([]scalarVal, len(stmt.Rhs))
	for i, rhs := range stmt.Rhs {
		v, ok := a.constString(rhs, st)
		scalars[i] = scalarVal{val: v, ok: ok}
	}
	for i, lhs := range stmt.Lhs {
		if isBlankIdent(lhs) {
			if vals[i].cl != nil {
				a.analyzeEscapedClosure(vals[i].cl, st)
			}
			continue
		}
		st = a.assignTargetWithValue(lhs, vals[i], st)
		if id, ok := unwrapParens(lhs).(*ast.Ident); ok {
			if obj := a.c.objectForIdent(id); obj != nil {
				if scalars[i].ok {
					st.scalars[obj] = scalars[i].val
				} else {
					delete(st.scalars, obj)
				}
			}
		}
	}
	return st
}

func isBlankIdent(expr ast.Expr) bool {
	id, ok := unwrapParens(expr).(*ast.Ident)
	return ok && id != nil && id.Name == "_"
}

func (a *flowAnalysis) assignTargetWithValue(lhs ast.Expr, v value, st *state) *state {
	st = a.assignTarget(lhs, v.tok, st)
	if id, ok := unwrapParens(lhs).(*ast.Ident); ok {
		if obj := a.c.objectForIdent(id); obj != nil {
			if v.cl != nil {
				st.closures[obj] = v.cl
			} else {
				delete(st.closures, obj)
			}
		}
	}
	return st
}

func (a *flowAnalysis) invalidateTarget(lhs ast.Expr, st *state) *state {
	if isBlankIdent(lhs) {
		return st
	}
	typ := a.c.pass.TypesInfo.TypeOf(lhs)
	hash := typeImplementsHash(typ)
	tok := a.addToken(tokenInfo{hash: hash})
	st = a.assignTarget(lhs, tok, st)
	if id, ok := unwrapParens(lhs).(*ast.Ident); ok {
		if obj := a.c.objectForIdent(id); obj != nil {
			delete(st.scalars, obj)
			delete(st.closures, obj)
		}
	}
	return st
}

func (a *flowAnalysis) assignTarget(lhs ast.Expr, tok tokenID, st *state) *state {
	if st == nil || lhs == nil {
		return st
	}
	lhs = unwrapParens(lhs)
	switch typed := lhs.(type) {
	case *ast.Ident:
		if typed == nil || typed.Name == "_" {
			return st
		}
		obj := a.c.objectForIdent(typed)
		if obj == nil {
			return st
		}
		if _, ok := obj.(*types.Var); !ok {
			return st
		}
		a.bumpVersion(st, obj)
		st.env[obj] = tok
		return st
	case *ast.SelectorExpr:
		if typed == nil || typed.X == nil || typed.Sel == nil {
			return st
		}
		if a.c.isPkgName(typed.X) {
			if obj, ok := a.c.pass.TypesInfo.Uses[typed.Sel].(*types.Var); ok {
				a.bumpVersion(st, obj)
				st.env[obj] = tok
			}
			return st
		}
		selection := a.c.pass.TypesInfo.Selections[typed]
		var fields []*types.Var
		if selection != nil && selection.Kind() == types.FieldVal {
			fields = a.fieldPathForSelection(selection, false)
		}
		if len(fields) == 0 {
			if fv, ok := a.c.pass.TypesInfo.Uses[typed.Sel].(*types.Var); ok {
				fields = []*types.Var{fv}
			}
		}
		base, st2 := a.evalExpr(typed.X, st)
		st = st2
		if len(fields) == 0 || base.tok == noToken {
			return st
		}
		parent := base.tok
		for i, field := range fields {
			if i == len(fields)-1 {
				key := fieldKey{base: parent, field: field}
				if tok == noToken {
					delete(st.fields, key)
				} else {
					st.fields[key] = tok
				}
			} else {
				parent = a.fieldToken(st, parent, field)
			}
		}
		return st
	case *ast.IndexExpr:
		base, st2 := a.evalExpr(typed.X, st)
		st = st2
		_, st = a.evalExpr(typed.Index, st)
		if base.tok == noToken {
			return st
		}
		key := a.indexKey(typed.Index, st)
		elemType := a.c.pass.TypesInfo.TypeOf(typed)
		ek := elemKey{base: base.tok, key: key, elem: typeKeyString(elemType)}
		if tok == noToken {
			delete(st.elems, ek)
		} else {
			st.elems[ek] = tok
		}
		return st
	case *ast.StarExpr:
		base, st2 := a.evalExpr(typed.X, st)
		st = st2
		if base.tok != noToken {
			a.bumpVersion(st, nil)
		}
		return st
	}
	return st
}

func (a *flowAnalysis) execDecl(stmt *ast.DeclStmt, st *state) *state {
	if stmt == nil {
		return st
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return st
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		if len(valueSpec.Values) == 0 {
			for _, name := range valueSpec.Names {
				obj := a.c.objectForIdent(name)
				if obj == nil {
					continue
				}
				a.bumpVersion(st, obj)
				st.env[obj] = a.defaultVarToken(obj)
				delete(st.closures, obj)
				delete(st.scalars, obj)
			}
			continue
		}
		if len(valueSpec.Names) != len(valueSpec.Values) {
			for _, val := range valueSpec.Values {
				_, st = a.evalExpr(val, st)
			}
			for _, name := range valueSpec.Names {
				obj := a.c.objectForIdent(name)
				if obj == nil {
					continue
				}
				a.bumpVersion(st, obj)
				hash := typeImplementsHash(obj.Type())
				st.env[obj] = a.addToken(tokenInfo{hash: hash})
				delete(st.closures, obj)
				delete(st.scalars, obj)
			}
			continue
		}
		vals := make([]value, len(valueSpec.Values))
		for i, expr := range valueSpec.Values {
			vals[i], st = a.evalExpr(expr, st)
		}
		for i, name := range valueSpec.Names {
			obj := a.c.objectForIdent(name)
			if obj == nil {
				continue
			}
			a.bumpVersion(st, obj)
			st.env[obj] = vals[i].tok
			if vals[i].cl != nil {
				st.closures[obj] = vals[i].cl
			} else {
				delete(st.closures, obj)
			}
			if s, ok := a.constString(valueSpec.Values[i], st); ok {
				st.scalars[obj] = s
			} else {
				delete(st.scalars, obj)
			}
		}
	}
	return st
}

func (a *flowAnalysis) evalCond(expr ast.Expr, st *state) (*state, *state) {
	if expr == nil || st == nil {
		return st, st
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.UnaryExpr:
		if typed.Op == token.NOT {
			tr, fa := a.evalCond(typed.X, st)
			return fa, tr
		}
	case *ast.BinaryExpr:
		switch typed.Op {
		case token.LAND:
			tx, fx := a.evalCond(typed.X, st)
			ty, fy := a.evalCond(typed.Y, tx)
			return ty, a.joinOptional(fx, fy)
		case token.LOR:
			tx, fx := a.evalCond(typed.X, st)
			ty, fy := a.evalCond(typed.Y, fx)
			return a.joinOptional(tx, ty), fy
		}
	}
	_, out := a.evalExpr(expr, st)
	if out == nil {
		out = st
	}
	return out, out.clone()
}

func (a *flowAnalysis) execIf(stmt *ast.IfStmt, st *state) flow {
	if stmt == nil {
		return flow{normal: st}
	}
	if stmt.Init != nil {
		f := a.execStmt(stmt.Init, st)
		if f.normal == nil {
			return f
		}
		st = f.normal
	}
	trueState, falseState := st.clone(), st.clone()
	if stmt.Cond != nil {
		trueState, falseState = a.evalCond(stmt.Cond, st)
		if trueState == nil {
			trueState = st.clone()
		}
		if falseState == nil {
			falseState = st.clone()
		}
	}
	thenFlow := flow{}
	if stmt.Body != nil {
		thenFlow = a.execBlock(stmt.Body.List, trueState.clone())
	} else {
		thenFlow = flow{normal: trueState.clone()}
	}
	elseFlow := flow{normal: falseState.clone()}
	if stmt.Else != nil {
		elseFlow = a.execStmt(stmt.Else, falseState.clone())
	}
	out := flow{
		normal: a.joinOptional(thenFlow.normal, elseFlow.normal),
		brk:    a.joinOptional(thenFlow.brk, elseFlow.brk),
		cont:   a.joinOptional(thenFlow.cont, elseFlow.cont),
		ret:    a.joinOptional(thenFlow.ret, elseFlow.ret),
		fall:   a.joinOptional(thenFlow.fall, elseFlow.fall),
	}
	return out
}

func (a *flowAnalysis) execFor(stmt *ast.ForStmt, st *state) flow {
	if stmt == nil {
		return flow{normal: st}
	}
	if stmt.Init != nil {
		f := a.execStmt(stmt.Init, st)
		if f.normal == nil {
			return f
		}
		st = f.normal
	}
	condTrue, condFalse := st.clone(), (*state)(nil)
	if stmt.Cond != nil {
		condTrue, condFalse = a.evalCond(stmt.Cond, st)
		if condTrue == nil {
			condTrue = st.clone()
		}
		if condFalse == nil {
			condFalse = st.clone()
		}
	}
	entry := condTrue.clone()
	exitCond := condFalse
	bodyIn := entry.clone()
	var finalRet, finalBrk *state
	for iter := 0; iter < 8; iter++ {
		bf := flow{}
		if stmt.Body != nil {
			bf = a.execBlock(stmt.Body.List, bodyIn.clone())
		} else {
			bf = flow{normal: bodyIn.clone()}
		}
		finalRet = a.joinOptional(finalRet, bf.ret)
		finalBrk = a.joinOptional(finalBrk, bf.brk)
		back := a.joinOptional(bf.normal, bf.cont)
		if back != nil && stmt.Post != nil {
			pf := a.execStmt(stmt.Post, back)
			back = a.joinOptional(pf.normal, pf.cont)
		}
		if back != nil && stmt.Cond != nil {
			ct, cf := a.evalCond(stmt.Cond, back)
			exitCond = a.joinOptional(exitCond, cf)
			back = ct
		}
		if back == nil {
			exit := a.joinOptional(exitCond, finalBrk)
			return flow{normal: exit, ret: finalRet}
		}
		nextIn := a.joinOptional(entry.clone(), back)
		if nextIn == nil {
			nextIn = entry.clone()
		}
		if statesEqual(bodyIn, nextIn) {
			exit := a.joinOptional(exitCond, nextIn)
			exit = a.joinOptional(exit, bf.brk)
			exit = a.joinOptional(exit, finalBrk)
			return flow{normal: exit, ret: finalRet}
		}
		bodyIn = nextIn
	}
	exit := a.joinOptional(exitCond, bodyIn)
	exit = a.joinOptional(exit, finalBrk)
	return flow{normal: exit, ret: finalRet}
}

func (a *flowAnalysis) execRange(stmt *ast.RangeStmt, st *state) flow {
	if stmt == nil {
		return flow{normal: st}
	}
	val, st := a.evalExpr(stmt.X, st)
	valTok := a.rangeValueToken(stmt, val)
	keyType := types.Type(nil)
	if keyObj := a.c.rangeVarObject(stmt.Key); keyObj != nil {
		keyType = keyObj.Type()
	}
	keyHash := typeImplementsHash(keyType)
	keyTok := a.addToken(tokenInfo{fresh: true, hash: keyHash})
	entry := st.clone()
	baseState := entry.clone()
	var finalRet, finalBrk *state
	bind := func(parent *state) *state {
		s := parent.clone()
		if obj := a.c.rangeVarObject(stmt.Value); obj != nil {
			a.bumpVersion(s, obj)
			s.env[obj] = valTok
		}
		if obj := a.c.rangeVarObject(stmt.Key); obj != nil {
			a.bumpVersion(s, obj)
			s.env[obj] = keyTok
		}
		return s
	}
	for iter := 0; iter < 8; iter++ {
		bodyStart := bind(baseState)
		var bf flow
		if stmt.Body != nil {
			bf = a.execBlock(stmt.Body.List, bodyStart)
		} else {
			bf = flow{normal: bodyStart}
		}
		finalRet = a.joinOptional(finalRet, bf.ret)
		finalBrk = a.joinOptional(finalBrk, bf.brk)
		back := a.joinOptional(bf.normal, bf.cont)
		if back == nil {
			exit := a.joinOptional(entry.clone(), finalBrk)
			return flow{normal: exit, ret: finalRet}
		}
		nextBase := a.joinOptional(entry.clone(), back)
		if nextBase == nil {
			nextBase = entry.clone()
		}
		if statesEqual(baseState, nextBase) {
			exit := a.joinOptional(entry.clone(), back)
			exit = a.joinOptional(exit, finalBrk)
			exit = a.joinOptional(exit, bf.brk)
			return flow{normal: exit, ret: finalRet}
		}
		baseState = nextBase
	}
	exit := a.joinOptional(baseState.clone(), finalBrk)
	return flow{normal: exit, ret: finalRet}
}

func (a *flowAnalysis) rangeValueToken(stmt *ast.RangeStmt, val value) tokenID {
	if val.tok != noToken {
		info := &a.tokens[val.tok]
		if info.hasMap && len(info.mapVals) > 0 {
			if len(info.mapVals) == 1 {
				if info.mapVals[0] != noToken {
					return info.mapVals[0]
				}
				return a.freshRangeValueToken(stmt)
			}
			counts := make(map[tokenID]int, len(info.mapVals))
			for _, t := range info.mapVals {
				if t != noToken {
					counts[t]++
				}
			}
			var duplicate tokenID
			for _, t := range info.mapVals {
				if t != noToken && counts[t] > 1 {
					if duplicate == noToken {
						duplicate = t
					} else if duplicate != t {
						duplicate = a.mergeTokens(duplicate, t)
					}
				}
			}
			if duplicate != noToken {
				return duplicate
			}
			return a.freshRangeValueToken(stmt)
		}
	}
	return a.freshRangeValueToken(stmt)
}

func (a *flowAnalysis) freshRangeValueToken(stmt *ast.RangeStmt) tokenID {
	elemType := types.Type(nil)
	if stmt != nil && stmt.X != nil {
		if m, ok := typeMapCore(a.c.pass.TypesInfo.TypeOf(stmt.X)); ok && m != nil {
			elemType = m.Elem()
		}
	}
	if elemType == nil && stmt != nil && stmt.Value != nil {
		elemType = a.c.pass.TypesInfo.TypeOf(stmt.Value)
	}
	return a.addToken(tokenInfo{fresh: true, hash: typeImplementsHash(elemType)})
}

func (a *flowAnalysis) execSwitch(stmt *ast.SwitchStmt, st *state) flow {
	if stmt == nil {
		return flow{normal: st}
	}
	if stmt.Init != nil {
		f := a.execStmt(stmt.Init, st)
		if f.normal == nil {
			return f
		}
		st = f.normal
	}
	if stmt.Tag != nil {
		_, st = a.evalExpr(stmt.Tag, st)
	}
	base := st
	if stmt.Body == nil {
		return flow{normal: base}
	}
	var exits, breaks, conts, rets *state
	var fallState *state
	hasDefault := false
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if clause.List == nil {
			hasDefault = true
		}
		incoming := base.clone()
		if fallState != nil {
			incoming = a.joinStates(base.clone(), fallState)
		}
		for _, expr := range clause.List {
			_, incoming = a.evalExpr(expr, incoming)
		}
		cf := a.execBlock(clause.Body, incoming)
		exits = a.joinOptional(exits, cf.normal)
		breaks = a.joinOptional(breaks, cf.brk)
		conts = a.joinOptional(conts, cf.cont)
		rets = a.joinOptional(rets, cf.ret)
		if cf.fall != nil {
			fallState = cf.fall
		} else {
			fallState = nil
		}
	}
	if fallState != nil {
		exits = a.joinOptional(exits, fallState)
	}
	if !hasDefault {
		exits = a.joinOptional(exits, base.clone())
	}
	normal := a.joinOptional(exits, breaks)
	return flow{normal: normal, cont: conts, ret: rets}
}

func (a *flowAnalysis) execTypeSwitch(stmt *ast.TypeSwitchStmt, st *state) flow {
	if stmt == nil {
		return flow{normal: st}
	}
	if stmt.Init != nil {
		f := a.execStmt(stmt.Init, st)
		if f.normal == nil {
			return f
		}
		st = f.normal
	}
	if stmt.Assign != nil {
		if f := a.execStmt(stmt.Assign, st); f.normal != nil {
			st = f.normal
		}
	}
	base := st
	if stmt.Body == nil {
		return flow{normal: base}
	}
	var exits, breaks, conts, rets *state
	hasDefault := false
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if clause.List == nil {
			hasDefault = true
		}
		cf := a.execBlock(clause.Body, base.clone())
		exits = a.joinOptional(exits, cf.normal)
		breaks = a.joinOptional(breaks, cf.brk)
		conts = a.joinOptional(conts, cf.cont)
		rets = a.joinOptional(rets, cf.ret)
	}
	if !hasDefault {
		exits = a.joinOptional(exits, base.clone())
	}
	normal := a.joinOptional(exits, breaks)
	return flow{normal: normal, cont: conts, ret: rets}
}

func (a *flowAnalysis) execSelect(stmt *ast.SelectStmt, st *state) flow {
	if stmt == nil || stmt.Body == nil {
		return flow{normal: st}
	}
	base := st
	var exits, breaks, conts, rets *state
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		state := base.clone()
		if clause.Comm != nil {
			if f := a.execStmt(clause.Comm, state); f.normal != nil {
				state = f.normal
			} else {
				continue
			}
		}
		cf := a.execBlock(clause.Body, state)
		exits = a.joinOptional(exits, cf.normal)
		breaks = a.joinOptional(breaks, cf.brk)
		conts = a.joinOptional(conts, cf.cont)
		rets = a.joinOptional(rets, cf.ret)
	}
	normal := a.joinOptional(exits, breaks)
	return flow{normal: normal, cont: conts, ret: rets}
}

// ---------------------------------------------------------------------------
// Expression evaluation
// ---------------------------------------------------------------------------

func (a *flowAnalysis) evalArgs(args []ast.Expr, st *state) ([]value, *state) {
	out := make([]value, 0, len(args))
	for _, arg := range args {
		v, st2 := a.evalExpr(arg, st)
		st = st2
		out = append(out, v)
	}
	return out, st
}

func (a *flowAnalysis) evalExpr(expr ast.Expr, st *state) (value, *state) {
	if expr == nil || st == nil {
		return value{}, st
	}
	switch typed := expr.(type) {
	case *ast.ParenExpr:
		return a.evalExpr(typed.X, st)
	case *ast.Ident:
		return a.evalIdent(typed, st)
	case *ast.BasicLit:
		return value{}, st
	case *ast.SelectorExpr:
		return a.evalSelector(typed, st)
	case *ast.IndexExpr:
		base, st2 := a.evalExpr(typed.X, st)
		st = st2
		_, st = a.evalExpr(typed.Index, st)
		if base.tok != noToken {
			key := a.indexKey(typed.Index, st)
			elemType := a.c.pass.TypesInfo.TypeOf(typed)
			ek := elemKey{base: base.tok, key: key, elem: typeKeyString(elemType)}
			if tok, ok := st.elems[ek]; ok {
				return value{tok: tok}, st
			}
			tok := a.defaultElemToken(base.tok, ek, elemType)
			st.elems[ek] = tok
			return value{tok: tok}, st
		}
		return value{}, st
	case *ast.IndexListExpr:
		_, st = a.evalExpr(typed.X, st)
		for _, index := range typed.Indices {
			_, st = a.evalExpr(index, st)
		}
		return value{}, st
	case *ast.SliceExpr:
		_, st = a.evalExpr(typed.X, st)
		if typed.Low != nil {
			_, st = a.evalExpr(typed.Low, st)
		}
		if typed.High != nil {
			_, st = a.evalExpr(typed.High, st)
		}
		if typed.Max != nil {
			_, st = a.evalExpr(typed.Max, st)
		}
		return value{}, st
	case *ast.CompositeLit:
		return a.evalCompositeLit(typed, typed, a.c.pass.TypesInfo.TypeOf(typed), typed.Pos(), st)
	case *ast.UnaryExpr:
		if typed.Op == token.AND {
			if inner, ok := unwrapParens(typed.X).(*ast.CompositeLit); ok {
				return a.evalCompositeLit(inner, typed, a.c.pass.TypesInfo.TypeOf(typed), typed.Pos(), st)
			}
			v, st2 := a.evalExpr(typed.X, st)
			st = st2
			rt := a.c.pass.TypesInfo.TypeOf(typed)
			if typeImplementsHash(rt) && v.tok != noToken {
				if a.tokHash(a.effectiveToken(v.tok)) {
					return v, st
				}
				return value{tok: a.ptrToken(v.tok), cl: v.cl}, st
			}
			return value{tok: v.tok, cl: v.cl}, st
		}
		v, st2 := a.evalExpr(typed.X, st)
		return value{tok: v.tok, cl: v.cl}, st2
	case *ast.StarExpr:
		v, st2 := a.evalExpr(typed.X, st)
		return v, st2
	case *ast.CallExpr:
		return a.evalCall(typed, st, callNormal)
	case *ast.FuncLit:
		return value{cl: &closureInfo{lit: typed}}, st
	case *ast.TypeAssertExpr:
		v, st2 := a.evalExpr(typed.X, st)
		st = st2
		if typeImplementsHash(a.typeAssertType(typed)) {
			if v.tok != noToken && a.tokHash(a.effectiveToken(v.tok)) {
				return v, st
			}
			if v.tok != noToken {
				fresh := a.isFreshToken(v.tok)
				tok := a.addToken(tokenInfo{pos: a.tokens[v.tok].pos, fresh: fresh, hash: true})
				return value{tok: tok}, st
			}
			return value{tok: a.defaultExprToken(typed.X)}, st
		}
		return v, st
	case *ast.BinaryExpr:
		_, st = a.evalExpr(typed.X, st)
		if typed.Op == token.LAND || typed.Op == token.LOR {
			clone := st.clone()
			_, stY := a.evalExpr(typed.Y, clone)
			joined := a.joinStates(st, stY)
			return value{}, joined
		}
		_, st = a.evalExpr(typed.Y, st)
		return value{}, st
	case *ast.KeyValueExpr:
		_, st = a.evalExpr(typed.Key, st)
		v, st2 := a.evalExpr(typed.Value, st)
		return v, st2
	case *ast.ArrayType:
		if typed.Len != nil {
			_, st = a.evalExpr(typed.Len, st)
		}
		return value{}, st
	case *ast.Ellipsis:
		if typed.Elt != nil {
			_, st = a.evalExpr(typed.Elt, st)
		}
		return value{}, st
	}
	return value{}, st
}

func (a *flowAnalysis) evalIdent(id *ast.Ident, st *state) (value, *state) {
	if id == nil {
		return value{}, st
	}
	obj := a.c.objectForIdent(id)
	if obj == nil {
		return value{}, st
	}
	if _, ok := obj.(*types.Var); !ok {
		return value{}, st
	}
	if cl, ok := st.closures[obj]; ok && cl != nil {
		return value{cl: cl}, st
	}
	tok, ok := st.env[obj]
	if !ok {
		tok = a.defaultVarToken(obj)
		st.env[obj] = tok
	}
	return value{tok: tok}, st
}

func (a *flowAnalysis) evalSelector(sel *ast.SelectorExpr, st *state) (value, *state) {
	if sel == nil || sel.X == nil || sel.Sel == nil {
		return value{}, st
	}
	if a.c.isPkgName(sel.X) {
		if obj, ok := a.c.pass.TypesInfo.Uses[sel.Sel].(*types.Var); ok {
			tok, exists := st.env[obj]
			if !exists {
				tok = a.defaultVarToken(obj)
				st.env[obj] = tok
			}
			return value{tok: tok}, st
		}
		return value{}, st
	}
	selection := a.c.pass.TypesInfo.Selections[sel]
	if selection != nil && selection.Kind() == types.MethodVal {
		_, st2 := a.evalExpr(sel.X, st)
		return value{}, st2
	}
	base, st2 := a.evalExpr(sel.X, st)
	st = st2
	fields := []*types.Var(nil)
	if selection != nil && selection.Kind() == types.FieldVal {
		fields = a.fieldPathForSelection(selection, false)
	}
	if len(fields) == 0 {
		if fv, ok := a.c.pass.TypesInfo.Uses[sel.Sel].(*types.Var); ok {
			fields = []*types.Var{fv}
		}
	}
	if len(fields) == 0 {
		return value{}, st
	}
	tok := base.tok
	for _, field := range fields {
		tok = a.fieldToken(st, tok, field)
	}
	return value{tok: tok}, st
}

func (a *flowAnalysis) evalCompositeLit(lit *ast.CompositeLit, outer ast.Expr, resultType types.Type, pos token.Pos, st *state) (value, *state) {
	if lit == nil || st == nil {
		return value{}, st
	}
	if resultType == nil {
		resultType = a.c.pass.TypesInfo.TypeOf(lit)
	}
	baseType := derefForComposite(resultType)
	underlying := types.Type(nil)
	if baseType != nil {
		underlying = baseType.Underlying()
	}
	if _, ok := underlying.(*types.Map); ok {
		tok := a.addToken(tokenInfo{pos: pos, fresh: a.creationFresh, hash: false, hasMap: true})
		var vals []tokenID
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				_, st = a.evalExpr(kv.Key, st)
				v, st2 := a.evalExpr(kv.Value, st)
				st = st2
				vals = append(vals, v.tok)
				if v.cl != nil {
					a.analyzeEscapedClosure(v.cl, st)
				}
			} else {
				v, st2 := a.evalExpr(elt, st)
				st = st2
				vals = append(vals, v.tok)
			}
		}
		a.tokens[tok].mapVals = vals
		return value{tok: tok}, st
	}
	stt, isStruct := underlying.(*types.Struct)
	hash := typeImplementsHash(resultType)
	tok := a.addToken(tokenInfo{pos: pos, fresh: a.creationFresh, hash: hash})
	if !isStruct {
		for _, elt := range lit.Elts {
			_, st = a.evalExpr(elt, st)
		}
		return value{tok: tok}, st
	}
	type recordedField struct {
		field *types.Var
		tok   tokenID
	}
	var recorded []recordedField
	for idx, elt := range lit.Elts {
		var field *types.Var
		var valExpr ast.Expr
		keyed := false
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			keyed = true
			if keyIdent, ok := unwrapParens(kv.Key).(*ast.Ident); ok {
				if obj, ok := a.c.pass.TypesInfo.Uses[keyIdent].(*types.Var); ok {
					field = obj
				} else {
					for i := 0; i < stt.NumFields(); i++ {
						if stt.Field(i).Name() == keyIdent.Name {
							field = stt.Field(i)
							break
						}
					}
				}
			}
			valExpr = kv.Value
		} else {
			valExpr = elt
			if idx < stt.NumFields() {
				field = stt.Field(idx)
			}
		}
		v, st2 := a.evalExpr(valExpr, st)
		st = st2
		if field != nil {
			st.fields[fieldKey{base: tok, field: field}] = v.tok
			recorded = append(recorded, recordedField{field: field, tok: v.tok})
		}
		_ = keyed
	}
	if hash {
		var embedded, firstHash tokenID
		hashCount := 0
		for _, rec := range recorded {
			if rec.tok == noToken {
				continue
			}
			if !typeImplementsHash(rec.field.Type()) && !a.tokHash(a.effectiveToken(rec.tok)) {
				continue
			}
			hashCount++
			if embedded == noToken && rec.field.Embedded() {
				embedded = rec.tok
			}
			if firstHash == noToken {
				firstHash = rec.tok
			}
		}
		if embedded != noToken {
			a.tokens[tok].delegate = embedded
			a.tokens[tok].delegateEmbedded = true
		} else if hashCount == 1 {
			a.tokens[tok].delegate = firstHash
		}
	}
	return value{tok: tok}, st
}

func derefForComposite(typ types.Type) types.Type {
	if typ == nil {
		return nil
	}
	typ = types.Unalias(typ)
	if p, ok := typ.(*types.Pointer); ok {
		return types.Unalias(p.Elem())
	}
	if p, ok := typ.Underlying().(*types.Pointer); ok {
		return types.Unalias(p.Elem())
	}
	return typ
}

// ---------------------------------------------------------------------------
// Call evaluation and write/reset detection
// ---------------------------------------------------------------------------

func (a *flowAnalysis) evalCall(call *ast.CallExpr, st *state, mode callMode) (value, *state) {
	if call == nil || call.Fun == nil || st == nil {
		return value{}, st
	}
	fun := unwrapParens(call.Fun)

	if tv, ok := a.c.pass.TypesInfo.Types[fun]; ok && tv.IsType() {
		var arg value
		for _, argExpr := range call.Args {
			v, st2 := a.evalExpr(argExpr, st)
			st = st2
			arg = v
		}
		target := types.Unalias(a.c.pass.TypesInfo.TypeOf(call))
		if target != nil {
			if _, isIface := target.Underlying().(*types.Interface); isIface {
				return value{tok: arg.tok}, st
			}
			if typeImplementsHash(target) && arg.tok != noToken {
				return value{tok: arg.tok, cl: arg.cl}, st
			}
		}
		return value{}, st
	}

	if lit, ok := fun.(*ast.FuncLit); ok && lit != nil {
		args, stAfter := a.evalArgs(call.Args, st)
		cl := &closureInfo{lit: lit}
		if mode == callDeferred {
			exec := stAfter.clone()
			exec.safe = make(map[tokenID]bool)
			a.invokeClosure(cl, args, exec)
			a.handleEscapedClosures(args, stAfter)
			return value{}, stAfter
		}
		_, out := a.invokeClosure(cl, args, stAfter)
		a.handleEscapedClosures(args, stAfter)
		if out == nil {
			out = stAfter
		}
		return value{}, out
	}

	if id, ok := fun.(*ast.Ident); ok {
		if _, isBuiltin := a.c.pass.TypesInfo.Uses[id].(*types.Builtin); isBuiltin {
			args, stAfter := a.evalArgs(call.Args, st)
			if id.Name == "new" {
				rt := a.c.pass.TypesInfo.TypeOf(call)
				tok := a.addToken(tokenInfo{pos: call.Pos(), fresh: a.creationFresh, hash: typeImplementsHash(rt)})
				return value{tok: tok}, stAfter
			}
			a.handleEscapedClosures(args, stAfter)
			return value{}, stAfter
		}
		if obj := a.c.pass.TypesInfo.Uses[id]; obj != nil {
			if cl := st.closures[obj]; cl != nil {
				args, stAfter := a.evalArgs(call.Args, st)
				if mode == callDeferred {
					exec := stAfter.clone()
					exec.safe = make(map[tokenID]bool)
					a.invokeClosure(cl, args, exec)
					a.handleEscapedClosures(args, stAfter)
					return value{}, stAfter
				}
				_, out := a.invokeClosure(cl, args, stAfter)
				a.handleEscapedClosures(args, stAfter)
				if out == nil {
					out = stAfter
				}
				return value{}, out
			}
		}
	}

	if sel, ok := fun.(*ast.SelectorExpr); ok && sel != nil {
		selection := a.c.pass.TypesInfo.Selections[sel]
		if selection != nil && selection.Kind() == types.MethodExpr {
			args, stAfter := a.evalArgs(call.Args, st)
			exec := stAfter
			if mode == callDeferred {
				exec = stAfter.clone()
				exec.safe = make(map[tokenID]bool)
			}
			if len(args) > 0 && len(call.Args) > 0 {
				a.dispatchMethodExpr(sel, selection, args[0], call, exec)
			}
			a.handleEscapedClosures(args, stAfter)
			if mode == callDeferred {
				return value{}, stAfter
			}
			rt := a.c.pass.TypesInfo.TypeOf(call)
			if typeImplementsHash(rt) {
				tok := a.addToken(tokenInfo{pos: call.Pos(), hash: true})
				return value{tok: tok}, stAfter
			}
			return value{}, stAfter
		}
		if selection != nil && selection.Kind() == types.MethodVal {
			recvVal, st2 := a.evalExpr(sel.X, st)
			st = st2
			args, stAfter := a.evalArgs(call.Args, st)
			st = stAfter
			exec := st
			if mode == callDeferred {
				exec = st.clone()
				exec.safe = make(map[tokenID]bool)
			}
			path := a.fieldPathForSelection(selection, true)
			a.dispatchMethodCall(sel, selection, recvVal, path, call, exec)
			a.handleEscapedClosures(args, stAfter)
			if mode == callDeferred {
				return value{}, stAfter
			}
			rt := a.c.pass.TypesInfo.TypeOf(call)
			if typeImplementsHash(rt) {
				tok := a.addToken(tokenInfo{pos: call.Pos(), hash: true})
				return value{tok: tok}, stAfter
			}
			return value{}, stAfter
		}
		if !a.c.isPkgName(sel.X) {
			_, st2 := a.evalExpr(sel.X, st)
			st = st2
		}
	}

	args, stAfter := a.evalArgs(call.Args, st)
	st = stAfter
	exec := st
	if mode == callDeferred {
		exec = st.clone()
		exec.safe = make(map[tokenID]bool)
	}
	fn := a.calledFunc(fun)
	if fn != nil {
		if idx, ok := helperWriteArgIndex(fn); ok && idx >= 0 && idx < len(args) && idx < len(call.Args) {
			av := args[idx]
			argExpr := call.Args[idx]
			if tok, ok := a.helperArgTarget(av, argExpr, st); ok {
				a.checkWrite(argExpr, call, tok, exec)
			}
		}
	}
	a.handleEscapedClosures(args, stAfter)

	rt := a.c.pass.TypesInfo.TypeOf(call)
	if fn != nil && typeImplementsHash(rt) {
		if a.c.funcDecls[fn] != nil && a.callDepth < 6 {
			if tok, ok := a.evalLocalFactory(fn, args, st, call.Pos()); ok {
				if mode == callDeferred {
					return value{tok: tok}, stAfter
				}
				return value{tok: tok}, st
			}
		}
		if isEstablishedFreshConstructor(fn) {
			tok := a.addToken(tokenInfo{pos: call.Pos(), fresh: a.creationFresh, hash: true})
			return value{tok: tok}, st
		}
		for _, av := range args {
			if av.tok == noToken {
				continue
			}
			eff := a.effectiveToken(av.tok)
			if eff != noToken && a.tokens[eff].hash {
				tok := a.addToken(tokenInfo{pos: call.Pos(), fresh: a.creationFresh, hash: true, delegate: eff})
				return value{tok: tok}, st
			}
		}
		tok := a.addToken(tokenInfo{pos: token.NoPos, hash: true})
		return value{tok: tok}, st
	}
	if mode == callDeferred {
		return value{}, stAfter
	}
	return value{}, st
}

func (a *flowAnalysis) invokeClosure(cl *closureInfo, args []value, st *state) (value, *state) {
	if cl == nil || cl.lit == nil || cl.lit.Body == nil || st == nil {
		return value{}, st
	}
	if a.activeClosures == nil {
		a.activeClosures = make(map[*ast.FuncLit]bool)
	}
	if a.activeClosures[cl.lit] {
		// Recursive re-entry: stop interpreting the same function literal and
		// conservatively drop reset facts rather than inventing safety.
		out := st.clone()
		out.safe = make(map[tokenID]bool)
		return value{}, out
	}
	a.activeClosures[cl.lit] = true
	defer delete(a.activeClosures, cl.lit)
	prevCapture := a.captureReturns
	prevCaptured := a.capturedReturns
	a.captureReturns = false
	a.capturedReturns = nil
	defer func() {
		a.captureReturns = prevCapture
		a.capturedReturns = prevCaptured
	}()
	if cl.lit.Type != nil && cl.lit.Type.Params != nil {
		index := 0
		for _, field := range cl.lit.Type.Params.List {
			if len(field.Names) == 0 {
				index++
				continue
			}
			for _, name := range field.Names {
				obj := a.c.pass.TypesInfo.Defs[name]
				if obj == nil {
					index++
					continue
				}
				if index < len(args) {
					st.env[obj] = args[index].tok
					if args[index].cl != nil {
						st.closures[obj] = args[index].cl
					} else {
						delete(st.closures, obj)
					}
				} else {
					st.env[obj] = a.defaultVarToken(obj)
				}
				index++
			}
		}
	}
	f := a.execBlock(cl.lit.Body.List, st)
	out := a.joinOptional(f.normal, f.ret)
	if out == nil {
		out = st
	}
	return value{}, out
}

func (a *flowAnalysis) analyzeEscapedClosure(cl *closureInfo, st *state) {
	if cl == nil || cl.lit == nil || cl.lit.Body == nil || st == nil {
		return
	}
	esc := st.clone()
	esc.safe = make(map[tokenID]bool)
	_, _ = a.invokeClosure(cl, nil, esc)
}

func (a *flowAnalysis) handleEscapedClosures(args []value, st *state) {
	for _, av := range args {
		if av.cl != nil {
			a.analyzeEscapedClosure(av.cl, st)
		}
	}
}

// ---------------------------------------------------------------------------
// Method/reset/write dispatch
// ---------------------------------------------------------------------------

func (a *flowAnalysis) dispatchMethodCall(sel *ast.SelectorExpr, selection *types.Selection, recvVal value, path []*types.Var, call *ast.CallExpr, st *state) {
	if selection == nil || selection.Obj() == nil || sel == nil {
		return
	}
	name := selection.Obj().Name()
	if name != "Write" && name != "Reset" {
		return
	}
	capable, usePtr := a.methodCapable(sel.X, selection, recvVal)
	if !capable {
		return
	}
	recvTok := recvVal.tok
	if recvTok == noToken {
		recvTok = a.defaultExprToken(sel.X)
	}
	if recvTok == noToken {
		return
	}
	if usePtr {
		recvTok = a.ptrToken(recvTok)
	}
	recvTok = a.resolveFieldPath(st, recvTok, path)
	if recvTok == noToken {
		return
	}
	if name == "Reset" {
		eff := recvTok
		if len(path) > 0 {
			eff = a.effectiveToken(recvTok)
		} else if recvTok != noToken && a.tokens[recvTok].delegate != noToken && !a.tokens[recvTok].delegateEmbedded {
			eff = a.effectiveToken(recvTok)
		} else {
			rt := a.c.pass.TypesInfo.TypeOf(sel.X)
			if rt != nil {
				if _, isIface := rt.Underlying().(*types.Interface); isIface {
					eff = a.effectiveToken(recvTok)
				}
			}
		}
		if eff != noToken && a.tokens[eff].hash {
			st.safe[eff] = true
		}
		return
	}
	// Write
	if len(path) == 0 && recvTok != noToken && a.tokens[recvTok].delegateEmbedded && a.isConcreteReceiver(sel.X) {
		// A method declared on the wrapper overrides the embedded hash's method.
		a.checkWriteDirect(sel.X, call, recvTok, st)
		return
	}
	eff := a.effectiveToken(recvTok)
	if eff != noToken && a.tokens[eff].hash {
		a.checkWrite(sel.X, call, eff, st)
	}
}

func (a *flowAnalysis) dispatchMethodExpr(sel *ast.SelectorExpr, selection *types.Selection, recvVal value, call *ast.CallExpr, st *state) {
	if selection == nil || selection.Obj() == nil || sel == nil {
		return
	}
	name := selection.Obj().Name()
	if name != "Write" && name != "Reset" {
		return
	}
	recvType := types.Unalias(selection.Recv())
	targetHash := typeImplementsHash(recvType)
	if !targetHash && recvVal.tok != noToken {
		eff := a.effectiveToken(recvVal.tok)
		if eff != noToken && a.tokens[eff].hash {
			targetHash = true
		}
	}
	if !targetHash {
		return
	}
	recvTok := recvVal.tok
	if recvTok == noToken {
		if len(call.Args) > 0 {
			recvTok = a.defaultExprToken(call.Args[0])
		}
	}
	if recvTok == noToken {
		return
	}
	path := a.fieldPathForSelection(selection, true)
	recvTok = a.resolveFieldPath(st, recvTok, path)
	if recvTok == noToken {
		return
	}
	if name == "Reset" {
		eff := recvTok
		if len(path) > 0 {
			eff = a.effectiveToken(recvTok)
		} else if recvTok != noToken && a.tokens[recvTok].delegate != noToken && !a.tokens[recvTok].delegateEmbedded {
			eff = a.effectiveToken(recvTok)
		} else if recvType != nil {
			if _, isIface := recvType.Underlying().(*types.Interface); isIface {
				eff = a.effectiveToken(recvTok)
			}
		}
		if eff != noToken && a.tokens[eff].hash {
			st.safe[eff] = true
		}
		return
	}
	var target ast.Expr
	if len(call.Args) > 0 {
		target = call.Args[0]
	}
	if len(path) == 0 && recvTok != noToken && a.tokens[recvTok].delegateEmbedded && recvType != nil {
		if _, isIface := recvType.Underlying().(*types.Interface); !isIface {
			a.checkWriteDirect(target, call, recvTok, st)
			return
		}
	}
	eff := a.effectiveToken(recvTok)
	if eff != noToken && a.tokens[eff].hash {
		a.checkWrite(target, call, eff, st)
	}
}

func (a *flowAnalysis) methodCapable(recvExpr ast.Expr, selection *types.Selection, recvVal value) (bool, bool) {
	if recvVal.tok != noToken {
		eff := a.effectiveToken(recvVal.tok)
		if eff != noToken && a.tokens[eff].hash {
			return true, false
		}
	}
	recvType := types.Unalias(a.c.pass.TypesInfo.TypeOf(recvExpr))
	if typeImplementsHash(recvType) {
		return true, false
	}
	if recvType == nil || selection == nil || selection.Obj() == nil {
		return false, false
	}
	if _, isPtr := recvType.(*types.Pointer); isPtr {
		return false, false
	}
	if _, isIface := recvType.Underlying().(*types.Interface); isIface {
		return false, false
	}
	if !a.isAddressable(recvExpr) {
		return false, false
	}
	ptrType := types.NewPointer(recvType)
	if !types.Implements(ptrType, hashHashInterface) {
		return false, false
	}
	sig, ok := selection.Obj().Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil {
		return false, false
	}
	if _, ok := types.Unalias(sig.Recv().Type()).(*types.Pointer); !ok {
		return false, false
	}
	return true, true
}

func (a *flowAnalysis) isConcreteReceiver(expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	rt := types.Unalias(a.c.pass.TypesInfo.TypeOf(expr))
	if rt == nil {
		return false
	}
	_, isIface := rt.Underlying().(*types.Interface)
	return !isIface
}

func (a *flowAnalysis) isAddressable(expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	if tv, ok := a.c.pass.TypesInfo.Types[expr]; ok {
		return tv.Addressable()
	}
	return false
}

func (a *flowAnalysis) resolveFieldPath(st *state, tok tokenID, path []*types.Var) tokenID {
	for _, field := range path {
		tok = a.fieldToken(st, tok, field)
	}
	return tok
}

func (a *flowAnalysis) fieldToken(st *state, base tokenID, field *types.Var) tokenID {
	if base == noToken || field == nil || st == nil {
		return noToken
	}
	key := fieldKey{base: base, field: field}
	if tok, ok := st.fields[key]; ok {
		return tok
	}
	tok := a.defaultFieldToken(base, field)
	st.fields[key] = tok
	return tok
}

func (a *flowAnalysis) helperArgTarget(v value, argExpr ast.Expr, st *state) (tokenID, bool) {
	if argExpr == nil {
		return noToken, false
	}
	typ := types.Unalias(a.c.pass.TypesInfo.TypeOf(argExpr))
	if typ == nil {
		return noToken, false
	}
	if _, isIface := typ.Underlying().(*types.Interface); !isIface {
		// For a concrete argument, the actual method set decides whether the
		// value is a hash at the call site; tracked provenance cannot turn a
		// non-hash value (for example *p where p is *T) into a hash.
		if !typeImplementsHash(typ) {
			return noToken, false
		}
		tok := v.tok
		if tok == noToken {
			tok = a.defaultExprToken(argExpr)
		}
		if tok == noToken {
			return noToken, false
		}
		if sel := types.NewMethodSet(typ).Lookup(nil, "Write"); sel != nil && sel.Obj() != nil {
			if _, ok := sel.Obj().(*types.Func); ok {
				path := a.fieldPathForSelection(sel, true)
				if len(path) > 0 {
					tok = a.resolveFieldPath(st, tok, path)
				}
			}
		}
		eff := a.effectiveToken(tok)
		if eff == noToken || !a.tokens[eff].hash {
			return noToken, false
		}
		return eff, true
	}
	// For interface arguments, use the dynamic provenance of the tracked value.
	if v.tok != noToken {
		if eff := a.effectiveToken(v.tok); eff != noToken && a.tokens[eff].hash {
			return eff, true
		}
	}
	if typeImplementsHash(typ) {
		if tok := a.defaultExprToken(argExpr); tok != noToken {
			if eff := a.effectiveToken(tok); eff != noToken && a.tokens[eff].hash {
				return eff, true
			}
		}
	}
	return noToken, false
}

func (a *flowAnalysis) checkWrite(target ast.Expr, call *ast.CallExpr, tok tokenID, st *state) {
	if tok == noToken {
		return
	}
	a.checkWriteDirect(target, call, a.effectiveToken(tok), st)
}

func (a *flowAnalysis) checkWriteDirect(target ast.Expr, call *ast.CallExpr, tok tokenID, st *state) {
	if a.suppress || tok == noToken || call == nil {
		return
	}
	if !a.tokens[tok].hash {
		return
	}
	if a.isFreshToken(tok) {
		return
	}
	if st != nil && st.safe[tok] {
		return
	}
	a.c.report(call, target)
}

func helperWriteArgIndex(fn *types.Func) (int, bool) {
	if fn == nil || fn.Pkg() == nil {
		return 0, false
	}
	switch fn.Pkg().Path() {
	case "io":
		switch fn.Name() {
		case "WriteString", "Copy", "CopyN", "CopyBuffer":
			return 0, true
		}
	case "fmt":
		switch fn.Name() {
		case "Fprint", "Fprintf", "Fprintln":
			return 0, true
		}
	}
	return 0, false
}

func isEstablishedFreshConstructor(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	name := fn.Name()
	switch fn.Pkg().Path() {
	case "crypto/md5", "crypto/sha1":
		return name == "New"
	case "crypto/sha256", "crypto/sha512", "crypto/sha3":
		return strings.HasPrefix(name, "New")
	case "hash/fnv", "hash/crc32", "hash/crc64", "hash/maphash":
		return strings.HasPrefix(name, "New")
	case "hash/adler32":
		return name == "New"
	case "crypto/hmac":
		return name == "New"
	}
	return false
}

func (a *flowAnalysis) evalLocalFactory(fn *types.Func, args []value, st *state, callPos token.Pos) (tokenID, bool) {
	decl := a.c.funcDecls[fn]
	if decl == nil || decl.Body == nil || a.callDepth > 6 {
		return noToken, false
	}
	// Do not try to inline method factories here.
	if sig, ok := fn.Type().(*types.Signature); ok && sig != nil && sig.Recv() != nil {
		return noToken, false
	}
	a.callDepth++
	defer func() { a.callDepth-- }()
	fst := st.clone()
	if decl.Type != nil && decl.Type.Params != nil {
		index := 0
		for _, field := range decl.Type.Params.List {
			if len(field.Names) == 0 {
				index++
				continue
			}
			for _, name := range field.Names {
				obj := a.c.pass.TypesInfo.Defs[name]
				if obj == nil {
					index++
					continue
				}
				if index < len(args) {
					fst.env[obj] = args[index].tok
					if args[index].cl != nil {
						fst.closures[obj] = args[index].cl
					}
				} else {
					fst.env[obj] = a.defaultVarToken(obj)
				}
				index++
			}
		}
	}
	prevSuppress := a.suppress
	a.suppress = true
	defer func() { a.suppress = prevSuppress }()

	prevCapture := a.captureReturns
	prevCaptured := a.capturedReturns
	a.captureReturns = true
	a.capturedReturns = nil
	ff := a.execBlock(decl.Body.List, fst.clone())
	captured := a.capturedReturns
	a.captureReturns = prevCapture
	a.capturedReturns = prevCaptured

	var merged tokenID
	for _, tok := range captured {
		if tok == noToken {
			continue
		}
		if merged == noToken {
			merged = tok
		} else {
			merged = a.mergeTokens(merged, tok)
		}
	}
	rst := ff.ret
	if rst == nil {
		rst = ff.normal
	}
	if rst != nil && decl.Type != nil && decl.Type.Results != nil {
		var named tokenID
		for _, field := range decl.Type.Results.List {
			for _, name := range field.Names {
				obj := a.c.pass.TypesInfo.Defs[name]
				if obj == nil {
					continue
				}
				if tok, ok := rst.env[obj]; ok && tok != noToken {
					if named == noToken {
						named = tok
					} else {
						named = a.mergeTokens(named, tok)
					}
				}
			}
		}
		if named != noToken {
			if merged == noToken {
				merged = named
			} else {
				merged = a.mergeTokens(merged, named)
			}
		}
	}
	if merged == noToken {
		return noToken, false
	}
	_ = callPos
	return merged, true
}

// ---------------------------------------------------------------------------
// Types and utilities
// ---------------------------------------------------------------------------

func (a *flowAnalysis) typeAssertType(expr *ast.TypeAssertExpr) types.Type {
	if expr == nil {
		return nil
	}
	if tv, ok := a.c.pass.TypesInfo.Types[expr]; ok && tv.Type != nil {
		if tup, ok := tv.Type.(*types.Tuple); ok {
			if tup.Len() > 0 {
				return tup.At(0).Type()
			}
			return nil
		}
		return tv.Type
	}
	if expr.Type != nil {
		return a.c.pass.TypesInfo.TypeOf(expr.Type)
	}
	return nil
}

func typeImplementsHash(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if typ == nil {
		return false
	}
	if _, ok := typ.(*types.TypeParam); ok {
		return false
	}
	return types.Implements(typ, hashHashInterface)
}

func (a *flowAnalysis) calledFunc(fun ast.Expr) *types.Func {
	if fun == nil || a.c == nil || a.c.pass == nil || a.c.pass.TypesInfo == nil {
		return nil
	}
	switch typed := unwrapParens(fun).(type) {
	case *ast.Ident:
		if fn, ok := a.c.pass.TypesInfo.Uses[typed].(*types.Func); ok {
			return fn
		}
	case *ast.SelectorExpr:
		if typed != nil && typed.Sel != nil {
			if fn, ok := a.c.pass.TypesInfo.Uses[typed.Sel].(*types.Func); ok {
				return fn
			}
		}
	}
	return nil
}

func (a *flowAnalysis) defaultExprToken(expr ast.Expr) tokenID {
	if expr == nil {
		return noToken
	}
	if root := a.c.rootObject(expr); root != nil {
		if vr, ok := root.(*types.Var); ok {
			return a.defaultVarToken(vr)
		}
	}
	return a.addToken(tokenInfo{hash: true})
}

func (a *flowAnalysis) fieldPathForSelection(selection *types.Selection, isMethod bool) []*types.Var {
	if selection == nil {
		return nil
	}
	indices := selection.Index()
	if isMethod {
		if len(indices) == 0 {
			return nil
		}
		indices = indices[:len(indices)-1]
	}
	if len(indices) == 0 {
		return nil
	}
	cur := selection.Recv()
	var out []*types.Var
	for _, idx := range indices {
		cur = derefForComposite(cur)
		if cur == nil {
			return out
		}
		st, ok := cur.Underlying().(*types.Struct)
		if !ok || idx < 0 || idx >= st.NumFields() {
			return out
		}
		field := st.Field(idx)
		out = append(out, field)
		cur = field.Type()
	}
	return out
}

func (a *flowAnalysis) indexKey(expr ast.Expr, st *state) string {
	if expr == nil {
		return ""
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.BasicLit:
		return "lit:" + typed.Value
	case *ast.Ident:
		obj := a.c.objectForIdent(typed)
		if obj == nil {
			return "ident:" + typed.Name
		}
		if val, ok := st.scalars[obj]; ok {
			return "val:" + val
		}
		return fmt.Sprintf("var:%p#%d", obj, st.versions[obj])
	case *ast.SelectorExpr:
		return "sel:" + a.indexKey(typed.X, st) + "." + typed.Sel.Name
	case *ast.IndexExpr:
		return "idx:" + a.indexKey(typed.X, st) + "[" + a.indexKey(typed.Index, st) + "]"
	}
	return "expr:" + types.ExprString(expr)
}

func (a *flowAnalysis) constString(expr ast.Expr, st *state) (string, bool) {
	if expr == nil {
		return "", false
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.BasicLit:
		switch typed.Kind {
		case token.STRING, token.INT, token.CHAR:
			return typed.Value, true
		}
	case *ast.Ident:
		if obj := a.c.objectForIdent(typed); obj != nil {
			if val, ok := st.scalars[obj]; ok {
				return val, true
			}
			if c, ok := obj.(*types.Const); ok && c != nil {
				return c.Val().ExactString(), true
			}
		}
	}
	return "", false
}

func typeKeyString(typ types.Type) string {
	if typ == nil {
		return ""
	}
	return types.TypeString(typ, nil)
}

func (c *checker) isPkgName(expr ast.Expr) bool {
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	_, ok = c.pass.TypesInfo.Uses[ident].(*types.PkgName)
	return ok
}

func (c *checker) objectForIdent(ident *ast.Ident) types.Object {
	if ident == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Uses[ident]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Defs[ident]
}

func (c *checker) rootObject(expr ast.Expr) types.Object {
	if c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	for {
		expr = unwrapParens(expr)
		switch typed := expr.(type) {
		case *ast.Ident:
			return c.objectForIdent(typed)
		case *ast.SelectorExpr:
			if typed == nil {
				return nil
			}
			if c.isPkgName(typed.X) {
				if typed.Sel == nil {
					return nil
				}
				return c.pass.TypesInfo.Uses[typed.Sel]
			}
			expr = typed.X
		case *ast.IndexExpr:
			expr = typed.X
		case *ast.IndexListExpr:
			expr = typed.X
		case *ast.SliceExpr:
			expr = typed.X
		case *ast.StarExpr:
			expr = typed.X
		case *ast.UnaryExpr:
			if typed.Op != token.AND && typed.Op != token.MUL {
				return nil
			}
			expr = typed.X
		case *ast.TypeAssertExpr:
			expr = typed.X
		default:
			return nil
		}
	}
}

func (c *checker) report(call *ast.CallExpr, target ast.Expr) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	targetText := types.ExprString(target)
	if targetText == "" {
		targetText = "hash.Hash"
	}
	c.pass.Reportf(
		call.Pos(),
		"write to shared hash.Hash %s inside range over map can mix entries in nondeterministic iteration order; sort map keys first with slices.Sorted(maps.Keys(m)) or sort.Strings, or create a fresh hash per iteration",
		targetText,
	)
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
