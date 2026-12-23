// Package testreinvoke defines a go/analysis rule that flags re-invoking or
// passing top-level TestXxx(*testing.T) functions from the same package.
package testreinvoke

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

// Analyzer reports references inside function bodies that invoke or pass a
// package-level Go test function from the same package.
var Analyzer = &analysis.Analyzer{
	Name:     "testreinvoke",
	Doc:      "testreinvoke reports references inside function bodies that invoke or pass a package-level TestXxx(*testing.T) function from the same package, which go test already runs independently",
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
	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			return true
		}
		if ident, ok := node.(*ast.Ident); ok && ident != nil && inFunctionBody(stack, ident.Pos()) {
			c.checkIdent(ident)
		}
		stack = append(stack, node)
		return true
	})
}

func inFunctionBody(stack []ast.Node, pos token.Pos) bool {
	for _, node := range stack {
		var body *ast.BlockStmt
		switch fn := node.(type) {
		case *ast.FuncDecl:
			if fn != nil {
				body = fn.Body
			}
		case *ast.FuncLit:
			if fn != nil {
				body = fn.Body
			}
		}
		if body != nil && pos >= body.Pos() && pos <= body.End() {
			return true
		}
	}
	return false
}

func (c *checker) checkIdent(ident *ast.Ident) {
	if ident == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	fn, ok := c.pass.TypesInfo.Uses[ident].(*types.Func)
	if !ok || fn == nil {
		return
	}
	if !c.isSamePackageTestFunc(fn) {
		return
	}
	c.report(ident, fn)
}

func (c *checker) isSamePackageTestFunc(fn *types.Func) bool {
	if fn == nil || c.pass == nil || c.pass.Pkg == nil {
		return false
	}
	if fn.Pkg() != c.pass.Pkg {
		return false
	}
	if !c.isPhysicalTestFile(fn.Pos()) {
		return false
	}
	if fn.Pkg().Scope().Lookup(fn.Name()) != fn {
		return false
	}
	if fn.Name() == "TestMain" || !isGoTestName(fn.Name()) {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil {
		return false
	}
	if sig.Recv() != nil || sig.Variadic() {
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

func (c *checker) report(ident *ast.Ident, fn *types.Func) {
	if c == nil || c.pass == nil || ident == nil || fn == nil || c.reported[ident.Pos()] {
		return
	}
	c.reported[ident.Pos()] = true
	helper := helperName(fn.Name())
	c.pass.Reportf(
		ident.Pos(),
		"re-invoking top-level test function %s; go test already runs it independently, so extract the shared test body into an unexported helper such as %s(t *testing.T) instead of invoking or passing %s",
		fn.Name(),
		helper,
		fn.Name(),
	)
}

func helperName(testName string) string {
	suffix := strings.TrimPrefix(testName, "Test")
	if suffix == "" {
		return "runTest"
	}
	return "run" + suffix
}
