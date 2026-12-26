// Package unbounded_package_map_cache defines an analyzer that reports
// package-level map caches that grow without any cleanup or eviction path.
package unbounded_package_map_cache

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const diagnosticMessage = "unbounded package-level map cache %s is written in a non-init function " +
	"with no cleanup or eviction path (no delete, clear, or map reassignment); " +
	"use weak.Pointer keys for weakly held entries"

// Analyzer reports package-level map caches written outside init without an
// eviction or replacement path.
var Analyzer = &analysis.Analyzer{
	Name:     "unbounded_package_map_cache",
	Doc:      "unbounded_package_map_cache reports package-level map caches written outside init without delete, clear, map replacement, or weak.Pointer keys",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass           *analysis.Pass
	files          []*ast.File
	roots          map[*types.Var]bool
	targets        []*mapTarget
	targetsByRoot  map[*types.Var]map[string]*mapTarget
	funcs          map[*types.Func]*funcUnit
	units          []*funcUnit
	bindings       map[types.Object]refSet
	methodBindings map[types.Object]boundMethodSet
	packageMethods methodEnv
	reported       map[token.Pos]bool
}

type mapTarget struct {
	root           *types.Var
	path           []int
	pathKey        string
	display        string
	mapType        *types.Map
	weakKey        bool
	writtenNonInit bool
	cleaned        bool
}

type funcUnit struct {
	decl       *ast.FuncDecl
	lit        *ast.FuncLit
	body       *ast.BlockStmt
	fn         *types.Func
	params     []types.Object
	paramTypes []types.Type
	isInit     bool
	isMethod   bool
}

type refKind uint8

const (
	refMapValue refKind = iota + 1
	refMapPointer
	refStructValue
	refStructPointer
)

type targetRef struct {
	root           *types.Var
	path           []int
	kind           refKind
	assignStorage  bool
	pointeeStorage bool
	initOnly       bool
}

type refKey struct {
	root           *types.Var
	path           string
	kind           refKind
	assignStorage  bool
	pointeeStorage bool
	initOnly       bool
}

type refSet map[refKey]targetRef

type env map[types.Object]refSet

type boundMethod struct {
	fn       *types.Func
	receiver targetRef
}

type boundMethodKey struct {
	fn       *types.Func
	receiver refKey
}

type boundMethodSet map[boundMethodKey]boundMethod

type methodEnv map[types.Object]boundMethodSet

func run(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil {
		return nil, nil
	}

	c := &checker{
		pass:          pass,
		roots:         make(map[*types.Var]bool),
		targetsByRoot: make(map[*types.Var]map[string]*mapTarget),
		funcs:         make(map[*types.Func]*funcUnit),
		reported:      make(map[token.Pos]bool),
	}
	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil || c.skipFile(file) {
			return
		}
		c.files = append(c.files, file)
		c.collectFile(file)
	})
	if len(c.targets) == 0 {
		return nil, nil
	}

	c.propagateCalls()
	for _, unit := range c.units {
		env := c.buildEnv(unit, c.bindings)
		c.analyzeBody(unit.body, env, unit.isInit)
	}
	c.report()
	return nil, nil
}

func (c *checker) skipFile(file *ast.File) bool {
	if file == nil || ast.IsGenerated(file) {
		return true
	}
	if c.pass == nil || c.pass.Fset == nil {
		return true
	}
	filename := c.pass.Fset.PositionFor(file.Pos(), false).Filename
	return strings.HasSuffix(filename, "_test.go")
}

func (c *checker) collectFile(file *ast.File) {
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			c.addFuncDecl(typed)
		case *ast.GenDecl:
			c.collectGenDecl(typed)
		}
	}
}

func (c *checker) collectGenDecl(decl *ast.GenDecl) {
	if decl == nil || decl.Tok != token.VAR {
		return
	}
	for _, spec := range decl.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		c.collectValueSpecRoots(valueSpec)
		c.addFuncLitsInValues(valueSpec.Values)
	}
}

func (c *checker) collectValueSpecRoots(spec *ast.ValueSpec) {
	for _, name := range spec.Names {
		obj, ok := c.identObject(name).(*types.Var)
		if !ok || obj == nil {
			continue
		}
		if c.pass.Pkg != nil && obj.Parent() != c.pass.Pkg.Scope() {
			continue
		}
		c.addRoot(obj)
	}
}

func (c *checker) addFuncLitsInValues(values []ast.Expr) {
	for _, value := range values {
		if value == nil {
			continue
		}
		ast.Inspect(value, func(node ast.Node) bool {
			lit, ok := node.(*ast.FuncLit)
			if !ok || lit == nil {
				return true
			}
			c.addFuncLit(lit)
			return false
		})
	}
}

func (c *checker) addFuncDecl(decl *ast.FuncDecl) {
	if decl == nil || decl.Body == nil {
		return
	}
	unit := &funcUnit{
		decl:     decl,
		body:     decl.Body,
		isInit:   decl.Recv == nil && decl.Name != nil && decl.Name.Name == "init",
		isMethod: decl.Recv != nil,
	}
	if decl.Name != nil {
		if fn, ok := c.pass.TypesInfo.Defs[decl.Name].(*types.Func); ok && fn != nil {
			unit.fn = fn
			c.funcs[fn] = unit
		}
	}
	unit.params, unit.paramTypes = c.funcParams(decl.Recv, decl.Type.Params)
	c.units = append(c.units, unit)
}

func (c *checker) addFuncLit(lit *ast.FuncLit) {
	if lit == nil || lit.Body == nil {
		return
	}
	unit := &funcUnit{lit: lit, body: lit.Body}
	unit.params, unit.paramTypes = c.funcParams(nil, lit.Type.Params)
	c.units = append(c.units, unit)
}

func (c *checker) funcParams(recv, params *ast.FieldList) ([]types.Object, []types.Type) {
	var objects []types.Object
	var typesList []types.Type
	add := func(list *ast.FieldList) {
		if list == nil {
			return
		}
		for _, field := range list.List {
			if field == nil {
				continue
			}
			fieldType := c.typeOf(field.Type)
			if len(field.Names) == 0 {
				objects = append(objects, nil)
				typesList = append(typesList, fieldType)
				continue
			}
			for _, name := range field.Names {
				objects = append(objects, c.identObject(name))
				typesList = append(typesList, fieldType)
			}
		}
	}
	add(recv)
	add(params)
	return objects, typesList
}

func (c *checker) addRoot(root *types.Var) {
	if root == nil || c.roots[root] {
		return
	}
	c.roots[root] = true
	var targets []*mapTarget
	c.walkType(root, root.Type(), nil, nil, make(map[types.Type]bool), &targets)
	if len(targets) == 0 {
		return
	}
	byPath := make(map[string]*mapTarget, len(targets))
	for _, target := range targets {
		if target == nil || target.weakKey {
			continue
		}
		c.targets = append(c.targets, target)
		byPath[target.pathKey] = target
	}
	if len(byPath) > 0 {
		c.targetsByRoot[root] = byPath
	}
}

func (c *checker) walkType(root *types.Var, typ types.Type, path []int, names []string, visiting map[types.Type]bool, out *[]*mapTarget) {
	if typ == nil {
		return
	}
	elem, _ := underlyingPointer(typ)
	if elem == nil {
		return
	}
	if mapType, ok := elem.Underlying().(*types.Map); ok {
		*out = append(*out, &mapTarget{
			root:    root,
			path:    clonePath(path),
			pathKey: encodePath(path),
			display: displayName(root, names),
			mapType: mapType,
			weakKey: isWeakPointerKey(mapType.Key()),
		})
		return
	}
	structType, ok := elem.Underlying().(*types.Struct)
	if !ok || structType == nil || visiting[elem] {
		return
	}
	visiting[elem] = true
	defer delete(visiting, elem)
	for index := 0; index < structType.NumFields(); index++ {
		field := structType.Field(index)
		if field == nil {
			continue
		}
		if field.Pkg() != nil && c.pass.Pkg != nil && field.Pkg() != c.pass.Pkg && !field.Exported() {
			continue
		}
		nextPath := appendPath(path, []int{index})
		nextNames := appendName(names, field.Name())
		c.walkType(root, field.Type(), nextPath, nextNames, visiting, out)
	}
}

func displayName(root *types.Var, names []string) string {
	if root == nil {
		return ""
	}
	if len(names) == 0 {
		return root.Name()
	}
	return root.Name() + "." + strings.Join(names, ".")
}

func underlyingPointer(typ types.Type) (types.Type, bool) {
	if typ == nil {
		return nil, false
	}
	typ = types.Unalias(typ)
	if pointer, ok := typ.(*types.Pointer); ok && pointer != nil {
		return types.Unalias(pointer.Elem()), true
	}
	if pointer, ok := typ.Underlying().(*types.Pointer); ok && pointer != nil {
		return types.Unalias(pointer.Elem()), true
	}
	return typ, false
}

func isWeakPointerKey(typ types.Type) bool {
	if typ == nil {
		return false
	}
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok || named == nil || named.Obj() == nil {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == "weak" && obj.Name() == "Pointer"
}

func (c *checker) propagateCalls() {
	c.bindings = make(map[types.Object]refSet)
	c.methodBindings = make(map[types.Object]boundMethodSet)
	c.packageMethods = c.buildPackageMethodEnv()
	for iteration := 0; iteration < 64; iteration++ {
		changed := false
		for _, unit := range c.units {
			env := c.buildEnv(unit, c.bindings)
			methods := c.buildMethodEnv(unit, env)
			if c.scanCalls(unit.body, env, methods, unit.isInit) {
				changed = true
			}
		}
		for _, file := range c.files {
			if c.scanTopLevelCalls(file) {
				changed = true
			}
		}
		if !changed {
			break
		}
	}
}

func (c *checker) scanCalls(root ast.Node, env env, methods methodEnv, initContext bool) bool {
	if root == nil {
		return false
	}
	changed := false
	ast.Inspect(root, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.GoStmt:
			if typed == nil || typed.Call == nil {
				return true
			}
			if c.propagateCall(typed.Call, env, methods, false) {
				changed = true
			}
			if c.scanCalls(typed.Call.Fun, env, methods, initContext) {
				changed = true
			}
			for _, arg := range typed.Call.Args {
				if c.scanCalls(arg, env, methods, initContext) {
					changed = true
				}
			}
			return false
		case *ast.CallExpr:
			if typed != nil && c.propagateCall(typed, env, methods, initContext) {
				changed = true
			}
		}
		return true
	})
	return changed
}

func (c *checker) scanTopLevelCalls(file *ast.File) bool {
	if file == nil {
		return false
	}
	changed := false
	for _, decl := range file.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl == nil || genDecl.Tok != token.VAR {
			continue
		}
		for _, spec := range genDecl.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok || valueSpec == nil {
				continue
			}
			for _, value := range valueSpec.Values {
				if value == nil {
					continue
				}
				ast.Inspect(value, func(node ast.Node) bool {
					if lit, ok := node.(*ast.FuncLit); ok && lit != nil {
						return false
					}
					call, ok := node.(*ast.CallExpr)
					if ok && call != nil && c.propagateCall(call, nil, c.packageMethods, false) {
						changed = true
					}
					return true
				})
			}
		}
	}
	return changed
}

func (c *checker) propagateCall(call *ast.CallExpr, env env, methods methodEnv, initContext bool) bool {
	if call == nil || call.Fun == nil {
		return false
	}
	if fn := c.calleeFunc(call.Fun); fn != nil {
		return c.propagateDirectCall(call, fn, env, methods, initContext)
	}
	changed := false
	for _, bound := range c.resolveMethodValues(call.Fun, env, methods) {
		unit := c.funcs[bound.fn]
		if unit == nil || !unit.isMethod {
			continue
		}
		receiver := bound.receiver
		if initContext {
			receiver.initOnly = true
		}
		if c.bindReceiver(unit, receiver) {
			changed = true
		}
		if c.bindArgs(unit, call.Args, 1, env, methods, initContext) {
			changed = true
		}
	}
	return changed
}

func (c *checker) propagateDirectCall(call *ast.CallExpr, fn *types.Func, env env, methods methodEnv, initContext bool) bool {
	unit := c.funcs[fn]
	if unit == nil {
		return false
	}
	changed := false
	argStart := 0
	if unit.isMethod {
		selector := selectorOf(call.Fun)
		if selector == nil {
			return false
		}
		refs := c.resolveExpr(selector.X, env)
		if initContext {
			refs = markInitRefs(refs)
		}
		if c.bindReceiverRefs(unit, refs) {
			changed = true
		}
		argStart = 1
	}
	if c.bindArgs(unit, call.Args, argStart, env, methods, initContext) {
		changed = true
	}
	return changed
}

func (c *checker) bindReceiver(unit *funcUnit, receiver targetRef) bool {
	refs := make(refSet)
	addRef(refs, receiver)
	return c.bindReceiverRefs(unit, refs)
}

func (c *checker) bindReceiverRefs(unit *funcUnit, refs refSet) bool {
	if unit == nil || !unit.isMethod || len(unit.params) == 0 || unit.params[0] == nil || len(refs) == 0 {
		return false
	}
	var paramType types.Type
	if len(unit.paramTypes) > 0 {
		paramType = unit.paramTypes[0]
	}
	adapted := c.adaptParamRefs(refs, paramType, true)
	return len(adapted) > 0 && addRefSet(c.bindings, unit.params[0], adapted)
}

func (c *checker) bindArgs(unit *funcUnit, args []ast.Expr, paramStart int, env env, methods methodEnv, initContext bool) bool {
	if unit == nil {
		return false
	}
	changed := false
	for offset, arg := range args {
		paramIndex := paramStart + offset
		if paramIndex >= len(unit.params) {
			break
		}
		param := unit.params[paramIndex]
		if param == nil || arg == nil {
			continue
		}
		var paramType types.Type
		if paramIndex < len(unit.paramTypes) {
			paramType = unit.paramTypes[paramIndex]
		}
		refs := c.resolveExpr(arg, env)
		if initContext {
			refs = markInitRefs(refs)
		}
		if len(refs) > 0 {
			adapted := c.adaptParamRefs(refs, paramType, false)
			if len(adapted) > 0 && addRefSet(c.bindings, param, adapted) {
				changed = true
			}
		}
		bound := c.resolveMethodValues(arg, env, methods)
		if initContext {
			bound = markInitBoundMethods(bound)
		}
		if addBoundMethodSet(c.methodBindings, param, bound) {
			changed = true
		}
	}
	return changed
}

func (c *checker) buildPackageMethodEnv() methodEnv {
	env := make(methodEnv)
	for iteration := 0; iteration < 64; iteration++ {
		if !c.collectPackageMethodAliases(env) {
			break
		}
	}
	return env
}

func (c *checker) collectPackageMethodAliases(env methodEnv) bool {
	changed := false
	for _, file := range c.files {
		if c.collectPackageFileMethodAliases(file, env) {
			changed = true
		}
	}
	return changed
}

func (c *checker) collectPackageFileMethodAliases(file *ast.File, env methodEnv) bool {
	if file == nil {
		return false
	}
	changed := false
	for _, decl := range file.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl == nil || genDecl.Tok != token.VAR {
			continue
		}
		for _, spec := range genDecl.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok || valueSpec == nil {
				continue
			}
			if c.collectPackageValueSpecMethodAliases(valueSpec, env) {
				changed = true
			}
		}
	}
	return changed
}

func (c *checker) collectPackageValueSpecMethodAliases(spec *ast.ValueSpec, env methodEnv) bool {
	if spec == nil || len(spec.Names) != len(spec.Values) {
		return false
	}
	changed := false
	for index, name := range spec.Names {
		obj := c.identObject(name)
		if obj == nil || (c.pass.Pkg != nil && obj.Parent() != c.pass.Pkg.Scope()) {
			continue
		}
		bound := c.resolveMethodValues(spec.Values[index], nil, env)
		if addBoundMethodSet(env, obj, bound) {
			changed = true
		}
	}
	return changed
}

func (c *checker) buildMethodEnv(unit *funcUnit, refsEnv env) methodEnv {
	env := make(methodEnv)
	for obj, methods := range c.packageMethods {
		addBoundMethodSet(env, obj, methods)
	}
	for obj, methods := range c.methodBindings {
		addBoundMethodSet(env, obj, methods)
	}
	if unit == nil || unit.body == nil {
		return env
	}
	for iteration := 0; iteration < 64; iteration++ {
		changed := false
		ast.Inspect(unit.body, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.ValueSpec:
				if c.collectMethodValueSpecAliases(typed, refsEnv, env) {
					changed = true
				}
			case *ast.AssignStmt:
				if c.collectMethodAssignAliases(typed, refsEnv, env) {
					changed = true
				}
			}
			return true
		})
		if !changed {
			break
		}
	}
	return env
}

func (c *checker) collectMethodValueSpecAliases(spec *ast.ValueSpec, refsEnv env, methods methodEnv) bool {
	if spec == nil || len(spec.Names) != len(spec.Values) {
		return false
	}
	changed := false
	for index, name := range spec.Names {
		obj := c.identObject(name)
		if !c.isLocalObject(obj) {
			continue
		}
		bound := c.resolveMethodValues(spec.Values[index], refsEnv, methods)
		if addBoundMethodSet(methods, obj, bound) {
			changed = true
		}
	}
	return changed
}

func (c *checker) collectMethodAssignAliases(stmt *ast.AssignStmt, refsEnv env, methods methodEnv) bool {
	if stmt == nil || (stmt.Tok != token.ASSIGN && stmt.Tok != token.DEFINE) || len(stmt.Lhs) != len(stmt.Rhs) {
		return false
	}
	changed := false
	for index, lhs := range stmt.Lhs {
		ident, ok := unwrapParens(lhs).(*ast.Ident)
		if !ok || ident == nil {
			continue
		}
		obj := c.identObject(ident)
		if !c.isLocalObject(obj) {
			continue
		}
		bound := c.resolveMethodValues(stmt.Rhs[index], refsEnv, methods)
		if addBoundMethodSet(methods, obj, bound) {
			changed = true
		}
	}
	return changed
}

func (c *checker) resolveMethodValues(expr ast.Expr, refsEnv env, methods methodEnv) boundMethodSet {
	out := make(boundMethodSet)
	if expr == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return out
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed == nil || methods == nil {
			return out
		}
		obj := c.identObject(typed)
		if obj == nil {
			return out
		}
		for _, bound := range methods[obj] {
			addBoundMethod(out, bound.fn, bound.receiver)
		}
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil {
			return out
		}
		selection := c.pass.TypesInfo.Selections[typed]
		if selection == nil || selection.Kind() != types.MethodVal {
			return out
		}
		fn, ok := selection.Obj().(*types.Func)
		if !ok || fn == nil {
			return out
		}
		for _, ref := range c.resolveExpr(typed.X, refsEnv) {
			addBoundMethod(out, fn, ref)
		}
	}
	return out
}

func addBoundMethodSet(dst map[types.Object]boundMethodSet, obj types.Object, src boundMethodSet) bool {
	if dst == nil || obj == nil || len(src) == 0 {
		return false
	}
	current := dst[obj]
	if current == nil {
		current = make(boundMethodSet)
		dst[obj] = current
	}
	changed := false
	for key, bound := range src {
		if _, exists := current[key]; exists {
			continue
		}
		current[key] = bound
		changed = true
	}
	return changed
}

func addBoundMethod(dst boundMethodSet, fn *types.Func, receiver targetRef) {
	if dst == nil || fn == nil || receiver.root == nil || receiver.kind == 0 {
		return
	}
	bound := boundMethod{fn: fn, receiver: receiver}
	dst[bound.key()] = bound
}

func (method boundMethod) key() boundMethodKey {
	return boundMethodKey{fn: method.fn, receiver: method.receiver.key()}
}

func selectorOf(fun ast.Expr) *ast.SelectorExpr {
	for {
		fun = unwrapParens(fun)
		switch typed := fun.(type) {
		case *ast.SelectorExpr:
			return typed
		case *ast.IndexExpr:
			fun = typed.X
		case *ast.IndexListExpr:
			fun = typed.X
		default:
			return nil
		}
	}
}

func (c *checker) calleeFunc(fun ast.Expr) *types.Func {
	fun = unwrapParens(fun)
	switch typed := fun.(type) {
	case *ast.IndexExpr:
		return c.calleeFunc(typed.X)
	case *ast.IndexListExpr:
		return c.calleeFunc(typed.X)
	case *ast.Ident:
		if typed == nil || c.pass.TypesInfo == nil {
			return nil
		}
		fn, _ := c.pass.TypesInfo.Uses[typed].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if typed == nil || c.pass.TypesInfo == nil {
			return nil
		}
		if selection := c.pass.TypesInfo.Selections[typed]; selection != nil {
			if fn, ok := selection.Obj().(*types.Func); ok {
				return fn
			}
		}
		fn, _ := c.pass.TypesInfo.Uses[typed.Sel].(*types.Func)
		return fn
	default:
		return nil
	}
}

func (c *checker) adaptParamRefs(refs refSet, paramType types.Type, receiver bool) refSet {
	out := make(refSet)
	shape := refKindOfType(paramType)
	for _, ref := range refs {
		adapted, ok := adaptParamRef(ref, shape, receiver)
		if ok {
			addRef(out, adapted)
		}
	}
	return out
}

func refKindOfType(typ types.Type) refKind {
	if typ == nil {
		return 0
	}
	elem, pointer := underlyingPointer(typ)
	if pointer {
		switch elem.Underlying().(type) {
		case *types.Map:
			return refMapPointer
		case *types.Struct:
			return refStructPointer
		default:
			return 0
		}
	}
	switch types.Unalias(typ).Underlying().(type) {
	case *types.Map:
		return refMapValue
	case *types.Struct:
		return refStructValue
	default:
		return 0
	}
}

func adaptParamRef(ref targetRef, shape refKind, receiver bool) (targetRef, bool) {
	switch shape {
	case refMapValue:
		if ref.kind == refMapValue {
			ref.assignStorage = false
			return ref, true
		}
		if receiver && ref.kind == refMapPointer {
			return targetRef{root: ref.root, path: clonePath(ref.path), kind: refMapValue, initOnly: ref.initOnly}, true
		}
		return targetRef{}, false
	case refMapPointer:
		if ref.kind == refMapPointer {
			ref.assignStorage = false
			return ref, true
		}
		if receiver && ref.kind == refMapValue {
			return targetRef{root: ref.root, path: clonePath(ref.path), kind: refMapPointer, pointeeStorage: ref.assignStorage, initOnly: ref.initOnly}, true
		}
		return targetRef{}, false
	case refStructValue:
		if ref.kind == refStructValue {
			ref.assignStorage = false
			return ref, true
		}
		if receiver && ref.kind == refStructPointer {
			return targetRef{root: ref.root, path: clonePath(ref.path), kind: refStructValue, initOnly: ref.initOnly}, true
		}
		return targetRef{}, false
	case refStructPointer:
		if ref.kind == refStructPointer {
			ref.assignStorage = false
			return ref, true
		}
		if receiver && ref.kind == refStructValue {
			return targetRef{root: ref.root, path: clonePath(ref.path), kind: refStructPointer, pointeeStorage: ref.assignStorage, initOnly: ref.initOnly}, true
		}
		return targetRef{}, false
	default:
		switch ref.kind {
		case refMapValue, refStructValue, refMapPointer, refStructPointer:
			ref.assignStorage = false
			return ref, true
		default:
			return targetRef{}, false
		}
	}
}

func (c *checker) buildEnv(unit *funcUnit, bindings map[types.Object]refSet) env {
	env := make(env)
	for obj, refs := range bindings {
		if obj == nil || len(refs) == 0 {
			continue
		}
		addRefSet(env, obj, refs)
	}
	if unit == nil || unit.body == nil {
		return env
	}
	for iteration := 0; iteration < 64; iteration++ {
		changed := false
		ast.Inspect(unit.body, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.ValueSpec:
				if c.collectValueSpecAliases(typed, env) {
					changed = true
				}
			case *ast.AssignStmt:
				if c.collectAssignAliases(typed, env) {
					changed = true
				}
			}
			return true
		})
		if !changed {
			break
		}
	}
	return env
}

func (c *checker) collectValueSpecAliases(spec *ast.ValueSpec, env env) bool {
	if spec == nil || len(spec.Values) != len(spec.Names) {
		return false
	}
	changed := false
	for index, name := range spec.Names {
		obj := c.identObject(name)
		if !c.isLocalObject(obj) {
			continue
		}
		if addLocalRefs(env, obj, c.resolveExpr(spec.Values[index], env)) {
			changed = true
		}
	}
	return changed
}

func (c *checker) collectAssignAliases(stmt *ast.AssignStmt, env env) bool {
	if stmt == nil || (stmt.Tok != token.ASSIGN && stmt.Tok != token.DEFINE) || len(stmt.Lhs) != len(stmt.Rhs) {
		return false
	}
	changed := false
	for index, lhs := range stmt.Lhs {
		ident, ok := unwrapParens(lhs).(*ast.Ident)
		if !ok || ident == nil {
			continue
		}
		obj := c.identObject(ident)
		if !c.isLocalObject(obj) {
			continue
		}
		if addLocalRefs(env, obj, c.resolveExpr(stmt.Rhs[index], env)) {
			changed = true
		}
	}
	return changed
}

func (c *checker) isLocalObject(obj types.Object) bool {
	if obj == nil || c.pass == nil || c.pass.Pkg == nil || obj.Pkg() != c.pass.Pkg {
		return false
	}
	if root, ok := obj.(*types.Var); ok && c.roots[root] {
		return false
	}
	return obj.Parent() != c.pass.Pkg.Scope()
}

func addLocalRefs(env env, obj types.Object, refs refSet) bool {
	if obj == nil || len(refs) == 0 {
		return false
	}
	localized := make(refSet, len(refs))
	for _, ref := range refs {
		ref.assignStorage = false
		addRef(localized, ref)
	}
	return addRefSet(env, obj, localized)
}

func addRefSet(dst map[types.Object]refSet, obj types.Object, refs refSet) bool {
	if dst == nil || obj == nil || len(refs) == 0 {
		return false
	}
	current := dst[obj]
	if current == nil {
		current = make(refSet)
		dst[obj] = current
	}
	changed := false
	for _, ref := range refs {
		key := ref.key()
		if _, exists := current[key]; exists {
			continue
		}
		current[key] = ref
		changed = true
	}
	return changed
}

func addRef(dst refSet, ref targetRef) {
	if dst == nil || ref.root == nil || ref.kind == 0 {
		return
	}
	dst[ref.key()] = ref
}

func markInitRefs(refs refSet) refSet {
	if len(refs) == 0 {
		return refs
	}
	out := make(refSet, len(refs))
	for _, ref := range refs {
		ref.initOnly = true
		addRef(out, ref)
	}
	return out
}

func markInitBoundMethods(methods boundMethodSet) boundMethodSet {
	if len(methods) == 0 {
		return methods
	}
	out := make(boundMethodSet, len(methods))
	for _, method := range methods {
		method.receiver.initOnly = true
		out[method.key()] = method
	}
	return out
}

func (ref targetRef) key() refKey {
	return refKey{
		root:           ref.root,
		path:           encodePath(ref.path),
		kind:           ref.kind,
		assignStorage:  ref.assignStorage,
		pointeeStorage: ref.pointeeStorage,
		initOnly:       ref.initOnly,
	}
}

func (c *checker) resolveExpr(expr ast.Expr, env env) refSet {
	out := make(refSet)
	c.resolveExprInto(expr, env, out, 0)
	return out
}

func (c *checker) resolveExprInto(expr ast.Expr, env env, out refSet, depth int) {
	if expr == nil || depth > 64 {
		return
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		c.resolveIdentInto(typed, env, out)
	case *ast.SelectorExpr:
		c.resolveSelectorInto(typed, env, out, depth)
	case *ast.StarExpr:
		c.resolveStarInto(typed, env, out, depth)
	case *ast.UnaryExpr:
		c.resolveUnaryInto(typed, env, out, depth)
	}
}

func (c *checker) resolveIdentInto(ident *ast.Ident, env env, out refSet) {
	obj := c.identObject(ident)
	if obj == nil {
		return
	}
	if root, ok := obj.(*types.Var); ok && c.roots[root] {
		c.addRootRef(root, out)
		return
	}
	if env == nil {
		return
	}
	for _, ref := range env[obj] {
		addRef(out, ref)
	}
}

func (c *checker) resolveSelectorInto(selector *ast.SelectorExpr, env env, out refSet, depth int) {
	xrefs := make(refSet)
	c.resolveExprInto(selector.X, env, xrefs, depth+1)
	for _, xref := range xrefs {
		if xref.kind != refStructValue && xref.kind != refStructPointer {
			continue
		}
		indexPath, fieldType, ok := c.selectionField(selector)
		if !ok {
			continue
		}
		fieldStorage := xref.assignStorage
		if xref.kind == refStructPointer {
			fieldStorage = xref.pointeeStorage
		}
		c.addFieldRef(xref.root, appendPath(xref.path, indexPath), fieldType, fieldStorage, xref.initOnly, out)
	}
}

func (c *checker) resolveStarInto(star *ast.StarExpr, env env, out refSet, depth int) {
	xrefs := make(refSet)
	c.resolveExprInto(star.X, env, xrefs, depth+1)
	for _, xref := range xrefs {
		switch xref.kind {
		case refMapPointer:
			addRef(out, targetRef{root: xref.root, path: clonePath(xref.path), kind: refMapValue, assignStorage: xref.pointeeStorage, initOnly: xref.initOnly})
		case refStructPointer:
			addRef(out, targetRef{root: xref.root, path: clonePath(xref.path), kind: refStructValue, assignStorage: xref.pointeeStorage, initOnly: xref.initOnly})
		}
	}
}

func (c *checker) resolveUnaryInto(unary *ast.UnaryExpr, env env, out refSet, depth int) {
	if unary.Op != token.AND {
		return
	}
	xrefs := make(refSet)
	c.resolveExprInto(unary.X, env, xrefs, depth+1)
	for _, xref := range xrefs {
		switch xref.kind {
		case refMapValue:
			addRef(out, targetRef{root: xref.root, path: clonePath(xref.path), kind: refMapPointer, pointeeStorage: xref.assignStorage, initOnly: xref.initOnly})
		case refStructValue:
			addRef(out, targetRef{root: xref.root, path: clonePath(xref.path), kind: refStructPointer, pointeeStorage: xref.assignStorage, initOnly: xref.initOnly})
		}
	}
}

func (c *checker) addRootRef(root *types.Var, out refSet) {
	if root == nil || len(c.targetsByRoot[root]) == 0 {
		return
	}
	elem, pointer := underlyingPointer(root.Type())
	if pointer {
		switch elem.Underlying().(type) {
		case *types.Map:
			addRef(out, targetRef{root: root, kind: refMapPointer, assignStorage: true, pointeeStorage: true})
		case *types.Struct:
			addRef(out, targetRef{root: root, kind: refStructPointer, assignStorage: true, pointeeStorage: true})
		}
		return
	}
	switch types.Unalias(root.Type()).Underlying().(type) {
	case *types.Map:
		addRef(out, targetRef{root: root, kind: refMapValue, assignStorage: true})
	case *types.Struct:
		addRef(out, targetRef{root: root, kind: refStructValue, assignStorage: true})
	}
}

func (c *checker) addFieldRef(root *types.Var, path []int, fieldType types.Type, fieldStorage, initOnly bool, out refSet) {
	if root == nil || fieldType == nil || !c.hasTargetsUnder(root, path) {
		return
	}
	elem, pointer := underlyingPointer(fieldType)
	if elem == nil {
		return
	}
	switch elem.Underlying().(type) {
	case *types.Map:
		if pointer {
			addRef(out, targetRef{root: root, path: clonePath(path), kind: refMapPointer, assignStorage: fieldStorage, pointeeStorage: true, initOnly: initOnly})
		} else {
			addRef(out, targetRef{root: root, path: clonePath(path), kind: refMapValue, assignStorage: fieldStorage, initOnly: initOnly})
		}
	case *types.Struct:
		if pointer {
			addRef(out, targetRef{root: root, path: clonePath(path), kind: refStructPointer, assignStorage: fieldStorage, pointeeStorage: true, initOnly: initOnly})
		} else {
			addRef(out, targetRef{root: root, path: clonePath(path), kind: refStructValue, assignStorage: fieldStorage, initOnly: initOnly})
		}
	}
}

func (c *checker) selectionField(selector *ast.SelectorExpr) ([]int, types.Type, bool) {
	if selector == nil || selector.Sel == nil || c.pass.TypesInfo == nil {
		return nil, nil, false
	}
	if selection := c.pass.TypesInfo.Selections[selector]; selection != nil {
		field, ok := selection.Obj().(*types.Var)
		if !ok || field == nil {
			return nil, nil, false
		}
		return selection.Index(), field.Type(), true
	}
	field, ok := c.pass.TypesInfo.Uses[selector.Sel].(*types.Var)
	if !ok || field == nil {
		return nil, nil, false
	}
	path, ok := findFieldPath(c.typeOf(selector.X), field.Name())
	if !ok {
		return nil, nil, false
	}
	return path, field.Type(), true
}

func findFieldPath(typ types.Type, name string) ([]int, bool) {
	return findFieldPathSeen(typ, name, make(map[types.Type]bool))
}

func findFieldPathSeen(typ types.Type, name string, seen map[types.Type]bool) ([]int, bool) {
	if typ == nil {
		return nil, false
	}
	typ = types.Unalias(typ)
	if pointer, ok := typ.Underlying().(*types.Pointer); ok && pointer != nil {
		typ = types.Unalias(pointer.Elem())
	}
	structType, ok := typ.Underlying().(*types.Struct)
	if !ok || structType == nil || seen[typ] {
		return nil, false
	}
	seen[typ] = true
	defer delete(seen, typ)
	for index := 0; index < structType.NumFields(); index++ {
		field := structType.Field(index)
		if field == nil {
			continue
		}
		if field.Name() == name {
			return []int{index}, true
		}
		if field.Anonymous() {
			if nested, ok := findFieldPathSeen(field.Type(), name, seen); ok {
				return append([]int{index}, nested...), true
			}
		}
	}
	return nil, false
}

func (c *checker) analyzeBody(root ast.Node, env env, isInit bool) {
	if root == nil {
		return
	}
	ast.Inspect(root, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.AssignStmt:
			c.analyzeAssign(typed, env, isInit)
		case *ast.IncDecStmt:
			c.analyzeIncDec(typed, env, isInit)
		case *ast.CallExpr:
			c.analyzeCall(typed, env, isInit)
		}
		return true
	})
}

func (c *checker) analyzeAssign(stmt *ast.AssignStmt, env env, isInit bool) {
	if stmt == nil {
		return
	}
	for _, lhs := range stmt.Lhs {
		lhs = unwrapParens(lhs)
		if indexExpr, ok := lhs.(*ast.IndexExpr); ok {
			if !isInit {
				c.markWrites(c.resolveExpr(indexExpr.X, env))
			}
			continue
		}
		c.markReplacementCleanup(c.resolveExpr(lhs, env), isInit)
	}
}

func (c *checker) analyzeIncDec(stmt *ast.IncDecStmt, env env, isInit bool) {
	if stmt == nil || isInit {
		return
	}
	if indexExpr, ok := unwrapParens(stmt.X).(*ast.IndexExpr); ok {
		c.markWrites(c.resolveExpr(indexExpr.X, env))
	}
}

func (c *checker) analyzeCall(call *ast.CallExpr, env env, isInit bool) {
	if call == nil {
		return
	}
	switch c.builtinName(call.Fun) {
	case "delete", "clear":
		if len(call.Args) > 0 {
			c.markMutationCleanup(c.resolveExpr(call.Args[0], env))
		}
		return
	}
	fn := c.calleeFunc(call.Fun)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "maps" {
		return
	}
	switch fn.Name() {
	case "Clear", "DeleteFunc":
		if len(call.Args) > 0 {
			c.markMutationCleanup(c.resolveExpr(call.Args[0], env))
		}
	case "Copy", "Insert":
		if !isInit && len(call.Args) > 0 {
			c.markWrites(c.resolveExpr(call.Args[0], env))
		}
	}
}

func (c *checker) builtinName(fun ast.Expr) string {
	ident, ok := unwrapParens(fun).(*ast.Ident)
	if !ok || ident == nil || c.pass.TypesInfo == nil {
		return ""
	}
	builtin, ok := c.pass.TypesInfo.Uses[ident].(*types.Builtin)
	if !ok || builtin == nil {
		return ""
	}
	return builtin.Name()
}

func (c *checker) markWrites(refs refSet) {
	for _, ref := range refs {
		if ref.kind != refMapValue || ref.initOnly {
			continue
		}
		if target := c.targetForRef(ref); target != nil {
			target.writtenNonInit = true
		}
	}
}

func (c *checker) markMutationCleanup(refs refSet) {
	for _, ref := range refs {
		if ref.kind != refMapValue {
			continue
		}
		if target := c.targetForRef(ref); target != nil {
			target.cleaned = true
		}
	}
}

func (c *checker) markReplacementCleanup(refs refSet, isInit bool) {
	if isInit {
		return
	}
	for _, ref := range refs {
		if !ref.assignStorage {
			continue
		}
		switch ref.kind {
		case refMapValue, refMapPointer:
			if target := c.targetForRef(ref); target != nil {
				target.cleaned = true
			}
		case refStructValue, refStructPointer:
			c.markStructCleanup(ref.root, ref.path)
		}
	}
}

func (c *checker) markStructCleanup(root *types.Var, path []int) {
	for _, target := range c.targetsByRoot[root] {
		if pathPrefix(target.path, path) {
			target.cleaned = true
		}
	}
}

func (c *checker) targetForRef(ref targetRef) *mapTarget {
	if ref.root == nil || c.targetsByRoot == nil {
		return nil
	}
	return c.targetsByRoot[ref.root][encodePath(ref.path)]
}

func (c *checker) hasTargetsUnder(root *types.Var, path []int) bool {
	for _, target := range c.targetsByRoot[root] {
		if pathPrefix(target.path, path) {
			return true
		}
	}
	return false
}

func pathPrefix(path, prefix []int) bool {
	if len(prefix) > len(path) {
		return false
	}
	for index := range prefix {
		if path[index] != prefix[index] {
			return false
		}
	}
	return true
}

func (c *checker) report() {
	if c.pass == nil || c.pass.Report == nil {
		return
	}
	for _, target := range c.targets {
		if target == nil || target.weakKey || !target.writtenNonInit || target.cleaned {
			continue
		}
		pos := target.root.Pos()
		if !pos.IsValid() || c.reported[pos] {
			continue
		}
		c.reported[pos] = true
		c.pass.Reportf(pos, diagnosticMessage, target.display)
	}
}

func (c *checker) identObject(ident *ast.Ident) types.Object {
	if ident == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Defs[ident]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Uses[ident]
}

func (c *checker) typeOf(expr ast.Expr) types.Type {
	if expr == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	return c.pass.TypesInfo.TypeOf(expr)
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

func encodePath(path []int) string {
	if len(path) == 0 {
		return ""
	}
	var builder strings.Builder
	for index, value := range path {
		if index > 0 {
			builder.WriteByte('.')
		}
		builder.WriteString(strconv.Itoa(value))
	}
	return builder.String()
}

func appendPath(path []int, extra []int) []int {
	out := make([]int, 0, len(path)+len(extra))
	out = append(out, path...)
	out = append(out, extra...)
	return out
}

func clonePath(path []int) []int {
	if len(path) == 0 {
		return nil
	}
	out := make([]int, len(path))
	copy(out, path)
	return out
}

func appendName(names []string, name string) []string {
	out := make([]string, 0, len(names)+1)
	out = append(out, names...)
	out = append(out, name)
	return out
}
