// Package http_json_decode_unknown_fields defines a go/analysis rule that
// flags json.Decoder.Decode calls on HTTP request bodies that do not call
// DisallowUnknownFields before decoding.
package http_json_decode_unknown_fields

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const (
	decodeUnknownFieldsMessage = "json.Decoder.Decode on an HTTP request body accepts unknown JSON fields; " +
		"call dec.DisallowUnknownFields() before decoding"
	encodingJSONPackagePath = "encoding/json"
	netHTTPPackagePath      = "net/http"
)

// Analyzer reports JSON decodes of HTTP request bodies that do not disallow
// unknown fields.
var Analyzer = &analysis.Analyzer{
	Name: "http_json_decode_unknown_fields",
	Doc: "http_json_decode_unknown_fields reports json.Decoder.Decode calls on HTTP request bodies " +
		"((*http.Request).Body and readers derived from it) that do not call DisallowUnknownFields before " +
		"decoding; decodes from non-request readers, decodes into open-ended destinations such as an " +
		"unassigned any, map[string]any, or json.RawMessage, tests, and generated files are ignored",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
}

type decoderState struct {
	disallowUnknownFields bool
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
	return strings.HasSuffix(filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn == nil || fn.Body == nil {
			continue
		}
		c.analyzeFuncBody(fn.Body)
	}

	ast.Inspect(file, func(node ast.Node) bool {
		lit, ok := node.(*ast.FuncLit)
		if !ok || lit == nil || lit.Body == nil {
			return true
		}
		c.analyzeFuncBody(lit.Body)
		return true
	})
}

func (c *checker) analyzeFuncBody(body *ast.BlockStmt) {
	if body == nil {
		return
	}
	stack := controlStack{}
	c.analyzeStmts(body.List, newEnv(), &stack)
}

func (c *checker) report(pos token.Pos) {
	if c == nil || c.pass == nil || !pos.IsValid() || c.reported[pos] {
		return
	}
	c.reported[pos] = true
	c.pass.Reportf(pos, decodeUnknownFieldsMessage)
}

func (c *checker) isJSONNewDecoder(call *ast.CallExpr) bool {
	if call == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	fn, ok := exprObject(c.pass, call.Fun).(*types.Func)
	return ok && fn != nil && fn.Pkg() != nil &&
		fn.Pkg().Path() == encodingJSONPackagePath && fn.Name() == "NewDecoder"
}

func (c *checker) jsonDecoderMethodCall(call *ast.CallExpr, method string) (ast.Expr, []ast.Expr, bool) {
	if call == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil, nil, false
	}
	sel, ok := unparenExpr(call.Fun).(*ast.SelectorExpr)
	if !ok || sel == nil || sel.Sel == nil || sel.Sel.Name != method {
		return nil, nil, false
	}
	selection := c.pass.TypesInfo.Selections[sel]
	if selection == nil || !isJSONDecoderMethod(selection.Obj(), method) {
		return nil, nil, false
	}
	if selection.Kind() == types.MethodExpr {
		if len(call.Args) == 0 {
			return nil, nil, false
		}
		return call.Args[0], call.Args[1:], true
	}
	return sel.X, call.Args, true
}

func isJSONDecoderMethod(obj types.Object, method string) bool {
	fn, ok := obj.(*types.Func)
	if !ok || fn == nil || fn.Pkg() == nil || fn.Name() != method || fn.Pkg().Path() != encodingJSONPackagePath {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil {
		return false
	}
	recv := types.Unalias(sig.Recv().Type())
	if ptr, ok := recv.(*types.Pointer); ok && ptr != nil {
		recv = types.Unalias(ptr.Elem())
	}
	named, ok := recv.(*types.Named)
	return ok && named != nil && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == encodingJSONPackagePath && named.Obj().Name() == "Decoder"
}

func (c *checker) applyDisallowUnknownFields(expr ast.Expr, current *env) bool {
	call, ok := unparenExpr(expr).(*ast.CallExpr)
	if !ok || call == nil {
		return false
	}
	receiver, args, ok := c.jsonDecoderMethodCall(call, "DisallowUnknownFields")
	if !ok || len(args) != 0 {
		return false
	}
	state := c.decoderStateFromExpr(receiver, current)
	if state == nil {
		return false
	}
	state.disallowUnknownFields = true
	return true
}

func (c *checker) walkCall(call *ast.CallExpr, current *env, deferred bool) {
	if call == nil || current == nil {
		return
	}
	if receiver, args, ok := c.jsonDecoderMethodCall(call, "Decode"); ok && len(args) == 1 {
		state := c.decoderStateFromExpr(receiver, current)
		if state != nil && !state.disallowUnknownFields && !c.isExemptDecodeTarget(args[0], current) {
			c.report(call.Pos())
		}
		c.walkExpr(receiver, current, deferred)
		c.walkExpr(args[0], current, deferred)
		return
	}
	c.walkExpr(call.Fun, current, deferred)
	for _, arg := range call.Args {
		c.walkExpr(arg, current, deferred)
	}
}

func (c *checker) walkExpr(expr ast.Expr, current *env, deferred bool) {
	if expr == nil || current == nil {
		return
	}
	expr = unparenExpr(expr)
	switch typed := expr.(type) {
	case *ast.FuncLit:
		return
	case *ast.CallExpr:
		c.walkCall(typed, current, deferred)
	case *ast.UnaryExpr:
		c.walkExpr(typed.X, current, deferred)
	case *ast.BinaryExpr:
		c.walkExpr(typed.X, current, deferred)
		c.walkExpr(typed.Y, current, deferred)
	case *ast.SelectorExpr:
		c.walkExpr(typed.X, current, deferred)
	case *ast.IndexExpr:
		c.walkExpr(typed.X, current, deferred)
		c.walkExpr(typed.Index, current, deferred)
	case *ast.IndexListExpr:
		c.walkExpr(typed.X, current, deferred)
		for _, index := range typed.Indices {
			c.walkExpr(index, current, deferred)
		}
	case *ast.SliceExpr:
		c.walkExpr(typed.X, current, deferred)
		c.walkExpr(typed.Low, current, deferred)
		c.walkExpr(typed.High, current, deferred)
		c.walkExpr(typed.Max, current, deferred)
	case *ast.TypeAssertExpr:
		c.walkExpr(typed.X, current, deferred)
	case *ast.StarExpr:
		c.walkExpr(typed.X, current, deferred)
	case *ast.CompositeLit:
		for _, elt := range typed.Elts {
			c.walkExpr(elt, current, deferred)
		}
	case *ast.KeyValueExpr:
		c.walkExpr(typed.Key, current, deferred)
		c.walkExpr(typed.Value, current, deferred)
	}
}

func (c *checker) isExemptDecodeTarget(arg ast.Expr, current *env) bool {
	if arg == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	if target := c.decodeArgConcreteTarget(arg, current); target != nil {
		return isOpenEndedDecodeType(target)
	}
	typ := c.pass.TypesInfo.TypeOf(arg)
	if typ == nil {
		return false
	}
	typ, _ = terminalPointedType(typ)
	if typ == nil {
		return false
	}
	return isOpenEndedDecodeType(typ)
}

func (c *checker) decodeArgConcreteTarget(arg ast.Expr, current *env) types.Type {
	if arg == nil || current == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	expr := unparenExpr(arg)
	for {
		call, ok := unparenExpr(expr).(*ast.CallExpr)
		if !ok || call == nil || !c.isTypeConversion(call) || len(call.Args) != 1 {
			break
		}
		if !isInterfaceContainerType(c.pass.TypesInfo.TypeOf(call)) {
			break
		}
		expr = unparenExpr(call.Args[0])
	}
	if target := c.concretePointerTarget(expr, current); target != nil {
		return target
	}
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary != nil && unary.Op == token.AND {
		expr = unparenExpr(unary.X)
	}
	ident, ok := expr.(*ast.Ident)
	if !ok || ident == nil {
		return nil
	}
	obj := objectForIdent(c.pass, ident)
	if obj == nil {
		return nil
	}
	return current.concreteTargets[obj]
}

func (c *checker) concretePointerTarget(expr ast.Expr, current *env) types.Type {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	expr = unparenExpr(expr)
	switch typed := expr.(type) {
	case *ast.CallExpr:
		if typed == nil {
			return nil
		}
		if c.isTypeConversion(typed) && len(typed.Args) == 1 {
			return c.concretePointerTarget(typed.Args[0], current)
		}
		if c.isBuiltinNew(typed) && len(typed.Args) == 1 {
			return nonOpenPointedType(c.pass.TypesInfo.TypeOf(typed))
		}
	case *ast.UnaryExpr:
		if typed != nil && typed.Op == token.AND && typed.X != nil {
			return nonOpenPointedType(c.pass.TypesInfo.TypeOf(typed))
		}
	case *ast.Ident:
		if current != nil && typed != nil {
			obj := objectForIdent(c.pass, typed)
			if obj != nil {
				return current.concreteTargets[obj]
			}
		}
	}
	return nil
}

func (c *checker) isBuiltinNew(call *ast.CallExpr) bool {
	if call == nil || c == nil || c.pass == nil {
		return false
	}
	builtin, ok := exprObject(c.pass, call.Fun).(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == "new"
}

func nonOpenPointedType(typ types.Type) types.Type {
	target, hasPointer := terminalPointedType(typ)
	if !hasPointer || target == nil || isOpenEndedDecodeType(target) {
		return nil
	}
	return target
}

func terminalPointedType(typ types.Type) (types.Type, bool) {
	target := typ
	hasPointer := false
	seen := make(map[types.Type]struct{})
	for target != nil {
		normalized := types.Unalias(target)
		if _, exists := seen[normalized]; exists {
			return nil, false
		}
		seen[normalized] = struct{}{}
		elem, ok := pointerElemType(normalized)
		if !ok {
			return target, hasPointer
		}
		target = elem
		hasPointer = true
	}
	return nil, false
}

func pointerElemType(typ types.Type) (types.Type, bool) {
	if typ == nil {
		return nil, false
	}
	typ = types.Unalias(typ)
	if ptr, ok := typ.(*types.Pointer); ok && ptr != nil {
		return ptr.Elem(), true
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok && ptr != nil {
		return ptr.Elem(), true
	}
	return nil, false
}

func tracksConcreteTarget(typ types.Type) bool {
	if isEmptyInterfaceType(typ) {
		return true
	}
	_, ok := pointerElemType(typ)
	return ok
}

func isInterfaceContainerType(typ types.Type) bool {
	if isInterfaceType(typ) {
		return true
	}
	elem, ok := pointerElemType(typ)
	return ok && isInterfaceType(elem)
}

func isInterfaceType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	_, ok := types.Unalias(typ).Underlying().(*types.Interface)
	return ok
}

func isTypeParameter(typ types.Type) bool {
	if typ == nil {
		return false
	}
	_, ok := types.Unalias(typ).(*types.TypeParam)
	return ok
}

func isOpenEndedDecodeType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if isTypeParameter(typ) {
		return false
	}
	if isEmptyInterfaceType(typ) {
		return true
	}
	if isJSONRawMessageType(typ) {
		return true
	}
	return isMapStringAnyType(typ)
}

func isEmptyInterfaceType(typ types.Type) bool {
	if typ == nil || isTypeParameter(typ) {
		return false
	}
	iface, ok := types.Unalias(typ).Underlying().(*types.Interface)
	return ok && iface != nil && iface.NumMethods() == 0 && iface.IsMethodSet()
}

func isJSONRawMessageType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	if isNamedType(types.Unalias(typ), encodingJSONPackagePath, "RawMessage") {
		return true
	}
	return isNamedType(types.Unalias(typ), "encoding/json/jsontext", "Value")
}

func isNamedType(typ types.Type, pkgPath, name string) bool {
	named, ok := typ.(*types.Named)
	return ok && named != nil && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == pkgPath && named.Obj().Name() == name
}

func isMapStringAnyType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	mapType, ok := types.Unalias(typ).Underlying().(*types.Map)
	return ok && mapType != nil && isStringType(mapType.Key()) && isEmptyInterfaceType(mapType.Elem())
}

func isStringType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	basic, ok := types.Unalias(typ).Underlying().(*types.Basic)
	return ok && basic != nil && basic.Kind() == types.String
}

func (c *checker) isRequestBodyExpr(expr ast.Expr, current *env) bool {
	if expr == nil {
		return false
	}
	expr = unparenExpr(expr)
	switch typed := expr.(type) {
	case *ast.SelectorExpr:
		return c.isHTTPRequestBodySelector(typed)
	case *ast.Ident:
		if current == nil {
			return false
		}
		obj := objectForIdent(c.pass, typed)
		return obj != nil && current.requestBodies[obj]
	case *ast.CallExpr:
		if c.isTypeConversion(typed) && len(typed.Args) == 1 {
			return c.isRequestBodyExpr(typed.Args[0], current)
		}
		return c.isRequestBodyWrapper(typed, current)
	}
	return false
}

func (c *checker) isRequestBodyWrapper(call *ast.CallExpr, current *env) bool {
	if call == nil || c == nil || c.pass == nil {
		return false
	}
	fn, ok := exprObject(c.pass, call.Fun).(*types.Func)
	if !ok || fn == nil || fn.Pkg() == nil {
		return false
	}
	argIndex := -1
	switch fn.Pkg().Path() + "." + fn.Name() {
	case "net/http.MaxBytesReader":
		argIndex = 1
	case "bufio.NewReader", "bufio.NewReaderSize", "io.LimitReader", "io.NopCloser", "io.TeeReader":
		argIndex = 0
	}
	if argIndex < 0 || argIndex >= len(call.Args) {
		return false
	}
	return c.isRequestBodyExpr(call.Args[argIndex], current)
}

func (c *checker) isHTTPRequestBodySelector(sel *ast.SelectorExpr) bool {
	if sel == nil || sel.Sel == nil || sel.Sel.Name != "Body" || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	if selection := c.pass.TypesInfo.Selections[sel]; selection != nil {
		if selection.Kind() != types.FieldVal {
			return false
		}
		return isHTTPRequestBodyField(selection.Obj())
	}
	return isHTTPRequestBodyField(c.pass.TypesInfo.Uses[sel.Sel])
}

func isHTTPRequestBodyField(obj types.Object) bool {
	field, ok := obj.(*types.Var)
	if !ok || field == nil || !field.IsField() || field.Name() != "Body" {
		return false
	}
	pkg := field.Pkg()
	if pkg == nil || pkg.Path() != netHTTPPackagePath {
		return false
	}
	return isFieldOfPackageType(field, pkg, "Request")
}

func isFieldOfPackageType(field *types.Var, pkg *types.Package, typeName string) bool {
	if field == nil || pkg == nil {
		return false
	}
	obj := pkg.Scope().Lookup(typeName)
	if obj == nil {
		return false
	}
	named, ok := types.Unalias(obj.Type()).(*types.Named)
	if !ok || named == nil {
		return false
	}
	structType, ok := named.Underlying().(*types.Struct)
	if !ok || structType == nil {
		return false
	}
	for index := 0; index < structType.NumFields(); index++ {
		if structType.Field(index) == field {
			return true
		}
	}
	return false
}

func (c *checker) decoderStateFromExpr(expr ast.Expr, current *env) *decoderState {
	if expr == nil || current == nil {
		return nil
	}
	expr = unparenExpr(expr)
	switch typed := expr.(type) {
	case *ast.CallExpr:
		if c.isJSONNewDecoder(typed) && len(typed.Args) == 1 && c.isRequestBodyExpr(typed.Args[0], current) {
			return &decoderState{}
		}
		if c.isTypeConversion(typed) && len(typed.Args) == 1 {
			return c.decoderStateFromExpr(typed.Args[0], current)
		}
	case *ast.Ident:
		obj := objectForIdent(c.pass, typed)
		if obj != nil {
			return current.decoders[obj]
		}
	}
	return nil
}

func (c *checker) isTypeConversion(call *ast.CallExpr) bool {
	if call == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	tv, ok := c.pass.TypesInfo.Types[unparenExpr(call.Fun)]
	return ok && tv.IsType()
}

func (c *checker) assignedObject(expr ast.Expr) types.Object {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	ident, ok := unparenExpr(expr).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" {
		return nil
	}
	if obj := c.pass.TypesInfo.Defs[ident]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Uses[ident]
}

func exprObject(pass *analysis.Pass, expr ast.Expr) types.Object {
	if pass == nil || pass.TypesInfo == nil || expr == nil {
		return nil
	}
	switch typed := unparenExpr(expr).(type) {
	case *ast.Ident:
		return objectForIdent(pass, typed)
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil {
			return nil
		}
		if obj := pass.TypesInfo.Uses[typed.Sel]; obj != nil {
			return obj
		}
		if selection := pass.TypesInfo.Selections[typed]; selection != nil {
			return selection.Obj()
		}
	}
	return nil
}

func objectForIdent(pass *analysis.Pass, ident *ast.Ident) types.Object {
	if pass == nil || pass.TypesInfo == nil || ident == nil {
		return nil
	}
	if obj := pass.TypesInfo.Uses[ident]; obj != nil {
		return obj
	}
	return pass.TypesInfo.Defs[ident]
}

func unparenExpr(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok || paren == nil {
			return expr
		}
		expr = paren.X
	}
}
