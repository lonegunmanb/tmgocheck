package locked_method_without_lock

import (
	"go/ast"
	"go/token"
	"go/types"
)

func (c *checker) receiverEscapedBefore(call *ast.CallExpr, receiver ast.Expr) bool {
	if c == nil || call == nil || c.caller == nil || c.caller.constructor == nil || c.caller.body == nil {
		return true
	}
	root := c.receiverRoot(receiver)
	if root == nil {
		return !c.isFreshReceiverExpr(receiver)
	}
	if !c.caller.locals[root] {
		// Parameters and package-level receivers may already be shared before
		// the constructor runs, so they do not receive the constructor exemption.
		return true
	}

	parents, nodes := precedingNodes(c.caller.body, call.Pos())
	targets := map[types.Object]bool{root: true}
	for changed := true; changed; {
		changed = false
		for _, node := range nodes {
			switch typed := node.(type) {
			case *ast.AssignStmt:
				if typed == nil || len(typed.Lhs) != len(typed.Rhs) {
					continue
				}
				for index, left := range typed.Lhs {
					ident, ok := unwrapParens(left).(*ast.Ident)
					if !ok || ident == nil || ident.Name == "_" {
						continue
					}
					object := c.pass.TypesInfo.Defs[ident]
					if object == nil {
						object = c.pass.TypesInfo.Uses[ident]
					}
					if object != nil && c.caller.locals[object] && !targets[object] && c.exprReferencesAny(typed.Rhs[index], targets) {
						targets[object] = true
						changed = true
					}
				}
			case *ast.ValueSpec:
				if typed == nil || len(typed.Names) != len(typed.Values) {
					continue
				}
				for index, name := range typed.Names {
					if name == nil || name.Name == "_" {
						continue
					}
					object := c.pass.TypesInfo.Defs[name]
					if object != nil && c.caller.locals[object] && !targets[object] && c.exprReferencesAny(typed.Values[index], targets) {
						targets[object] = true
						changed = true
					}
				}
			}
		}
	}

	for _, node := range nodes {
		ident, ok := node.(*ast.Ident)
		if !ok || ident == nil {
			continue
		}
		object := c.pass.TypesInfo.Uses[ident]
		if object == nil || !targets[object] || object.Pos() == ident.Pos() {
			continue
		}
		if c.identEscapes(ident, parents) {
			return true
		}
	}
	return false
}

func precedingNodes(body *ast.BlockStmt, limit token.Pos) (map[ast.Node]ast.Node, []ast.Node) {
	parents := make(map[ast.Node]ast.Node)
	var nodes []ast.Node
	var stack []ast.Node
	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if node.Pos() >= limit {
			return false
		}
		if len(stack) > 0 {
			parents[node] = stack[len(stack)-1]
		}
		stack = append(stack, node)
		nodes = append(nodes, node)
		return true
	})
	return parents, nodes
}

func (c *checker) exprReferencesAny(expr ast.Expr, targets map[types.Object]bool) bool {
	found := false
	ast.Inspect(expr, func(node ast.Node) bool {
		if found {
			return false
		}
		ident, ok := node.(*ast.Ident)
		if !ok || ident == nil {
			return true
		}
		object := c.pass.TypesInfo.Uses[ident]
		if object == nil {
			object = c.pass.TypesInfo.Defs[ident]
		}
		if targets[object] {
			found = true
			return false
		}
		return true
	})
	return found
}

func (c *checker) identEscapes(ident *ast.Ident, parents map[ast.Node]ast.Node) bool {
	var current ast.Node = ident
	for {
		parent := parents[current]
		if parent == nil {
			return false
		}
		switch typed := parent.(type) {
		case *ast.SelectorExpr:
			current = typed
		case *ast.IndexExpr:
			current = typed
		case *ast.IndexListExpr:
			current = typed
		case *ast.SliceExpr:
			current = typed
		case *ast.StarExpr:
			current = typed
		case *ast.ParenExpr:
			current = typed
		case *ast.UnaryExpr:
			current = typed
		case *ast.BinaryExpr:
			current = typed
		case *ast.TypeAssertExpr:
			current = typed
		case *ast.KeyValueExpr:
			current = typed
		case *ast.CompositeLit:
			current = typed
		case *ast.Ellipsis:
			current = typed
		case *ast.FuncLit:
			current = typed
		case *ast.CallExpr:
			if typed.Fun == current {
				current = typed
				continue
			}
			for _, arg := range typed.Args {
				if arg == current {
					return true
				}
			}
			return false
		case *ast.AssignStmt:
			for _, right := range typed.Rhs {
				if right == current {
					return c.assignmentEscapes(typed.Lhs)
				}
			}
			return false
		case *ast.ValueSpec:
			return false
		case *ast.SendStmt:
			return typed.Value == current
		case *ast.ReturnStmt:
			for _, result := range typed.Results {
				if result == current {
					return true
				}
			}
			return false
		case *ast.GoStmt:
			return true
		case *ast.DeferStmt:
			return false
		case *ast.ExprStmt:
			return false
		case *ast.BlockStmt:
			return false
		case *ast.IfStmt:
			if typed.Cond == current {
				return false
			}
			current = typed
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.CaseClause, *ast.CommClause, *ast.DeclStmt, *ast.LabeledStmt:
			return false
		default:
			current = typed
		}
	}
}

func (c *checker) assignmentEscapes(lhs []ast.Expr) bool {
	for _, target := range lhs {
		ident, ok := unwrapParens(target).(*ast.Ident)
		if !ok || ident == nil {
			return true
		}
		if ident.Name == "_" {
			continue
		}
		object := c.pass.TypesInfo.Defs[ident]
		if object == nil {
			object = c.pass.TypesInfo.Uses[ident]
		}
		if object == nil || c.caller == nil || !c.caller.locals[object] {
			return true
		}
	}
	return false
}

func (c *checker) receiverRoot(expr ast.Expr) types.Object {
	if expr == nil {
		return nil
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if object := c.pass.TypesInfo.Uses[typed]; object != nil {
			return object
		}
		return c.pass.TypesInfo.Defs[typed]
	case *ast.SelectorExpr:
		return c.receiverRoot(typed.X)
	case *ast.IndexExpr:
		return c.receiverRoot(typed.X)
	case *ast.IndexListExpr:
		return c.receiverRoot(typed.X)
	case *ast.SliceExpr:
		return c.receiverRoot(typed.X)
	case *ast.StarExpr:
		return c.receiverRoot(typed.X)
	case *ast.UnaryExpr:
		if typed.Op == token.AND {
			return c.receiverRoot(typed.X)
		}
	case *ast.TypeAssertExpr:
		return c.receiverRoot(typed.X)
	}
	return nil
}

func (c *checker) isFreshReceiverExpr(expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.UnaryExpr:
		if typed.Op == token.AND {
			return c.isFreshReceiverExpr(typed.X)
		}
	case *ast.StarExpr:
		return c.isFreshReceiverExpr(typed.X)
	case *ast.CompositeLit:
		return true
	case *ast.CallExpr:
		ident, ok := unwrapParens(typed.Fun).(*ast.Ident)
		if !ok || ident == nil || ident.Name != "new" {
			return false
		}
		object := c.pass.TypesInfo.Uses[ident]
		builtin, ok := object.(*types.Builtin)
		return ok && builtin.Name() == "new"
	}
	return false
}
