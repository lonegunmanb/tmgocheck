// Package test_setenv_tmpdir_portable defines a go/analysis rule that reports
// cross-platform tests that redirect temporary files by setting only TMPDIR.
//
// Windows os.TempDir() reads TMP and TEMP and ignores TMPDIR, so a test that
// calls Setenv("TMPDIR", dir) without also setting TMP and TEMP in the same
// function scope still uses the system temporary directory on Windows.
package test_setenv_tmpdir_portable

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports Setenv("TMPDIR", ...) calls in cross-platform tests that do
// not also set both TMP and TEMP in the same function or function literal
// scope.
var Analyzer = &analysis.Analyzer{
	Name: "test_setenv_tmpdir_portable",
	Doc: "test_setenv_tmpdir_portable reports tests that set TMPDIR via t.Setenv, b.Setenv, f.Setenv, " +
		"testing.TB.Setenv, or os.Setenv without also setting both TMP and TEMP in the same function scope; " +
		"Windows os.TempDir() reads TMP and TEMP and ignores TMPDIR, so set TMP and TEMP alongside TMPDIR",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
}

type scope struct {
	tmpdirCalls []*ast.CallExpr
	hasTMP      bool
	hasTEMP     bool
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
	filename := c.pass.Fset.PositionFor(file.FileStart, false).Filename
	if filename == "" {
		filename = c.pass.Fset.PositionFor(file.Pos(), false).Filename
	}
	if !strings.HasSuffix(filename, "_test.go") {
		return true
	}
	return !c.fileBuildableOnWindows(file, filename)
}

func (c *checker) checkFile(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			return true
		}
		switch typed := node.(type) {
		case *ast.FuncDecl:
			if typed.Body != nil {
				c.checkScope(typed.Body)
			}
			return false
		case *ast.FuncLit:
			if typed.Body != nil {
				c.checkScope(typed.Body)
			}
			return false
		}
		return true
	})
}

func (c *checker) checkScope(body *ast.BlockStmt) {
	if body == nil {
		return
	}
	current := &scope{}
	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			return true
		}
		switch typed := node.(type) {
		case *ast.FuncLit:
			if typed.Body != nil {
				c.checkScope(typed.Body)
			}
			return false
		case *ast.CallExpr:
			c.recordCall(current, typed)
		}
		return true
	})
	current.report(c)
}

func (c *checker) recordCall(current *scope, call *ast.CallExpr) {
	if current == nil || call == nil {
		return
	}
	key, ok := c.setenvKey(call)
	if !ok {
		return
	}
	switch key {
	case "TMPDIR":
		current.tmpdirCalls = append(current.tmpdirCalls, call)
	case "TMP":
		current.hasTMP = true
	case "TEMP":
		current.hasTEMP = true
	}
}

func (s *scope) report(c *checker) {
	if s == nil || c == nil || len(s.tmpdirCalls) == 0 || (s.hasTMP && s.hasTEMP) {
		return
	}
	missing := missingEnvList(s.hasTMP, s.hasTEMP)
	for _, call := range s.tmpdirCalls {
		c.report(call, missing)
	}
}

func missingEnvList(hasTMP, hasTEMP bool) string {
	switch {
	case !hasTMP && !hasTEMP:
		return "TMP and TEMP"
	case !hasTMP:
		return "TMP"
	default:
		return "TEMP"
	}
}

func (c *checker) report(call *ast.CallExpr, missing string) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(
		call.Pos(),
		"TMPDIR is set without %s in this function; Windows os.TempDir() reads TMP and TEMP and ignores TMPDIR, so set TMP and TEMP alongside TMPDIR",
		missing,
	)
}

func (c *checker) setenvKey(call *ast.CallExpr) (string, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return "", false
	}
	keyIndex, ok := c.setenvKeyIndex(call)
	if !ok || keyIndex < 0 || len(call.Args) <= keyIndex || call.Ellipsis != token.NoPos {
		return "", false
	}
	return c.constantString(call.Args[keyIndex])
}

func (c *checker) setenvKeyIndex(call *ast.CallExpr) (int, bool) {
	switch fun := unparen(call.Fun).(type) {
	case *ast.SelectorExpr:
		return c.selectorSetenvKeyIndex(fun)
	case *ast.Ident:
		return c.identSetenvKeyIndex(fun)
	default:
		return 0, false
	}
}

func (c *checker) selectorSetenvKeyIndex(expr *ast.SelectorExpr) (int, bool) {
	if expr == nil || expr.Sel == nil {
		return 0, false
	}
	if selection := c.pass.TypesInfo.Selections[expr]; selection != nil {
		fn, ok := selection.Obj().(*types.Func)
		if !ok || !isTestingSetenvFunc(fn) {
			return 0, false
		}
		switch selection.Kind() {
		case types.MethodVal:
			return 0, true
		case types.MethodExpr:
			return 1, true
		default:
			return 0, false
		}
	}
	fn, ok := c.pass.TypesInfo.Uses[expr.Sel].(*types.Func)
	if !ok || !isOSSetenvFunc(fn) {
		return 0, false
	}
	return 0, true
}

func (c *checker) identSetenvKeyIndex(ident *ast.Ident) (int, bool) {
	if ident == nil {
		return 0, false
	}
	fn, ok := c.pass.TypesInfo.Uses[ident].(*types.Func)
	if !ok || !isOSSetenvFunc(fn) {
		return 0, false
	}
	return 0, true
}

func isTestingSetenvFunc(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "testing" || fn.Name() != "Setenv" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil || !isSetenvSignature(sig) {
		return false
	}
	return isTestingSetenvReceiver(sig.Recv().Type())
}

func isOSSetenvFunc(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "os" || fn.Name() != "Setenv" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() != nil || !isSetenvSignature(sig) {
		return false
	}
	return true
}

func isSetenvSignature(sig *types.Signature) bool {
	if sig == nil || sig.Params().Len() != 2 {
		return false
	}
	return isStringType(sig.Params().At(0).Type()) && isStringType(sig.Params().At(1).Type())
}

func isStringType(t types.Type) bool {
	if t == nil {
		return false
	}
	basic, ok := types.Unalias(t).(*types.Basic)
	return ok && basic != nil && basic.Kind() == types.String
}

func isTestingSetenvReceiver(t types.Type) bool {
	if t == nil {
		return false
	}
	if ptr, ok := types.Unalias(t).(*types.Pointer); ok && ptr != nil {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	if named.Obj().Pkg().Path() != "testing" {
		return false
	}
	switch named.Obj().Name() {
	case "T", "B", "F", "common", "TB":
		return true
	default:
		return false
	}
}

func (c *checker) constantString(expr ast.Expr) (string, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return "", false
	}
	tv, ok := c.pass.TypesInfo.Types[unparen(expr)]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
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
