// Package grpc_server_stream_send_concurrent defines a go/analysis rule that
// flags unsynchronized concurrent Send and SendMsg calls on gRPC ServerStream
// implementations inside goroutine closures and callback function literals.
package grpc_server_stream_send_concurrent

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports unsynchronized concurrent Send and SendMsg calls on gRPC
// ServerStream implementations inside goroutine closures and callback function
// literals.
var Analyzer = &analysis.Analyzer{
	Name: "grpc_server_stream_send_concurrent",
	Doc: "grpc_server_stream_send_concurrent reports Send and SendMsg calls on gRPC ServerStream " +
		"implementations inside goroutine closures or callback function literals when no sync.Mutex or " +
		"sync.RWMutex Lock is held in the enclosing closure; direct sequential sends, guarded sends, " +
		"non-ServerStream receivers, tests, and generated files are ignored",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass           *analysis.Pass
	reported       map[token.Pos]bool
	aliases        map[types.Object]ast.Expr
	funcLits       map[types.Object][]*ast.FuncLit
	activeFuncLits map[*ast.FuncLit]bool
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
		pass:           pass,
		reported:       make(map[token.Pos]bool),
		aliases:        make(map[types.Object]ast.Expr),
		funcLits:       make(map[types.Object][]*ast.FuncLit),
		activeFuncLits: make(map[*ast.FuncLit]bool),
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
	if file == nil || c == nil || c.pass == nil || c.pass.Fset == nil {
		return true
	}
	if ast.IsGenerated(file) {
		return true
	}
	filename := c.pass.Fset.PositionFor(file.Pos(), false).Filename
	return strings.HasSuffix(filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	if file == nil {
		return
	}
	c.indexBindings(file)
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			if typed != nil && typed.Body != nil {
				c.analyzeFuncBody(typed.Body, initialStates(), false)
			}
		case *ast.GenDecl:
			c.checkGenDecl(typed)
		}
	}
}

func (c *checker) indexBindings(file *ast.File) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || file == nil {
		return
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.AssignStmt:
			c.indexAssignBindings(typed)
		case *ast.ValueSpec:
			c.indexValueSpecBindings(typed)
		}
		return true
	})
}

func (c *checker) indexAssignBindings(stmt *ast.AssignStmt) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || stmt == nil {
		return
	}
	if (stmt.Tok != token.DEFINE && stmt.Tok != token.ASSIGN) || len(stmt.Lhs) != len(stmt.Rhs) {
		return
	}
	for index, left := range stmt.Lhs {
		ident, ok := unparen(left).(*ast.Ident)
		if !ok || ident == nil {
			continue
		}
		object := c.pass.TypesInfo.Defs[ident]
		if object == nil {
			object = c.pass.TypesInfo.Uses[ident]
		}
		c.indexBinding(object, stmt.Rhs[index])
	}
}

func (c *checker) indexValueSpecBindings(spec *ast.ValueSpec) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || spec == nil || len(spec.Names) != len(spec.Values) {
		return
	}
	for index, name := range spec.Names {
		c.indexBinding(c.pass.TypesInfo.Defs[name], spec.Values[index])
	}
}

func (c *checker) indexBinding(object types.Object, expr ast.Expr) {
	if c == nil || object == nil || expr == nil {
		return
	}
	expr = unparen(expr)
	if _, exists := c.aliases[object]; !exists {
		c.aliases[object] = expr
	}
	if lit, ok := expr.(*ast.FuncLit); ok && lit != nil {
		c.funcLits[object] = append(c.funcLits[object], lit)
	}
}

func (c *checker) boundFuncLits(expr ast.Expr) []*ast.FuncLit {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	return c.boundFuncLitsSeen(expr, make(map[types.Object]bool))
}

func (c *checker) boundFuncLitsSeen(expr ast.Expr, seen map[types.Object]bool) []*ast.FuncLit {
	expr = unparen(expr)
	if lit, ok := expr.(*ast.FuncLit); ok && lit != nil {
		return []*ast.FuncLit{lit}
	}
	ident, ok := expr.(*ast.Ident)
	if !ok || ident == nil {
		return nil
	}
	object := c.pass.TypesInfo.Uses[ident]
	if object == nil {
		object = c.pass.TypesInfo.Defs[ident]
	}
	if object == nil {
		return nil
	}
	if seen[object] {
		return nil
	}
	seen[object] = true
	if lits := c.funcLits[object]; len(lits) > 0 {
		return lits
	}
	alias, ok := c.aliases[object]
	if !ok || alias == nil {
		return nil
	}
	return c.boundFuncLitsSeen(alias, seen)
}

func (c *checker) checkGenDecl(decl *ast.GenDecl) {
	if decl == nil || (decl.Tok != token.VAR && decl.Tok != token.CONST) {
		return
	}
	for _, spec := range decl.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		for _, value := range valueSpec.Values {
			c.analyzeExpr(value, initialStates(), false)
		}
	}
}

func (c *checker) isServerStreamSendCall(call *ast.CallExpr) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return false
	}
	selector, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || selector == nil || selector.Sel == nil {
		return false
	}
	if selector.Sel.Name != "Send" && selector.Sel.Name != "SendMsg" {
		return false
	}
	selection := c.pass.TypesInfo.Selections[selector]
	if selection == nil || selection.Kind() != types.MethodVal {
		return false
	}
	return isServerStreamType(c.pass.TypesInfo.TypeOf(selector.X))
}

func (c *checker) reportSendCall(call *ast.CallExpr) {
	if c == nil || c.pass == nil || c.pass.Report == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	selector, _ := unparen(call.Fun).(*ast.SelectorExpr)
	if selector == nil || selector.Sel == nil {
		return
	}
	receiver := types.ExprString(selector.X)
	if receiver == "" {
		receiver = "stream"
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(
		call.Pos(),
		"unsynchronized concurrent call to %s.%s on a gRPC ServerStream; acquire a sync.Mutex or sync.RWMutex Lock in the enclosing closure before sending",
		receiver,
		selector.Sel.Name,
	)
}
