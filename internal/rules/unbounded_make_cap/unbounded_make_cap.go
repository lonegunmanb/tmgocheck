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

type status uint8

const (
	statusUnknown status = iota
	statusBounded
	statusUnbounded
)

type flowState struct {
	vars   map[types.Object]status
	fields map[string]status
}

type flowResult struct {
	state  *flowState
	exits  bool
	breaks *flowState
	conts  *flowState
}

type checker struct {
	pass       *analysis.Pass
	reported   map[token.Pos]bool
	fieldRoots map[string]types.Object
}

func run(pass *analysis.Pass) (any, error) {
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	c := &checker{
		pass:       pass,
		reported:   make(map[token.Pos]bool),
		fieldRoots: make(map[string]types.Object),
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
	return strings.HasSuffix(c.pass.Fset.Position(file.Pos()).Filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			c.checkFuncDecl(typed)
		case *ast.GenDecl:
			if typed != nil && typed.Tok == token.VAR {
				for _, spec := range typed.Specs {
					if vs, ok := spec.(*ast.ValueSpec); ok && vs != nil {
						c.walkExprList(vs.Values, newFlowState(), map[types.Object]bool{})
					}
				}
			}
		}
	}
}

func (c *checker) checkFuncDecl(decl *ast.FuncDecl) {
	if decl == nil || decl.Body == nil {
		return
	}
	params := make(map[types.Object]bool)
	st := newFlowState()
	c.addFieldList(decl.Recv, params, st)
	if decl.Type != nil {
		c.addFieldList(decl.Type.Params, params, st)
	}
	c.walkBlock(decl.Body.List, st, params)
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
				st.vars[obj] = statusUnbounded
			}
		}
	}
}

func (c *checker) analyzeFuncLit(lit *ast.FuncLit, st *flowState, params map[types.Object]bool) {
	if lit == nil || lit.Body == nil {
		return
	}
	childParams := cloneParams(params)
	childState := st.clone()
	if lit.Type != nil {
		c.addFieldList(lit.Type.Params, childParams, childState)
	}
	c.walkBlock(lit.Body.List, childState, childParams)
}

func newFlowState() *flowState {
	return &flowState{
		vars:   make(map[types.Object]status),
		fields: make(map[string]status),
	}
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
	for obj, s := range st.vars {
		out.vars[obj] = s
	}
	for key, s := range st.fields {
		out.fields[key] = s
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
	for obj := range a.vars {
		out.vars[obj] = mergeStatus(statusForVar(a, obj, params), statusForVar(b, obj, params))
	}
	for obj := range b.vars {
		if _, ok := out.vars[obj]; !ok {
			out.vars[obj] = mergeStatus(statusForVar(a, obj, params), statusForVar(b, obj, params))
		}
	}
	for key := range a.fields {
		out.fields[key] = mergeStatus(
			c.statusForField(a, key, params),
			c.statusForField(b, key, params),
		)
	}
	for key := range b.fields {
		if _, ok := out.fields[key]; !ok {
			out.fields[key] = mergeStatus(
				c.statusForField(a, key, params),
				c.statusForField(b, key, params),
			)
		}
	}
	return out
}

func (c *checker) joinOptional(a, b *flowState, params map[types.Object]bool) *flowState {
	if a == nil {
		return b.clone()
	}
	if b == nil {
		return a.clone()
	}
	return c.joinStates(a, b, params)
}

func statusForVar(st *flowState, obj types.Object, params map[types.Object]bool) status {
	if st != nil {
		if s, ok := st.vars[obj]; ok {
			return s
		}
	}
	if params[obj] {
		return statusUnbounded
	}
	return statusUnknown
}

func (c *checker) statusForField(st *flowState, key string, params map[types.Object]bool) status {
	if st != nil {
		if s, ok := st.fields[key]; ok {
			return s
		}
	}
	return c.defaultFieldStatus(c.fieldRoots[key], st, params)
}

func (c *checker) defaultFieldStatus(root types.Object, st *flowState, params map[types.Object]bool) status {
	if root == nil {
		return statusUnknown
	}
	if params[root] {
		return statusUnbounded
	}
	if st != nil {
		if s, ok := st.vars[root]; ok && s == statusUnbounded {
			return statusUnbounded
		}
	}
	return statusUnknown
}

func mergeStatus(a, b status) status {
	if a == b {
		return a
	}
	if a == statusUnbounded || b == statusUnbounded {
		return statusUnbounded
	}
	return statusUnknown
}

func (c *checker) walkBlock(stmts []ast.Stmt, st *flowState, params map[types.Object]bool) flowResult {
	cur := st
	if cur == nil {
		cur = newFlowState()
	}
	var breaks, conts *flowState
	for _, stmt := range stmts {
		res := c.walkStmt(stmt, cur, params)
		breaks = c.joinOptional(breaks, res.breaks, params)
		conts = c.joinOptional(conts, res.conts, params)
		if res.exits {
			return flowResult{state: res.state, exits: true, breaks: breaks, conts: conts}
		}
		cur = res.state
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
		c.walkExprList(typed.Results, st, params)
		return flowResult{state: st, exits: true}
	case *ast.BranchStmt:
		return c.walkBranch(typed, st)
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
		c.walkExpr(typed.Call, st, params)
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
		return c.walkStmt(typed.Stmt, st, params)
	default:
		return flowResult{state: st}
	}
}

func (c *checker) walkBranch(stmt *ast.BranchStmt, st *flowState) flowResult {
	if stmt == nil || stmt.Tok == token.FALLTHROUGH {
		return flowResult{state: st}
	}
	switch stmt.Tok {
	case token.BREAK:
		return flowResult{state: st, exits: true, breaks: st.clone()}
	case token.CONTINUE:
		return flowResult{state: st, exits: true, conts: st.clone()}
	default:
		return flowResult{state: st, exits: true}
	}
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
		c.walkExpr(lhs, st, params)
	}
	c.walkExprList(stmt.Rhs, st, params)
	if stmt.Tok != token.ASSIGN && stmt.Tok != token.DEFINE {
		c.applyCompoundAssign(stmt, st, params)
		return st
	}
	if len(stmt.Lhs) != len(stmt.Rhs) {
		for _, lhs := range stmt.Lhs {
			c.assignTarget(lhs, statusUnknown, st, params)
		}
		return st
	}
	statuses := make([]status, len(stmt.Rhs))
	for i, rhs := range stmt.Rhs {
		statuses[i] = c.classify(rhs, st, params)
	}
	for i, lhs := range stmt.Lhs {
		c.assignTarget(lhs, statuses[i], st, params)
	}
	return st
}

func (c *checker) applyCompoundAssign(stmt *ast.AssignStmt, st *flowState, params map[types.Object]bool) {
	if stmt == nil || len(stmt.Lhs) != len(stmt.Rhs) {
		return
	}
	for i := range stmt.Lhs {
		lhsStatus := c.classify(stmt.Lhs[i], st, params)
		rhsStatus := c.classify(stmt.Rhs[i], st, params)
		c.assignTarget(stmt.Lhs[i], combineArith(lhsStatus, rhsStatus), st, params)
	}
}

func (c *checker) assignTarget(lhs ast.Expr, value status, st *flowState, params map[types.Object]bool) {
	if lhs == nil || st == nil {
		return
	}
	lhs = unwrapParens(lhs)
	switch typed := lhs.(type) {
	case *ast.Ident:
		obj := c.objectForIdent(typed)
		if obj == nil || obj.Name() == "_" {
			return
		}
		if _, ok := obj.(*types.Var); !ok {
			return
		}
		st.vars[obj] = value
		c.invalidateFieldRoot(st, obj)
	case *ast.SelectorExpr:
		key, _, ok := c.selectorKey(typed)
		if !ok {
			return
		}
		st.fields[key] = value
		c.invalidateFieldPrefix(st, key+".")
	}
}

func (c *checker) invalidateFieldRoot(st *flowState, root types.Object) {
	if st == nil || root == nil {
		return
	}
	prefix := fmt.Sprintf("v:%p.", root)
	for key := range st.fields {
		if strings.HasPrefix(key, prefix) {
			delete(st.fields, key)
		}
	}
}

func (c *checker) invalidateFieldPrefix(st *flowState, prefix string) {
	if st == nil {
		return
	}
	for key := range st.fields {
		if strings.HasPrefix(key, prefix) {
			delete(st.fields, key)
		}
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
		c.walkExprList(vs.Values, st, params)
		if len(vs.Values) == 0 {
			for _, name := range vs.Names {
				c.assignTarget(name, statusBounded, st, params)
			}
			continue
		}
		if len(vs.Names) != len(vs.Values) {
			for _, name := range vs.Names {
				c.assignTarget(name, statusUnknown, st, params)
			}
			continue
		}
		statuses := make([]status, len(vs.Values))
		for i, value := range vs.Values {
			statuses[i] = c.classify(value, st, params)
		}
		for i, name := range vs.Names {
			c.assignTarget(name, statuses[i], st, params)
		}
	}
	return st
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
	breaks := c.joinOptional(bodyRes.breaks, elseRes.breaks, params)
	conts := c.joinOptional(bodyRes.conts, elseRes.conts, params)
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
	if cond == nil {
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
	op := bin.Op
	var subject ast.Expr
	if c.isTrackable(left) && c.classify(right, st, params) == statusBounded {
		subject = left
	} else if c.isTrackable(right) && c.classify(left, st, params) == statusBounded {
		subject = right
		op = flipCmp(op)
	} else {
		return trueSt, falseSt
	}
	switch op {
	case token.GTR, token.GEQ:
		c.markBounded(subject, falseSt)
	case token.LSS, token.LEQ:
		c.markBounded(subject, trueSt)
	case token.EQL:
		c.markBounded(subject, trueSt)
	case token.NEQ:
		c.markBounded(subject, falseSt)
	}
	return trueSt, falseSt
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

func (c *checker) isTrackable(expr ast.Expr) bool {
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		_, ok := c.objectForIdent(typed).(*types.Var)
		return ok
	case *ast.SelectorExpr:
		_, _, ok := c.selectorKey(typed)
		return ok
	}
	return false
}

func (c *checker) markBounded(expr ast.Expr, st *flowState) {
	if st == nil || expr == nil {
		return
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if obj := c.objectForIdent(typed); obj != nil {
			if v, ok := obj.(*types.Var); ok && v != nil && v.Name() != "_" {
				st.vars[v] = statusBounded
			}
		}
	case *ast.SelectorExpr:
		if key, _, ok := c.selectorKey(typed); ok {
			st.fields[key] = statusBounded
		}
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
	c.walkExpr(stmt.Cond, st, params)
	trueSt, falseSt := c.condStates(stmt.Cond, st, params)
	if stmt.Cond == nil {
		trueSt, falseSt = st.clone(), nil
	}
	first := c.walkLoopBody(stmt.Body, stmt.Post, trueSt, params)
	start := trueSt
	if first.state != nil {
		start = c.joinStates(trueSt, first.state, params)
	}
	second := c.walkLoopBody(stmt.Body, stmt.Post, start, params)
	breaks := c.joinOptional(first.breaks, second.breaks, params)
	after := c.joinOptional(falseSt, breaks, params)
	if after == nil {
		after = st.clone()
	}
	return flowResult{state: after}
}

func (c *checker) walkLoopBody(body *ast.BlockStmt, post ast.Stmt, start *flowState, params map[types.Object]bool) flowResult {
	bodyRes := flowResult{state: start}
	if body != nil {
		bodyRes = c.walkBlock(body.List, start.clone(), params)
	}
	back := c.joinOptional(bodyRes.state, bodyRes.conts, params)
	breaks := bodyRes.breaks
	if back != nil && post != nil {
		postRes := c.walkStmt(post, back, params)
		back = c.joinOptional(postRes.state, postRes.conts, params)
		breaks = c.joinOptional(breaks, postRes.breaks, params)
	}
	return flowResult{state: back, breaks: breaks}
}

func (c *checker) walkRange(stmt *ast.RangeStmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil {
		return flowResult{state: st}
	}
	c.walkExpr(stmt.X, st, params)
	keyStatus := statusBounded
	if isIntegerType(c.pass.TypesInfo.TypeOf(stmt.X)) &&
		c.classify(stmt.X, st, params) == statusUnbounded {
		keyStatus = statusUnbounded
	}
	iterSt := st.clone()
	c.assignRangeVar(stmt.Key, keyStatus, iterSt)
	c.assignRangeVar(stmt.Value, statusUnknown, iterSt)
	first := c.walkRangeBody(stmt.Body, iterSt, params)
	start := iterSt
	if first.state != nil {
		start = c.joinStates(iterSt, first.state, params)
	}
	second := c.walkRangeBody(stmt.Body, start, params)
	breaks := c.joinOptional(first.breaks, second.breaks, params)
	back := c.joinOptional(first.state, second.state, params)
	after := c.joinStates(st, breaks, params)
	after = c.joinOptional(after, back, params)
	return flowResult{state: after}
}

func (c *checker) walkRangeBody(body *ast.BlockStmt, start *flowState, params map[types.Object]bool) flowResult {
	if body == nil {
		return flowResult{state: start}
	}
	res := c.walkBlock(body.List, start.clone(), params)
	back := c.joinOptional(res.state, res.conts, params)
	return flowResult{state: back, breaks: res.breaks}
}

func (c *checker) assignRangeVar(expr ast.Expr, value status, st *flowState) {
	if expr == nil {
		return
	}
	if id, ok := unwrapParens(expr).(*ast.Ident); ok && id.Name != "_" {
		c.assignTarget(id, value, st, nil)
	}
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
	after := base.clone()
	hasDefault := false
	var conts *flowState
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			clause, ok := item.(*ast.CaseClause)
			if !ok || clause == nil {
				continue
			}
			if clause.List == nil {
				hasDefault = true
			}
			c.walkExprList(clause.List, base, params)
			res := c.walkBlock(clause.Body, base.clone(), params)
			after = c.joinOptional(after, res.breaks, params)
			if !res.exits {
				after = c.joinOptional(after, res.state, params)
			}
			conts = c.joinOptional(conts, res.conts, params)
		}
	}
	if !hasDefault {
		after = c.joinOptional(after, base, params)
	}
	if after == nil {
		after = base.clone()
	}
	return flowResult{state: after, conts: conts}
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
	c.walkStmt(stmt.Assign, st, params)
	base := st.clone()
	after := base.clone()
	var conts *flowState
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			clause, ok := item.(*ast.CaseClause)
			if !ok || clause == nil {
				continue
			}
			res := c.walkBlock(clause.Body, base.clone(), params)
			after = c.joinOptional(after, res.breaks, params)
			if !res.exits {
				after = c.joinOptional(after, res.state, params)
			}
			conts = c.joinOptional(conts, res.conts, params)
		}
	}
	if after == nil {
		after = base.clone()
	}
	return flowResult{state: after, conts: conts}
}

func (c *checker) walkSelect(stmt *ast.SelectStmt, st *flowState, params map[types.Object]bool) flowResult {
	if stmt == nil {
		return flowResult{state: st}
	}
	base := st.clone()
	after := base.clone()
	var conts *flowState
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			clause, ok := item.(*ast.CommClause)
			if !ok || clause == nil {
				continue
			}
			if clause.Comm != nil {
				c.walkStmt(clause.Comm, base, params)
			}
			res := c.walkBlock(clause.Body, base.clone(), params)
			after = c.joinOptional(after, res.breaks, params)
			if !res.exits {
				after = c.joinOptional(after, res.state, params)
			}
			conts = c.joinOptional(conts, res.conts, params)
		}
	}
	return flowResult{state: after, conts: conts}
}

func (c *checker) walkExpr(expr ast.Expr, st *flowState, params map[types.Object]bool) {
	if expr == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	ast.Inspect(expr, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		switch typed := node.(type) {
		case *ast.FuncLit:
			c.analyzeFuncLit(typed, st, params)
			return false
		case *ast.CallExpr:
			c.checkMake(typed, st, params)
		}
		return true
	})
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
	if resultType == nil {
		return
	}
	if _, ok := types.Unalias(resultType).Underlying().(*types.Slice); !ok {
		return
	}
	var parts []string
	if c.classify(call.Args[1], st, params) == statusUnbounded {
		parts = append(parts, "length "+types.ExprString(call.Args[1]))
	}
	if len(call.Args) == 3 && c.classify(call.Args[2], st, params) == statusUnbounded {
		parts = append(parts, "capacity "+types.ExprString(call.Args[2]))
	}
	if len(parts) == 0 {
		return
	}
	c.report(call, strings.Join(parts, " and "))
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

func (c *checker) classify(expr ast.Expr, st *flowState, params map[types.Object]bool) status {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return statusUnknown
	}
	expr = unwrapParens(expr)
	if c.isConstant(expr) {
		return statusBounded
	}
	switch typed := expr.(type) {
	case *ast.Ident:
		return c.classifyIdent(typed, st, params)
	case *ast.SelectorExpr:
		return c.classifySelector(typed, st, params)
	case *ast.UnaryExpr:
		if typed.Op == token.AND {
			return statusUnknown
		}
		return c.classify(typed.X, st, params)
	case *ast.StarExpr:
		return c.classify(typed.X, st, params)
	case *ast.BinaryExpr:
		return c.classifyBinary(typed, st, params)
	case *ast.CallExpr:
		return c.classifyCall(typed, st, params)
	}
	return statusUnknown
}

func (c *checker) isConstant(expr ast.Expr) bool {
	if expr == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil {
		return true
	}
	if id, ok := expr.(*ast.Ident); ok {
		if _, ok := c.objectForIdent(id).(*types.Const); ok {
			return true
		}
	}
	return false
}

func (c *checker) classifyIdent(id *ast.Ident, st *flowState, params map[types.Object]bool) status {
	if id == nil {
		return statusUnknown
	}
	obj := c.objectForIdent(id)
	if obj == nil {
		return statusUnknown
	}
	if _, ok := obj.(*types.Const); ok {
		return statusBounded
	}
	if _, ok := obj.(*types.Var); !ok {
		return statusUnknown
	}
	return statusForVar(st, obj, params)
}

func (c *checker) classifySelector(sel *ast.SelectorExpr, st *flowState, params map[types.Object]bool) status {
	key, root, ok := c.selectorKey(sel)
	if !ok {
		return statusUnknown
	}
	if st != nil {
		if s, exists := st.fields[key]; exists {
			return s
		}
	}
	return c.defaultFieldStatus(root, st, params)
}

func (c *checker) classifyBinary(bin *ast.BinaryExpr, st *flowState, params map[types.Object]bool) status {
	if bin == nil {
		return statusUnknown
	}
	switch bin.Op {
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ, token.LAND, token.LOR:
		return statusUnknown
	}
	l := c.classify(bin.X, st, params)
	r := c.classify(bin.Y, st, params)
	switch bin.Op {
	case token.ADD, token.SUB, token.MUL, token.QUO, token.OR, token.XOR, token.AND_NOT:
		if bin.Op == token.MUL && (c.isZeroConst(bin.X) || c.isZeroConst(bin.Y)) {
			return statusBounded
		}
		return combineArith(l, r)
	case token.REM:
		if l == statusBounded || r == statusBounded {
			return statusBounded
		}
		if l == statusUnbounded || r == statusUnbounded {
			return statusUnbounded
		}
		return statusUnknown
	case token.AND:
		if c.isNonNegativeConst(bin.X) || c.isNonNegativeConst(bin.Y) {
			return statusBounded
		}
		return combineArith(l, r)
	case token.SHL:
		if c.isZeroConst(bin.Y) {
			return l
		}
		return combineArith(l, r)
	case token.SHR:
		if l == statusBounded {
			return statusBounded
		}
		if l == statusUnbounded && r == statusBounded {
			return statusUnbounded
		}
		return statusUnknown
	}
	return statusUnknown
}

func combineArith(a, b status) status {
	if a == statusUnbounded || b == statusUnbounded {
		return statusUnbounded
	}
	if a == statusBounded && b == statusBounded {
		return statusBounded
	}
	return statusUnknown
}

func (c *checker) constSign(expr ast.Expr) (int, bool) {
	if expr == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return 0, false
	}
	tv, ok := c.pass.TypesInfo.Types[unwrapParens(expr)]
	if !ok || tv.Value == nil {
		return 0, false
	}
	return constant.Sign(constant.ToInt(tv.Value)), true
}

func (c *checker) isZeroConst(expr ast.Expr) bool {
	sign, ok := c.constSign(expr)
	return ok && sign == 0
}

func (c *checker) isNonNegativeConst(expr ast.Expr) bool {
	sign, ok := c.constSign(expr)
	return ok && sign >= 0
}

func (c *checker) classifyCall(call *ast.CallExpr, st *flowState, params map[types.Object]bool) status {
	if call == nil || call.Fun == nil || call.Ellipsis.IsValid() {
		return statusUnknown
	}
	fun := unwrapParens(call.Fun)
	if id, ok := fun.(*ast.Ident); ok && id != nil && c.pass != nil && c.pass.TypesInfo != nil {
		if obj := c.pass.TypesInfo.Uses[id]; obj != nil {
			if builtin, ok := obj.(*types.Builtin); ok && builtin != nil {
				switch builtin.Name() {
				case "len", "cap":
					return statusBounded
				case "min":
					return c.classifyMin(call.Args, st, params)
				case "max":
					return c.classifyMax(call.Args, st, params)
				default:
					return statusUnknown
				}
			}
		}
	}
	if c.pass != nil && c.pass.TypesInfo != nil {
		if tv, ok := c.pass.TypesInfo.Types[fun]; ok && tv.IsType() {
			return c.classifyConversion(call, st, params)
		}
	}
	return statusUnknown
}

func (c *checker) classifyConversion(call *ast.CallExpr, st *flowState, params map[types.Object]bool) status {
	if len(call.Args) != 1 {
		return statusUnknown
	}
	target := c.pass.TypesInfo.TypeOf(call)
	if !isIntegerType(target) {
		return statusUnknown
	}
	if b, ok := types.Unalias(target).Underlying().(*types.Basic); ok {
		switch b.Kind() {
		case types.Int8, types.Uint8, types.Int16, types.Uint16:
			return statusBounded
		}
	}
	return c.classify(call.Args[0], st, params)
}

func (c *checker) classifyMin(args []ast.Expr, st *flowState, params map[types.Object]bool) status {
	if len(args) == 0 {
		return statusUnknown
	}
	anyBounded := false
	anyUnbounded := false
	for _, arg := range args {
		s := c.classify(arg, st, params)
		if s == statusBounded {
			anyBounded = true
		}
		if s == statusUnbounded {
			anyUnbounded = true
		}
	}
	if anyBounded {
		return statusBounded
	}
	if anyUnbounded {
		return statusUnbounded
	}
	return statusUnknown
}

func (c *checker) classifyMax(args []ast.Expr, st *flowState, params map[types.Object]bool) status {
	if len(args) == 0 {
		return statusUnknown
	}
	allBounded := true
	anyUnbounded := false
	for _, arg := range args {
		s := c.classify(arg, st, params)
		if s != statusBounded {
			allBounded = false
		}
		if s == statusUnbounded {
			anyUnbounded = true
		}
	}
	if allBounded {
		return statusBounded
	}
	if anyUnbounded {
		return statusUnbounded
	}
	return statusUnknown
}

func isIntegerType(t types.Type) bool {
	if t == nil {
		return false
	}
	if b, ok := types.Unalias(t).Underlying().(*types.Basic); ok {
		return b.Info()&types.IsInteger != 0
	}
	return false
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

func (c *checker) fieldObject(sel *ast.SelectorExpr) *types.Var {
	if sel == nil || sel.Sel == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	if obj, ok := c.pass.TypesInfo.Uses[sel.Sel].(*types.Var); ok && obj != nil {
		return obj
	}
	if selection := c.pass.TypesInfo.Selections[sel]; selection != nil && selection.Kind() == types.FieldVal {
		if obj, ok := selection.Obj().(*types.Var); ok {
			return obj
		}
	}
	return nil
}

func (c *checker) selectorKey(expr ast.Expr) (string, types.Object, bool) {
	expr = unwrapParens(expr)
	var fields []*types.Var
	cur := expr
	for {
		cur = unwrapParens(cur)
		if star, ok := cur.(*ast.StarExpr); ok {
			cur = unwrapParens(star.X)
			continue
		}
		sel, ok := cur.(*ast.SelectorExpr)
		if !ok {
			break
		}
		field := c.fieldObject(sel)
		if field == nil {
			return "", nil, false
		}
		fields = append(fields, field)
		cur = unwrapParens(sel.X)
	}
	for {
		star, ok := cur.(*ast.StarExpr)
		if !ok {
			break
		}
		cur = unwrapParens(star.X)
	}
	ident, ok := cur.(*ast.Ident)
	if !ok || ident == nil || len(fields) == 0 {
		return "", nil, false
	}
	root, ok := c.objectForIdent(ident).(*types.Var)
	if !ok || root == nil {
		return "", nil, false
	}
	key := fmt.Sprintf("v:%p", root)
	for i := len(fields) - 1; i >= 0; i-- {
		key += fmt.Sprintf(".%p", fields[i])
	}
	if c.fieldRoots != nil {
		c.fieldRoots[key] = root
	}
	return key, root, true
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
