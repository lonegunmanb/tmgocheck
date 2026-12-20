// Package urlqueryerr defines a go/analysis rule that flags calls to
// (*net/url.URL).Query on URLs from incoming net/http requests.
//
// URL.Query calls ParseQuery and silently discards any parse error, so
// malformed query parameters are dropped without returning HTTP 400.
package urlqueryerr

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports (*net/url.URL).Query calls on incoming HTTP request URLs.
var Analyzer = &analysis.Analyzer{
	Name:     "urlqueryerr",
	Doc:      "urlqueryerr reports URL.Query calls on incoming HTTP request URLs, which silently discard malformed query parse errors",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type varKind uint8

const (
	kindRequestURL varKind = 1 << iota
	kindQueryMethod
)

type env map[types.Object]varKind

func (e env) clone() env {
	out := make(env, len(e))
	for obj, kind := range e {
		out[obj] = kind
	}
	return out
}

func mergeEnvs(envs ...env) env {
	if len(envs) == 0 {
		return env{}
	}
	out := env{}
	for obj, kind := range envs[0] {
		if kind == 0 {
			continue
		}
		allMatch := true
		for _, other := range envs[1:] {
			if other == nil || other[obj] != kind {
				allMatch = false
				break
			}
		}
		if allMatch {
			out[obj] = kind
		}
	}
	return out
}

type checker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
}

func run(pass *analysis.Pass) (any, error) {
	inspector, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || inspector == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}

	c := &checker{
		pass:     pass,
		reported: make(map[token.Pos]bool),
	}
	inspector.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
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
	filename := c.pass.Fset.Position(file.Pos()).Filename
	return strings.HasSuffix(filename, "_test.go")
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
			c.analyzeBody(typed.Body, env{})
		case *ast.GenDecl:
			c.checkGenDecl(typed)
		}
	}
}

func (c *checker) checkGenDecl(decl *ast.GenDecl) {
	if decl == nil || decl.Tok != token.VAR {
		return
	}
	e := env{}
	for _, spec := range decl.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		for _, value := range valueSpec.Values {
			c.analyzeExpr(value, e)
		}
	}
}

func (c *checker) analyzeFuncLit(lit *ast.FuncLit, parent env) {
	if lit == nil || lit.Body == nil {
		return
	}
	c.analyzeBody(lit.Body, parent.clone())
}

func (c *checker) analyzeBody(body *ast.BlockStmt, e env) env {
	if body == nil {
		return e
	}
	return c.analyzeStmts(body.List, e)
}

func (c *checker) analyzeStmts(stmts []ast.Stmt, e env) env {
	for _, stmt := range stmts {
		e = c.analyzeStmt(stmt, e)
	}
	return e
}

func (c *checker) analyzeStmt(stmt ast.Stmt, e env) env {
	if stmt == nil {
		return e
	}
	switch typed := stmt.(type) {
	case *ast.AssignStmt:
		c.analyzeAssign(typed, e)
	case *ast.DeclStmt:
		c.analyzeDeclStmt(typed, e)
	case *ast.ExprStmt:
		c.analyzeExpr(typed.X, e)
	case *ast.ReturnStmt:
		for _, result := range typed.Results {
			c.analyzeExpr(result, e)
		}
	case *ast.BlockStmt:
		return c.analyzeBody(typed, e)
	case *ast.IfStmt:
		return c.analyzeIf(typed, e)
	case *ast.ForStmt:
		return c.analyzeFor(typed, e)
	case *ast.RangeStmt:
		return c.analyzeRange(typed, e)
	case *ast.SwitchStmt:
		return c.analyzeSwitch(typed, e)
	case *ast.TypeSwitchStmt:
		return c.analyzeTypeSwitch(typed, e)
	case *ast.SelectStmt:
		return c.analyzeSelect(typed, e)
	case *ast.DeferStmt:
		c.analyzeExpr(typed.Call, e)
	case *ast.GoStmt:
		c.analyzeExpr(typed.Call, e)
	case *ast.SendStmt:
		c.analyzeExpr(typed.Chan, e)
		c.analyzeExpr(typed.Value, e)
	case *ast.IncDecStmt:
		c.analyzeExpr(typed.X, e)
	case *ast.LabeledStmt:
		return c.analyzeStmt(typed.Stmt, e)
	}
	return e
}

func (c *checker) analyzeAssign(stmt *ast.AssignStmt, e env) {
	if stmt == nil {
		return
	}
	for _, lhs := range stmt.Lhs {
		c.analyzeExpr(lhs, e)
	}
	for _, rhs := range stmt.Rhs {
		c.analyzeExpr(rhs, e)
	}
	kinds := c.rhsKinds(stmt.Rhs, len(stmt.Lhs), e)
	define := stmt.Tok == token.DEFINE
	for i, lhs := range stmt.Lhs {
		kind := varKind(0)
		if i < len(kinds) {
			kind = kinds[i]
		}
		c.assignLHS(lhs, kind, e, define)
	}
}

func (c *checker) analyzeDeclStmt(stmt *ast.DeclStmt, e env) {
	if stmt == nil {
		return
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		for _, value := range valueSpec.Values {
			c.analyzeExpr(value, e)
		}
		kinds := c.rhsKinds(valueSpec.Values, len(valueSpec.Names), e)
		for i, name := range valueSpec.Names {
			kind := varKind(0)
			if i < len(kinds) {
				kind = kinds[i]
			}
			c.assignLHS(name, kind, e, true)
		}
	}
}

func (c *checker) analyzeIf(stmt *ast.IfStmt, e env) env {
	if stmt == nil {
		return e
	}
	if stmt.Init != nil {
		e = c.analyzeStmt(stmt.Init, e)
	}
	c.analyzeExpr(stmt.Cond, e)

	bodyEnv := c.analyzeBody(stmt.Body, e.clone())
	if stmt.Else == nil {
		return mergeEnvs(e, bodyEnv)
	}
	elseEnv := c.analyzeStmt(stmt.Else, e.clone())
	return mergeEnvs(bodyEnv, elseEnv)
}

func (c *checker) analyzeFor(stmt *ast.ForStmt, e env) env {
	if stmt == nil {
		return e
	}
	if stmt.Init != nil {
		e = c.analyzeStmt(stmt.Init, e)
	}
	c.analyzeExpr(stmt.Cond, e)
	bodyEnv := c.analyzeBody(stmt.Body, e.clone())
	if stmt.Post != nil {
		bodyEnv = c.analyzeStmt(stmt.Post, bodyEnv)
	}
	return mergeEnvs(e, bodyEnv)
}

func (c *checker) analyzeRange(stmt *ast.RangeStmt, e env) env {
	if stmt == nil {
		return e
	}
	c.analyzeExpr(stmt.X, e)
	bodyEnv := e.clone()
	for _, expr := range []ast.Expr{stmt.Key, stmt.Value} {
		if expr != nil {
			c.assignLHS(expr, 0, bodyEnv, stmt.Tok == token.DEFINE)
		}
	}
	bodyEnv = c.analyzeBody(stmt.Body, bodyEnv)
	return mergeEnvs(e, bodyEnv)
}

func (c *checker) analyzeSwitch(stmt *ast.SwitchStmt, e env) env {
	if stmt == nil {
		return e
	}
	if stmt.Init != nil {
		e = c.analyzeStmt(stmt.Init, e)
	}
	c.analyzeExpr(stmt.Tag, e)
	if stmt.Body == nil {
		return e
	}
	return c.analyzeCaseClauses(stmt.Body.List, e)
}

func (c *checker) analyzeTypeSwitch(stmt *ast.TypeSwitchStmt, e env) env {
	if stmt == nil {
		return e
	}
	if stmt.Init != nil {
		e = c.analyzeStmt(stmt.Init, e)
	}
	if stmt.Assign != nil {
		e = c.analyzeStmt(stmt.Assign, e)
	}
	if stmt.Body == nil {
		return e
	}
	return c.analyzeCaseClauses(stmt.Body.List, e)
}

func (c *checker) analyzeCaseClauses(list []ast.Stmt, e env) env {
	exits := make([]env, 0, len(list)+1)
	hasDefault := false
	for _, item := range list {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if clause.List == nil {
			hasDefault = true
		}
		for _, expr := range clause.List {
			c.analyzeExpr(expr, e)
		}
		exits = append(exits, c.analyzeStmts(clause.Body, e.clone()))
	}
	if !hasDefault {
		exits = append(exits, e)
	}
	return mergeEnvs(exits...)
}

func (c *checker) analyzeSelect(stmt *ast.SelectStmt, e env) env {
	if stmt == nil || stmt.Body == nil {
		return e
	}
	exits := make([]env, 0, len(stmt.Body.List))
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		clauseEnv := e.clone()
		if clause.Comm != nil {
			clauseEnv = c.analyzeStmt(clause.Comm, clauseEnv)
		}
		exits = append(exits, c.analyzeStmts(clause.Body, clauseEnv))
	}
	if len(exits) == 0 {
		return e
	}
	return mergeEnvs(exits...)
}

func (c *checker) rhsKinds(rhs []ast.Expr, lhsCount int, e env) []varKind {
	if len(rhs) != lhsCount {
		return nil
	}
	out := make([]varKind, len(rhs))
	for i, expr := range rhs {
		out[i] = c.exprKind(expr, e)
	}
	return out
}

func (c *checker) assignLHS(lhs ast.Expr, kind varKind, e env, define bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || e == nil || lhs == nil {
		return
	}
	ident, ok := unwrapParens(lhs).(*ast.Ident)
	if !ok || ident == nil {
		return
	}
	obj := c.objectForAssign(ident, define)
	if obj == nil || obj.Name() == "_" {
		return
	}
	if kind == 0 {
		delete(e, obj)
		return
	}
	e[obj] = kind
}

func (c *checker) objectForAssign(ident *ast.Ident, define bool) types.Object {
	if ident == nil {
		return nil
	}
	if define {
		if obj := c.pass.TypesInfo.Defs[ident]; obj != nil {
			return obj
		}
		return c.pass.TypesInfo.Uses[ident]
	}
	if obj := c.pass.TypesInfo.Uses[ident]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Defs[ident]
}

func (c *checker) analyzeExpr(expr ast.Expr, e env) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.FuncLit:
			if typed != nil && typed.Body != nil {
				c.analyzeFuncLit(typed, e)
			}
			return false
		case *ast.CallExpr:
			c.checkCall(typed, e)
		}
		return true
	})
}

func (c *checker) checkCall(call *ast.CallExpr, e env) {
	if call == nil || call.Fun == nil {
		return
	}
	switch fun := unwrapParens(call.Fun).(type) {
	case *ast.SelectorExpr:
		c.checkSelectorCall(call, fun, e)
	case *ast.Ident:
		obj := c.objectForIdent(fun)
		if obj == nil || obj.Name() == "_" || len(call.Args) != 0 {
			return
		}
		if e[obj]&kindQueryMethod != 0 {
			c.report(call, nil)
		}
	}
}

func (c *checker) checkSelectorCall(call *ast.CallExpr, selExpr *ast.SelectorExpr, e env) {
	sel := c.selection(selExpr)
	if sel == nil || !isURLQueryMethod(sel.Obj()) {
		return
	}
	sig, ok := sel.Type().(*types.Signature)
	if !ok || sig == nil || sig.Results().Len() != 1 || !isURLValuesType(sig.Results().At(0).Type()) {
		return
	}
	switch sel.Kind() {
	case types.MethodVal:
		if len(call.Args) != 0 || sig.Params().Len() != 0 {
			return
		}
		if c.isRequestURLExpr(selExpr.X, e) {
			c.report(call, selExpr.X)
		}
	case types.MethodExpr:
		if len(call.Args) != 1 || sig.Params().Len() != 1 {
			return
		}
		if c.isRequestURLExpr(call.Args[0], e) {
			c.report(call, call.Args[0])
		}
	}
}

func (c *checker) report(call *ast.CallExpr, receiver ast.Expr) {
	if c == nil || c.pass == nil || call == nil {
		return
	}
	if c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true

	name := ""
	if receiver != nil {
		name = strings.TrimSpace(types.ExprString(unwrapParens(receiver)))
	}
	if name == "" {
		c.pass.Reportf(
			call.Pos(),
			"URL.Query() silently discards malformed query parse errors; use url.ParseQuery(rawQuery) and handle the error",
		)
		return
	}
	c.pass.Reportf(
		call.Pos(),
		"%s.Query() silently discards malformed query parse errors; use url.ParseQuery(%s.RawQuery) and handle the error",
		name,
		name,
	)
}

func (c *checker) exprKind(expr ast.Expr, e env) varKind {
	if expr == nil {
		return 0
	}
	expr = unwrapParens(expr)
	if c.isRequestURLExpr(expr, e) {
		return kindRequestURL
	}
	switch typed := expr.(type) {
	case *ast.Ident:
		if e != nil {
			if obj := c.objectForIdent(typed); obj != nil && obj.Name() != "_" {
				if e[obj]&kindQueryMethod != 0 {
					return kindQueryMethod
				}
			}
		}
	case *ast.SelectorExpr:
		sel := c.selection(typed)
		if sel == nil || sel.Kind() != types.MethodVal || !isURLQueryMethod(sel.Obj()) {
			return 0
		}
		if isZeroArgQuerySignature(sel.Type()) && c.isRequestURLExpr(typed.X, e) {
			return kindQueryMethod
		}
	}
	return 0
}

func (c *checker) isRequestURLExpr(expr ast.Expr, e env) bool {
	if expr == nil {
		return false
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.SelectorExpr:
		if sel := c.selection(typed); sel != nil {
			return sel.Kind() == types.FieldVal && isRequestURLField(sel.Obj())
		}
		if typed.Sel != nil && c.pass != nil && c.pass.TypesInfo != nil {
			return isRequestURLField(c.pass.TypesInfo.Uses[typed.Sel])
		}
		return false
	case *ast.Ident:
		if e == nil {
			return false
		}
		obj := c.objectForIdent(typed)
		return obj != nil && e[obj]&kindRequestURL != 0
	case *ast.StarExpr:
		return c.isRequestURLExpr(typed.X, e)
	default:
		return false
	}
}

func (c *checker) selection(sel *ast.SelectorExpr) *types.Selection {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || sel == nil {
		return nil
	}
	if c.pass.TypesInfo.Selections == nil {
		return nil
	}
	return c.pass.TypesInfo.Selections[sel]
}

func (c *checker) objectForIdent(ident *ast.Ident) types.Object {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || ident == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Uses[ident]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Defs[ident]
}

func isZeroArgQuerySignature(t types.Type) bool {
	sig, ok := t.(*types.Signature)
	if !ok || sig == nil || sig.Params().Len() != 0 || sig.Results().Len() != 1 {
		return false
	}
	return isURLValuesType(sig.Results().At(0).Type())
}

func isURLQueryMethod(obj types.Object) bool {
	fn, ok := obj.(*types.Func)
	if !ok || fn == nil || fn.Name() != "Query" {
		return false
	}
	pkg := fn.Pkg()
	if pkg == nil || pkg.Path() != "net/url" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil {
		return false
	}
	return namedURLType(sig.Recv().Type()) != nil
}

func isRequestURLField(obj types.Object) bool {
	field, ok := obj.(*types.Var)
	if !ok || field == nil || field.Name() != "URL" {
		return false
	}
	pkg := field.Pkg()
	if pkg == nil || pkg.Path() != "net/http" {
		return false
	}
	ptr, ok := types.Unalias(field.Type()).(*types.Pointer)
	if !ok || ptr == nil {
		return false
	}
	return namedURLType(ptr.Elem()) != nil
}

func isURLValuesType(t types.Type) bool {
	if t == nil {
		return false
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == "net/url" && named.Obj().Name() == "Values"
}

func namedURLType(t types.Type) *types.Named {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		if ptr == nil {
			return nil
		}
		t = types.Unalias(ptr.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return nil
	}
	if named.Obj().Pkg().Path() != "net/url" || named.Obj().Name() != "URL" {
		return nil
	}
	return named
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
