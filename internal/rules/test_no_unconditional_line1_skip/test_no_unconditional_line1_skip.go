// Package test_no_unconditional_line1_skip defines a go/analysis rule that
// flags tests whose first substantive statement unconditionally skips the test.
package test_no_unconditional_line1_skip

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports Test functions and t.Run subtests whose first substantive
// statement unconditionally calls Skip, Skipf, or SkipNow.
var Analyzer = &analysis.Analyzer{
	Name:     "test_no_unconditional_line1_skip",
	Doc:      "test_no_unconditional_line1_skip reports Test functions and t.Run subtests whose first substantive statement unconditionally calls t.Skip, t.Skipf, or t.SkipNow",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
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
	return !c.isPhysicalTestFile(file.Pos())
}

func (c *checker) isPhysicalTestFile(pos token.Pos) bool {
	if c == nil || c.pass == nil || c.pass.Fset == nil {
		return false
	}
	return strings.HasSuffix(c.pass.Fset.PositionFor(pos, false).Filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncDecl:
			c.checkFuncDecl(n)
		case *ast.CallExpr:
			c.checkRunCall(n)
		}
		return true
	})
}

func (c *checker) checkFuncDecl(fn *ast.FuncDecl) {
	if fn == nil || fn.Body == nil || fn.Recv != nil || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	if !isGoTestName(fn.Name.Name) {
		return
	}
	obj, ok := c.pass.TypesInfo.Defs[fn.Name].(*types.Func)
	if !ok || obj == nil {
		return
	}
	sig, ok := obj.Type().(*types.Signature)
	if !ok || sig == nil || !isTestFunctionSignature(sig) {
		return
	}
	name := sig.Params().At(0).Name()
	if name == "" || name == "_" {
		return
	}
	c.checkBody(fn.Body, name, "test function "+fn.Name.Name)
}

func isTestFunctionSignature(sig *types.Signature) bool {
	if sig == nil || sig.Recv() != nil || sig.Variadic() {
		return false
	}
	if sig.TypeParams() != nil && sig.TypeParams().Len() > 0 {
		return false
	}
	if sig.Params().Len() != 1 || sig.Results().Len() != 0 {
		return false
	}
	return isTestingT(sig.Params().At(0).Type())
}

func isGoTestName(name string) bool {
	const prefix = "Test"
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	rest := name[len(prefix):]
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsLower(r)
}

func isTestingT(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	ptr, ok := typ.(*types.Pointer)
	if !ok || ptr == nil {
		return false
	}
	elem := types.Unalias(ptr.Elem())
	named, ok := elem.(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == "testing" && named.Obj().Name() == "T"
}

func (c *checker) checkRunCall(call *ast.CallExpr) {
	if call == nil || len(call.Args) != 2 {
		return
	}
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel == nil {
		return
	}
	fn, ok := c.testingMethod(sel)
	if !ok || fn.Name() != "Run" || !isTestingTRunSignature(fn) {
		return
	}
	lit, ok := unparen(call.Args[1]).(*ast.FuncLit)
	if !ok || lit == nil || lit.Body == nil {
		return
	}
	sig, ok := c.pass.TypesInfo.TypeOf(lit).(*types.Signature)
	if !ok || sig == nil || sig.Params().Len() != 1 || !isTestingT(sig.Params().At(0).Type()) {
		return
	}
	name := sig.Params().At(0).Name()
	if name == "" || name == "_" {
		return
	}
	c.checkBody(lit.Body, name, "t.Run subtest")
}

func isTestingTRunSignature(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Variadic() {
		return false
	}
	if sig.Params().Len() != 2 || sig.Results().Len() != 1 {
		return false
	}
	if !isBasicKind(sig.Params().At(0).Type(), types.String) {
		return false
	}
	sub, ok := sig.Params().At(1).Type().(*types.Signature)
	if !ok || sub == nil || sub.Variadic() || sub.Params().Len() != 1 || sub.Results().Len() != 0 {
		return false
	}
	if !isTestingT(sub.Params().At(0).Type()) {
		return false
	}
	return isBasicKind(sig.Results().At(0).Type(), types.Bool)
}

func isBasicKind(typ types.Type, kind types.BasicKind) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	basic, ok := typ.(*types.Basic)
	return ok && basic != nil && basic.Kind() == kind
}

func (c *checker) checkBody(body *ast.BlockStmt, receiver, subject string) {
	if body == nil || receiver == "" {
		return
	}
	for _, stmt := range body.List {
		if stmt == nil {
			continue
		}
		if _, ok := stmt.(*ast.EmptyStmt); ok {
			continue
		}
		if c.isLeadingSetupCall(stmt, receiver) {
			continue
		}
		if call, method, ok := c.unconditionalSkipCall(stmt, receiver); ok {
			c.report(call, receiver+"."+method, subject)
		}
		return
	}
}

func (c *checker) isLeadingSetupCall(stmt ast.Stmt, receiver string) bool {
	call, method, ok := c.receiverMethodCall(stmt, receiver)
	if !ok {
		return false
	}
	if method != "Parallel" && method != "Helper" {
		return false
	}
	return len(call.Args) == 0 && call.Ellipsis == token.NoPos
}

func (c *checker) unconditionalSkipCall(stmt ast.Stmt, receiver string) (*ast.CallExpr, string, bool) {
	call, method, ok := c.receiverMethodCall(stmt, receiver)
	if !ok {
		return nil, "", false
	}
	switch method {
	case "Skip", "Skipf", "SkipNow":
		return call, method, true
	default:
		return nil, "", false
	}
}

func (c *checker) receiverMethodCall(stmt ast.Stmt, receiver string) (*ast.CallExpr, string, bool) {
	exprStmt, ok := stmt.(*ast.ExprStmt)
	if !ok || exprStmt == nil {
		return nil, "", false
	}
	call, ok := unparen(exprStmt.X).(*ast.CallExpr)
	if !ok || call == nil {
		return nil, "", false
	}
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel == nil || sel.Sel == nil {
		return nil, "", false
	}
	ident, ok := unparen(sel.X).(*ast.Ident)
	if !ok || ident == nil || ident.Name != receiver {
		return nil, "", false
	}
	fn, ok := c.testingMethod(sel)
	if !ok || fn == nil || fn.Name() != sel.Sel.Name {
		return nil, "", false
	}
	return call, fn.Name(), true
}

func (c *checker) testingMethod(sel *ast.SelectorExpr) (*types.Func, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || sel == nil {
		return nil, false
	}
	selection, ok := c.pass.TypesInfo.Selections[sel]
	if !ok || selection == nil {
		return nil, false
	}
	fn, ok := selection.Obj().(*types.Func)
	if !ok || fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "testing" {
		return nil, false
	}
	return fn, true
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

func (c *checker) report(call *ast.CallExpr, callName, subject string) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(
		call.Pos(),
		"unconditional %s is the first substantive statement in %s; gate it on an environment check or move it after setup so the test is not always skipped",
		callName,
		subject,
	)
}
