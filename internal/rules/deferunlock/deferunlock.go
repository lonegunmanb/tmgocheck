// Package deferunlock defines a go/analysis rule that flags functions combining
// an unconditional deferred mutex unlock with an explicit unlock of the same lock.
package deferunlock

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports functions that mix an unconditional deferred sync.Mutex or
// sync.RWMutex Unlock/RUnlock with an explicit direct unlock on the same lock.
var Analyzer = &analysis.Analyzer{
	Name:     "deferunlock",
	Doc:      "deferunlock reports functions that combine an unconditional deferred mutex unlock with an explicit unlock on the same lock, which can panic with double unlock",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type lockKey struct {
	expr string
	kind string
}

type unlockSite struct {
	key  lockKey
	text string
	pos  token.Pos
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
		if !ok || file == nil || ast.IsGenerated(file) {
			return
		}
		c.checkFile(file)
	})

	return nil, nil
}

func (c *checker) checkFile(file *ast.File) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.FuncDecl:
			if typed != nil && typed.Body != nil {
				c.analyzeBody(typed.Body)
			}
		case *ast.FuncLit:
			if typed != nil && typed.Body != nil {
				c.analyzeBody(typed.Body)
			}
		}
		return true
	})
}

func (c *checker) analyzeBody(body *ast.BlockStmt) {
	if body == nil {
		return
	}
	deferred := make(map[lockKey]unlockSite)
	var explicit []unlockSite
	ast.Inspect(body, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.FuncLit:
			// Nested closures are analyzed as their own function bodies.
			return false
		case *ast.DeferStmt:
			if typed != nil && typed.Call != nil {
				if site, ok := c.unlockCall(typed.Call); ok {
					deferred[site.key] = site
				}
			}
			// Do not treat the deferred call itself as an explicit unlock.
			return false
		case *ast.CallExpr:
			if site, ok := c.unlockCall(typed); ok {
				explicit = append(explicit, site)
			}
		}
		return true
	})

	for _, site := range explicit {
		deferredSite, ok := deferred[site.key]
		if !ok {
			continue
		}
		c.report(site, deferredSite)
	}
}

func (c *checker) unlockCall(call *ast.CallExpr) (unlockSite, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return unlockSite{}, false
	}
	selector, ok := unwrapParens(call.Fun).(*ast.SelectorExpr)
	if !ok || selector == nil || selector.Sel == nil {
		return unlockSite{}, false
	}
	selection := c.pass.TypesInfo.Selections[selector]
	if selection == nil || selection.Kind() != types.MethodVal {
		return unlockSite{}, false
	}
	fn, ok := selection.Obj().(*types.Func)
	if !ok || !isSyncLockUnlock(fn) {
		return unlockSite{}, false
	}
	canonical := canonicalReceiver(c.pass, selector.X, selection)
	if canonical == "" {
		return unlockSite{}, false
	}
	receiver := types.ExprString(selector.X)
	if receiver == "" {
		receiver = canonical
	}
	return unlockSite{
		key: lockKey{
			expr: canonical,
			kind: fn.Name(),
		},
		text: receiver + "." + fn.Name() + "()",
		pos:  call.Pos(),
	}, true
}

func isSyncLockUnlock(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "sync" {
		return false
	}
	switch fn.Name() {
	case "Unlock", "RUnlock":
	default:
		return false
	}
	signature, ok := fn.Type().(*types.Signature)
	if !ok || signature == nil || signature.Recv() == nil {
		return false
	}
	named := namedType(signature.Recv().Type())
	if named == nil || named.Obj() == nil || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "sync" {
		return false
	}
	switch named.Obj().Name() {
	case "Mutex":
		return fn.Name() == "Unlock"
	case "RWMutex":
		return true
	default:
		return false
	}
}

func namedType(t types.Type) *types.Named {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if pointer, ok := t.(*types.Pointer); ok {
		t = types.Unalias(pointer.Elem())
	}
	named, _ := t.(*types.Named)
	return named
}

func canonicalReceiver(pass *analysis.Pass, expr ast.Expr, selection *types.Selection) string {
	base := canonicalExpr(pass, expr)
	if base == "" || selection == nil {
		return base
	}
	indices := selection.Index()
	if len(indices) <= 1 {
		return base
	}
	fields := embeddedFields(pass.TypesInfo.TypeOf(expr), indices[:len(indices)-1])
	if len(fields) == 0 {
		return base
	}
	for _, field := range fields {
		base += "." + fmt.Sprintf("obj:%p", field)
	}
	return base
}

func embeddedFields(t types.Type, indices []int) []*types.Var {
	if t == nil || len(indices) == 0 {
		return nil
	}
	fields := make([]*types.Var, 0, len(indices))
	for _, index := range indices {
		typ := dereferenceType(t)
		structType, ok := typ.Underlying().(*types.Struct)
		if !ok || structType == nil || index < 0 || index >= structType.NumFields() {
			return nil
		}
		field := structType.Field(index)
		if field == nil {
			return nil
		}
		fields = append(fields, field)
		t = field.Type()
	}
	return fields
}

func dereferenceType(t types.Type) types.Type {
	for {
		t = types.Unalias(t)
		pointer, ok := t.(*types.Pointer)
		if !ok || pointer == nil {
			return t
		}
		t = pointer.Elem()
	}
}

func canonicalExpr(pass *analysis.Pass, expr ast.Expr) string {
	if pass == nil || pass.TypesInfo == nil || expr == nil {
		return ""
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if obj := pass.TypesInfo.Uses[typed]; obj != nil {
			return fmt.Sprintf("obj:%p", obj)
		}
		if obj := pass.TypesInfo.Defs[typed]; obj != nil {
			return fmt.Sprintf("obj:%p", obj)
		}
		return "ident:" + typed.Name
	case *ast.SelectorExpr:
		base := canonicalExpr(pass, typed.X)
		if base == "" {
			return ""
		}
		field := ""
		if typed.Sel != nil {
			if obj := pass.TypesInfo.Uses[typed.Sel]; obj != nil {
				field = fmt.Sprintf("obj:%p", obj)
			} else {
				field = typed.Sel.Name
			}
		}
		return base + "." + field
	case *ast.StarExpr:
		return canonicalExpr(pass, typed.X)
	case *ast.UnaryExpr:
		if typed.Op == token.AND {
			return canonicalExpr(pass, typed.X)
		}
		return "unary:" + typed.Op.String() + ":" + canonicalExpr(pass, typed.X)
	case *ast.IndexExpr:
		return canonicalExpr(pass, typed.X) + "[" + canonicalExpr(pass, typed.Index) + "]"
	default:
		return types.ExprString(expr)
	}
}

func (c *checker) report(explicit, deferred unlockSite) {
	if c == nil || c.pass == nil || explicit.pos == 0 {
		return
	}
	pos := explicit.pos
	if c.reported[pos] {
		return
	}
	c.reported[pos] = true
	c.pass.Reportf(
		pos,
		"unconditional defer %s and explicit %s in the same function can double-unlock; split the locked section into a helper, use explicit paired Lock()/Unlock() calls (or RLock()/RUnlock() for read locks), or guard the defer with a boolean flag such as defer func() { if locked { %s } }()",
		deferred.text,
		explicit.text,
		explicit.text,
	)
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
