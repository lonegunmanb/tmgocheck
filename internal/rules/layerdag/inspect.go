package layerdag

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
)

type importUsage struct {
	used      map[string]bool
	nonExempt map[string]bool
}

type checker struct {
	pass          *analysis.Pass
	config        *compiledConfig
	modulePath    string
	callerPackage string
	callerLayer   int
}

func (c *checker) checkFiles(insp *inspector.Inspector) error {
	var firstErr error
	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		if firstErr != nil {
			return
		}
		file, ok := node.(*ast.File)
		if !ok || file == nil || ast.IsGenerated(file) {
			return
		}
		if err := c.checkImports(file, c.collectFileUsage(file)); err != nil {
			firstErr = err
			return
		}
		if err := c.checkCalls(file); err != nil {
			firstErr = err
		}
	})

	return firstErr
}

func (c *checker) checkImports(file *ast.File, usage importUsage) error {
	for _, spec := range file.Imports {
		if spec == nil || spec.Path == nil {
			continue
		}
		importPath, ok := unquoteImportPath(spec.Path.Value)
		if !ok {
			continue
		}
		calleeLayer, ok, err := c.config.classify(importPath, c.modulePath)
		if err != nil {
			return err
		}
		if !ok || calleeLayer >= c.callerLayer {
			continue
		}
		if c.config.isExemptPackage(importPath, c.modulePath) {
			continue
		}
		if !isBlankImport(spec) && c.importOnlyUsesExemptSymbols(importPath, usage) {
			continue
		}
		c.reportImport(spec.Pos(), importPath, calleeLayer)
	}

	return nil
}

func isBlankImport(spec *ast.ImportSpec) bool {
	return spec != nil && spec.Name != nil && spec.Name.Name == "_"
}

func (c *checker) importOnlyUsesExemptSymbols(importPath string, usage importUsage) bool {
	if !c.config.hasExemptSymbolPatterns() {
		return false
	}

	return usage.used[importPath] && !usage.nonExempt[importPath]
}

func (c *checker) checkCalls(file *ast.File) error {
	var stack []ast.Node
	var firstErr error
	ast.Inspect(file, func(node ast.Node) bool {
		if firstErr != nil {
			return false
		}
		if node == nil {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			return true
		}
		if call, ok := node.(*ast.CallExpr); ok && call != nil {
			if err := c.checkCall(call, stack); err != nil {
				firstErr = err
				return false
			}
		}
		stack = append(stack, node)
		return true
	})

	return firstErr
}

func (c *checker) checkCall(call *ast.CallExpr, stack []ast.Node) error {
	if isAsyncCall(call, stack) {
		return nil
	}
	object := c.calleeObject(call)
	if object == nil {
		return nil
	}
	if _, ok := object.(*types.PkgName); ok {
		return nil
	}
	pkg := object.Pkg()
	if pkg == nil || pkg.Path() == "" || pkg.Path() == c.callerPackage {
		return nil
	}
	calleePackage := pkg.Path()
	calleeLayer, ok, err := c.config.classify(calleePackage, c.modulePath)
	if err != nil {
		return err
	}
	if !ok || calleeLayer >= c.callerLayer {
		return nil
	}
	if c.config.isExemptPackage(calleePackage, c.modulePath) {
		return nil
	}
	names := symbolNames(object)
	if c.config.isExemptSymbol(calleePackage, c.modulePath, names) {
		return nil
	}
	c.reportCall(call.Pos(), displaySymbol(object, names), calleePackage, calleeLayer)

	return nil
}

func (c *checker) calleeObject(call *ast.CallExpr) types.Object {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return nil
	}
	switch fun := unwrapCallFun(call.Fun).(type) {
	case *ast.Ident:
		return c.pass.TypesInfo.Uses[fun]
	case *ast.SelectorExpr:
		if fun == nil {
			return nil
		}
		if selection, ok := c.pass.TypesInfo.Selections[fun]; ok && selection != nil {
			return selection.Obj()
		}
		if fun.Sel == nil {
			return nil
		}
		return c.pass.TypesInfo.Uses[fun.Sel]
	default:
		return nil
	}
}

func unwrapCallFun(expr ast.Expr) ast.Expr {
	for {
		switch typed := expr.(type) {
		case *ast.ParenExpr:
			if typed == nil {
				return expr
			}
			expr = typed.X
		case *ast.IndexExpr:
			if typed == nil {
				return expr
			}
			expr = typed.X
		case *ast.IndexListExpr:
			if typed == nil {
				return expr
			}
			expr = typed.X
		default:
			return expr
		}
	}
}

func isAsyncCall(call *ast.CallExpr, stack []ast.Node) bool {
	for index := len(stack) - 1; index >= 0; index-- {
		goStmt, ok := stack[index].(*ast.GoStmt)
		if !ok || goStmt == nil || goStmt.Call == nil {
			continue
		}
		if goStmt.Call == call {
			return true
		}
		funcLit, ok := unwrapCallFun(goStmt.Call.Fun).(*ast.FuncLit)
		if !ok || funcLit == nil || funcLit.Body == nil {
			continue
		}
		if call.Pos() >= funcLit.Body.Pos() && call.End() <= funcLit.Body.End() {
			return true
		}
	}

	return false
}

func (c *checker) collectFileUsage(file *ast.File) importUsage {
	usage := importUsage{
		used:      make(map[string]bool),
		nonExempt: make(map[string]bool),
	}
	if file == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return usage
	}
	record := func(object types.Object) {
		if object == nil {
			return
		}
		if _, ok := object.(*types.PkgName); ok {
			return
		}
		if _, ok := object.(*types.Builtin); ok {
			return
		}
		pkg := object.Pkg()
		if pkg == nil || pkg.Path() == "" || pkg.Path() == c.callerPackage {
			return
		}
		path := pkg.Path()
		usage.used[path] = true
		if !c.config.isExemptSymbol(path, c.modulePath, symbolNames(object)) {
			usage.nonExempt[path] = true
		}
	}

	for identifier, object := range c.pass.TypesInfo.Uses {
		if identifier == nil || identifier.Pos() < file.Pos() || identifier.End() > file.End() {
			continue
		}
		record(object)
	}
	for selector, selection := range c.pass.TypesInfo.Selections {
		if selector == nil || selector.Pos() < file.Pos() || selector.End() > file.End() {
			continue
		}
		if selection != nil {
			record(selection.Obj())
		}
	}

	return usage
}

func symbolNames(object types.Object) []string {
	if object == nil {
		return nil
	}
	function, ok := object.(*types.Func)
	if !ok {
		if name := object.Name(); name != "" {
			return []string{name}
		}
		return nil
	}
	name := function.Name()
	names := []string{name}
	if signature, ok := function.Type().(*types.Signature); ok && signature.Recv() != nil {
		if receiver := namedTypeName(signature.Recv().Type()); receiver != "" {
			names = append(names, receiver+"."+name)
		}
	}

	return names
}

func displaySymbol(object types.Object, names []string) string {
	if function, ok := object.(*types.Func); ok {
		if signature, ok := function.Type().(*types.Signature); ok && signature.Recv() != nil {
			if receiver := namedTypeName(signature.Recv().Type()); receiver != "" {
				return receiver + "." + function.Name()
			}
		}
	}
	if name := object.Name(); name != "" {
		return name
	}
	if len(names) > 0 {
		return names[0]
	}

	return "<unknown>"
}

func namedTypeName(typ types.Type) string {
	for {
		typ = types.Unalias(typ)
		if pointer, ok := typ.(*types.Pointer); ok {
			typ = pointer.Elem()
			continue
		}
		named, ok := typ.(*types.Named)
		if !ok || named == nil || named.Obj() == nil {
			return ""
		}
		return named.Obj().Name()
	}
}

func (c *checker) reportImport(pos token.Pos, calleePackage string, calleeLayer int) {
	c.report(pos, fmt.Sprintf(
		"layerdag: package %q (layer %d) must not import %q (layer %d); use asynchronous Outbox/PubSub notifications for upward layer communication",
		c.callerPackage,
		c.callerLayer,
		calleePackage,
		calleeLayer,
	))
}

func (c *checker) reportCall(pos token.Pos, symbol, calleePackage string, calleeLayer int) {
	c.report(pos, fmt.Sprintf(
		"layerdag: package %q (layer %d) must not synchronously invoke %s from %q (layer %d); use asynchronous Outbox/PubSub notifications for upward layer communication",
		c.callerPackage,
		c.callerLayer,
		symbol,
		calleePackage,
		calleeLayer,
	))
}

func (c *checker) report(pos token.Pos, message string) {
	if c == nil || c.pass == nil || c.pass.Report == nil {
		return
	}
	c.pass.Report(analysis.Diagnostic{Pos: pos, Message: message})
}
