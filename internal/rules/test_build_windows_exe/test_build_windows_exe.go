// Package test_build_windows_exe defines a go/analysis rule that reports test
// calls to exec.Command or exec.CommandContext that run "go build -o" with a
// static output path missing the Windows ".exe" suffix when the call is
// reachable on Windows.
package test_build_windows_exe

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports tests that invoke "go build -o" with a static output path
// missing the Windows ".exe" suffix when the call can execute on Windows.
var Analyzer = &analysis.Analyzer{
	Name:     "test_build_windows_exe",
	Doc:      "test_build_windows_exe reports tests that run go build -o with a static output path missing the Windows .exe suffix when the call is reachable on Windows; calls guarded by runtime.GOOS branches, Windows skips, or non-Windows build constraints are ignored",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type localBinding struct {
	expr    ast.Expr
	mutable bool
}

type checker struct {
	pass          *analysis.Pass
	reported      map[token.Pos]bool
	locals        map[types.Object]*localBinding
	packageConsts map[types.Object]ast.Expr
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
		pass:          pass,
		reported:      make(map[token.Pos]bool),
		packageConsts: collectPackageConstants(pass),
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
	if !strings.HasSuffix(filename, "_test.go") {
		return true
	}
	source := c.readSource(file, filename)
	return !fileBuildableOnWindows(source, filename)
}

func (c *checker) checkFile(file *ast.File) {
	c.locals = collectLocalBindings(c.pass, file)
	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			return true
		}
		if call, ok := node.(*ast.CallExpr); ok && call != nil {
			c.checkCall(call, stack)
		}
		stack = append(stack, node)
		return true
	})
}

func (c *checker) checkCall(call *ast.CallExpr, stack []ast.Node) {
	if c == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	fn := c.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "os/exec" {
		return
	}
	var goIndex int
	switch fn.Name() {
	case "Command":
		goIndex = 0
	case "CommandContext":
		goIndex = 1
	default:
		return
	}
	if len(call.Args) <= goIndex+1 {
		return
	}
	command, ok := c.staticString(call.Args[goIndex])
	if !ok || command != "go" {
		return
	}
	subcommand, ok := c.staticString(call.Args[goIndex+1])
	if !ok || subcommand != "build" {
		return
	}
	if c.unreachableOnWindows(stack) {
		return
	}
	flags := call.Args[goIndex+2:]
	if c.nonExecutableBuildMode(flags) {
		return
	}
	out := c.findBuildOutput(flags)
	if c.classifyBuildOutput(out) != outputMissingExe {
		return
	}
	c.report(call, out)
}

type localCollector struct {
	pass     *analysis.Pass
	info     *types.Info
	bindings map[types.Object]*localBinding
}

func collectLocalBindings(pass *analysis.Pass, file *ast.File) map[types.Object]*localBinding {
	bindings := make(map[types.Object]*localBinding)
	if pass == nil || pass.TypesInfo == nil || file == nil {
		return bindings
	}
	collector := &localCollector{pass: pass, info: pass.TypesInfo, bindings: bindings}
	ast.Inspect(file, collector.inspect)
	return bindings
}

func (c *localCollector) inspect(node ast.Node) bool {
	switch typed := node.(type) {
	case *ast.AssignStmt:
		c.recordAssign(typed)
	case *ast.ValueSpec:
		c.recordValueSpec(typed)
	case *ast.IncDecStmt:
		if typed != nil {
			c.markMutable(typed.X)
		}
	case *ast.RangeStmt:
		if typed != nil && typed.Tok != token.DEFINE {
			c.markMutable(typed.Key)
			c.markMutable(typed.Value)
		}
	case *ast.UnaryExpr:
		if typed != nil && typed.Op == token.AND {
			c.markMutable(typed.X)
		}
	}
	return true
}

func (c *localCollector) recordAssign(stmt *ast.AssignStmt) {
	if stmt == nil {
		return
	}
	if stmt.Tok != token.DEFINE {
		for _, lhs := range stmt.Lhs {
			c.markMutable(lhs)
		}
		return
	}
	for i, lhs := range stmt.Lhs {
		id, ok := lhs.(*ast.Ident)
		if !ok || id == nil {
			continue
		}
		if obj := c.info.Defs[id]; obj != nil {
			var expr ast.Expr
			if len(stmt.Lhs) == len(stmt.Rhs) {
				expr = stmt.Rhs[i]
			}
			c.add(obj, expr)
		} else {
			c.markObject(c.info.Uses[id])
		}
	}
}

func (c *localCollector) recordValueSpec(spec *ast.ValueSpec) {
	if spec == nil {
		return
	}
	for i, name := range spec.Names {
		obj := c.info.Defs[name]
		var expr ast.Expr
		if len(spec.Names) == len(spec.Values) {
			expr = spec.Values[i]
		} else if len(spec.Names) == 1 && len(spec.Values) == 1 {
			expr = spec.Values[0]
		}
		c.add(obj, expr)
	}
}

func (c *localCollector) isLocal(obj types.Object) bool {
	if obj == nil {
		return false
	}
	return c.pass.Pkg == nil || obj.Parent() != c.pass.Pkg.Scope()
}

func (c *localCollector) add(obj types.Object, expr ast.Expr) {
	if obj == nil || !c.isLocal(obj) {
		return
	}
	if existing := c.bindings[obj]; existing != nil {
		existing.mutable = true
		return
	}
	c.bindings[obj] = &localBinding{expr: expr, mutable: expr == nil}
}

func (c *localCollector) markObject(obj types.Object) {
	if binding := c.bindings[obj]; binding != nil {
		binding.mutable = true
	}
}

func (c *localCollector) markMutable(expr ast.Expr) {
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed != nil {
			c.markObject(c.info.Uses[typed])
		}
	case *ast.SelectorExpr:
		if typed != nil {
			c.markMutable(typed.X)
		}
	case *ast.IndexExpr:
		if typed != nil {
			c.markMutable(typed.X)
		}
	case *ast.StarExpr:
		if typed != nil {
			c.markMutable(typed.X)
		}
	}
}

func collectPackageConstants(pass *analysis.Pass) map[types.Object]ast.Expr {
	consts := make(map[types.Object]ast.Expr)
	if pass == nil || pass.TypesInfo == nil {
		return consts
	}
	for _, file := range pass.Files {
		if file == nil {
			continue
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen == nil || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				valueSpec, ok := spec.(*ast.ValueSpec)
				if !ok || valueSpec == nil || len(valueSpec.Names) != len(valueSpec.Values) {
					continue
				}
				for i, name := range valueSpec.Names {
					if obj := pass.TypesInfo.Defs[name]; obj != nil {
						consts[obj] = valueSpec.Values[i]
					}
				}
			}
		}
	}
	return consts
}

func (c *checker) resolvePackageConstExpr(expr ast.Expr) ast.Expr {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return expr
	}
	expr = unwrapParens(expr)
	id, ok := expr.(*ast.Ident)
	if !ok || id == nil {
		return expr
	}
	obj := c.pass.TypesInfo.Uses[id]
	if obj == nil {
		return expr
	}
	if _, ok := obj.(*types.Const); !ok {
		return expr
	}
	initializer := c.packageConsts[obj]
	if initializer == nil {
		return expr
	}
	return initializer
}

func (c *checker) resolveLocalExpr(expr ast.Expr) ast.Expr {
	return c.resolveLocalExprDepth(expr, 0)
}

func (c *checker) resolveConstExpr(expr ast.Expr) ast.Expr {
	for depth := 0; depth < 16; depth++ {
		expr = unwrapParens(expr)
		resolved := c.resolveLocalExprDepth(expr, 0)
		if resolved == expr {
			resolved = c.resolvePackageConstExpr(expr)
		}
		if resolved == expr {
			return expr
		}
		expr = resolved
	}
	return unwrapParens(expr)
}

func (c *checker) resolveLocalExprDepth(expr ast.Expr, depth int) ast.Expr {
	if depth > 16 {
		return unwrapParens(expr)
	}
	expr = unwrapParens(expr)
	id, ok := expr.(*ast.Ident)
	if !ok || id == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return expr
	}
	obj := c.pass.TypesInfo.Uses[id]
	if obj == nil {
		obj = c.pass.TypesInfo.Defs[id]
	}
	binding := c.locals[obj]
	if binding == nil || binding.mutable || binding.expr == nil {
		return expr
	}
	return c.resolveLocalExprDepth(binding.expr, depth+1)
}

func (c *checker) report(call *ast.CallExpr, out buildOutput) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	if c.pass.Report == nil {
		return
	}
	c.pass.Report(analysis.Diagnostic{
		Pos: call.Pos(),
		Message: fmt.Sprintf(
			"go build -o %s is missing the .exe suffix required on Windows; append .exe when runtime.GOOS == \"windows\" or gate the test with //go:build !windows",
			c.describeBuildOutput(out),
		),
	})
}

func (c *checker) calleeFunc(call *ast.CallExpr) *types.Func {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil || call.Fun == nil {
		return nil
	}
	switch fun := unwrapParens(call.Fun).(type) {
	case *ast.Ident:
		fn, _ := c.pass.TypesInfo.Uses[fun].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if fun == nil {
			return nil
		}
		fn, _ := c.pass.TypesInfo.Uses[fun.Sel].(*types.Func)
		return fn
	}
	return nil
}

func (c *checker) isPkgFunc(call *ast.CallExpr, pkgPath, name string) bool {
	fn := c.calleeFunc(call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == pkgPath && fn.Name() == name
}

func (c *checker) isFilepathCall(call *ast.CallExpr, name string) bool {
	return c.isPkgFunc(call, "path/filepath", name)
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

func (c *checker) staticString(expr ast.Expr) (string, bool) {
	return c.staticStringDepth(expr, 0)
}

func (c *checker) staticStringDepth(expr ast.Expr, depth int) (string, bool) {
	if depth > 16 || c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return "", false
	}
	expr = unwrapParens(expr)
	if resolved := c.resolveLocalExprDepth(expr, 0); resolved != expr {
		return c.staticStringDepth(resolved, depth+1)
	}
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), true
	}
	if lit, ok := expr.(*ast.BasicLit); ok && lit != nil && lit.Kind == token.STRING {
		if value, err := strconv.Unquote(lit.Value); err == nil {
			return value, true
		}
	}
	if bin, ok := expr.(*ast.BinaryExpr); ok && bin != nil && bin.Op == token.ADD {
		parts := flattenConcat(bin)
		var value strings.Builder
		for _, part := range parts {
			partValue, ok := c.staticStringDepth(part, depth+1)
			if !ok {
				return "", false
			}
			value.WriteString(partValue)
		}
		return value.String(), true
	}
	if call, ok := expr.(*ast.CallExpr); ok && call != nil && c.isFilepathCall(call, "Join") {
		return c.evalFilepathJoin(call)
	}
	return "", false
}

func (c *checker) resolvedString(expr ast.Expr) (string, bool) {
	return c.staticStringDepth(expr, 0)
}

func (c *checker) evalFilepathJoin(call *ast.CallExpr) (string, bool) {
	if call == nil {
		return "", false
	}
	if len(call.Args) == 0 {
		return "", true
	}
	parts := make([]string, 0, len(call.Args))
	for _, arg := range call.Args {
		value, ok := c.staticString(arg)
		if !ok {
			return "", false
		}
		parts = append(parts, value)
	}
	return filepath.ToSlash(filepath.Join(parts...)), true
}
