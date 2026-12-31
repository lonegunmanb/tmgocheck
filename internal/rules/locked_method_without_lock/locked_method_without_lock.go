// Package locked_method_without_lock defines a go/analysis rule that flags
// calls to *Locked receiver helpers when the caller does not hold a mutex on
// that receiver.
package locked_method_without_lock

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer reports calls to receiver methods whose names end in Locked when the
// receiver's sync.Mutex or sync.RWMutex is not held by the caller.
var Analyzer = &analysis.Analyzer{
	Name: "locked_method_without_lock",
	Doc: "locked_method_without_lock reports calls from non-*Locked functions to receiver methods whose " +
		"names end in Locked when a sync.Mutex or sync.RWMutex on the receiver is not held; it tracks " +
		"Lock, RLock, TryLock, explicit unlocks, and deferred unlocks, and skips init and local receivers " +
		"in New* constructors before they escape",
	Run: run,
}

type checker struct {
	pass          *analysis.Pass
	reported      map[token.Pos]bool
	lockedMethods map[*types.Func]lockedMethod
	caller        *callerContext
}

type lockedMethod struct {
	lockPaths [][]string
}

type callerContext struct {
	name        string
	constructor *ast.FuncDecl
	body        *ast.BlockStmt
	locals      map[types.Object]bool
}

func run(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.Fset == nil || pass.TypesInfo == nil {
		return nil, nil
	}

	c := &checker{
		pass:          pass,
		reported:      make(map[token.Pos]bool),
		lockedMethods: make(map[*types.Func]lockedMethod),
	}
	c.indexLockedMethods()

	for _, file := range pass.Files {
		if file == nil || ast.IsGenerated(file) {
			continue
		}
		c.checkFile(file)
	}

	return nil, nil
}

func (c *checker) indexLockedMethods() {
	for _, file := range c.pass.Files {
		if file == nil {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn == nil || fn.Recv == nil || fn.Name == nil || fn.Body == nil {
				continue
			}
			if !strings.HasSuffix(fn.Name.Name, "Locked") {
				continue
			}
			object, ok := c.pass.TypesInfo.Defs[fn.Name].(*types.Func)
			if !ok || object == nil {
				continue
			}
			signature, ok := object.Type().(*types.Signature)
			if !ok || signature.Recv() == nil {
				continue
			}
			if _, pointer := types.Unalias(signature.Recv().Type()).(*types.Pointer); !pointer {
				continue
			}
			paths := lockFieldPaths(signature.Recv().Type())
			if len(paths) > 0 {
				c.lockedMethods[object] = lockedMethod{lockPaths: paths}
			}
		}
	}
}

func (c *checker) checkFile(file *ast.File) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn == nil || fn.Body == nil || fn.Name == nil {
			continue
		}
		// *Locked helpers assume their caller already holds the lock, so calls
		// inside another *Locked helper are valid by convention. Package init
		// also runs before the receiver can be shared.
		if fn.Name.Name == "init" || strings.HasSuffix(fn.Name.Name, "Locked") {
			continue
		}

		locals := c.callerLocals(fn.Body)
		context := &callerContext{
			name:   fn.Name.Name,
			body:   fn.Body,
			locals: locals,
		}
		if fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "New") {
			context.constructor = fn
			if fn.Type != nil && fn.Type.Results != nil {
				for _, field := range fn.Type.Results.List {
					for _, name := range field.Names {
						if object := c.pass.TypesInfo.Defs[name]; object != nil {
							locals[object] = true
						}
					}
				}
			}
		}
		c.analyzeFunction(context, fn.Body.List, []lockState{newLockState()})
	}
}

func (c *checker) analyzeFunction(context *callerContext, statements []ast.Stmt, states []lockState) flowResult {
	previous := c.caller
	c.caller = context
	result := c.analyzeBlock(statements, states)
	c.caller = previous
	return result
}

func (c *checker) callerLocals(body *ast.BlockStmt) map[types.Object]bool {
	objects := make(map[types.Object]bool)
	if body == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return objects
	}
	ast.Inspect(body, func(node ast.Node) bool {
		ident, ok := node.(*ast.Ident)
		if !ok || ident == nil {
			return true
		}
		object := c.pass.TypesInfo.Defs[ident]
		if object != nil && object.Pos() > body.Pos() && object.Pos() <= body.End() {
			objects[object] = true
		}
		return true
	})
	return objects
}

func (c *checker) analyzeInvokedFuncLit(lit *ast.FuncLit, states []lockState, inheritConstructor bool) []lockState {
	if lit == nil || lit.Body == nil {
		return states
	}
	context := &callerContext{
		body:   lit.Body,
		locals: c.callerLocals(lit.Body),
	}
	if c.caller != nil {
		context.name = c.caller.name
		if inheritConstructor && c.caller.constructor != nil {
			context.constructor = c.caller.constructor
			context.body = c.caller.body
			context.locals = cloneObjectSet(c.caller.locals)
			for object := range c.callerLocals(lit.Body) {
				context.locals[object] = true
			}
		}
	}
	result := c.analyzeFunction(context, lit.Body.List, states)
	return mergeStates(result.normal, result.returns)
}

func (c *checker) analyzeConcurrentFuncLit(lit *ast.FuncLit) {
	if lit == nil || lit.Body == nil {
		return
	}
	context := &callerContext{
		name:   "",
		body:   lit.Body,
		locals: c.callerLocals(lit.Body),
	}
	if c.caller != nil {
		context.name = c.caller.name
	}
	c.analyzeFunction(context, lit.Body.List, []lockState{newLockState()})
}

func cloneObjectSet(source map[types.Object]bool) map[types.Object]bool {
	clone := make(map[types.Object]bool, len(source))
	for object := range source {
		clone[object] = true
	}
	return clone
}

type lockActionKind int

const (
	lockActionNone lockActionKind = iota
	lockActionAcquire
	lockActionTryAcquire
	lockActionRelease
)

type lockAction struct {
	kind lockActionKind
	key  string
}

func (c *checker) lockActionForCall(call *ast.CallExpr) (lockAction, bool) {
	receiver, fn, fields, ok := c.selectedMethod(call)
	if !ok || fn == nil {
		return lockAction{}, false
	}
	signature, ok := fn.Type().(*types.Signature)
	if !ok || signature.Recv() == nil {
		return lockAction{}, false
	}
	named := namedType(signature.Recv().Type())
	if named == nil || named.Obj() == nil || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "sync" {
		return lockAction{}, false
	}

	var kind lockActionKind
	switch named.Obj().Name() {
	case "Mutex":
		switch fn.Name() {
		case "Lock":
			kind = lockActionAcquire
		case "TryLock":
			kind = lockActionTryAcquire
		case "Unlock":
			kind = lockActionRelease
		default:
			return lockAction{}, false
		}
	case "RWMutex":
		switch fn.Name() {
		case "Lock", "RLock":
			kind = lockActionAcquire
		case "TryLock", "TryRLock":
			kind = lockActionTryAcquire
		case "Unlock", "RUnlock":
			kind = lockActionRelease
		default:
			return lockAction{}, false
		}
	default:
		return lockAction{}, false
	}

	key := c.canonicalExpr(receiver)
	for _, field := range fields {
		key = appendFieldKey(key, field)
	}
	if key == "" {
		return lockAction{}, false
	}
	return lockAction{kind: kind, key: key}, true
}

// selectedMethod resolves a call to a receiver method, accepting both method
// values (x.M()) and method expressions ((*T).M(x)). The returned expression is
// the receiver value for the call: sel.X for a method value, or the explicit
// receiver argument for a method expression.
func (c *checker) selectedMethod(call *ast.CallExpr) (ast.Expr, *types.Func, []*types.Var, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return nil, nil, nil, false
	}
	sel, ok := calleeSelector(call.Fun)
	if !ok || sel == nil {
		return nil, nil, nil, false
	}
	selection := c.pass.TypesInfo.Selections[sel]
	if selection == nil || (selection.Kind() != types.MethodVal && selection.Kind() != types.MethodExpr) {
		return nil, nil, nil, false
	}
	fn, ok := selection.Obj().(*types.Func)
	if !ok || fn == nil {
		return nil, nil, nil, false
	}
	receiver := sel.X
	if selection.Kind() == types.MethodExpr {
		if len(call.Args) == 0 {
			return nil, nil, nil, false
		}
		receiver = call.Args[0]
	}
	var fields []*types.Var
	indices := selection.Index()
	if len(indices) > 1 {
		fields = embeddedFields(c.pass.TypesInfo.TypeOf(receiver), indices[:len(indices)-1])
	}
	return receiver, fn, fields, true
}

func (c *checker) checkLockedCall(call *ast.CallExpr, states []lockState, method lockedMethod) {
	if call == nil || len(states) == 0 {
		return
	}
	receiver, fn, prefix, ok := c.selectedMethod(call)
	if !ok || receiver == nil || fn == nil {
		return
	}
	if c.caller != nil && c.caller.constructor != nil && !c.receiverEscapedBefore(call, receiver) {
		return
	}

	base := c.canonicalExpr(receiver)
	allowed := make([]string, 0, len(method.lockPaths))
	for _, path := range method.lockPaths {
		key := base
		for _, field := range prefix {
			key = appendFieldKey(key, field)
		}
		for _, fieldKey := range path {
			if key == "" {
				key = fieldKey
			} else {
				key += "." + fieldKey
			}
		}
		if key != "" {
			allowed = append(allowed, key)
		}
	}

	for _, state := range states {
		if !state.holdsAny(allowed) {
			c.report(call, fn.Name())
			return
		}
	}
}

func (c *checker) report(call *ast.CallExpr, methodName string) {
	if c == nil || c.pass == nil || call == nil {
		return
	}
	pos := call.Pos()
	if c.reported[pos] {
		return
	}
	c.reported[pos] = true
	c.pass.Reportf(
		pos,
		"call to locked helper %s without holding the receiver's mutex; acquire sync.Mutex or sync.RWMutex before calling a *Locked method",
		methodName,
	)
}

func (c *checker) canonicalExpr(expr ast.Expr) string {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return ""
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed == nil {
			return ""
		}
		if object := c.pass.TypesInfo.Uses[typed]; object != nil {
			return fmt.Sprintf("obj:%p", object)
		}
		if object := c.pass.TypesInfo.Defs[typed]; object != nil {
			return fmt.Sprintf("obj:%p", object)
		}
		return "ident:" + typed.Name
	case *ast.SelectorExpr:
		base := c.canonicalExpr(typed.X)
		if base == "" {
			return ""
		}
		if selection := c.pass.TypesInfo.Selections[typed]; selection != nil {
			if selection.Kind() != types.MethodVal && selection.Kind() != types.MethodExpr {
				fields := embeddedFields(c.pass.TypesInfo.TypeOf(typed.X), selection.Index())
				if len(fields) > 0 {
					for _, field := range fields {
						base = appendFieldKey(base, field)
					}
					return base
				}
			}
		}
		if typed.Sel != nil {
			if object := c.pass.TypesInfo.Uses[typed.Sel]; object != nil {
				return appendObjectKey(base, object)
			}
			return base + ".ident:" + typed.Sel.Name
		}
		return base
	case *ast.StarExpr:
		return c.canonicalExpr(typed.X)
	case *ast.UnaryExpr:
		if typed.Op == token.AND {
			return c.canonicalExpr(typed.X)
		}
		return "unary:" + typed.Op.String() + ":" + c.canonicalExpr(typed.X)
	case *ast.IndexExpr:
		return c.canonicalExpr(typed.X) + "[" + c.canonicalExpr(typed.Index) + "]"
	case *ast.IndexListExpr:
		parts := make([]string, 0, len(typed.Indices))
		for _, index := range typed.Indices {
			parts = append(parts, c.canonicalExpr(index))
		}
		return c.canonicalExpr(typed.X) + "[" + strings.Join(parts, ",") + "]"
	case *ast.TypeAssertExpr:
		return c.canonicalExpr(typed.X) + ".(" + types.ExprString(typed.Type) + ")"
	case *ast.CallExpr:
		return "call:" + types.ExprString(typed)
	default:
		return types.ExprString(expr)
	}
}

func appendObjectKey(base string, object types.Object) string {
	if base == "" {
		return fmt.Sprintf("obj:%p", object)
	}
	return base + "." + fmt.Sprintf("obj:%p", object)
}

func appendFieldKey(base string, field *types.Var) string {
	if field == nil {
		return base
	}
	return appendObjectKey(base, field)
}

func calleeSelector(expr ast.Expr) (*ast.SelectorExpr, bool) {
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.SelectorExpr:
		return typed, true
	case *ast.IndexExpr:
		return calleeSelector(typed.X)
	case *ast.IndexListExpr:
		return calleeSelector(typed.X)
	default:
		return nil, false
	}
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

func lockFieldPaths(typ types.Type) [][]string {
	var paths [][]string
	walkLockFieldPaths(typ, nil, make(map[*types.TypeName]bool), &paths)
	return paths
}

func walkLockFieldPaths(typ types.Type, prefix []string, stack map[*types.TypeName]bool, paths *[][]string) {
	if typ == nil {
		return
	}
	typ = dereferenceType(typ)
	if named, ok := typ.(*types.Named); ok && named != nil {
		obj := named.Obj()
		if obj != nil {
			if stack[obj] {
				return
			}
			stack[obj] = true
			defer delete(stack, obj)
		}
		typ = named.Underlying()
	}
	structure, ok := typ.Underlying().(*types.Struct)
	if !ok || structure == nil {
		return
	}
	for index := 0; index < structure.NumFields(); index++ {
		field := structure.Field(index)
		if field == nil {
			continue
		}
		fieldKey := fmt.Sprintf("obj:%p", field)
		path := append(append([]string(nil), prefix...), fieldKey)
		if isSyncLockType(field.Type()) {
			*paths = append(*paths, path)
			continue
		}
		if field.Embedded() {
			walkLockFieldPaths(field.Type(), path, stack, paths)
		}
	}
}

func isSyncLockType(typ types.Type) bool {
	named := namedType(typ)
	if named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	if named.Obj().Pkg().Path() != "sync" {
		return false
	}
	return named.Obj().Name() == "Mutex" || named.Obj().Name() == "RWMutex"
}

func namedType(typ types.Type) *types.Named {
	if typ == nil {
		return nil
	}
	typ = dereferenceType(typ)
	named, _ := typ.(*types.Named)
	return named
}

func dereferenceType(typ types.Type) types.Type {
	for {
		typ = types.Unalias(typ)
		pointer, ok := typ.(*types.Pointer)
		if !ok || pointer == nil {
			return typ
		}
		typ = pointer.Elem()
	}
}

func embeddedFields(typ types.Type, indices []int) []*types.Var {
	if typ == nil || len(indices) == 0 {
		return nil
	}
	fields := make([]*types.Var, 0, len(indices))
	for _, index := range indices {
		current := dereferenceType(typ)
		structure, ok := current.Underlying().(*types.Struct)
		if !ok || structure == nil || index < 0 || index >= structure.NumFields() {
			return nil
		}
		field := structure.Field(index)
		if field == nil {
			return nil
		}
		fields = append(fields, field)
		typ = field.Type()
	}
	return fields
}
