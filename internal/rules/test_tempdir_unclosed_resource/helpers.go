package test_tempdir_unclosed_resource

import (
	"go/ast"
	"go/types"
)

func (c *checker) isSelfCleaningTestHelper(call *ast.CallExpr) bool {
	if call == nil || !c.callPassesTestingTB(call) {
		return false
	}
	fn := c.calleeFunc(call.Fun)
	if fn == nil {
		return false
	}
	decl, inPkg := c.funcDecls[fn]
	if !inPkg {
		return false
	}
	return c.funcCleansReturnedCloser(fn, decl, make(map[*types.Func]bool))
}

func (c *checker) funcCleansReturnedCloser(fn *types.Func, decl *ast.FuncDecl, visiting map[*types.Func]bool) bool {
	if res, ok := c.selfCleanMemo[fn]; ok {
		return res
	}
	if decl == nil || decl.Body == nil || visiting[fn] {
		return false
	}
	visiting[fn] = true

	cleaned := c.collectCleanupClosedObjs(decl.Body)
	parentEdges := c.collectSimpleHandoffEdges(decl.Body)
	namedReturns := collectNamedResults(c, decl.Type)

	hasCloserReturn := false
	allCleaned := true
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		if _, isLit := node.(*ast.FuncLit); isLit {
			return false
		}
		ret, ok := node.(*ast.ReturnStmt)
		if !ok || ret == nil {
			return true
		}
		has, okClean := c.checkReturnCleaned(ret, namedReturns, cleaned, parentEdges, visiting)
		if has {
			hasCloserReturn = true
		}
		if !okClean {
			allCleaned = false
		}
		return false
	})

	result := hasCloserReturn && allCleaned
	c.selfCleanMemo[fn] = result
	return result
}

func (c *checker) checkReturnCleaned(
	ret *ast.ReturnStmt,
	namedReturns []types.Object,
	cleaned map[types.Object]bool,
	parentEdges map[types.Object][]types.Object,
	visiting map[*types.Func]bool,
) (hasCloser bool, allCleaned bool) {
	allCleaned = true
	if len(ret.Results) == 0 {
		for _, obj := range namedReturns {
			if !hasCloseMethod(obj.Type()) {
				continue
			}
			hasCloser = true
			if !objReachesSet(obj, cleaned, parentEdges) {
				allCleaned = false
			}
		}
		return hasCloser, allCleaned
	}
	for _, expr := range ret.Results {
		typ := c.pass.TypesInfo.TypeOf(expr)
		if !hasCloseMethod(typ) || isNilIdent(expr) {
			continue
		}
		hasCloser = true
		if !c.returnExprIsCleaned(expr, cleaned, parentEdges, visiting) {
			allCleaned = false
		}
	}
	return hasCloser, allCleaned
}

func (c *checker) returnExprIsCleaned(
	expr ast.Expr,
	cleaned map[types.Object]bool,
	edges map[types.Object][]types.Object,
	visiting map[*types.Func]bool,
) bool {
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		obj := c.objectForIdent(typed)
		return obj != nil && objReachesSet(obj, cleaned, edges)
	case *ast.CallExpr:
		subFn := c.calleeFunc(typed.Fun)
		if subFn == nil || !c.callPassesTestingTB(typed) {
			return false
		}
		if subDecl, ok := c.funcDecls[subFn]; ok {
			return c.funcCleansReturnedCloser(subFn, subDecl, visiting)
		}
	}
	return false
}

func (c *checker) collectCleanupClosedObjs(body *ast.BlockStmt) map[types.Object]bool {
	cleaned := make(map[types.Object]bool)
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || !c.isTestingCleanupCall(call) {
			return true
		}
		arg := unwrapParens(call.Args[0])
		switch typed := arg.(type) {
		case *ast.SelectorExpr:
			if c.isCloseMethodSelector(typed) {
				if obj := c.identObj(typed.X); obj != nil {
					cleaned[obj] = true
				}
			}
		case *ast.FuncLit:
			if typed.Body != nil {
				c.collectDirectClosedObjs(typed.Body, cleaned)
			}
		}
		return false
	})
	return cleaned
}

func (c *checker) collectDirectClosedObjs(body *ast.BlockStmt, out map[types.Object]bool) {
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || call == nil {
			return true
		}
		if sel, ok := unwrapParens(call.Fun).(*ast.SelectorExpr); ok && c.isCloseMethodSelector(sel) {
			if obj := c.identObj(sel.X); obj != nil {
				out[obj] = true
			}
			return true
		}
		if fn := c.calleeFunc(call.Fun); fn != nil {
			for i, arg := range call.Args {
				if c.funcClosesParam(fn, i) {
					if obj := c.identObj(arg); obj != nil {
						out[obj] = true
					}
				}
			}
		}
		return true
	})
}

func (c *checker) collectSimpleHandoffEdges(body *ast.BlockStmt) map[types.Object][]types.Object {
	edges := make(map[types.Object][]types.Object)
	ast.Inspect(body, func(node ast.Node) bool {
		assign, ok := node.(*ast.AssignStmt)
		if !ok || assign == nil || len(assign.Lhs) == 0 || len(assign.Rhs) == 0 {
			return true
		}
		parent := c.identObj(assign.Lhs[0])
		if parent == nil {
			return true
		}
		ast.Inspect(assign.Rhs[0], func(n ast.Node) bool {
			if ident, ok := n.(*ast.Ident); ok {
				if child := c.objectForIdent(ident); child != nil && child != parent {
					edges[child] = append(edges[child], parent)
				}
			}
			return true
		})
		return true
	})
	return edges
}

func objReachesSet(start types.Object, target map[types.Object]bool, edges map[types.Object][]types.Object) bool {
	visited := make(map[types.Object]bool)
	queue := []types.Object{start}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if curr == nil || visited[curr] {
			continue
		}
		visited[curr] = true
		if target[curr] {
			return true
		}
		for _, next := range edges[curr] {
			if !visited[next] {
				queue = append(queue, next)
			}
		}
	}
	return false
}

func (c *checker) funcClosesParam(fn *types.Func, paramIdx int) bool {
	return c.funcClosesParamVisited(fn, paramIdx, make(map[paramCloseKey]bool))
}

func (c *checker) funcClosesParamVisited(fn *types.Func, paramIdx int, visiting map[paramCloseKey]bool) bool {
	if fn == nil || paramIdx < 0 {
		return false
	}
	key := paramCloseKey{fn: fn, idx: paramIdx}
	if res, ok := c.paramCloseMemo[key]; ok {
		return res
	}
	if visiting[key] {
		return false
	}
	decl, ok := c.funcDecls[fn]
	if !ok || decl == nil || decl.Body == nil || decl.Type == nil {
		return false
	}
	paramObj := c.paramObjectAt(decl.Type.Params, paramIdx)
	if paramObj == nil {
		return false
	}
	visiting[key] = true
	closed := false
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		if closed {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok || call == nil {
			return true
		}
		if c.callClosesObj(call, paramObj, visiting) {
			closed = true
			return false
		}
		return true
	})
	c.paramCloseMemo[key] = closed
	return closed
}

func (c *checker) callClosesObj(call *ast.CallExpr, paramObj types.Object, visiting map[paramCloseKey]bool) bool {
	if sel, ok := unwrapParens(call.Fun).(*ast.SelectorExpr); ok && c.isCloseMethodSelector(sel) {
		if c.identObj(sel.X) == paramObj {
			return true
		}
	}
	if c.isTestingCleanupCall(call) {
		if sel, ok := unwrapParens(call.Args[0]).(*ast.SelectorExpr); ok && c.isCloseMethodSelector(sel) {
			if c.identObj(sel.X) == paramObj {
				return true
			}
		}
	}
	if subFn := c.calleeFunc(call.Fun); subFn != nil {
		for i, arg := range call.Args {
			if c.identObj(arg) == paramObj && c.funcClosesParamVisited(subFn, i, visiting) {
				return true
			}
		}
	}
	return false
}

func (c *checker) paramObjectAt(fields *ast.FieldList, idx int) types.Object {
	if fields == nil || idx < 0 {
		return nil
	}
	pos := 0
	for _, field := range fields.List {
		if field == nil {
			continue
		}
		if len(field.Names) == 0 {
			if pos == idx {
				return nil
			}
			pos++
			continue
		}
		for _, name := range field.Names {
			if pos == idx {
				return c.objectForIdent(name)
			}
			pos++
		}
	}
	return nil
}

func (c *checker) isProvenFluentMethod(call *ast.CallExpr) bool {
	if call == nil {
		return false
	}
	sel, ok := unwrapParens(call.Fun).(*ast.SelectorExpr)
	if !ok || sel == nil {
		return false
	}
	selection := c.selection(sel)
	if selection == nil || selection.Kind() != types.MethodVal {
		return false
	}
	fn, ok := selection.Obj().(*types.Func)
	if !ok || fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Results().Len() != 1 {
		return false
	}
	recvType := c.pass.TypesInfo.TypeOf(sel.X)
	retType := sig.Results().At(0).Type()
	if recvType == nil || !types.Identical(recvType, retType) {
		return false
	}
	if res, ok := c.fluentMemo[fn]; ok {
		return res
	}
	decl, inPkg := c.funcDecls[fn]
	if !inPkg || decl == nil || decl.Body == nil || decl.Recv == nil {
		return false
	}
	recvObj := c.paramObjectAt(decl.Recv, 0)
	if recvObj == nil {
		return false
	}
	res := c.bodyAlwaysReturnsObj(decl.Body, recvObj)
	c.fluentMemo[fn] = res
	return res
}

func (c *checker) bodyAlwaysReturnsObj(body *ast.BlockStmt, obj types.Object) bool {
	if body == nil || obj == nil {
		return false
	}
	foundReturn := false
	allMatch := true
	ast.Inspect(body, func(node ast.Node) bool {
		if _, isLit := node.(*ast.FuncLit); isLit {
			return false
		}
		ret, ok := node.(*ast.ReturnStmt)
		if !ok || ret == nil {
			return true
		}
		foundReturn = true
		if len(ret.Results) != 1 || c.identObj(ret.Results[0]) != obj {
			allMatch = false
		}
		return false
	})
	return foundReturn && allMatch
}

func collectNamedResults(c *checker, fnType *ast.FuncType) []types.Object {
	if fnType == nil || fnType.Results == nil {
		return nil
	}
	var out []types.Object
	for _, field := range fnType.Results.List {
		if field == nil {
			continue
		}
		for _, name := range field.Names {
			if name == nil || name.Name == "_" {
				continue
			}
			if obj := c.objectForIdent(name); obj != nil {
				out = append(out, obj)
			}
		}
	}
	return out
}

func isNilIdent(expr ast.Expr) bool {
	ident, ok := unwrapParens(expr).(*ast.Ident)
	return ok && ident != nil && ident.Name == "nil"
}
