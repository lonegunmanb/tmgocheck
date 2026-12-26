package test_tempdir_unclosed_resource

import (
	"go/ast"
	"go/token"
	"go/types"
)

func (c *checker) isTempDirExpr(expr ast.Expr, tempVars map[types.Object]bool, tempFields map[fieldRef]bool) bool {
	if expr == nil {
		return false
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		obj := c.objectForIdent(typed)
		if obj == nil {
			return false
		}
		if tempVars[obj] {
			return true
		}
		return hasAnyTempField(obj, tempFields)
	case *ast.SelectorExpr:
		if ref, ok := c.fieldRefForSelector(typed); ok {
			return tempFields[ref]
		}
		return false
	case *ast.CallExpr:
		return c.isTempDirCallExpr(typed, tempVars, tempFields)
	case *ast.BinaryExpr:
		if typed.Op != token.ADD {
			return false
		}
		return c.isTempDirExpr(typed.X, tempVars, tempFields) || c.isTempDirExpr(typed.Y, tempVars, tempFields)
	case *ast.UnaryExpr:
		if typed.Op != token.AND {
			return false
		}
		return c.isTempDirExpr(typed.X, tempVars, tempFields)
	case *ast.CompositeLit:
		for _, elt := range typed.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if c.isTempDirExpr(kv.Value, tempVars, tempFields) {
					return true
				}
			} else if c.isTempDirExpr(elt, tempVars, tempFields) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func hasAnyTempField(obj types.Object, tempFields map[fieldRef]bool) bool {
	for ref, ok := range tempFields {
		if ok && ref.parent == obj {
			return true
		}
	}
	return false
}

func (c *checker) isTempDirCallExpr(call *ast.CallExpr, tempVars map[types.Object]bool, tempFields map[fieldRef]bool) bool {
	if call == nil {
		return false
	}
	if c.isTempDirCall(call) {
		return true
	}
	if c.isTypeConversion(call) && len(call.Args) == 1 {
		return c.isTempDirExpr(call.Args[0], tempVars, tempFields)
	}
	if c.isPathDerivingCall(call) {
		for _, arg := range call.Args {
			if c.isTempDirExpr(arg, tempVars, tempFields) {
				return true
			}
		}
	}
	return false
}

func (c *checker) callHasTempDirArg(call *ast.CallExpr, tempVars map[types.Object]bool, tempFields map[fieldRef]bool) bool {
	if call == nil {
		return false
	}
	for _, arg := range call.Args {
		if c.isTempDirExpr(arg, tempVars, tempFields) {
			return true
		}
	}
	return false
}

func (c *checker) isTempDirCall(call *ast.CallExpr) bool {
	if call == nil || len(call.Args) != 0 {
		return false
	}
	fn := c.calleeFunc(call.Fun)
	if fn == nil || fn.Name() != "TempDir" {
		return false
	}
	return fn.Pkg() != nil && fn.Pkg().Path() == "testing"
}

func (c *checker) isPathDerivingCall(call *ast.CallExpr) bool {
	fn := c.calleeFunc(call.Fun)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	switch fn.Pkg().Path() {
	case "path/filepath":
		switch fn.Name() {
		case "Join", "Clean", "Abs", "Dir", "ToSlash", "FromSlash", "EvalSymlinks":
			return true
		}
	case "path":
		switch fn.Name() {
		case "Join", "Clean", "Dir":
			return true
		}
	case "fmt":
		return fn.Name() == "Sprintf"
	case "strings":
		switch fn.Name() {
		case "Join", "Replace", "ReplaceAll", "TrimSpace", "TrimSuffix", "TrimPrefix":
			return true
		}
	case "net/url":
		return fn.Name() == "PathEscape" || fn.Name() == "QueryEscape"
	}
	return false
}

func (c *checker) isTypeConversion(call *ast.CallExpr) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return false
	}
	tv, ok := c.pass.TypesInfo.Types[call.Fun]
	return ok && tv.IsType()
}

func (c *checker) closerResultIndices(call *ast.CallExpr) []int {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return nil
	}
	if c.isTypeConversion(call) {
		return nil
	}
	typ := c.pass.TypesInfo.TypeOf(call)
	if typ == nil {
		return nil
	}
	if tuple, ok := typ.(*types.Tuple); ok {
		var indices []int
		for i := range tuple.Len() {
			if hasCloseMethod(tuple.At(i).Type()) {
				indices = append(indices, i)
			}
		}
		return indices
	}
	if hasCloseMethod(typ) {
		return []int{0}
	}
	return nil
}

func (c *checker) callResultType(call *ast.CallExpr, idx int) types.Type {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return nil
	}
	typ := c.pass.TypesInfo.TypeOf(call)
	if tuple, ok := typ.(*types.Tuple); ok {
		if idx >= 0 && idx < tuple.Len() {
			return tuple.At(idx).Type()
		}
		return nil
	}
	if idx == 0 {
		return typ
	}
	return nil
}

func (c *checker) callReturnsOwnable(call *ast.CallExpr) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return false
	}
	typ := c.pass.TypesInfo.TypeOf(call)
	if typ == nil {
		return false
	}
	if tuple, ok := typ.(*types.Tuple); ok {
		for i := range tuple.Len() {
			if c.canOwnCloser(tuple.At(i).Type()) {
				return true
			}
		}
		return false
	}
	return c.canOwnCloser(typ)
}

func hasCloseMethod(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if isInvalidOrBasic(typ) {
		return false
	}
	obj, _, _ := types.LookupFieldOrMethod(typ, true, nil, "Close")
	fn, ok := obj.(*types.Func)
	if !ok || fn == nil {
		return false
	}
	return isCloseSignature(fn.Type())
}

func isCloseSignature(typ types.Type) bool {
	sig, ok := typ.(*types.Signature)
	if !ok || sig == nil || sig.Params().Len() != 0 {
		return false
	}
	switch sig.Results().Len() {
	case 0:
		return true
	case 1:
		return isErrorType(sig.Results().At(0).Type())
	default:
		return false
	}
}

func isErrorType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	errObj := types.Universe.Lookup("error")
	if errObj == nil {
		return false
	}
	return types.Identical(typ, errObj.Type())
}

func isInvalidOrBasic(typ types.Type) bool {
	basic, ok := typ.(*types.Basic)
	return ok && basic != nil
}

func (c *checker) canOwnCloser(typ types.Type) bool {
	return c.canOwnCloserVisited(typ, make(map[types.Type]bool))
}

func (c *checker) canOwnCloserVisited(typ types.Type, visited map[types.Type]bool) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if visited[typ] {
		return false
	}
	visited[typ] = true
	if hasCloseMethod(typ) {
		return true
	}
	if isErrorType(typ) {
		return false
	}
	switch underlying := typ.Underlying().(type) {
	case *types.Struct, *types.Interface, *types.Signature:
		return true
	case *types.Pointer:
		return c.canOwnCloserVisited(underlying.Elem(), visited)
	case *types.Slice:
		return c.canOwnCloserVisited(underlying.Elem(), visited)
	case *types.Array:
		return c.canOwnCloserVisited(underlying.Elem(), visited)
	case *types.Map:
		return c.canOwnCloserVisited(underlying.Elem(), visited)
	default:
		return false
	}
}

func (c *checker) isCloseMethodSelector(sel *ast.SelectorExpr) bool {
	if sel == nil || sel.Sel == nil || sel.Sel.Name != "Close" {
		return false
	}
	selection := c.selection(sel)
	if selection == nil || selection.Kind() != types.MethodVal {
		return false
	}
	fn, ok := selection.Obj().(*types.Func)
	return ok && fn != nil && isCloseSignature(fn.Type())
}

func (c *checker) isTestingCleanupCall(call *ast.CallExpr) bool {
	if call == nil || len(call.Args) != 1 {
		return false
	}
	fn := c.calleeFunc(call.Fun)
	return fn != nil && fn.Name() == "Cleanup" && fn.Pkg() != nil && fn.Pkg().Path() == "testing"
}

func (c *checker) callPassesTestingTB(call *ast.CallExpr) bool {
	if call == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	for _, arg := range call.Args {
		if isTestingTBType(c.pass.TypesInfo.TypeOf(arg)) {
			return true
		}
	}
	return false
}

func isTestingTBType(typ types.Type) bool {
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
	if named.Obj().Pkg().Path() != "testing" {
		return false
	}
	switch named.Obj().Name() {
	case "T", "B", "F", "TB":
		return true
	default:
		return false
	}
}

func isCallerVisibleStorageType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	switch typ.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Interface, *types.Chan:
		return true
	default:
		return false
	}
}

func (c *checker) calleeFunc(fun ast.Expr) *types.Func {
	if fun == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	switch typed := unwrapParens(fun).(type) {
	case *ast.Ident:
		fn, _ := c.pass.TypesInfo.Uses[typed].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if sel := c.selection(typed); sel != nil {
			fn, _ := sel.Obj().(*types.Func)
			return fn
		}
		if typed.Sel != nil {
			fn, _ := c.pass.TypesInfo.Uses[typed.Sel].(*types.Func)
			return fn
		}
	}
	return nil
}

func (c *checker) selection(sel *ast.SelectorExpr) *types.Selection {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || c.pass.TypesInfo.Selections == nil || sel == nil {
		return nil
	}
	return c.pass.TypesInfo.Selections[sel]
}

func (c *checker) objectForIdent(ident *ast.Ident) types.Object {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || ident == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Uses[ident]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Defs[ident]
}

func (c *checker) identObj(expr ast.Expr) types.Object {
	if expr == nil {
		return nil
	}
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" {
		return nil
	}
	return c.objectForIdent(ident)
}

func (c *checker) fieldRefForSelector(sel *ast.SelectorExpr) (fieldRef, bool) {
	if sel == nil || sel.Sel == nil {
		return fieldRef{}, false
	}
	parent := c.identObj(sel.X)
	if parent == nil {
		return fieldRef{}, false
	}
	field := c.objectForIdent(sel.Sel)
	if field == nil {
		return fieldRef{}, false
	}
	return fieldRef{parent: parent, field: field}, true
}

func (c *checker) structTypeOf(expr ast.Expr) *types.Struct {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return nil
	}
	typ := c.pass.TypesInfo.TypeOf(expr)
	if typ == nil {
		return nil
	}
	typ = types.Unalias(typ)
	if ptr, ok := typ.(*types.Pointer); ok && ptr != nil {
		typ = types.Unalias(ptr.Elem())
	}
	st, _ := typ.Underlying().(*types.Struct)
	return st
}

func (c *checker) formatType(typ types.Type) string {
	if typ == nil {
		return "closer"
	}
	return types.TypeString(typ, types.RelativeTo(c.pass.Pkg))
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
