// Package test_windows_slash_assert defines a go/analysis rule that reports
// Windows-incompatible path assertions in test files.
package test_windows_slash_assert

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const (
	assertImportPath  = "github.com/stretchr/testify/assert"
	requireImportPath = "github.com/stretchr/testify/require"

	diagnosticMessage = "path built with filepath.Join or t.TempDir is compared against forward-slash text without filepath.ToSlash(...); on Windows the path uses backslashes and this assertion fails; wrap the path with filepath.ToSlash(...)"
)

// Analyzer reports test assertions that compare unnormalized filepath.Join or
// t.TempDir paths against slash-normalized output or forward-slash literals.
var Analyzer = &analysis.Analyzer{
	Name: "test_windows_slash_assert",
	Doc: "test_windows_slash_assert reports *_test.go string assertions that compare an unnormalized " +
		"filepath.Join(...) or t.TempDir() path against slash-normalized output (such as filepath.ToSlash, " +
		"path.Join, URL, JSON, or normalization helpers) or a forward-slash literal; wrap paths with " +
		"filepath.ToSlash(...); ignores filepath.ToSlash/filepath.Clean-wrapped paths, OS-native path comparisons, " +
		"plain error strings, generated files, non-test files, and Windows-excluded build-constrained files",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass              *analysis.Pass
	reported          map[token.Pos]bool
	locals            map[types.Object]*localBinding
	normalizedHelpers map[*types.Func]bool
}

type callTarget struct {
	name      string
	argOffset int
	testify   bool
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
		pass:              pass,
		reported:          make(map[token.Pos]bool),
		normalizedHelpers: collectNormalizedHelpers(pass),
	}
	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil || c.skipFile(file) {
			return
		}
		c.locals = collectLocalBindings(pass, file)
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
	if file == nil {
		return
	}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if ok && call != nil {
			c.checkCall(call)
		}
		return true
	})
}

func (c *checker) checkCall(call *ast.CallExpr) {
	if c == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	if target, ok := c.testifyTarget(call); ok {
		switch target.name {
		case "Contains":
			c.checkStringMatch(call, target)
		case "Equal", "EqualValues", "Exactly":
			c.checkEquality(call, target)
		}
		return
	}
	if target, ok := c.stringsTarget(call); ok {
		c.checkStringMatch(call, target)
	}
}

func (c *checker) checkStringMatch(call *ast.CallExpr, target callTarget) {
	haystack, ok := callArgument(call, target.argOffset)
	if !ok {
		return
	}
	needle, ok := callArgument(call, target.argOffset+1)
	if !ok {
		return
	}
	if c.slashMismatchReason(haystack, needle, false) != "" {
		c.report(call)
	}
}

func (c *checker) checkEquality(call *ast.CallExpr, target callTarget) {
	expected, ok := callArgument(call, target.argOffset)
	if !ok {
		return
	}
	actual, ok := callArgument(call, target.argOffset+1)
	if !ok {
		return
	}
	if c.slashMismatchReason(expected, actual, true) != "" {
		c.report(call)
	}
}

func (c *checker) slashMismatchReason(first, second ast.Expr, equality bool) string {
	if c == nil || first == nil || second == nil {
		return ""
	}
	firstInfo := c.classifyPath(first)
	secondInfo := c.classifyPath(second)

	if firstInfo.raw && c.literalContainsSlash(second) {
		return "literal slash"
	}
	if secondInfo.raw && c.literalContainsSlash(first) {
		return "literal slash"
	}
	if equality {
		if (firstInfo.raw && secondInfo.normalized) || (secondInfo.raw && firstInfo.normalized) {
			return "slash-normalized equality operand"
		}
		return ""
	}

	if secondInfo.raw && firstInfo.normalized && !firstInfo.wrappedPath {
		return "slash-normalized haystack"
	}
	if firstInfo.raw && secondInfo.normalized {
		return "slash-normalized needle"
	}
	return ""
}

func (c *checker) literalContainsSlash(expr ast.Expr) bool {
	value, ok := c.constantString(expr)
	return ok && strings.Contains(value, "/")
}

func (c *checker) report(call *ast.CallExpr) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	if c.pass.Report == nil {
		return
	}
	c.pass.Report(analysis.Diagnostic{
		Pos:     call.Pos(),
		Message: diagnosticMessage,
	})
}

func (c *checker) testifyTarget(call *ast.CallExpr) (callTarget, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return callTarget{}, false
	}
	switch fun := unwrapParens(call.Fun).(type) {
	case *ast.Ident:
		fn, ok := c.pass.TypesInfo.Uses[fun].(*types.Func)
		if !ok || fn == nil || !isTestifyHelper(fn) || !isPackageFunction(fn) {
			return callTarget{}, false
		}
		return callTarget{name: fn.Name(), argOffset: 1, testify: true}, true
	case *ast.SelectorExpr:
		if fun == nil || fun.Sel == nil {
			return callTarget{}, false
		}
		if selection := c.pass.TypesInfo.Selections[fun]; selection != nil {
			fn, ok := selection.Obj().(*types.Func)
			if !ok || !isTestifyHelper(fn) || !isAssertionsMethod(fn) {
				return callTarget{}, false
			}
			switch selection.Kind() {
			case types.MethodVal:
				return callTarget{name: fn.Name(), argOffset: 0, testify: true}, true
			case types.MethodExpr:
				return callTarget{name: fn.Name(), argOffset: 1, testify: true}, true
			default:
				return callTarget{}, false
			}
		}
		fn, ok := c.pass.TypesInfo.Uses[fun.Sel].(*types.Func)
		if !ok || !isTestifyHelper(fn) || !isPackageFunction(fn) {
			return callTarget{}, false
		}
		return callTarget{name: fn.Name(), argOffset: 1, testify: true}, true
	default:
		return callTarget{}, false
	}
}

func (c *checker) stringsTarget(call *ast.CallExpr) (callTarget, bool) {
	fn := calleeFuncWithInfo(c.pass.TypesInfo, call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "strings" || !isPackageFunction(fn) {
		return callTarget{}, false
	}
	switch fn.Name() {
	case "Contains", "HasPrefix", "HasSuffix":
		return callTarget{name: fn.Name(), argOffset: 0}, true
	default:
		return callTarget{}, false
	}
}

func isTestifyHelper(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || !isTestifyPackagePath(fn.Pkg().Path()) {
		return false
	}
	switch fn.Name() {
	case "Contains", "Equal", "EqualValues", "Exactly":
		return true
	default:
		return false
	}
}

func isTestifyPackagePath(path string) bool {
	return path == assertImportPath || path == requireImportPath
}

func isPackageFunction(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig != nil && sig.Recv() == nil
}

func isAssertionsMethod(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil {
		return false
	}
	return isAssertionsType(sig.Recv().Type())
}

func isAssertionsType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if ptr, ok := typ.(*types.Pointer); ok && ptr != nil {
		typ = types.Unalias(ptr.Elem())
	}
	named, ok := typ.(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Name() == "Assertions" && isTestifyPackagePath(named.Obj().Pkg().Path())
}

func callArgument(call *ast.CallExpr, index int) (ast.Expr, bool) {
	if call == nil || index < 0 || len(call.Args) <= index {
		return nil, false
	}
	return call.Args[index], true
}

func calleeFuncWithInfo(info *types.Info, call *ast.CallExpr) *types.Func {
	if info == nil || call == nil || call.Fun == nil {
		return nil
	}
	switch fun := unwrapParens(call.Fun).(type) {
	case *ast.Ident:
		fn, _ := info.Uses[fun].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if fun == nil || fun.Sel == nil {
			return nil
		}
		fn, _ := info.Uses[fun.Sel].(*types.Func)
		return fn
	default:
		return nil
	}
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

func isStringType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	basic, ok := types.Unalias(typ).(*types.Basic)
	return ok && basic != nil && basic.Kind() == types.String
}
