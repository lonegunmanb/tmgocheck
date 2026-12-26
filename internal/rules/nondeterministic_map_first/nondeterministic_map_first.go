// Package nondeterministic_map_first defines an analyzer that reports map
// range loops that select arbitrary map entries instead of using deterministic
// ordering or tie-breaking.
package nondeterministic_map_first

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const (
	unconditionalMessage = "map range returns or breaks on the first iteration, selecting an arbitrary entry nondeterministically; sort the keys or iterate all matching entries"
	conditionalMessage   = "map range conditionally selects a map key or value nondeterministically without deterministic tie-breaking; sort the keys or compare all matching entries"
)

// Analyzer reports map range loops that return or break on the first arbitrary
// entry, or conditionally select a key/value-derived result without
// deterministic tie-breaking.
var Analyzer = &analysis.Analyzer{
	Name:     "nondeterministic_map_first",
	Doc:      "nondeterministic_map_first reports map range loops that return or break on the first iteration, or select a key/value-derived result without deterministic tie-breaking",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type binding struct {
	pos  token.Pos
	expr ast.Expr
}

type checker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
	parents  map[ast.Node]ast.Node
	bindings map[types.Object][]binding
}

func run(pass *analysis.Pass) (any, error) {
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}

	c := &checker{
		pass:     pass,
		reported: make(map[token.Pos]bool),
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
		return true
	}
	return strings.HasSuffix(c.pass.Fset.PositionFor(file.Pos(), false).Filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	c.parents = make(map[ast.Node]ast.Node)
	c.bindings = make(map[types.Object][]binding)

	c.collectParents(file)
	c.collectBindings(file)

	ast.Inspect(file, func(node ast.Node) bool {
		stmt, ok := node.(*ast.RangeStmt)
		if !ok || stmt == nil {
			return true
		}
		c.checkRange(stmt)
		return true
	})
}

func (c *checker) collectParents(file *ast.File) {
	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		if len(stack) > 0 {
			c.parents[node] = stack[len(stack)-1]
		}
		stack = append(stack, node)
		return true
	})
}

func (c *checker) collectBindings(file *ast.File) {
	record := func(id *ast.Ident, expr ast.Expr, pos token.Pos) {
		if id == nil || id.Name == "_" {
			return
		}
		obj := c.assignedObject(id)
		if obj == nil {
			return
		}
		c.bindings[obj] = append(c.bindings[obj], binding{pos: pos, expr: expr})
	}

	ast.Inspect(file, func(node ast.Node) bool {
		switch stmt := node.(type) {
		case *ast.ValueSpec:
			for i, name := range stmt.Names {
				var expr ast.Expr
				if len(stmt.Values) == len(stmt.Names) {
					expr = stmt.Values[i]
				}
				record(name, expr, stmt.Pos())
			}
		case *ast.AssignStmt:
			if len(stmt.Lhs) == len(stmt.Rhs) && (stmt.Tok == token.ASSIGN || stmt.Tok == token.DEFINE) {
				for i, lhs := range stmt.Lhs {
					if id, ok := unparen(lhs).(*ast.Ident); ok {
						record(id, stmt.Rhs[i], stmt.Pos())
					}
				}
			} else {
				for _, lhs := range stmt.Lhs {
					if id, ok := unparen(lhs).(*ast.Ident); ok {
						record(id, nil, stmt.Pos())
					}
				}
			}
		case *ast.RangeStmt:
			if id, ok := unparen(stmt.Key).(*ast.Ident); ok {
				record(id, nil, stmt.Pos())
			}
			if id, ok := unparen(stmt.Value).(*ast.Ident); ok {
				record(id, nil, stmt.Pos())
			}
		case *ast.IncDecStmt:
			if id, ok := unparen(stmt.X).(*ast.Ident); ok {
				record(id, nil, stmt.Pos())
			}
		}
		return true
	})
}

func aliasCandidate(expr ast.Expr) bool {
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
		return true
	case *ast.CallExpr:
		fun, ok := unparen(typed.Fun).(*ast.Ident)
		return ok && fun.Name == "len" && len(typed.Args) == 1
	default:
		return false
	}
}

func (c *checker) checkRange(stmt *ast.RangeStmt) {
	if stmt == nil || stmt.Body == nil || stmt.X == nil || !c.isMapRange(stmt) {
		return
	}
	newFlowAnalysis(c, stmt).run()
}

func (c *checker) isMapRange(stmt *ast.RangeStmt) bool {
	if stmt == nil || stmt.X == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	_, ok := typeMapCore(types.Unalias(c.pass.TypesInfo.TypeOf(stmt.X)))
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
	if tp == nil || tp.Constraint() == nil {
		return nil, false
	}
	iface, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok || iface == nil {
		return nil, false
	}
	iface.Complete()
	termSets := collectInterfaceTermSets(iface, make(map[*types.Interface]bool))
	if len(termSets) == 0 {
		return nil, false
	}

	terms := termSets[0]
	for _, next := range termSets[1:] {
		terms = intersectTypeTerms(terms, next)
	}
	if len(terms) == 0 {
		return nil, false
	}

	var result *types.Map
	for _, term := range terms {
		if term == nil {
			return nil, false
		}
		m, ok := types.Unalias(term).Underlying().(*types.Map)
		if !ok {
			return nil, false
		}
		if result == nil {
			result = m
		}
	}
	return result, result != nil
}

func collectInterfaceTermSets(iface *types.Interface, seen map[*types.Interface]bool) [][]types.Type {
	if iface == nil || seen[iface] {
		return nil
	}
	seen[iface] = true
	var sets [][]types.Type
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		et := types.Unalias(iface.EmbeddedType(i))
		if et == nil {
			continue
		}
		switch embedded := et.(type) {
		case *types.Union:
			var terms []types.Type
			for j := 0; j < embedded.Len(); j++ {
				term := embedded.Term(j)
				if term == nil || term.Type() == nil {
					terms = append(terms, nil)
					continue
				}
				terms = append(terms, term.Type())
			}
			if len(terms) > 0 {
				sets = append(sets, terms)
			}
		case *types.Interface:
			sets = append(sets, collectInterfaceTermSets(embedded, seen)...)
		default:
			if sub, ok := et.Underlying().(*types.Interface); ok {
				sets = append(sets, collectInterfaceTermSets(sub, seen)...)
			} else {
				sets = append(sets, []types.Type{et})
			}
		}
	}
	return sets
}

func intersectTypeTerms(left, right []types.Type) []types.Type {
	var out []types.Type
	for _, l := range left {
		if l == nil {
			continue
		}
		for _, r := range right {
			if r == nil {
				continue
			}
			if sameTypeTerm(l, r) {
				out = append(out, l)
				break
			}
		}
	}
	return out
}

func sameTypeTerm(left, right types.Type) bool {
	if left == nil || right == nil {
		return false
	}
	left = types.Unalias(left)
	right = types.Unalias(right)
	return types.Identical(left, right) || types.Identical(left.Underlying(), right.Underlying())
}

func (c *checker) rangeVarObject(expr ast.Expr) types.Object {
	id, ok := unparen(expr).(*ast.Ident)
	if !ok || id == nil || id.Name == "_" || c.pass.TypesInfo == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Defs[id]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Uses[id]
}

func (c *checker) rangeLabel(stmt *ast.RangeStmt) string {
	if stmt == nil {
		return ""
	}
	if labeled, ok := c.parents[stmt].(*ast.LabeledStmt); ok && labeled != nil && labeled.Stmt == stmt {
		return labeled.Label.Name
	}
	return ""
}

type mapRefKind uint8

const (
	mapRefInvalid mapRefKind = iota
	mapRefObject
	mapRefInstance
	mapRefSelector
	mapRefCall
	mapRefOther
)

type mapRef struct {
	kind    mapRefKind
	obj     types.Object
	baseObj types.Object
	key     string
	pos     token.Pos
}

func (r mapRef) valid() bool {
	return r.kind != mapRefInvalid
}

func (r mapRef) equal(other mapRef) bool {
	if !r.valid() || !other.valid() || r.kind != other.kind {
		return false
	}
	switch r.kind {
	case mapRefObject, mapRefInstance:
		return r.obj != nil && r.obj == other.obj
	case mapRefSelector, mapRefOther, mapRefCall:
		return r.key != "" && r.key == other.key
	default:
		return false
	}
}

type singletonProof struct {
	mapExpr ast.Expr
	evalPos token.Pos
}

func (c *checker) latestBinding(obj types.Object, before token.Pos) (binding, bool) {
	if c == nil || obj == nil {
		return binding{}, false
	}
	var latest binding
	found := false
	for _, candidate := range c.bindings[obj] {
		if candidate.pos < before && (!found || candidate.pos >= latest.pos) {
			latest = candidate
			found = true
		}
	}
	return latest, found
}

func (c *checker) isMapObject(obj types.Object) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || obj == nil {
		return false
	}
	_, ok := typeMapCore(obj.Type())
	return ok
}

func (c *checker) canonicalMapRef(expr ast.Expr, atPos token.Pos, depth int) mapRef {
	if c == nil || expr == nil || depth > 16 {
		return mapRef{}
	}
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		obj := c.identObject(typed)
		if obj == nil {
			return mapRef{}
		}
		if c.isMapObject(obj) {
			if latest, ok := c.latestBinding(obj, atPos); ok && latest.expr != nil {
				if _, ok := typeMapCore(c.pass.TypesInfo.TypeOf(latest.expr)); ok {
					if aliasCandidate(latest.expr) {
						if resolved := c.canonicalMapRef(latest.expr, latest.pos, depth+1); resolved.valid() {
							return resolved
						}
					}
					return mapRef{
						kind: mapRefInstance,
						obj:  obj,
						key:  fmt.Sprintf("inst@%d:%s", latest.pos, objectKey(obj)),
						pos:  latest.pos,
					}
				}
			}
		}
		return mapRef{kind: mapRefObject, obj: obj, key: objectKey(obj), pos: typed.Pos()}
	case *ast.SelectorExpr:
		return mapRef{
			kind:    mapRefSelector,
			baseObj: c.rootObject(typed.X),
			key:     c.exprKey(typed),
			pos:     typed.Pos(),
		}
	case *ast.CallExpr:
		return mapRef{
			kind: mapRefCall,
			key:  fmt.Sprintf("call@%d", typed.Pos()),
			pos:  typed.Pos(),
		}
	default:
		return mapRef{kind: mapRefOther, key: c.exprKey(expr), pos: expr.Pos()}
	}
}

func (c *checker) exprKey(expr ast.Expr) string {
	if expr == nil {
		return ""
	}
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		return objectKey(c.identObject(typed))
	case *ast.SelectorExpr:
		return c.exprKey(typed.X) + "." + typed.Sel.Name
	case *ast.StarExpr:
		return "*" + c.exprKey(typed.X)
	case *ast.IndexExpr:
		return c.exprKey(typed.X) + "[" + c.exprKey(typed.Index) + "]"
	case *ast.BasicLit:
		return "lit:" + typed.Value
	case *ast.CallExpr:
		return fmt.Sprintf("call@%d", typed.Pos())
	default:
		return fmt.Sprintf("expr@%d", expr.Pos())
	}
}

func (c *checker) rootObject(expr ast.Expr) types.Object {
	if c == nil || expr == nil {
		return nil
	}
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		return c.identObject(typed)
	case *ast.StarExpr:
		return c.rootObject(typed.X)
	case *ast.SelectorExpr:
		return c.rootObject(typed.X)
	case *ast.IndexExpr:
		return c.rootObject(typed.X)
	default:
		return nil
	}
}

func (c *checker) hasMapMutation(ref mapRef, from, to token.Pos, funcNode ast.Node) bool {
	if c == nil || !ref.valid() || funcNode == nil || from >= to {
		return false
	}
	found := false
	ast.Inspect(funcNode, func(node ast.Node) bool {
		if found || node == nil {
			return false
		}
		if lit, ok := node.(*ast.FuncLit); ok && node != funcNode {
			_ = lit
			return false
		}
		pos := node.Pos()
		if pos < from || pos > to {
			return true
		}
		switch typed := node.(type) {
		case *ast.ValueSpec:
			for _, name := range typed.Names {
				obj := c.assignedObject(name)
				if obj == nil {
					continue
				}
				if (ref.kind == mapRefObject || ref.kind == mapRefInstance) && obj == ref.obj {
					found = true
					return false
				}
				if ref.kind == mapRefSelector && ref.baseObj != nil && obj == ref.baseObj {
					found = true
					return false
				}
			}
		case *ast.AssignStmt:
			for _, lhs := range typed.Lhs {
				if c.assignmentMutatesMap(lhs, ref, pos) {
					found = true
					return false
				}
			}
		case *ast.IncDecStmt:
			if c.assignmentMutatesMap(typed.X, ref, pos) {
				found = true
				return false
			}
		case *ast.CallExpr:
			if c.isBuiltin(typed.Fun, "len") || c.isBuiltin(typed.Fun, "cap") {
				return true
			}
			if c.isBuiltin(typed.Fun, "delete") || c.isBuiltin(typed.Fun, "clear") {
				if len(typed.Args) > 0 && c.exprRefersToMap(typed.Args[0], ref, pos) {
					found = true
					return false
				}
				return true
			}
			for _, arg := range typed.Args {
				if c.exprRefersToMap(arg, ref, pos) {
					found = true
					return false
				}
			}
		}
		return true
	})
	return found
}

func (c *checker) assignmentMutatesMap(lhs ast.Expr, ref mapRef, pos token.Pos) bool {
	if c == nil || lhs == nil || !ref.valid() {
		return false
	}
	lhs = unparen(lhs)
	switch typed := lhs.(type) {
	case *ast.Ident:
		obj := c.assignedObject(typed)
		if obj == nil {
			return false
		}
		if (ref.kind == mapRefObject || ref.kind == mapRefInstance) && obj == ref.obj {
			return true
		}
		if ref.kind == mapRefSelector && ref.baseObj != nil && obj == ref.baseObj {
			return true
		}
	case *ast.SelectorExpr:
		if ref.kind == mapRefSelector && c.exprKey(typed) == ref.key {
			return true
		}
	case *ast.IndexExpr:
		return c.exprRefersToMap(typed.X, ref, pos)
	case *ast.StarExpr:
		return c.exprRefersToMap(typed.X, ref, pos)
	}
	return false
}

func (c *checker) exprRefersToMap(expr ast.Expr, ref mapRef, atPos token.Pos) bool {
	if c == nil || expr == nil || !ref.valid() {
		return false
	}
	return c.canonicalMapRef(expr, atPos, 0).equal(ref)
}

func (c *checker) resolveLenCall(expr ast.Expr, atPos token.Pos, depth int) (*ast.CallExpr, token.Pos, bool) {
	if c == nil || expr == nil || depth > 16 {
		return nil, token.NoPos, false
	}
	expr = unparen(expr)
	if call, ok := expr.(*ast.CallExpr); ok && len(call.Args) == 1 && c.isBuiltin(call.Fun, "len") {
		return call, atPos, true
	}
	id, ok := expr.(*ast.Ident)
	if !ok {
		return nil, token.NoPos, false
	}
	obj := c.identObject(id)
	if obj == nil || !isIntegerType(c.pass.TypesInfo.TypeOf(id)) {
		return nil, token.NoPos, false
	}
	latest, ok := c.latestBinding(obj, atPos)
	if !ok || latest.expr == nil {
		return nil, token.NoPos, false
	}
	return c.resolveLenCall(latest.expr, latest.pos, depth+1)
}

func (c *checker) atMostOneProofs(expr ast.Expr, wantTruth bool, atPos token.Pos, depth int) []singletonProof {
	if c == nil || expr == nil || depth > 32 {
		return nil
	}
	expr = unparen(expr)

	if id, ok := expr.(*ast.Ident); ok && isBoolType(c.pass.TypesInfo.TypeOf(id)) {
		obj := c.identObject(id)
		if obj != nil {
			if latest, ok := c.latestBinding(obj, atPos); ok && latest.expr != nil {
				return c.atMostOneProofs(latest.expr, wantTruth, latest.pos, depth+1)
			}
		}
	}

	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.NOT {
		return c.atMostOneProofs(unary.X, !wantTruth, atPos, depth+1)
	}
	if binary, ok := expr.(*ast.BinaryExpr); ok {
		switch binary.Op {
		case token.LAND:
			if wantTruth {
				return append(c.atMostOneProofs(binary.X, true, atPos, depth+1), c.atMostOneProofs(binary.Y, true, atPos, depth+1)...)
			}
			return c.commonSingletonProofs(
				c.atMostOneProofs(binary.X, false, atPos, depth+1),
				c.atMostOneProofs(binary.Y, false, atPos, depth+1),
			)
		case token.LOR:
			if !wantTruth {
				return append(c.atMostOneProofs(binary.X, false, atPos, depth+1), c.atMostOneProofs(binary.Y, false, atPos, depth+1)...)
			}
			return c.commonSingletonProofs(
				c.atMostOneProofs(binary.X, true, atPos, depth+1),
				c.atMostOneProofs(binary.Y, true, atPos, depth+1),
			)
		}
	}

	binary, ok := expr.(*ast.BinaryExpr)
	if !ok {
		return nil
	}
	var op token.Token
	var value int64
	var call *ast.CallExpr
	var evalPos token.Pos
	if resolved, pos, ok := c.resolveLenCall(binary.X, atPos, 0); ok {
		if v, ok := c.intConstant(binary.Y); ok {
			call, evalPos, op, value = resolved, pos, binary.Op, v
		}
	}
	if call == nil {
		if resolved, pos, ok := c.resolveLenCall(binary.Y, atPos, 0); ok {
			if v, ok := c.intConstant(binary.X); ok {
				call, evalPos, op, value = resolved, pos, reverseComparison(binary.Op), v
			}
		}
	}
	if call == nil {
		return nil
	}
	if !wantTruth {
		op = inverseComparison(op)
	}
	atMostOne := false
	switch op {
	case token.EQL:
		atMostOne = value == 0 || value == 1
	case token.LEQ:
		atMostOne = value <= 1
	case token.LSS:
		atMostOne = value <= 2
	}
	if !atMostOne || len(call.Args) != 1 {
		return nil
	}
	return []singletonProof{{mapExpr: call.Args[0], evalPos: evalPos}}
}

func (c *checker) commonSingletonProofs(left, right []singletonProof) []singletonProof {
	if len(left) == 0 || len(right) == 0 {
		return nil
	}
	var out []singletonProof
	for _, l := range left {
		lref := c.canonicalMapRef(l.mapExpr, l.evalPos, 0)
		for _, r := range right {
			rref := c.canonicalMapRef(r.mapExpr, r.evalPos, 0)
			if lref.equal(rref) {
				proof := l
				if r.evalPos < proof.evalPos {
					proof.evalPos = r.evalPos
				}
				out = append(out, proof)
				break
			}
		}
	}
	return out
}

func (c *checker) conditionAtMostOne(cond ast.Expr, mapExpr ast.Expr, wantTruth bool, depth int) bool {
	if c == nil || cond == nil || mapExpr == nil {
		return false
	}
	mapRef := c.canonicalMapRef(mapExpr, mapExpr.Pos(), 0)
	if !mapRef.valid() {
		return false
	}
	for _, proof := range c.atMostOneProofs(cond, wantTruth, cond.Pos(), depth) {
		if c.canonicalMapRef(proof.mapExpr, proof.evalPos, 0).equal(mapRef) {
			return true
		}
	}
	return false
}

func (c *checker) singletonAt(node ast.Node, stmt *ast.RangeStmt) bool {
	if c == nil || node == nil || stmt == nil || stmt.X == nil {
		return false
	}
	funcNode := c.enclosingFunc(stmt)
	child := node
	for parent := c.parents[child]; parent != nil; child, parent = parent, c.parents[parent] {
		switch typed := parent.(type) {
		case *ast.BlockStmt:
			index := statementIndex(typed.List, child)
			for i := index - 1; i >= 0; i-- {
				if guard, want, ok := terminatingGuard(typed.List[i]); ok {
					if c.proofsDominate(guard.Cond, want, stmt, node, funcNode) {
						return true
					}
				}
			}
		case *ast.CaseClause:
			index := statementIndex(typed.Body, child)
			for i := index - 1; i >= 0; i-- {
				if guard, want, ok := terminatingGuard(typed.Body[i]); ok {
					if c.proofsDominate(guard.Cond, want, stmt, node, funcNode) {
						return true
					}
				}
			}
		case *ast.CommClause:
			index := statementIndex(typed.Body, child)
			for i := index - 1; i >= 0; i-- {
				if guard, want, ok := terminatingGuard(typed.Body[i]); ok {
					if c.proofsDominate(guard.Cond, want, stmt, node, funcNode) {
						return true
					}
				}
			}
		case *ast.IfStmt:
			if typed.Cond == nil {
				continue
			}
			want := false
			matched := false
			if typed.Body == child {
				want, matched = true, true
			} else if typed.Else == child {
				want, matched = false, true
			}
			if matched && c.proofsDominate(typed.Cond, want, stmt, node, funcNode) {
				return true
			}
		}
		switch parent.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return false
		}
	}
	return false
}

func (c *checker) proofsDominate(cond ast.Expr, wantTruth bool, stmt *ast.RangeStmt, node ast.Node, funcNode ast.Node) bool {
	if cond == nil || stmt == nil || stmt.X == nil {
		return false
	}
	proofs := c.atMostOneProofs(cond, wantTruth, cond.Pos(), 0)
	for _, proof := range proofs {
		if c.proofValidForRange(proof, stmt, node.Pos(), funcNode) {
			return true
		}
	}
	return false
}

func (c *checker) proofValidForRange(proof singletonProof, stmt *ast.RangeStmt, exitPos token.Pos, funcNode ast.Node) bool {
	if c == nil || stmt == nil || stmt.X == nil || funcNode == nil || proof.evalPos >= exitPos {
		return false
	}
	rangePos := stmt.X.Pos()
	rangeRef := c.canonicalMapRef(stmt.X, rangePos, 0)
	proofRef := c.canonicalMapRef(proof.mapExpr, proof.evalPos, 0)
	if !rangeRef.valid() || !proofRef.valid() || !rangeRef.equal(proofRef) {
		return false
	}
	from := proof.evalPos
	if rangePos < from {
		from = rangePos
	}
	if exitPos <= from {
		return false
	}
	return !c.hasMapMutation(proofRef, from, exitPos, funcNode)
}

func terminatingGuard(stmt ast.Stmt) (*ast.IfStmt, bool, bool) {
	if labeled, ok := stmt.(*ast.LabeledStmt); ok {
		stmt = labeled.Stmt
	}
	ifStmt, ok := stmt.(*ast.IfStmt)
	if !ok || ifStmt == nil || ifStmt.Cond == nil {
		return nil, false, false
	}
	bodyTerminates := blockTerminates(ifStmt.Body)
	if ifStmt.Else == nil {
		if bodyTerminates {
			return ifStmt, false, true
		}
		return nil, false, false
	}
	elseTerminates := blockTerminates(stmtAsBlock(ifStmt.Else))
	if elseTerminates && !bodyTerminates {
		return ifStmt, true, true
	}
	return nil, false, false
}

func statementIndex(list []ast.Stmt, child ast.Node) int {
	for i, candidate := range list {
		if candidate == child {
			return i
		}
	}
	return -1
}

func (c *checker) enclosingFunc(node ast.Node) ast.Node {
	for current := node; current != nil; current = c.parents[current] {
		switch current.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return current
		}
	}
	return nil
}

func objectKey(obj types.Object) string {
	if obj == nil {
		return ""
	}
	return fmt.Sprintf("obj:%p", obj)
}

func isBoolType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	basic, ok := types.Unalias(typ).Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsBoolean != 0
}

func isIntegerType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	basic, ok := types.Unalias(typ).Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsInteger != 0
}

func isUnsignedType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	basic, ok := types.Unalias(typ).Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsUnsigned != 0
}

func blockTerminates(block *ast.BlockStmt) bool {
	if block == nil {
		return false
	}
	for _, stmt := range block.List {
		switch typed := stmt.(type) {
		case *ast.ReturnStmt:
			return true
		case *ast.BranchStmt:
			if typed.Tok == token.BREAK || typed.Tok == token.CONTINUE || typed.Tok == token.GOTO {
				return true
			}
		case *ast.ExprStmt:
			if call, ok := unparen(typed.X).(*ast.CallExpr); ok {
				if id, ok := unparen(call.Fun).(*ast.Ident); ok && id.Name == "panic" {
					return true
				}
			}
		case *ast.BlockStmt:
			if blockTerminates(typed) {
				return true
			}
		case *ast.IfStmt:
			if typed.Else != nil && blockTerminates(typed.Body) && blockTerminates(stmtAsBlock(typed.Else)) {
				return true
			}
		}
	}
	return false
}

func stmtAsBlock(stmt ast.Stmt) *ast.BlockStmt {
	switch typed := stmt.(type) {
	case *ast.BlockStmt:
		return typed
	case *ast.IfStmt:
		return &ast.BlockStmt{List: []ast.Stmt{typed}}
	}
	return nil
}

func (c *checker) isBuiltin(expr ast.Expr, name string) bool {
	id, ok := unparen(expr).(*ast.Ident)
	if !ok || id.Name != name {
		return false
	}
	obj := c.identObject(id)
	if obj == nil {
		return true
	}
	_, ok = obj.(*types.Builtin)
	return ok
}

func (c *checker) intConstant(expr ast.Expr) (int64, bool) {
	expr = unparen(expr)
	if c.pass == nil || c.pass.TypesInfo == nil {
		return 0, false
	}
	tv, ok := c.pass.TypesInfo.Types[expr]
	if !ok || tv.Value == nil {
		return 0, false
	}
	value := tv.Value
	if value.Kind() != constant.Int {
		value = constant.ToInt(value)
		if value.Kind() != constant.Int {
			return 0, false
		}
	}
	return constant.Int64Val(value)
}

func reverseComparison(op token.Token) token.Token {
	switch op {
	case token.LSS:
		return token.GTR
	case token.LEQ:
		return token.GEQ
	case token.GTR:
		return token.LSS
	case token.GEQ:
		return token.LEQ
	default:
		return op
	}
}

func inverseComparison(op token.Token) token.Token {
	switch op {
	case token.EQL:
		return token.NEQ
	case token.NEQ:
		return token.EQL
	case token.LSS:
		return token.GEQ
	case token.LEQ:
		return token.GTR
	case token.GTR:
		return token.LEQ
	case token.GEQ:
		return token.LSS
	default:
		return token.ILLEGAL
	}
}

func (c *checker) identObject(id *ast.Ident) types.Object {
	if id == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Uses[id]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Defs[id]
}

func (c *checker) assignedObject(id *ast.Ident) types.Object {
	if id == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Defs[id]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Uses[id]
}

func unparen(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok || paren == nil {
			return expr
		}
		expr = paren.X
	}
}

type fieldKey struct {
	base  types.Object
	field string
}

func (c *checker) report(stmt *ast.RangeStmt, message string) {
	if c == nil || c.pass == nil || stmt == nil || c.reported[stmt.Pos()] {
		return
	}
	c.reported[stmt.Pos()] = true
	c.pass.Reportf(stmt.Pos(), "%s", message)
}
