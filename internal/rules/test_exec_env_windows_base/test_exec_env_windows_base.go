// Package test_exec_env_windows_base defines a go/analysis rule that reports
// cross-platform tests that replace exec.Cmd.Env with a freshly constructed
// environment slice missing Windows base variables.
//
// On Windows, Go's os/exec restores SYSTEMROOT from the parent environment when
// it is absent, but it does not restore TEMP or TMP. Missing TEMP and TMP makes
// os.TempDir() fall back to C:\WINDOWS and fail with Access is denied. This rule
// still requires tests to set SYSTEMROOT explicitly so behavior does not depend
// on os/exec's special case, and requires at least one of TEMP/TMP. Tests should
// derive cmd.Env from os.Environ() or cmd.Environ() instead of constructing a
// bare []string literal.
package test_exec_env_windows_base

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports cross-platform test assignments that replace exec.Cmd.Env
// with a freshly constructed []string literal missing Windows base variables.
var Analyzer = &analysis.Analyzer{
	Name: "test_exec_env_windows_base",
	Doc: "test_exec_env_windows_base reports cross-platform *_test.go assignments that replace " +
		"exec.Cmd.Env with a freshly constructed []string literal (or a local variable initialized from one) " +
		"missing Windows base variables SYSTEMROOT and at least one of TEMP/TMP (matched case-insensitively " +
		"on the KEY= prefix); generated files, Unix-only build-tagged or OS-suffixed files, nil assignments, " +
		"os.Environ()/cmd.Environ() derivations, helper or loop-derived environments, and safe literals are ignored",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type envKind uint8

const (
	envUnknown envKind = iota
	envLiteral
	envPreserving
)

type envState struct {
	kind          envKind
	hasSystemRoot bool
	hasTempOrTmp  bool
	complete      bool
}

type envEntry struct {
	known     bool
	hasEquals bool
	key       string
}

type bindingEvent struct {
	pos        token.Pos
	expr       ast.Expr
	mutation   bool
	rangeValue bool
	loops      []ast.Node
}

type localBinding struct {
	events []bindingEvent
}

type checker struct {
	pass      *analysis.Pass
	reported  map[token.Pos]bool
	locals    map[types.Object]*localBinding
	rangeVars map[types.Object]ast.Expr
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
		pass:      pass,
		reported:  make(map[token.Pos]bool),
		locals:    make(map[types.Object]*localBinding),
		rangeVars: make(map[types.Object]ast.Expr),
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
	filename := c.pass.Fset.PositionFor(file.FileStart, false).Filename
	if filename == "" {
		filename = c.pass.Fset.PositionFor(file.Pos(), false).Filename
	}
	if !strings.HasSuffix(filename, "_test.go") {
		return true
	}
	return !c.fileBuildableOnWindows(file, filename)
}

func (c *checker) checkFile(file *ast.File) {
	if file == nil {
		return
	}
	c.locals = make(map[types.Object]*localBinding)
	c.rangeVars = make(map[types.Object]ast.Expr)
	c.walkFile(file, c.collectNode)
	c.walkFile(file, c.checkNode)
}

func (c *checker) walkFile(file *ast.File, visit func(node ast.Node, loops []ast.Node)) {
	if file == nil || visit == nil {
		return
	}
	var stack []ast.Node
	var loops []ast.Node
	funcDepth := 0
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			if len(stack) == 0 {
				return true
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			switch top.(type) {
			case *ast.FuncDecl, *ast.FuncLit:
				funcDepth--
			case *ast.ForStmt, *ast.RangeStmt:
				if len(loops) > 0 {
					loops = loops[:len(loops)-1]
				}
			}
			return true
		}
		switch node.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			funcDepth++
		case *ast.ForStmt, *ast.RangeStmt:
			loops = append(loops, node)
		}
		stack = append(stack, node)
		if funcDepth > 0 {
			visit(node, loops)
		}
		return true
	})
}

func (c *checker) collectNode(node ast.Node, loops []ast.Node) {
	switch typed := node.(type) {
	case *ast.ValueSpec:
		c.collectValueSpec(typed, loops)
	case *ast.AssignStmt:
		c.collectAssign(typed, loops)
	case *ast.RangeStmt:
		c.collectRange(typed, loops)
	case *ast.UnaryExpr:
		if typed != nil && typed.Op == token.AND {
			c.markMutation(typed.X, typed.Pos(), loops)
		}
	}
}

func (c *checker) collectValueSpec(spec *ast.ValueSpec, loops []ast.Node) {
	if spec == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	if len(spec.Values) == 0 {
		return
	}
	for i, name := range spec.Names {
		if name == nil {
			continue
		}
		obj := c.pass.TypesInfo.Defs[name]
		if !c.isLocalObject(obj) {
			continue
		}
		if len(spec.Values) == len(spec.Names) {
			c.addEvent(obj, bindingEvent{
				pos:   spec.Pos(),
				expr:  spec.Values[i],
				loops: cloneNodes(loops),
			})
			continue
		}
		c.addEvent(obj, bindingEvent{
			pos:      spec.Pos(),
			mutation: true,
			loops:    cloneNodes(loops),
		})
	}
}

func (c *checker) collectAssign(stmt *ast.AssignStmt, loops []ast.Node) {
	if stmt == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	if stmt.Tok == token.DEFINE {
		for i, lhs := range stmt.Lhs {
			id, ok := lhs.(*ast.Ident)
			if !ok || id == nil {
				continue
			}
			obj := c.pass.TypesInfo.Defs[id]
			if obj == nil {
				obj = c.pass.TypesInfo.Uses[id]
			}
			if !c.isLocalObject(obj) {
				continue
			}
			var expr ast.Expr
			if len(stmt.Lhs) == len(stmt.Rhs) {
				expr = stmt.Rhs[i]
			}
			if expr == nil {
				c.addEvent(obj, bindingEvent{pos: stmt.Pos(), mutation: true, loops: cloneNodes(loops)})
				continue
			}
			c.addEvent(obj, bindingEvent{pos: stmt.Pos(), expr: expr, loops: cloneNodes(loops)})
		}
		return
	}
	for i, lhs := range stmt.Lhs {
		if id, ok := lhs.(*ast.Ident); ok && id != nil {
			obj := c.pass.TypesInfo.Uses[id]
			if !c.isLocalObject(obj) {
				continue
			}
			if stmt.Tok == token.ASSIGN && len(stmt.Lhs) == len(stmt.Rhs) {
				c.addEvent(obj, bindingEvent{pos: stmt.Pos(), expr: stmt.Rhs[i], loops: cloneNodes(loops)})
			} else {
				c.addEvent(obj, bindingEvent{pos: stmt.Pos(), mutation: true, loops: cloneNodes(loops)})
			}
			continue
		}
		c.markMutation(lhs, stmt.Pos(), loops)
	}
}

func (c *checker) markMutation(expr ast.Expr, pos token.Pos, loops []ast.Node) {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	switch typed := unparen(expr).(type) {
	case *ast.Ident:
		if typed == nil {
			return
		}
		obj := c.pass.TypesInfo.Uses[typed]
		if c.isLocalObject(obj) {
			c.addEvent(obj, bindingEvent{pos: pos, mutation: true, loops: cloneNodes(loops)})
		}
	case *ast.IndexExpr:
		if typed != nil {
			c.markMutation(typed.X, pos, loops)
		}
	case *ast.SliceExpr:
		if typed != nil {
			c.markMutation(typed.X, pos, loops)
		}
	case *ast.StarExpr:
		if typed != nil {
			c.markMutation(typed.X, pos, loops)
		}
	}
}

func (c *checker) collectRange(stmt *ast.RangeStmt, loops []ast.Node) {
	if stmt == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	if stmt.Tok == token.DEFINE {
		if stmt.Value != nil {
			if id, ok := stmt.Value.(*ast.Ident); ok && id != nil {
				if obj := c.pass.TypesInfo.Defs[id]; obj != nil {
					c.rangeVars[obj] = stmt.X
				}
			}
		}
		return
	}
	if stmt.Value != nil {
		if id, ok := stmt.Value.(*ast.Ident); ok && id != nil {
			if obj := c.pass.TypesInfo.Uses[id]; c.isLocalObject(obj) {
				c.addEvent(obj, bindingEvent{
					pos:        stmt.Pos(),
					expr:       stmt.X,
					rangeValue: true,
					loops:      cloneNodes(loops),
				})
			}
		}
	}
}

func (c *checker) addEvent(obj types.Object, event bindingEvent) {
	if obj == nil || c == nil {
		return
	}
	binding := c.locals[obj]
	if binding == nil {
		binding = &localBinding{}
		c.locals[obj] = binding
	}
	binding.events = append(binding.events, event)
}

func (c *checker) isLocalObject(obj types.Object) bool {
	if obj == nil || c == nil || c.pass == nil || c.pass.Pkg == nil {
		return false
	}
	if _, ok := obj.(*types.Var); !ok {
		return false
	}
	if obj.Pkg() != c.pass.Pkg {
		return false
	}
	return obj.Parent() != nil && obj.Parent() != c.pass.Pkg.Scope()
}

func (c *checker) checkNode(node ast.Node, loops []ast.Node) {
	stmt, ok := node.(*ast.AssignStmt)
	if !ok || stmt == nil || stmt.Tok != token.ASSIGN {
		return
	}
	if len(stmt.Lhs) != len(stmt.Rhs) {
		return
	}
	for i, lhs := range stmt.Lhs {
		if !c.isExecCmdEnvSelector(lhs) {
			continue
		}
		c.checkEnvAssignment(lhs, stmt.Rhs[i], cloneNodes(loops))
	}
}

func (c *checker) checkEnvAssignment(lhs ast.Expr, rhs ast.Expr, loops []ast.Node) {
	if c == nil || lhs == nil || rhs == nil {
		return
	}
	state := c.analyzeEnvExpr(rhs, lhs.Pos(), loops, make(map[types.Object]bool))
	if state.kind != envLiteral || !state.complete {
		return
	}
	if state.hasSystemRoot && state.hasTempOrTmp {
		return
	}
	c.report(lhs, state.hasSystemRoot, state.hasTempOrTmp)
}

func (c *checker) report(lhs ast.Expr, hasSystemRoot, hasTempOrTmp bool) {
	if c == nil || c.pass == nil || lhs == nil || c.reported[lhs.Pos()] {
		return
	}
	c.reported[lhs.Pos()] = true
	c.pass.Reportf(lhs.Pos(), "%s", missingWindowsBaseMessage(hasSystemRoot, hasTempOrTmp))
}

func missingWindowsBaseMessage(hasSystemRoot, hasTempOrTmp bool) string {
	switch {
	case !hasSystemRoot && !hasTempOrTmp:
		return "cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP; derive it from os.Environ() or cmd.Environ() or include SYSTEMROOT and TEMP/TMP"
	case !hasSystemRoot:
		return "cmd.Env replaces the environment without Windows base variable SYSTEMROOT; derive it from os.Environ() or cmd.Environ() or include SYSTEMROOT"
	default:
		return "cmd.Env replaces the environment without Windows base variable TEMP or TMP; derive it from os.Environ() or cmd.Environ() or include TEMP or TMP"
	}
}

func (c *checker) analyzeEnvExpr(expr ast.Expr, usePos token.Pos, useLoops []ast.Node, visiting map[types.Object]bool) envState {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return unknownEnv()
	}
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		return c.analyzeIdent(typed, usePos, useLoops, visiting)
	case *ast.CompositeLit:
		return c.analyzeCompositeLit(typed)
	case *ast.CallExpr:
		return c.analyzeCall(typed, usePos, useLoops, visiting)
	case *ast.SliceExpr:
		if typed != nil && typed.Low == nil && typed.High == nil && typed.Max == nil {
			return c.analyzeEnvExpr(typed.X, usePos, useLoops, visiting)
		}
		return unknownEnv()
	default:
		return unknownEnv()
	}
}

func (c *checker) analyzeIdent(ident *ast.Ident, usePos token.Pos, useLoops []ast.Node, visiting map[types.Object]bool) envState {
	if ident == nil || ident.Name == "nil" {
		return unknownEnv()
	}
	obj := c.pass.TypesInfo.Uses[ident]
	if obj == nil {
		return unknownEnv()
	}
	if source, ok := c.rangeVars[obj]; ok {
		return c.analyzeRangeSource(source, usePos, useLoops, visiting)
	}
	if c.isLocalObject(obj) {
		return c.resolveLocal(obj, usePos, useLoops, visiting)
	}
	return unknownEnv()
}

func (c *checker) analyzeRangeSource(source ast.Expr, usePos token.Pos, useLoops []ast.Node, visiting map[types.Object]bool) envState {
	if source == nil {
		return unknownEnv()
	}
	state := c.analyzeEnvExpr(source, usePos, useLoops, visiting)
	if state.kind == envPreserving {
		return preservingEnv()
	}
	return unknownEnv()
}

func (c *checker) analyzeCompositeLit(lit *ast.CompositeLit) envState {
	if lit == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return unknownEnv()
	}
	tv, ok := c.pass.TypesInfo.Types[lit]
	if !ok || !isStringSliceType(tv.Type) {
		return unknownEnv()
	}
	result := literalEnv()
	for _, elt := range lit.Elts {
		if elt == nil {
			continue
		}
		if kv, ok := elt.(*ast.KeyValueExpr); ok && kv != nil {
			elt = kv.Value
		}
		entry := c.staticEnvEntry(elt)
		if !entry.known {
			result.complete = false
			continue
		}
		if entry.hasEquals && strings.EqualFold(entry.key, "SYSTEMROOT") {
			result.hasSystemRoot = true
		}
		if entry.hasEquals && (strings.EqualFold(entry.key, "TEMP") || strings.EqualFold(entry.key, "TMP")) {
			result.hasTempOrTmp = true
		}
	}
	return result
}

func (c *checker) analyzeCall(call *ast.CallExpr, usePos token.Pos, useLoops []ast.Node, visiting map[types.Object]bool) envState {
	if call == nil {
		return unknownEnv()
	}
	if c.isEnvironCall(call) {
		return preservingEnv()
	}
	if c.isAppendCall(call) {
		if len(call.Args) == 0 {
			return unknownEnv()
		}
		if c.isExecCmdEnvSelector(call.Args[0]) {
			return unknownEnv()
		}
		base := c.analyzeEnvExpr(call.Args[0], usePos, useLoops, visiting)
		return c.applyAppend(base, call, usePos, useLoops, visiting)
	}
	return unknownEnv()
}

func (c *checker) applyAppend(base envState, call *ast.CallExpr, usePos token.Pos, useLoops []ast.Node, visiting map[types.Object]bool) envState {
	if call == nil {
		return unknownEnv()
	}
	switch base.kind {
	case envPreserving:
		return preservingEnv()
	case envUnknown:
		return unknownEnv()
	}
	result := base
	args := call.Args[1:]
	for i, arg := range args {
		if arg == nil {
			return unknownEnv()
		}
		if call.Ellipsis != token.NoPos && i == len(args)-1 {
			elemState := c.analyzeEnvExpr(arg, usePos, useLoops, visiting)
			switch elemState.kind {
			case envPreserving:
				return preservingEnv()
			case envUnknown:
				return unknownEnv()
			case envLiteral:
				result.hasSystemRoot = result.hasSystemRoot || elemState.hasSystemRoot
				result.hasTempOrTmp = result.hasTempOrTmp || elemState.hasTempOrTmp
				result.complete = result.complete && elemState.complete
			}
			continue
		}
		entry := c.staticEnvEntry(arg)
		if !entry.known {
			return unknownEnv()
		}
		if entry.hasEquals && strings.EqualFold(entry.key, "SYSTEMROOT") {
			result.hasSystemRoot = true
		}
		if entry.hasEquals && (strings.EqualFold(entry.key, "TEMP") || strings.EqualFold(entry.key, "TMP")) {
			result.hasTempOrTmp = true
		}
	}
	return result
}

func (c *checker) resolveLocal(obj types.Object, usePos token.Pos, useLoops []ast.Node, visiting map[types.Object]bool) envState {
	if obj == nil || c == nil {
		return unknownEnv()
	}
	if visiting == nil {
		visiting = make(map[types.Object]bool)
	}
	if visiting[obj] {
		return unknownEnv()
	}
	binding := c.locals[obj]
	if binding == nil || len(binding.events) == 0 {
		return unknownEnv()
	}
	visiting[obj] = true
	defer delete(visiting, obj)

	state := unknownEnv()
	for _, event := range binding.events {
		if !eventApplies(event, usePos, useLoops) {
			continue
		}
		if event.mutation {
			state = unknownEnv()
			continue
		}
		switch {
		case event.rangeValue:
			state = c.analyzeRangeSource(event.expr, event.pos, event.loops, visiting)
		case c.isSelfAppend(event.expr, obj):
			state = c.applySelfAppend(state, event.expr, event.pos, event.loops, visiting)
		default:
			state = c.analyzeEnvExpr(event.expr, event.pos, event.loops, visiting)
		}
	}
	return state
}

func (c *checker) isSelfAppend(expr ast.Expr, obj types.Object) bool {
	if expr == nil || obj == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	call, ok := unparen(expr).(*ast.CallExpr)
	if !ok || !c.isAppendCall(call) || len(call.Args) < 1 {
		return false
	}
	ident, ok := unparen(call.Args[0]).(*ast.Ident)
	if !ok || ident == nil {
		return false
	}
	return c.pass.TypesInfo.Uses[ident] == obj
}

func (c *checker) applySelfAppend(state envState, expr ast.Expr, usePos token.Pos, useLoops []ast.Node, visiting map[types.Object]bool) envState {
	call, ok := unparen(expr).(*ast.CallExpr)
	if !ok || call == nil {
		return unknownEnv()
	}
	return c.applyAppend(state, call, usePos, useLoops, visiting)
}

func eventApplies(event bindingEvent, usePos token.Pos, useLoops []ast.Node) bool {
	if event.pos < usePos {
		return true
	}
	for _, eventLoop := range event.loops {
		for _, useLoop := range useLoops {
			if eventLoop == useLoop {
				return true
			}
		}
	}
	return false
}

func (c *checker) isAppendCall(call *ast.CallExpr) bool {
	if call == nil || len(call.Args) < 1 || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	ident, ok := unparen(call.Fun).(*ast.Ident)
	if !ok || ident == nil || ident.Name != "append" {
		return false
	}
	builtin, ok := c.pass.TypesInfo.Uses[ident].(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == "append"
}

func (c *checker) isEnvironCall(call *ast.CallExpr) bool {
	if call == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	if call.Ellipsis != token.NoPos {
		return false
	}
	switch fun := unparen(call.Fun).(type) {
	case *ast.SelectorExpr:
		if fun == nil || fun.Sel == nil {
			return false
		}
		if selection := c.pass.TypesInfo.Selections[fun]; selection != nil {
			fn, ok := selection.Obj().(*types.Func)
			if !ok || !isExecEnvironFunc(fn) {
				return false
			}
			switch selection.Kind() {
			case types.MethodVal:
				return len(call.Args) == 0
			case types.MethodExpr:
				return len(call.Args) == 1
			default:
				return false
			}
		}
		fn, ok := c.pass.TypesInfo.Uses[fun.Sel].(*types.Func)
		if !ok || !isOSEnvironFunc(fn) {
			return false
		}
		return len(call.Args) == 0
	case *ast.Ident:
		fn, ok := c.pass.TypesInfo.Uses[fun].(*types.Func)
		if !ok || !isOSEnvironFunc(fn) {
			return false
		}
		return len(call.Args) == 0
	default:
		return false
	}
}

func isOSEnvironFunc(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "os" || fn.Name() != "Environ" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() != nil {
		return false
	}
	return sig.Params().Len() == 0 && sig.Results().Len() == 1 && isStringSliceType(sig.Results().At(0).Type())
}

func isExecEnvironFunc(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "os/exec" || fn.Name() != "Environ" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil {
		return false
	}
	if !isExecCmdType(sig.Recv().Type()) {
		return false
	}
	return sig.Params().Len() == 0 && sig.Results().Len() == 1 && isStringSliceType(sig.Results().At(0).Type())
}

func (c *checker) isExecCmdEnvSelector(expr ast.Expr) bool {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	sel, ok := unparen(expr).(*ast.SelectorExpr)
	if !ok || sel == nil || sel.Sel == nil || sel.Sel.Name != "Env" {
		return false
	}
	selection := c.pass.TypesInfo.Selections[sel]
	if selection == nil {
		return false
	}
	obj, ok := selection.Obj().(*types.Var)
	if !ok || obj == nil || obj.Name() != "Env" {
		return false
	}
	if !isExecCmdType(selection.Recv()) {
		return false
	}
	return isStringSliceType(obj.Type())
}

func isExecCmdType(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok && ptr != nil {
		t = types.Unalias(ptr.Elem())
	}
	named, ok := t.(*types.Named)
	return ok && named != nil && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == "os/exec" && named.Obj().Name() == "Cmd"
}

func isStringSliceType(t types.Type) bool {
	if t == nil {
		return false
	}
	slice, ok := types.Unalias(t).Underlying().(*types.Slice)
	if !ok || slice == nil {
		return false
	}
	basic, ok := types.Unalias(slice.Elem()).Underlying().(*types.Basic)
	return ok && basic != nil && basic.Kind() == types.String
}

func (c *checker) staticEnvEntry(expr ast.Expr) envEntry {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return envEntry{}
	}
	expr = unparen(expr)
	if full, ok := c.constantString(expr); ok {
		return envEntryFromString(full)
	}
	prefix, complete, ok := c.stringPrefix(expr)
	if !ok {
		return envEntry{}
	}
	if complete {
		return envEntryFromString(prefix)
	}
	idx := strings.IndexByte(prefix, '=')
	if idx < 0 {
		return envEntry{}
	}
	return envEntry{known: true, hasEquals: true, key: prefix[:idx]}
}

func envEntryFromString(value string) envEntry {
	idx := strings.IndexByte(value, '=')
	if idx < 0 {
		return envEntry{known: true}
	}
	return envEntry{known: true, hasEquals: true, key: value[:idx]}
}

func (c *checker) constantString(expr ast.Expr) (string, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return "", false
	}
	tv, ok := c.pass.TypesInfo.Types[unparen(expr)]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

func (c *checker) stringPrefix(expr ast.Expr) (prefix string, complete bool, ok bool) {
	expr = unparen(expr)
	if expr == nil {
		return "", false, false
	}
	if value, ok := c.constantString(expr); ok {
		return value, true, true
	}
	if call, ok := expr.(*ast.CallExpr); ok && c.isFmtSprintfCall(call) {
		format, ok := c.constantString(call.Args[0])
		if !ok {
			return "", false, false
		}
		if idx := strings.IndexByte(format, '%'); idx >= 0 {
			return format[:idx], false, true
		}
		if len(call.Args) > 1 {
			return format, false, true
		}
		return format, true, true
	}
	if bin, ok := expr.(*ast.BinaryExpr); ok && bin != nil && bin.Op == token.ADD {
		left, leftComplete, leftOK := c.stringPrefix(bin.X)
		if !leftOK {
			return "", false, false
		}
		if !leftComplete {
			return left, false, true
		}
		right, rightComplete, rightOK := c.stringPrefix(bin.Y)
		if !rightOK {
			return left, false, true
		}
		return left + right, rightComplete, true
	}
	return "", false, false
}

func (c *checker) isFmtSprintfCall(call *ast.CallExpr) bool {
	if call == nil || len(call.Args) == 0 || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	var fn *types.Func
	switch fun := unparen(call.Fun).(type) {
	case *ast.SelectorExpr:
		if fun == nil || fun.Sel == nil || c.pass.TypesInfo.Selections[fun] != nil {
			return false
		}
		fn, _ = c.pass.TypesInfo.Uses[fun.Sel].(*types.Func)
	case *ast.Ident:
		fn, _ = c.pass.TypesInfo.Uses[fun].(*types.Func)
	default:
		return false
	}
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "fmt" || fn.Name() != "Sprintf" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() != nil || sig.Params().Len() < 1 || sig.Results().Len() != 1 {
		return false
	}
	format, ok := types.Unalias(sig.Params().At(0).Type()).Underlying().(*types.Basic)
	if !ok || format == nil || format.Kind() != types.String {
		return false
	}
	result, ok := types.Unalias(sig.Results().At(0).Type()).Underlying().(*types.Basic)
	return ok && result != nil && result.Kind() == types.String
}

func unknownEnv() envState {
	return envState{kind: envUnknown}
}

func preservingEnv() envState {
	return envState{kind: envPreserving}
}

func literalEnv() envState {
	return envState{kind: envLiteral, complete: true}
}

func cloneNodes(nodes []ast.Node) []ast.Node {
	if len(nodes) == 0 {
		return nil
	}
	return append([]ast.Node(nil), nodes...)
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
