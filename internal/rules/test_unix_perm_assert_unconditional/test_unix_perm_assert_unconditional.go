// Package test_unix_perm_assert_unconditional defines a go/analysis rule that
// reports test assertions on fine-grained Unix file permissions in tests that
// can also run on Windows.
//
// On Windows, FileMode.Perm() can represent only the read-only attribute:
// writable files report 0o666, read-only files report 0o444, and read-only
// directories report 0o555. Assertions against fine-grained POSIX modes such
// as 0o600 or 0o755 can therefore fail or become vacuous on Windows, depending
// on the comparison, unless the test is guarded by a runtime.GOOS check or a
// Unix-only build constraint.
package test_unix_perm_assert_unconditional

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
	assertImportPath  = "github.com/stretchr/testify/assert"
	requireImportPath = "github.com/stretchr/testify/require"

	permissionMask      = uint64(0o777)
	windowsReadOnlyMode = uint64(0o444)
	windowsReadOnlyDir  = uint64(0o555)
	windowsWritableMode = uint64(0o666)
)

// Analyzer reports *_test.go comparisons and testify assertions that compare
// fine-grained Unix permissions against a FileMode without a runtime.GOOS
// guard or a Unix-only build constraint.
var Analyzer = &analysis.Analyzer{
	Name: "test_unix_perm_assert_unconditional",
	Doc: "test_unix_perm_assert_unconditional reports *_test.go comparisons (==, !=) and testify " +
		"assertions (assert/require Equal, EqualValues, NotEqual, and *Assertions methods) that compare " +
		"fs.FileMode.Perm() or permission-masked modes (mode & 0o777 / os.ModePerm) against fine-grained " +
		"POSIX permission constants such as 0o600, 0o640, 0o700, 0o750, or 0o755, including lossless " +
		"integer conversions such as int(mode.Perm()); Windows reports read-only (0o444) and writable " +
		"(0o666) files and read-only directories (0o555), so these assertions can fail or become vacuous " +
		"on Windows unless guarded by runtime.GOOS or a Unix-only build constraint; ignores " +
		"Windows-observable modes (0, 0o444, 0o555, 0o666, 0o777), runtime.GOOS-guarded code, generated " +
		"files, non-test files, and Unix-only build-tagged or OS-suffixed files",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass         *analysis.Pass
	reported     map[token.Pos]bool
	locals       map[types.Object]*localBinding
	consts       map[types.Object]ast.Expr
	reachable    map[ast.Node]bool
	frames       []controlFrame
	pendingLabel string
}

type assertTarget struct {
	expected int
	actual   int
}

type permExprKind uint8

const (
	permExprNone permExprKind = iota
	permExprPermission
	permExprFineConstant
)

type permExprInfo struct {
	kind permExprKind
	mode uint64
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
		consts:   collectConstBindings(pass),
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
	c.computeWindowsReachability(file)
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.BinaryExpr:
			if typed != nil {
				c.checkBinaryComparison(typed)
			}
		case *ast.CallExpr:
			if typed != nil {
				c.checkAssertionCall(typed)
			}
		}
		return true
	})
}

func (c *checker) checkBinaryComparison(expr *ast.BinaryExpr) {
	if c == nil || expr == nil || (expr.Op != token.EQL && expr.Op != token.NEQ) || c.reported[expr.Pos()] {
		return
	}
	if !c.reachable[expr] {
		return
	}
	mode, ok := c.fineGrainedComparisonMode(expr.X, expr.Y)
	if !ok {
		return
	}
	c.report(expr.Pos(), mode)
}

func (c *checker) checkAssertionCall(call *ast.CallExpr) {
	if c == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	target, ok := c.testifyAssertTarget(call)
	if !ok {
		return
	}
	expected, ok := callArgument(call, target.expected)
	if !ok {
		return
	}
	actual, ok := callArgument(call, target.actual)
	if !ok {
		return
	}
	if !c.reachable[call] {
		return
	}
	mode, ok := c.fineGrainedComparisonMode(expected, actual)
	if !ok {
		return
	}
	c.report(call.Pos(), mode)
}

func (c *checker) fineGrainedComparisonMode(first, second ast.Expr) (uint64, bool) {
	firstInfo := c.classifyPermOperand(first)
	secondInfo := c.classifyPermOperand(second)
	switch {
	case firstInfo.kind == permExprPermission && secondInfo.kind == permExprFineConstant:
		return secondInfo.mode, true
	case secondInfo.kind == permExprPermission && firstInfo.kind == permExprFineConstant:
		return firstInfo.mode, true
	default:
		return 0, false
	}
}

func (c *checker) classifyPermOperand(expr ast.Expr) permExprInfo {
	if expr == nil {
		return permExprInfo{}
	}
	expr = c.resolveLocalExpr(expr)
	if expr == nil {
		return permExprInfo{}
	}
	if mode, ok := c.constantUint64(expr); ok {
		if isFineGrainedPOSIXMode(mode) {
			return permExprInfo{kind: permExprFineConstant, mode: mode}
		}
		return permExprInfo{}
	}
	if mode, ok := c.constantPermCallValue(expr); ok {
		if isFineGrainedPOSIXMode(mode) {
			return permExprInfo{kind: permExprFineConstant, mode: mode}
		}
		return permExprInfo{}
	}
	if c.isPermExpression(expr, 0) {
		return permExprInfo{kind: permExprPermission}
	}
	return permExprInfo{}
}

func (c *checker) constantPermCallValue(expr ast.Expr) (uint64, bool) {
	expr = unwrapParens(expr)
	if call, ok := expr.(*ast.CallExpr); ok {
		if operand, ok := c.losslessConversionOperand(call); ok {
			return c.constantPermCallValue(operand)
		}
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok || call == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return 0, false
	}
	sel, ok := unwrapParens(call.Fun).(*ast.SelectorExpr)
	if !ok || sel == nil || sel.Sel == nil {
		return 0, false
	}
	selection := c.pass.TypesInfo.Selections[sel]
	if selection == nil {
		return 0, false
	}
	fn, ok := selection.Obj().(*types.Func)
	if !ok || fn == nil || fn.Pkg() == nil || fn.Name() != "Perm" || !isFileModePackagePath(fn.Pkg().Path()) {
		return 0, false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil || !isFileModeType(sig.Recv().Type()) {
		return 0, false
	}
	var recvExpr ast.Expr
	switch selection.Kind() {
	case types.MethodVal:
		if len(call.Args) != 0 {
			return 0, false
		}
		recvExpr = sel.X
	case types.MethodExpr:
		if len(call.Args) != 1 {
			return 0, false
		}
		recvExpr = call.Args[0]
	default:
		return 0, false
	}
	recvMode, ok := c.constantUint64(c.resolveLocalExprDepth(recvExpr, 0))
	if !ok {
		return 0, false
	}
	return recvMode & permissionMask, true
}

func (c *checker) isPermExpression(expr ast.Expr, depth int) bool {
	if depth > 16 || c == nil || expr == nil {
		return false
	}
	expr = c.resolveLocalExprDepth(expr, 0)
	if expr == nil {
		return false
	}
	switch typed := expr.(type) {
	case *ast.CallExpr:
		if operand, ok := c.losslessConversionOperand(typed); ok {
			return c.isPermExpression(operand, depth+1)
		}
		return c.isFileModePermCall(typed)
	case *ast.BinaryExpr:
		if typed == nil || typed.Op != token.AND {
			return false
		}
		return (c.isPermMask(typed.X) && c.isFileModeValue(typed.Y)) ||
			(c.isPermMask(typed.Y) && c.isFileModeValue(typed.X))
	default:
		return false
	}
}

func (c *checker) losslessConversionOperand(call *ast.CallExpr) (ast.Expr, bool) {
	if call == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil || len(call.Args) != 1 {
		return nil, false
	}
	funTV, ok := c.pass.TypesInfo.Types[unwrapParens(call.Fun)]
	if !ok || !funTV.IsType() || !isLosslessPermissionIntType(funTV.Type) {
		return nil, false
	}
	return call.Args[0], true
}

func isLosslessPermissionIntType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	basic, ok := types.Unalias(typ).Underlying().(*types.Basic)
	if !ok || basic == nil {
		return false
	}
	switch basic.Kind() {
	case types.Int16, types.Uint16, types.Int32, types.Uint32, types.Int64, types.Uint64,
		types.Int, types.Uint, types.Uintptr:
		return true
	default:
		return false
	}
}

func (c *checker) isFileModePermCall(call *ast.CallExpr) bool {
	if call == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	sel, ok := unwrapParens(call.Fun).(*ast.SelectorExpr)
	if !ok || sel == nil || sel.Sel == nil {
		return false
	}
	var fn *types.Func
	methodExpr := false
	if selection := c.pass.TypesInfo.Selections[sel]; selection != nil {
		fn, _ = selection.Obj().(*types.Func)
		methodExpr = selection.Kind() == types.MethodExpr
	} else {
		fn, _ = c.pass.TypesInfo.Uses[sel.Sel].(*types.Func)
	}
	if fn == nil || fn.Pkg() == nil || fn.Name() != "Perm" || !isFileModePackagePath(fn.Pkg().Path()) {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil || !isFileModeType(sig.Recv().Type()) {
		return false
	}
	if methodExpr {
		if len(call.Args) == 0 || !c.isFileModeValue(call.Args[0]) {
			return false
		}
	} else if len(call.Args) != 0 {
		return false
	}
	return c.isFileModeValue(call)
}

func (c *checker) isPermMask(expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	mode, ok := c.constantUint64(c.resolveLocalExprDepth(expr, 0))
	return ok && mode == permissionMask
}

func (c *checker) isFileModeValue(expr ast.Expr) bool {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	tv, ok := c.pass.TypesInfo.Types[unwrapParens(expr)]
	return ok && isFileModeType(tv.Type)
}

func (c *checker) constantUint64(expr ast.Expr) (uint64, bool) {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return 0, false
	}
	tv, ok := c.pass.TypesInfo.Types[unwrapParens(expr)]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	value, ok := constant.Uint64Val(tv.Value)
	if !ok {
		return 0, false
	}
	return value, true
}

func isFineGrainedPOSIXMode(mode uint64) bool {
	if mode == 0 || mode&^permissionMask != 0 {
		return false
	}
	switch mode {
	case windowsReadOnlyMode, windowsReadOnlyDir, windowsWritableMode, permissionMask:
		return false
	default:
		return true
	}
}

func (c *checker) testifyAssertTarget(call *ast.CallExpr) (assertTarget, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil || call.Fun == nil {
		return assertTarget{}, false
	}
	switch fun := unwrapParens(call.Fun).(type) {
	case *ast.Ident:
		fn, ok := c.pass.TypesInfo.Uses[fun].(*types.Func)
		if !ok || !isTestifyAssertFunc(fn) || !isPackageFunction(fn) {
			return assertTarget{}, false
		}
		return assertTarget{expected: 1, actual: 2}, true
	case *ast.SelectorExpr:
		if fun == nil || fun.Sel == nil {
			return assertTarget{}, false
		}
		if selection := c.pass.TypesInfo.Selections[fun]; selection != nil {
			fn, ok := selection.Obj().(*types.Func)
			if !ok || !isTestifyAssertFunc(fn) || !isAssertionsMethod(fn) {
				return assertTarget{}, false
			}
			switch selection.Kind() {
			case types.MethodVal:
				return assertTarget{expected: 0, actual: 1}, true
			case types.MethodExpr:
				return assertTarget{expected: 1, actual: 2}, true
			default:
				return assertTarget{}, false
			}
		}
		fn, ok := c.pass.TypesInfo.Uses[fun.Sel].(*types.Func)
		if !ok || !isTestifyAssertFunc(fn) || !isPackageFunction(fn) {
			return assertTarget{}, false
		}
		return assertTarget{expected: 1, actual: 2}, true
	default:
		return assertTarget{}, false
	}
}

func isTestifyAssertFunc(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || !isTestifyPackagePath(fn.Pkg().Path()) {
		return false
	}
	switch fn.Name() {
	case "Equal", "EqualValues", "NotEqual":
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

func isFileModeType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Name() == "FileMode" && isFileModePackagePath(named.Obj().Pkg().Path())
}

func isFileModePackagePath(path string) bool {
	return path == "io/fs" || path == "os"
}

func callArgument(call *ast.CallExpr, index int) (ast.Expr, bool) {
	if call == nil || index < 0 || len(call.Args) <= index {
		return nil, false
	}
	return call.Args[index], true
}

func (c *checker) report(pos token.Pos, mode uint64) {
	if c == nil || c.pass == nil || pos == token.NoPos || c.reported[pos] {
		return
	}
	c.reported[pos] = true
	if c.pass.Report == nil {
		return
	}
	c.pass.Report(analysis.Diagnostic{
		Pos: pos,
		Message: fmt.Sprintf(
			"test asserts fine-grained Unix permission 0o%o unconditionally; Windows FileMode reports only 0o444 (read-only) or 0o666 (writable) for files and 0o555 for read-only directories and cannot represent this mode; guard the assertion with runtime.GOOS or a //go:build !windows constraint",
			mode,
		),
	})
}
