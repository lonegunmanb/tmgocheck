// Package serial_analysistest_run defines a go/analysis rule that reports
// repeated sequential analysistest.Run calls in Go test functions.
package serial_analysistest_run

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

const analysisTestImportPath = "golang.org/x/tools/go/analysis/analysistest"

// Analyzer reports Test functions that call analysistest.Run or
// analysistest.RunWithSuggestedFixes inside a loop or three or more times
// sequentially.
var Analyzer = &analysis.Analyzer{
	Name:     "serial_analysistest_run",
	Doc:      "serial_analysistest_run reports Test functions that call analysistest.Run or analysistest.RunWithSuggestedFixes inside a loop or three or more times sequentially; batch fixture packages into one variadic call or mark independent subtests t.Parallel()",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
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
	return !c.isPhysicalTestFile(file.Pos())
}

func (c *checker) isPhysicalTestFile(pos token.Pos) bool {
	if c == nil || c.pass == nil || c.pass.Fset == nil {
		return false
	}
	return strings.HasSuffix(c.pass.Fset.PositionFor(pos, false).Filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn == nil || fn.Body == nil || fn.Recv != nil || !c.isGoTestFunc(fn) {
			continue
		}
		c.checkTestFunc(fn.Body)
	}
}

func (c *checker) isGoTestFunc(fn *ast.FuncDecl) bool {
	if fn == nil || fn.Name == nil || !isGoTestName(fn.Name.Name) {
		return false
	}
	obj, ok := c.pass.TypesInfo.Defs[fn.Name].(*types.Func)
	if !ok || obj == nil {
		return false
	}
	sig, ok := obj.Type().(*types.Signature)
	return ok && isTestFunctionSignature(sig)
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

func (c *checker) checkTestFunc(body *ast.BlockStmt) {
	parallelCallbacks := c.parallelRunCallbacks(body)
	var stack []ast.Node
	var sequential []*ast.CallExpr

	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			return true
		}
		stack = append(stack, node)

		call, ok := node.(*ast.CallExpr)
		if !ok || !c.isAnalysisTestRunCall(call) {
			return true
		}
		if enclosedInParallelRun(stack, parallelCallbacks) {
			return true
		}
		if enclosedInLoop(stack) {
			c.reportLoop(call)
			return true
		}
		sequential = append(sequential, call)
		return true
	})

	if len(sequential) >= 3 {
		c.reportSequential(sequential[2], len(sequential))
	}
}

func (c *checker) parallelRunCallbacks(body *ast.BlockStmt) map[*ast.FuncLit]bool {
	callbacks := make(map[*ast.FuncLit]bool)
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		lit, ok := c.runCallback(call)
		if ok && c.callbackCallsParallel(lit) {
			callbacks[lit] = true
		}
		return true
	})
	return callbacks
}

func enclosedInParallelRun(stack []ast.Node, parallelCallbacks map[*ast.FuncLit]bool) bool {
	for _, node := range stack {
		lit, ok := node.(*ast.FuncLit)
		if ok && parallelCallbacks[lit] {
			return true
		}
	}
	return false
}

func enclosedInLoop(stack []ast.Node) bool {
	for _, node := range stack {
		switch node.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			return true
		}
	}
	return false
}

func (c *checker) runCallback(call *ast.CallExpr) (*ast.FuncLit, bool) {
	if call == nil || len(call.Args) != 2 || call.Ellipsis != token.NoPos {
		return nil, false
	}
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel == nil {
		return nil, false
	}
	fn, ok := c.testingMethod(sel)
	if !ok || fn.Name() != "Run" || !isTestingTRunSignature(fn) {
		return nil, false
	}
	lit, ok := unparen(call.Args[1]).(*ast.FuncLit)
	if !ok || lit == nil || lit.Body == nil {
		return nil, false
	}
	sig, ok := c.pass.TypesInfo.TypeOf(lit).(*types.Signature)
	if !ok || sig == nil || sig.Params().Len() != 1 || !isTestingT(sig.Params().At(0).Type()) {
		return nil, false
	}
	return lit, true
}

func (c *checker) callbackCallsParallel(lit *ast.FuncLit) bool {
	if lit == nil || lit.Body == nil {
		return false
	}
	sig, ok := c.pass.TypesInfo.TypeOf(lit).(*types.Signature)
	if !ok || sig == nil || sig.Params().Len() != 1 {
		return false
	}
	param := sig.Params().At(0)
	if param == nil {
		return false
	}

	found := false
	ast.Inspect(lit.Body, func(node ast.Node) bool {
		if found {
			return false
		}
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok || call == nil || len(call.Args) != 0 || call.Ellipsis != token.NoPos {
			return true
		}
		sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || sel == nil || sel.Sel == nil || sel.Sel.Name != "Parallel" {
			return true
		}
		ident, ok := unparen(sel.X).(*ast.Ident)
		if !ok || ident == nil || c.pass.TypesInfo.Uses[ident] != param {
			return true
		}
		fn, ok := c.testingMethod(sel)
		if !ok || fn.Name() != "Parallel" {
			return true
		}
		found = true
		return false
	})
	return found
}

func (c *checker) isAnalysisTestRunCall(call *ast.CallExpr) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return false
	}
	var obj types.Object
	switch fun := unparen(call.Fun).(type) {
	case *ast.SelectorExpr:
		if fun == nil || fun.Sel == nil {
			return false
		}
		obj = c.pass.TypesInfo.Uses[fun.Sel]
	case *ast.Ident:
		if fun == nil {
			return false
		}
		obj = c.pass.TypesInfo.Uses[fun]
	default:
		return false
	}
	fn, ok := obj.(*types.Func)
	if !ok || fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != analysisTestImportPath {
		return false
	}
	if fn.Name() != "Run" && fn.Name() != "RunWithSuggestedFixes" {
		return false
	}
	return fn.Pkg().Scope().Lookup(fn.Name()) == fn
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

func (c *checker) reportLoop(call *ast.CallExpr) {
	c.report(
		call,
		"calling analysistest.Run/RunWithSuggestedFixes inside a for/range loop repeats go list and type checking on every iteration; batch fixture packages into one variadic analysistest.Run call or mark independent subtests t.Parallel()",
	)
}

func (c *checker) reportSequential(call *ast.CallExpr, count int) {
	c.report(
		call,
		"calling analysistest.Run/RunWithSuggestedFixes %d times sequentially in one Test function repeats go list and type checking; batch fixture packages into one variadic analysistest.Run call or mark independent subtests t.Parallel()",
		count,
	)
}

func (c *checker) report(call *ast.CallExpr, format string, args ...any) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(call.Pos(), format, args...)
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
