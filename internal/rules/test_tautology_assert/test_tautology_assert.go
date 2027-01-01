// Package test_tautology_assert defines a go/analysis rule that flags
// tautological testify assertions in test files.
package test_tautology_assert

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

const (
	assertImportPath  = "github.com/stretchr/testify/assert"
	requireImportPath = "github.com/stretchr/testify/require"
)

// Analyzer reports testify assert and require assertions in test files that
// compare identical compile-time constants or the same identifier, or assert a
// compile-time constant boolean value that matches the helper name.
var Analyzer = &analysis.Analyzer{
	Name:     "test_tautology_assert",
	Doc:      "test_tautology_assert reports testify assert/require assertions in *_test.go files that compare identical compile-time constants or the same identifier, or assert compile-time constant true/false values",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
}

type testifyTarget struct {
	packagePath string
	name        string
	method      bool
}

type constantOperand struct {
	value constant.Value
	typ   types.Type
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
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if ok && call != nil {
				c.checkCall(call)
			}
			return true
		})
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
	return !strings.HasSuffix(filename, "_test.go")
}

func (c *checker) checkCall(call *ast.CallExpr) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	target, ok := c.testifyTarget(call)
	if !ok {
		return
	}

	if isBooleanHelper(target.name) {
		expr, ok := booleanArgument(call, target)
		if !ok || !c.isExpectedBooleanConstant(expr, target.name == "True") {
			return
		}
		reason := "asserts a compile-time constant false"
		if target.name == "True" {
			reason = "asserts a compile-time constant true"
		}
		c.report(call, target, reason)
		return
	}

	left, right, ok := equalityArguments(call, target)
	if !ok {
		return
	}
	if reason := c.equalityTautologyReason(left, right); reason != "" {
		c.report(call, target, reason)
	}
}

func (c *checker) testifyTarget(call *ast.CallExpr) (testifyTarget, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return testifyTarget{}, false
	}
	fun := unparen(call.Fun)
	switch expr := fun.(type) {
	case *ast.SelectorExpr:
		if expr == nil || expr.Sel == nil {
			return testifyTarget{}, false
		}
		if selection := c.pass.TypesInfo.Selections[expr]; selection != nil {
			return methodTarget(selection)
		}
		fn, ok := c.pass.TypesInfo.Uses[expr.Sel].(*types.Func)
		if !ok {
			return testifyTarget{}, false
		}
		return packageFunctionTarget(fn)
	case *ast.Ident:
		fn, ok := c.pass.TypesInfo.Uses[expr].(*types.Func)
		if !ok {
			return testifyTarget{}, false
		}
		return packageFunctionTarget(fn)
	default:
		return testifyTarget{}, false
	}
}

func packageFunctionTarget(fn *types.Func) (testifyTarget, bool) {
	if fn == nil || fn.Pkg() == nil || !isTestifyPackagePath(fn.Pkg().Path()) || !isSupportedHelper(fn.Name()) {
		return testifyTarget{}, false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() != nil {
		return testifyTarget{}, false
	}
	if fn.Pkg().Scope() == nil || fn.Pkg().Scope().Lookup(fn.Name()) != fn {
		return testifyTarget{}, false
	}
	return testifyTarget{
		packagePath: fn.Pkg().Path(),
		name:        fn.Name(),
	}, true
}

func methodTarget(selection *types.Selection) (testifyTarget, bool) {
	if selection == nil || selection.Kind() != types.MethodVal {
		return testifyTarget{}, false
	}
	fn, ok := selection.Obj().(*types.Func)
	if !ok || fn == nil || fn.Pkg() == nil || !isTestifyPackagePath(fn.Pkg().Path()) || !isSupportedHelper(fn.Name()) {
		return testifyTarget{}, false
	}
	receiverPath := assertionsReceiverPath(selection.Recv())
	if receiverPath == "" {
		return testifyTarget{}, false
	}
	return testifyTarget{
		packagePath: receiverPath,
		name:        fn.Name(),
		method:      true,
	}, true
}

func isTestifyPackagePath(path string) bool {
	return path == assertImportPath || path == requireImportPath
}

func assertionsReceiverPath(typ types.Type) string {
	if typ == nil {
		return ""
	}
	typ = types.Unalias(typ)
	if ptr, ok := typ.(*types.Pointer); ok && ptr != nil {
		typ = types.Unalias(ptr.Elem())
	}
	named, ok := typ.(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return ""
	}
	if named.Obj().Name() != "Assertions" {
		return ""
	}
	path := named.Obj().Pkg().Path()
	if !isTestifyPackagePath(path) {
		return ""
	}
	return path
}

func isSupportedHelper(name string) bool {
	return isEqualityHelper(name) || isBooleanHelper(name)
}

func isEqualityHelper(name string) bool {
	switch name {
	case "Equal", "EqualValues", "Exactly", "Same", "NotEqual", "NotEqualValues", "NotSame":
		return true
	default:
		return false
	}
}

func isBooleanHelper(name string) bool {
	return name == "True" || name == "False"
}

func equalityArguments(call *ast.CallExpr, target testifyTarget) (ast.Expr, ast.Expr, bool) {
	if call == nil {
		return nil, nil, false
	}
	offset := 0
	if !target.method {
		offset = 1
	}
	if len(call.Args) < offset+2 {
		return nil, nil, false
	}
	return call.Args[offset], call.Args[offset+1], true
}

func booleanArgument(call *ast.CallExpr, target testifyTarget) (ast.Expr, bool) {
	if call == nil {
		return nil, false
	}
	offset := 0
	if !target.method {
		offset = 1
	}
	if len(call.Args) < offset+1 {
		return nil, false
	}
	return call.Args[offset], true
}

func (c *checker) equalityTautologyReason(left, right ast.Expr) string {
	left = unparen(left)
	right = unparen(right)
	if left == nil || right == nil || c.containsFunctionCall(left) || c.containsFunctionCall(right) {
		return ""
	}
	if c.identicalConstants(left, right) {
		return "compares identical compile-time constants"
	}
	if c.sameIdentifier(left, right) {
		return "compares the same identifier"
	}
	return ""
}

func (c *checker) identicalConstants(left, right ast.Expr) bool {
	leftValue, ok := c.constantValue(left)
	if !ok {
		return false
	}
	rightValue, ok := c.constantValue(right)
	if !ok {
		return false
	}
	if leftValue.typ == nil || rightValue.typ == nil || !types.Identical(leftValue.typ, rightValue.typ) {
		return false
	}
	if !comparableConstantKinds(leftValue.value.Kind(), rightValue.value.Kind()) {
		return false
	}
	return constant.Compare(leftValue.value, token.EQL, rightValue.value)
}

func (c *checker) constantValue(expr ast.Expr) (constantOperand, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return constantOperand{}, false
	}
	expr = unparen(expr)
	if expr == nil {
		return constantOperand{}, false
	}
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Type != nil && tv.Value.Kind() != constant.Unknown {
		return constantOperand{
			value: tv.Value,
			typ:   normalizeConstantType(tv.Type),
		}, true
	}
	obj, ok := c.identifierObject(expr)
	if !ok {
		return constantOperand{}, false
	}
	con, ok := obj.(*types.Const)
	if !ok || con == nil || con.Val() == nil || con.Type() == nil || con.Val().Kind() == constant.Unknown {
		return constantOperand{}, false
	}
	return constantOperand{
		value: con.Val(),
		typ:   normalizeConstantType(con.Type()),
	}, true
}

func normalizeConstantType(typ types.Type) types.Type {
	if typ == nil {
		return nil
	}
	typ = types.Unalias(typ)
	basic, ok := typ.(*types.Basic)
	if !ok || basic == nil {
		return typ
	}
	switch basic.Kind() {
	case types.UntypedBool:
		return types.Typ[types.Bool]
	case types.UntypedInt:
		return types.Typ[types.Int]
	case types.UntypedRune:
		return types.Typ[types.Rune]
	case types.UntypedFloat:
		return types.Typ[types.Float64]
	case types.UntypedComplex:
		return types.Typ[types.Complex128]
	case types.UntypedString:
		return types.Typ[types.String]
	default:
		return typ
	}
}

func comparableConstantKinds(left, right constant.Kind) bool {
	if left == right {
		return left == constant.Bool || left == constant.String || isNumericConstantKind(left)
	}
	return isNumericConstantKind(left) && isNumericConstantKind(right)
}

func isNumericConstantKind(kind constant.Kind) bool {
	return kind == constant.Int || kind == constant.Float || kind == constant.Complex
}

func (c *checker) sameIdentifier(left, right ast.Expr) bool {
	leftObj, ok := c.identifierObject(left)
	if !ok {
		return false
	}
	rightObj, ok := c.identifierObject(right)
	if !ok || leftObj != rightObj {
		return false
	}
	switch leftObj.(type) {
	case *types.Var, *types.Const:
		return true
	default:
		return false
	}
}

func (c *checker) identifierObject(expr ast.Expr) (types.Object, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil, false
	}
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed == nil || typed.Name == "_" {
			return nil, false
		}
		obj := c.pass.TypesInfo.Uses[typed]
		return obj, obj != nil
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil || typed.Sel.Name == "_" {
			return nil, false
		}
		base, ok := unparen(typed.X).(*ast.Ident)
		if !ok || base == nil {
			return nil, false
		}
		if _, ok := c.pass.TypesInfo.Uses[base].(*types.PkgName); !ok {
			return nil, false
		}
		obj := c.pass.TypesInfo.Uses[typed.Sel]
		return obj, obj != nil
	default:
		return nil, false
	}
}

func (c *checker) isExpectedBooleanConstant(expr ast.Expr, want bool) bool {
	expr = unparen(expr)
	if expr == nil || c.containsFunctionCall(expr) {
		return false
	}
	operand, ok := c.constantValue(expr)
	if !ok || operand.value == nil || operand.value.Kind() != constant.Bool {
		return false
	}
	return constant.BoolVal(operand.value) == want
}

func (c *checker) containsFunctionCall(expr ast.Expr) bool {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	found := false
	ast.Inspect(expr, func(node ast.Node) bool {
		if found {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok || call == nil {
			return true
		}
		if c.isTypeConversion(call) {
			return true
		}
		found = true
		return false
	})
	return found
}

func (c *checker) isTypeConversion(call *ast.CallExpr) bool {
	if call == nil || call.Fun == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	tv, ok := c.pass.TypesInfo.Types[unparen(call.Fun)]
	return ok && tv.IsType()
}

func (c *checker) report(call *ast.CallExpr, target testifyTarget, reason string) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(
		call.Pos(),
		"tautological assertion: %s %s; assert behavior under test instead of a fixed value",
		target.displayName(),
		reason,
	)
}

func (t testifyTarget) displayName() string {
	pkg := "assert"
	if t.packagePath == requireImportPath {
		pkg = "require"
	}
	if t.method {
		return pkg + ".Assertions." + t.name
	}
	return pkg + "." + t.name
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
