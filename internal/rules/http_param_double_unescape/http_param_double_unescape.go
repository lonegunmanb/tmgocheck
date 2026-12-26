// Package http_param_double_unescape defines a go/analysis rule that flags
// calls to url.PathUnescape or url.QueryUnescape on HTTP/URL values that are
// already percent-decoded.
//
// Decoding an already percent-decoded parameter corrupts legitimate literal
// percent sequences (such as "%25" or "%20" in user data) and can introduce
// path traversal or authorization bypass bugs.
package http_param_double_unescape

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports calls to url.PathUnescape or url.QueryUnescape on already
// percent-decoded HTTP/URL values.
var Analyzer = &analysis.Analyzer{
	Name: "http_param_double_unescape",
	Doc: "http_param_double_unescape reports calls to url.PathUnescape or url.QueryUnescape on HTTP/URL values " +
		"that are already percent-decoded (chi.URLParam, (*http.Request).PathValue, (*url.URL).Path, url.Values.Get); " +
		"tests and generated files are ignored",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

const (
	sourceChiURLParam       = "chi.URLParam"
	sourceRequestPathValue  = "(*http.Request).PathValue"
	sourceURLPath           = "(*url.URL).Path"
	sourceURLValuesGet      = "url.Values.Get"
	maxLoopAnalysisPasses   = 2
	netHTTPPackagePath      = "net/http"
	netURLPackagePath       = "net/url"
	stringsPackagePath      = "strings"
	chiRootPackagePath      = "github.com/go-chi/chi"
	chiVersionedPathSegment = "/chi/v"
)

type env map[types.Object]string

func (e env) clone() env {
	if e == nil {
		return nil
	}
	out := make(env, len(e))
	for obj, src := range e {
		out[obj] = src
	}
	return out
}

func envEqual(a, b env) bool {
	if len(a) != len(b) {
		return false
	}
	for obj, src := range a {
		if b[obj] != src {
			return false
		}
	}
	return true
}

func mergeEnvs(envs ...env) env {
	var out env
	for _, current := range envs {
		if current == nil {
			continue
		}
		if out == nil {
			out = make(env, len(current))
		}
		for obj, src := range current {
			if src == "" {
				continue
			}
			existing, ok := out[obj]
			if !ok || src < existing {
				out[obj] = src
			}
		}
	}
	return out
}

type checker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
}

func run(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil {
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
	if c == nil || c.pass == nil || c.pass.Fset == nil {
		return true
	}
	filename := c.pass.Fset.PositionFor(file.Pos(), false).Filename
	return strings.HasSuffix(filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			if typed != nil && typed.Body != nil {
				c.analyzeBody(typed.Body, env{})
			}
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

func (c *checker) analyzeBody(body *ast.BlockStmt, e env) env {
	if body == nil || e == nil {
		return e
	}
	return c.analyzeStmts(body.List, e)
}

func (c *checker) analyzeStmts(stmts []ast.Stmt, e env) env {
	for _, stmt := range stmts {
		if e == nil {
			return nil
		}
		e = c.analyzeStmt(stmt, e)
	}
	return e
}

func (c *checker) analyzeStmt(stmt ast.Stmt, e env) env {
	if stmt == nil || e == nil {
		return e
	}
	switch typed := stmt.(type) {
	case *ast.AssignStmt:
		c.analyzeAssign(typed, e)
		return e
	case *ast.DeclStmt:
		c.analyzeDeclStmt(typed, e)
		return e
	case *ast.ExprStmt:
		c.analyzeExpr(typed.X, e)
		if c.isBuiltinPanicCall(typed.X) {
			return nil
		}
		return e
	case *ast.ReturnStmt:
		for _, result := range typed.Results {
			c.analyzeExpr(result, e)
		}
		return nil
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
	case *ast.LabeledStmt:
		return c.analyzeStmt(typed.Stmt, e)
	default:
		c.analyzeSimpleStmt(typed, e)
		return e
	}
}

func (c *checker) analyzeSimpleStmt(stmt ast.Stmt, e env) {
	switch typed := stmt.(type) {
	case *ast.DeferStmt:
		c.analyzeExpr(typed.Call, e)
	case *ast.GoStmt:
		c.analyzeExpr(typed.Call, e)
	case *ast.SendStmt:
		c.analyzeExpr(typed.Chan, e)
		c.analyzeExpr(typed.Value, e)
	case *ast.IncDecStmt:
		c.analyzeExpr(typed.X, e)
	}
}

func (c *checker) analyzeAssign(stmt *ast.AssignStmt, e env) {
	if stmt == nil || e == nil {
		return
	}
	for _, lhs := range stmt.Lhs {
		if _, ok := unwrapParens(lhs).(*ast.Ident); !ok {
			c.analyzeExpr(lhs, e)
		}
	}
	for _, rhs := range stmt.Rhs {
		c.analyzeExpr(rhs, e)
	}
	define := stmt.Tok == token.DEFINE
	if len(stmt.Lhs) != len(stmt.Rhs) {
		for _, lhs := range stmt.Lhs {
			c.assignLHS(lhs, "", e, define, false)
		}
		return
	}
	sources := make([]string, len(stmt.Rhs))
	for i, rhs := range stmt.Rhs {
		sources[i] = c.decodedSource(rhs, e)
	}
	addAssign := stmt.Tok == token.ADD_ASSIGN
	for i, lhs := range stmt.Lhs {
		c.assignLHS(lhs, sources[i], e, define, addAssign)
	}
}

func (c *checker) analyzeDeclStmt(stmt *ast.DeclStmt, e env) {
	if stmt == nil || e == nil {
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
		if len(valueSpec.Names) != len(valueSpec.Values) {
			for _, name := range valueSpec.Names {
				c.assignLHS(name, "", e, true, false)
			}
			continue
		}
		sources := make([]string, len(valueSpec.Values))
		for i, value := range valueSpec.Values {
			sources[i] = c.decodedSource(value, e)
		}
		for i, name := range valueSpec.Names {
			c.assignLHS(name, sources[i], e, true, false)
		}
	}
}

func (c *checker) assignLHS(lhs ast.Expr, src string, e env, define, addAssign bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || e == nil || lhs == nil {
		return
	}
	ident, ok := unwrapParens(lhs).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" {
		return
	}
	obj := c.objectForAssign(ident, define)
	if obj == nil || obj.Name() == "_" {
		return
	}
	if addAssign {
		if src != "" && e[obj] == "" {
			e[obj] = src
		}
		return
	}
	if src == "" {
		delete(e, obj)
		return
	}
	e[obj] = src
}

func (c *checker) objectForAssign(ident *ast.Ident, define bool) types.Object {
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

func (c *checker) analyzeIf(stmt *ast.IfStmt, e env) env {
	if stmt == nil || e == nil {
		return e
	}
	if stmt.Init != nil {
		e = c.analyzeStmt(stmt.Init, e)
		if e == nil {
			return nil
		}
	}
	c.analyzeExpr(stmt.Cond, e)

	thenEnv := c.analyzeBody(stmt.Body, e.clone())
	var elseEnv env
	if stmt.Else == nil {
		elseEnv = e.clone()
	} else {
		elseEnv = c.analyzeStmt(stmt.Else, e.clone())
	}
	return mergeEnvs(thenEnv, elseEnv)
}

func (c *checker) analyzeFor(stmt *ast.ForStmt, e env) env {
	if stmt == nil || e == nil {
		return e
	}
	if stmt.Init != nil {
		e = c.analyzeStmt(stmt.Init, e)
		if e == nil {
			return nil
		}
	}
	loopEnv := e.clone()
	for range maxLoopAnalysisPasses {
		c.analyzeExpr(stmt.Cond, loopEnv)
		bodyEnv := c.analyzeBody(stmt.Body, loopEnv.clone())
		if stmt.Post != nil && bodyEnv != nil {
			bodyEnv = c.analyzeStmt(stmt.Post, bodyEnv)
		}
		nextEnv := mergeEnvs(loopEnv, bodyEnv)
		if envEqual(loopEnv, nextEnv) {
			break
		}
		loopEnv = nextEnv
	}
	return loopEnv
}

func (c *checker) analyzeRange(stmt *ast.RangeStmt, e env) env {
	if stmt == nil || e == nil {
		return e
	}
	c.analyzeExpr(stmt.X, e)
	loopEnv := e.clone()
	define := stmt.Tok == token.DEFINE
	for range maxLoopAnalysisPasses {
		bodyEnv := loopEnv.clone()
		if stmt.Key != nil {
			c.assignLHS(stmt.Key, "", bodyEnv, define, false)
		}
		if stmt.Value != nil {
			c.assignLHS(stmt.Value, "", bodyEnv, define, false)
		}
		bodyEnv = c.analyzeBody(stmt.Body, bodyEnv)
		nextEnv := mergeEnvs(loopEnv, bodyEnv)
		if envEqual(loopEnv, nextEnv) {
			break
		}
		loopEnv = nextEnv
	}
	return loopEnv
}

func (c *checker) analyzeSwitch(stmt *ast.SwitchStmt, e env) env {
	if stmt == nil || e == nil {
		return e
	}
	if stmt.Init != nil {
		e = c.analyzeStmt(stmt.Init, e)
		if e == nil {
			return nil
		}
	}
	c.analyzeExpr(stmt.Tag, e)
	if stmt.Body == nil {
		return e
	}
	return c.analyzeCaseClauses(stmt.Body.List, e)
}

func (c *checker) analyzeTypeSwitch(stmt *ast.TypeSwitchStmt, e env) env {
	if stmt == nil || e == nil {
		return e
	}
	if stmt.Init != nil {
		e = c.analyzeStmt(stmt.Init, e)
		if e == nil {
			return nil
		}
	}
	if stmt.Assign != nil {
		e = c.analyzeStmt(stmt.Assign, e)
		if e == nil {
			return nil
		}
	}
	if stmt.Body == nil {
		return e
	}
	return c.analyzeCaseClauses(stmt.Body.List, e)
}

func (c *checker) analyzeCaseClauses(list []ast.Stmt, e env) env {
	exits := make([]env, 0, len(list)+1)
	hasDefault := false
	var fallthroughEnv env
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
		clauseEnv := mergeEnvs(e.clone(), fallthroughEnv)
		fallthroughEnv = nil
		outEnv := c.analyzeStmts(clause.Body, clauseEnv)
		if endsWithFallthrough(clause.Body) {
			fallthroughEnv = outEnv
			continue
		}
		exits = append(exits, outEnv)
	}
	if !hasDefault {
		exits = append(exits, e.clone())
	}
	return mergeEnvs(exits...)
}

func endsWithFallthrough(stmts []ast.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	branch, ok := stmts[len(stmts)-1].(*ast.BranchStmt)
	return ok && branch != nil && branch.Tok == token.FALLTHROUGH
}

func (c *checker) analyzeSelect(stmt *ast.SelectStmt, e env) env {
	if stmt == nil || e == nil || stmt.Body == nil {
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

func (c *checker) analyzeExpr(expr ast.Expr, e env) {
	if expr == nil || e == nil {
		return
	}
	ast.Inspect(expr, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.FuncLit:
			if typed != nil && typed.Body != nil {
				c.analyzeBody(typed.Body, e.clone())
			}
			return false
		case *ast.CallExpr:
			c.checkCall(typed, e)
		}
		return true
	})
}

func (c *checker) checkCall(call *ast.CallExpr, e env) {
	if call == nil || len(call.Args) != 1 {
		return
	}
	sinkName := c.unescapeSinkName(call.Fun)
	if sinkName == "" {
		return
	}
	src := c.decodedSource(call.Args[0], e)
	if src == "" {
		return
	}
	c.report(call, sinkName, src)
}

func (c *checker) report(call *ast.CallExpr, sinkName, src string) {
	if c == nil || c.pass == nil || call == nil {
		return
	}
	if c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(
		call.Pos(),
		"%s called on already percent-decoded value from %s; use the value directly or decode from a raw URL/request source",
		sinkName,
		src,
	)
}

func (c *checker) unescapeSinkName(fun ast.Expr) string {
	fn := c.calleeFunc(fun)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != netURLPackagePath {
		return ""
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() != nil {
		return ""
	}
	switch fn.Name() {
	case "PathUnescape":
		return "url.PathUnescape"
	case "QueryUnescape":
		return "url.QueryUnescape"
	default:
		return ""
	}
}

func (c *checker) decodedSource(expr ast.Expr, e env) string {
	if expr == nil {
		return ""
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		if e == nil {
			return ""
		}
		obj := c.objectForIdent(typed)
		if obj == nil {
			return ""
		}
		return e[obj]
	case *ast.SelectorExpr:
		if c.isURLPathSelector(typed) {
			return sourceURLPath
		}
		return ""
	case *ast.CallExpr:
		return c.decodedSourceFromCall(typed, e)
	default:
		return ""
	}
}

func (c *checker) decodedSourceFromCall(call *ast.CallExpr, e env) string {
	if call == nil || call.Fun == nil {
		return ""
	}
	if c.isStringTrimSpaceCall(call) && len(call.Args) == 1 {
		return c.decodedSource(call.Args[0], e)
	}
	if c.isStringConversion(call) && len(call.Args) == 1 {
		return c.decodedSource(call.Args[0], e)
	}
	if c.isChiURLParamCall(call) {
		return sourceChiURLParam
	}
	if c.isRequestPathValueCall(call) {
		return sourceRequestPathValue
	}
	if c.isURLValuesGetCall(call) {
		return sourceURLValuesGet
	}
	return ""
}

func (c *checker) isStringTrimSpaceCall(call *ast.CallExpr) bool {
	fn := c.calleeFunc(call.Fun)
	if fn == nil || fn.Name() != "TrimSpace" || fn.Pkg() == nil || fn.Pkg().Path() != stringsPackagePath {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig != nil && sig.Recv() == nil && sig.Params().Len() == 1 && sig.Results().Len() == 1
}

func (c *checker) isStringConversion(call *ast.CallExpr) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return false
	}
	tv, ok := c.pass.TypesInfo.Types[call.Fun]
	if !ok || !tv.IsType() {
		return false
	}
	return isStringType(tv.Type)
}

func (c *checker) isChiURLParamCall(call *ast.CallExpr) bool {
	if len(call.Args) != 2 {
		return false
	}
	fn := c.calleeFunc(call.Fun)
	if fn == nil || fn.Name() != "URLParam" || !isChiPackage(fn.Pkg()) {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() != nil || sig.Params().Len() != 2 || sig.Results().Len() != 1 {
		return false
	}
	return isHTTPRequestPointer(sig.Params().At(0).Type()) &&
		isStringType(sig.Params().At(1).Type()) &&
		isStringType(sig.Results().At(0).Type())
}

func (c *checker) isRequestPathValueCall(call *ast.CallExpr) bool {
	selExpr, ok := unwrapParens(call.Fun).(*ast.SelectorExpr)
	if !ok || selExpr == nil {
		return false
	}
	sel := c.selection(selExpr)
	if sel == nil {
		return false
	}
	fn, ok := sel.Obj().(*types.Func)
	if !ok || fn == nil || fn.Name() != "PathValue" || fn.Pkg() == nil || fn.Pkg().Path() != netHTTPPackagePath {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil || !isHTTPRequestType(sig.Recv().Type()) {
		return false
	}
	if sig.Params().Len() != 1 || sig.Results().Len() != 1 {
		return false
	}
	switch sel.Kind() {
	case types.MethodVal:
		return len(call.Args) == 1
	case types.MethodExpr:
		return len(call.Args) == 2
	default:
		return false
	}
}

func (c *checker) isURLValuesGetCall(call *ast.CallExpr) bool {
	selExpr, ok := unwrapParens(call.Fun).(*ast.SelectorExpr)
	if !ok || selExpr == nil {
		return false
	}
	sel := c.selection(selExpr)
	if sel == nil {
		return false
	}
	fn, ok := sel.Obj().(*types.Func)
	if !ok || fn == nil || fn.Name() != "Get" || fn.Pkg() == nil || fn.Pkg().Path() != netURLPackagePath {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil || !isURLValuesType(sig.Recv().Type()) {
		return false
	}
	if sig.Params().Len() != 1 || sig.Results().Len() != 1 {
		return false
	}
	switch sel.Kind() {
	case types.MethodVal:
		return len(call.Args) == 1
	case types.MethodExpr:
		return len(call.Args) == 2
	default:
		return false
	}
}

func (c *checker) isURLPathSelector(selExpr *ast.SelectorExpr) bool {
	if selExpr == nil || selExpr.Sel == nil || selExpr.Sel.Name != "Path" {
		return false
	}
	if sel := c.selection(selExpr); sel != nil {
		return sel.Kind() == types.FieldVal && isURLPathField(sel.Obj())
	}
	if c.pass != nil && c.pass.TypesInfo != nil {
		return isURLPathField(c.pass.TypesInfo.Uses[selExpr.Sel])
	}
	return false
}

func (c *checker) isBuiltinPanicCall(expr ast.Expr) bool {
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil {
		return false
	}
	ident, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || ident == nil || ident.Name != "panic" {
		return false
	}
	builtin, ok := c.objectForIdent(ident).(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == "panic"
}

func (c *checker) calleeFunc(fun ast.Expr) *types.Func {
	if fun == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	switch typed := unwrapParens(fun).(type) {
	case *ast.Ident:
		fn, _ := c.pass.TypesInfo.Uses[typed].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if sel := c.selection(typed); sel != nil {
			fn, _ := sel.Obj().(*types.Func)
			return fn
		}
		if typed.Sel != nil {
			fn, _ := c.pass.TypesInfo.Uses[typed.Sel].(*types.Func)
			return fn
		}
	}
	return nil
}

func (c *checker) selection(sel *ast.SelectorExpr) *types.Selection {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || c.pass.TypesInfo.Selections == nil || sel == nil {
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

func isChiPackage(pkg *types.Package) bool {
	if pkg == nil {
		return false
	}
	if pkg.Name() == "chi" {
		return true
	}
	path := pkg.Path()
	return path == chiRootPackagePath ||
		strings.HasPrefix(path, chiRootPackagePath+"/") ||
		strings.HasSuffix(path, "/chi") ||
		strings.Contains(path, chiVersionedPathSegment)
}

func isURLPathField(obj types.Object) bool {
	field, ok := obj.(*types.Var)
	if !ok || field == nil || !field.IsField() || field.Name() != "Path" {
		return false
	}
	return field.Pkg() != nil && field.Pkg().Path() == netURLPackagePath && isStringType(field.Type())
}

func isHTTPRequestPointer(t types.Type) bool {
	if t == nil {
		return false
	}
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok || ptr == nil {
		return false
	}
	return isNamedType(ptr.Elem(), netHTTPPackagePath, "Request")
}

func isHTTPRequestType(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok && ptr != nil {
		t = ptr.Elem()
	}
	return isNamedType(t, netHTTPPackagePath, "Request")
}

func isURLValuesType(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok && ptr != nil {
		t = ptr.Elem()
	}
	return isNamedType(t, netURLPackagePath, "Values")
}

func isNamedType(t types.Type, pkgPath, name string) bool {
	if t == nil {
		return false
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named != nil && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == pkgPath && named.Obj().Name() == name
}

func isStringType(t types.Type) bool {
	if t == nil {
		return false
	}
	basic, ok := types.Unalias(t).Underlying().(*types.Basic)
	return ok && basic != nil && basic.Kind() == types.String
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
