package grpc_server_stream_send_concurrent

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

var serverStreamMethodNames = [...]string{
	"SetHeader",
	"SendHeader",
	"SetTrailer",
	"Context",
	"SendMsg",
	"RecvMsg",
}

type mutexOp struct {
	acquire bool
	release bool
}

func isServerStreamType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if methodSetMatchesServerStream(typ) {
		return true
	}
	if types.IsInterface(typ) {
		return false
	}
	if _, ok := typ.(*types.TypeParam); ok {
		return false
	}
	if basic, ok := typ.(*types.Basic); ok && basic.Kind() == types.Invalid {
		return false
	}
	return methodSetMatchesServerStream(types.NewPointer(typ))
}

func methodSetMatchesServerStream(typ types.Type) bool {
	if typ == nil {
		return false
	}
	methodSet := types.NewMethodSet(typ)
	found := make(map[string]*types.Signature, len(serverStreamMethodNames))
	for index := 0; index < methodSet.Len(); index++ {
		selection := methodSet.At(index)
		if selection == nil || selection.Kind() != types.MethodVal {
			continue
		}
		function, ok := selection.Obj().(*types.Func)
		if !ok || function == nil {
			continue
		}
		signature, ok := function.Type().(*types.Signature)
		if !ok || signature == nil {
			continue
		}
		found[function.Name()] = signature
	}
	for _, name := range serverStreamMethodNames {
		signature, ok := found[name]
		if !ok || !serverStreamMethodSignature(name, signature) {
			return false
		}
	}
	return true
}

func serverStreamMethodSignature(name string, signature *types.Signature) bool {
	if signature == nil || signature.Variadic() {
		return false
	}
	params := signature.Params()
	results := signature.Results()
	paramCount := tupleLen(params)
	resultCount := tupleLen(results)
	switch name {
	case "SetHeader", "SendHeader":
		return paramCount == 1 && isMetadataType(params.At(0).Type()) &&
			resultCount == 1 && isErrorType(results.At(0).Type())
	case "SetTrailer":
		return paramCount == 1 && isMetadataType(params.At(0).Type()) && resultCount == 0
	case "Context":
		return paramCount == 0 && resultCount == 1 && isContextType(results.At(0).Type())
	case "SendMsg", "RecvMsg":
		return paramCount == 1 && isAnyType(params.At(0).Type()) &&
			resultCount == 1 && isErrorType(results.At(0).Type())
	default:
		return false
	}
}

func tupleLen(tuple *types.Tuple) int {
	if tuple == nil {
		return 0
	}
	return tuple.Len()
}

func isErrorType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	errorType := types.Universe.Lookup("error")
	return errorType != nil && types.Identical(types.Unalias(typ), errorType.Type())
}

func isMetadataType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	mapType, ok := typ.Underlying().(*types.Map)
	if !ok || mapType == nil {
		return false
	}
	key, ok := types.Unalias(mapType.Key()).(*types.Basic)
	if !ok || key == nil || key.Kind() != types.String {
		return false
	}
	sliceType, ok := types.Unalias(mapType.Elem()).(*types.Slice)
	if !ok || sliceType == nil {
		return false
	}
	element, ok := types.Unalias(sliceType.Elem()).(*types.Basic)
	return ok && element != nil && element.Kind() == types.String
}

func isAnyType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	iface, ok := typ.(*types.Interface)
	return ok && iface != nil && iface.NumMethods() == 0 && iface.NumEmbeddeds() == 0
}

func isContextType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	named, ok := typ.(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == "context" && named.Obj().Name() == "Context"
}

func syncMutexOp(call *ast.CallExpr, info *types.Info) (mutexOp, bool) {
	if call == nil || info == nil {
		return mutexOp{}, false
	}
	selector, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || selector == nil || selector.Sel == nil {
		return mutexOp{}, false
	}
	selection := info.Selections[selector]
	if selection == nil || (selection.Kind() != types.MethodVal && selection.Kind() != types.MethodExpr) {
		return mutexOp{}, false
	}
	if selection.Kind() == types.MethodExpr && len(call.Args) == 0 {
		return mutexOp{}, false
	}
	function, ok := selection.Obj().(*types.Func)
	if !ok || function == nil || function.Pkg() == nil || function.Pkg().Path() != "sync" {
		return mutexOp{}, false
	}
	signature, ok := function.Type().(*types.Signature)
	if !ok || signature == nil || signature.Recv() == nil {
		return mutexOp{}, false
	}
	receiver := namedType(signature.Recv().Type())
	if receiver == nil || receiver.Obj() == nil || receiver.Obj().Pkg() == nil || receiver.Obj().Pkg().Path() != "sync" {
		return mutexOp{}, false
	}
	switch receiver.Obj().Name() {
	case "Mutex", "RWMutex":
		switch function.Name() {
		case "Lock":
			return mutexOp{acquire: true}, true
		case "Unlock":
			return mutexOp{release: true}, true
		}
	}
	return mutexOp{}, false
}

func namedType(typ types.Type) *types.Named {
	if typ == nil {
		return nil
	}
	typ = types.Unalias(typ)
	if pointer, ok := typ.(*types.Pointer); ok {
		typ = types.Unalias(pointer.Elem())
	}
	named, _ := typ.(*types.Named)
	return named
}

func lockKeyForCall(call *ast.CallExpr, info *types.Info, aliases map[types.Object]ast.Expr) string {
	if call == nil || info == nil {
		return ""
	}
	selector, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || selector == nil {
		return ""
	}
	selection := info.Selections[selector]
	receiver := selector.X
	if selection != nil && selection.Kind() == types.MethodExpr {
		if len(call.Args) == 0 {
			return ""
		}
		receiver = call.Args[0]
	}
	base := canonicalExpr(receiver, info, aliases)
	if base == "" {
		return ""
	}
	if selection != nil && len(selection.Index()) > 1 {
		fields := embeddedFields(info.TypeOf(receiver), selection.Index()[:len(selection.Index())-1])
		for _, field := range fields {
			base += fmt.Sprintf(".obj:%p", field)
		}
	}
	return base
}

func canonicalExpr(expr ast.Expr, info *types.Info, aliases map[types.Object]ast.Expr) string {
	return canonicalExprWithSeen(expr, info, aliases, make(map[types.Object]bool))
}

func canonicalExprWithSeen(expr ast.Expr, info *types.Info, aliases map[types.Object]ast.Expr, seen map[types.Object]bool) string {
	if expr == nil || info == nil {
		return ""
	}
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		return canonicalIdent(typed, info, aliases, seen)
	case *ast.SelectorExpr:
		return canonicalSelector(typed, info, aliases, seen)
	case *ast.StarExpr:
		if typed == nil {
			return ""
		}
		return canonicalExprWithSeen(typed.X, info, aliases, seen)
	case *ast.UnaryExpr:
		if typed != nil && typed.Op == token.AND {
			return canonicalExprWithSeen(typed.X, info, aliases, seen)
		}
		return ""
	case *ast.IndexExpr:
		return canonicalIndex(typed, info, aliases, seen)
	case *ast.BasicLit:
		if typed == nil {
			return ""
		}
		return "lit:" + typed.Kind.String() + ":" + typed.Value
	default:
		return ""
	}
}

func canonicalIdent(ident *ast.Ident, info *types.Info, aliases map[types.Object]ast.Expr, seen map[types.Object]bool) string {
	if ident == nil {
		return ""
	}
	object := info.Uses[ident]
	if object == nil {
		object = info.Defs[ident]
	}
	if object == nil {
		return "ident:" + ident.Name
	}
	if alias, ok := aliases[object]; ok && !seen[object] {
		seen[object] = true
		if resolved := canonicalExprWithSeen(alias, info, aliases, seen); resolved != "" {
			return resolved
		}
	}
	return fmt.Sprintf("obj:%p", object)
}

func canonicalSelector(selector *ast.SelectorExpr, info *types.Info, aliases map[types.Object]ast.Expr, seen map[types.Object]bool) string {
	if selector == nil || selector.Sel == nil {
		return ""
	}
	base := canonicalExprWithSeen(selector.X, info, aliases, seen)
	if base == "" {
		return ""
	}
	if selection := info.Selections[selector]; selection != nil && selection.Kind() == types.FieldVal {
		fields := embeddedFields(info.TypeOf(selector.X), selection.Index())
		if len(fields) > 0 {
			for _, field := range fields {
				base += fmt.Sprintf(".obj:%p", field)
			}
			return base
		}
	}
	if object := info.Uses[selector.Sel]; object != nil {
		return base + fmt.Sprintf(".obj:%p", object)
	}
	return base + "." + selector.Sel.Name
}

func canonicalIndex(index *ast.IndexExpr, info *types.Info, aliases map[types.Object]ast.Expr, seen map[types.Object]bool) string {
	if index == nil {
		return ""
	}
	base := canonicalExprWithSeen(index.X, info, aliases, seen)
	element := canonicalExprWithSeen(index.Index, info, aliases, seen)
	if base == "" || element == "" {
		return ""
	}
	return base + "[" + element + "]"
}

func embeddedFields(typ types.Type, indices []int) []*types.Var {
	if typ == nil || len(indices) == 0 {
		return nil
	}
	fields := make([]*types.Var, 0, len(indices))
	for _, index := range indices {
		current := dereferenceType(typ)
		if current == nil {
			return nil
		}
		structType, ok := current.Underlying().(*types.Struct)
		if !ok || structType == nil || index < 0 || index >= structType.NumFields() {
			return nil
		}
		field := structType.Field(index)
		if field == nil {
			return nil
		}
		fields = append(fields, field)
		typ = field.Type()
	}
	return fields
}

func dereferenceType(typ types.Type) types.Type {
	if typ == nil {
		return nil
	}
	typ = types.Unalias(typ)
	if pointer, ok := typ.(*types.Pointer); ok {
		return pointer.Elem()
	}
	return typ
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
