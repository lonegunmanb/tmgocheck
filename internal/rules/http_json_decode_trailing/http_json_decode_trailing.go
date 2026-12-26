// Package http_json_decode_trailing defines a go/analysis rule that flags
// single-value JSON decodes in HTTP handlers that do not verify trailing data.
package http_json_decode_trailing

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports HTTP handler JSON decodes that accept trailing data.
var Analyzer = &analysis.Analyzer{
	Name: "http_json_decode_trailing",
	Doc: "http_json_decode_trailing reports json.Decoder.Decode calls in HTTP handlers that do not verify " +
		"trailing JSON with a subsequent io.EOF check or dec.More; streaming loops, verified helpers, tests, " +
		"and generated files are ignored",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
}

type decoderEnv struct {
	decoders   map[types.Object]map[*ast.CallExpr]bool
	decodeErrs map[types.Object]map[*decodeEvent]bool
	mores      map[types.Object]map[*moreEvent]bool
}

type decodeEvent struct {
	id        int
	call      *ast.CallExpr
	origins   map[*ast.CallExpr]bool
	pos       token.Pos
	streaming bool
	accepted  bool
}

type moreEvent struct {
	id      int
	call    *ast.CallExpr
	origins map[*ast.CallExpr]bool
	pos     token.Pos
}

type flowState struct {
	env        *decoderEnv
	pending    map[*decodeEvent]bool
	nonNilErrs map[types.Object]bool
}

type controlKind uint8

const (
	controlLoop controlKind = iota
	controlSwitch
	controlSelect
)

type controlFrame struct {
	label            string
	kind             controlKind
	breaks           *flowState
	continues        *flowState
	fallthroughState *flowState
}

type handlerState struct {
	pass         *analysis.Pass
	resultTypes  []types.Type
	decodeByCall map[*ast.CallExpr]*decodeEvent
	moreByCall   map[*ast.CallExpr]*moreEvent
	events       []*decodeEvent
	loops        []map[*ast.CallExpr]bool
	control      []*controlFrame
	reported     map[token.Pos]bool
	nextEventID  int
}

func newDecoderEnv() *decoderEnv {
	return &decoderEnv{
		decoders:   make(map[types.Object]map[*ast.CallExpr]bool),
		decodeErrs: make(map[types.Object]map[*decodeEvent]bool),
		mores:      make(map[types.Object]map[*moreEvent]bool),
	}
}

func cloneCallSet(in map[*ast.CallExpr]bool) map[*ast.CallExpr]bool {
	out := make(map[*ast.CallExpr]bool, len(in))
	for value := range in {
		out[value] = true
	}
	return out
}

func addCallSet(dst, src map[*ast.CallExpr]bool) {
	for value := range src {
		dst[value] = true
	}
}

func cloneDecodeSet(in map[*decodeEvent]bool) map[*decodeEvent]bool {
	out := make(map[*decodeEvent]bool, len(in))
	for value := range in {
		out[value] = true
	}
	return out
}

func cloneMoreSet(in map[*moreEvent]bool) map[*moreEvent]bool {
	out := make(map[*moreEvent]bool, len(in))
	for value := range in {
		out[value] = true
	}
	return out
}

func cloneDecoderEnv(env *decoderEnv) *decoderEnv {
	out := newDecoderEnv()
	if env == nil {
		return out
	}
	for obj, origins := range env.decoders {
		out.decoders[obj] = cloneCallSet(origins)
	}
	for obj, events := range env.decodeErrs {
		out.decodeErrs[obj] = cloneDecodeSet(events)
	}
	for obj, events := range env.mores {
		out.mores[obj] = cloneMoreSet(events)
	}
	return out
}

func mergeDecoderEnvInto(dst, src *decoderEnv) {
	if dst == nil || src == nil {
		return
	}
	for obj, origins := range src.decoders {
		if dst.decoders[obj] == nil {
			dst.decoders[obj] = make(map[*ast.CallExpr]bool)
		}
		addCallSet(dst.decoders[obj], origins)
	}
	for obj, events := range src.decodeErrs {
		if dst.decodeErrs[obj] == nil {
			dst.decodeErrs[obj] = make(map[*decodeEvent]bool)
		}
		for event := range events {
			dst.decodeErrs[obj][event] = true
		}
	}
	for obj, events := range src.mores {
		if dst.mores[obj] == nil {
			dst.mores[obj] = make(map[*moreEvent]bool)
		}
		for event := range events {
			dst.mores[obj][event] = true
		}
	}
}

func newFlowState(env *decoderEnv) *flowState {
	return &flowState{
		env:        cloneDecoderEnv(env),
		pending:    make(map[*decodeEvent]bool),
		nonNilErrs: make(map[types.Object]bool),
	}
}

func (state *flowState) clone() *flowState {
	if state == nil {
		return nil
	}
	return &flowState{
		env:        cloneDecoderEnv(state.env),
		pending:    cloneDecodeSet(state.pending),
		nonNilErrs: cloneBoolMap(state.nonNilErrs),
	}
}

func cloneBoolMap(in map[types.Object]bool) map[types.Object]bool {
	out := make(map[types.Object]bool, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func mergeFlow(a, b *flowState) *flowState {
	if a == nil {
		return b.clone()
	}
	if b == nil {
		return a.clone()
	}
	out := a.clone()
	mergeDecoderEnvInto(out.env, b.env)
	for event := range b.pending {
		out.pending[event] = true
	}
	for obj := range out.nonNilErrs {
		if !b.nonNilErrs[obj] {
			delete(out.nonNilErrs, obj)
		}
	}
	return out
}

func sameCallSet(a, b map[*ast.CallExpr]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for value := range a {
		if !b[value] {
			return false
		}
	}
	return true
}

func sameCallSetMap(a, b map[types.Object]map[*ast.CallExpr]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for obj, values := range a {
		if !sameCallSet(values, b[obj]) {
			return false
		}
	}
	return true
}

func sameDecodeSetMap(a, b map[types.Object]map[*decodeEvent]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for obj, values := range a {
		other := b[obj]
		if len(values) != len(other) {
			return false
		}
		for value := range values {
			if !other[value] {
				return false
			}
		}
	}
	return true
}

func sameMoreSetMap(a, b map[types.Object]map[*moreEvent]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for obj, values := range a {
		other := b[obj]
		if len(values) != len(other) {
			return false
		}
		for value := range values {
			if !other[value] {
				return false
			}
		}
	}
	return true
}

func sameFlow(a, b *flowState) bool {
	if a == nil || b == nil {
		return a == b
	}
	if len(a.pending) != len(b.pending) {
		return false
	}
	for event := range a.pending {
		if !b.pending[event] {
			return false
		}
	}
	if len(a.nonNilErrs) != len(b.nonNilErrs) {
		return false
	}
	for obj, value := range a.nonNilErrs {
		if b.nonNilErrs[obj] != value {
			return false
		}
	}
	return sameCallSetMap(a.env.decoders, b.env.decoders) &&
		sameDecodeSetMap(a.env.decodeErrs, b.env.decodeErrs) &&
		sameMoreSetMap(a.env.mores, b.env.mores)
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
		if sig := c.funcDeclSignature(fn); isHTTPHandlerSignature(sig) {
			c.analyzeHandler(fn.Body, signatureResultTypes(sig))
		}
	}

	ast.Inspect(file, func(node ast.Node) bool {
		lit, ok := node.(*ast.FuncLit)
		if !ok || lit == nil || lit.Body == nil {
			return true
		}
		if sig := c.funcLitSignature(lit); isHTTPHandlerSignature(sig) {
			c.analyzeHandler(lit.Body, signatureResultTypes(sig))
		}
		return true
	})
}

func (c *checker) funcDeclSignature(decl *ast.FuncDecl) *types.Signature {
	if decl == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Defs[decl.Name]; obj != nil {
		if sig, ok := obj.Type().(*types.Signature); ok {
			return sig
		}
	}
	sig, _ := c.pass.TypesInfo.TypeOf(decl.Type).(*types.Signature)
	return sig
}

func (c *checker) funcLitSignature(lit *ast.FuncLit) *types.Signature {
	if lit == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	sig, _ := c.pass.TypesInfo.TypeOf(lit).(*types.Signature)
	return sig
}

func signatureResultTypes(sig *types.Signature) []types.Type {
	if sig == nil || sig.Results() == nil {
		return nil
	}
	out := make([]types.Type, sig.Results().Len())
	for index := 0; index < sig.Results().Len(); index++ {
		param := sig.Results().At(index)
		if param != nil {
			out[index] = param.Type()
		}
	}
	return out
}

func isHTTPHandlerSignature(sig *types.Signature) bool {
	if sig == nil || sig.Params() == nil {
		return false
	}
	var hasWriter, hasRequest bool
	for index := 0; index < sig.Params().Len(); index++ {
		param := sig.Params().At(index)
		if param == nil {
			continue
		}
		hasWriter = hasWriter || isHTTPResponseWriter(param.Type())
		hasRequest = hasRequest || isHTTPRequestPointer(param.Type())
	}
	return hasWriter && hasRequest
}

func isHTTPResponseWriter(typ types.Type) bool {
	named, ok := namedType(typ)
	return ok && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == "net/http" && named.Obj().Name() == "ResponseWriter"
}

func isHTTPRequestPointer(typ types.Type) bool {
	if typ == nil {
		return false
	}
	ptr, ok := types.Unalias(typ).(*types.Pointer)
	if !ok || ptr == nil {
		return false
	}
	named, ok := namedType(ptr.Elem())
	return ok && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == "net/http" && named.Obj().Name() == "Request"
}

func namedType(typ types.Type) (*types.Named, bool) {
	if typ == nil {
		return nil, false
	}
	named, ok := types.Unalias(typ).(*types.Named)
	return named, ok && named != nil
}

func (c *checker) analyzeHandler(body *ast.BlockStmt, resultTypes []types.Type) {
	if body == nil {
		return
	}
	h := &handlerState{
		pass:         c.pass,
		resultTypes:  resultTypes,
		decodeByCall: make(map[*ast.CallExpr]*decodeEvent),
		moreByCall:   make(map[*ast.CallExpr]*moreEvent),
		reported:     c.reported,
	}
	out := h.analyzeBlock(body.List, newFlowState(newDecoderEnv()))
	if out != nil {
		h.markAccepted(out)
	}
	h.finish()
}

func (h *handlerState) streamingOrigins(origins map[*ast.CallExpr]bool) bool {
	if len(origins) == 0 || len(h.loops) == 0 {
		return false
	}
	for origin := range origins {
		covered := false
		for _, frame := range h.loops {
			if frame[origin] {
				covered = true
				break
			}
		}
		if !covered {
			return false
		}
	}
	return true
}

func (h *handlerState) recordDecode(call *ast.CallExpr, origins map[*ast.CallExpr]bool) *decodeEvent {
	if call == nil || len(origins) == 0 {
		return nil
	}
	if event := h.decodeByCall[call]; event != nil {
		addCallSet(event.origins, origins)
		if h.streamingOrigins(event.origins) {
			event.streaming = true
		}
		return event
	}
	event := &decodeEvent{
		id:      h.nextEventID,
		call:    call,
		origins: cloneCallSet(origins),
		pos:     call.Pos(),
	}
	h.nextEventID++
	if h.streamingOrigins(event.origins) {
		event.streaming = true
	}
	h.decodeByCall[call] = event
	h.events = append(h.events, event)
	return event
}

func (h *handlerState) recordMore(call *ast.CallExpr, origins map[*ast.CallExpr]bool) *moreEvent {
	if call == nil || len(origins) == 0 {
		return nil
	}
	if event := h.moreByCall[call]; event != nil {
		addCallSet(event.origins, origins)
		return event
	}
	event := &moreEvent{
		id:      h.nextEventID,
		call:    call,
		origins: cloneCallSet(origins),
		pos:     call.Pos(),
	}
	h.nextEventID++
	h.moreByCall[call] = event
	return event
}

func (h *handlerState) markStreamingFrom(start int, frame map[*ast.CallExpr]bool) {
	if len(frame) == 0 {
		return
	}
	for _, event := range h.events[start:] {
		if event == nil || len(event.origins) == 0 {
			continue
		}
		covered := true
		for origin := range event.origins {
			if !frame[origin] {
				covered = false
				break
			}
		}
		if covered {
			event.streaming = true
		}
	}
}

func (h *handlerState) finish() {
	for _, event := range h.events {
		if event == nil || event.call == nil || event.streaming || !event.accepted || h.reported[event.pos] {
			continue
		}
		h.reported[event.pos] = true
		h.pass.Reportf(
			event.pos,
			"json.Decoder.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io.EOF (or reject dec.More())",
		)
	}
}

func (h *handlerState) markAccepted(state *flowState) {
	if state == nil {
		return
	}
	for event := range state.pending {
		if event != nil {
			event.accepted = true
		}
	}
}

func (h *handlerState) analyzeBlock(stmts []ast.Stmt, state *flowState) *flowState {
	for _, stmt := range stmts {
		if state == nil {
			return nil
		}
		state = h.analyzeStmt(stmt, state)
	}
	return state
}

func (h *handlerState) analyzeStmt(stmt ast.Stmt, state *flowState) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	switch typed := stmt.(type) {
	case *ast.BlockStmt:
		return h.analyzeBlock(typed.List, state)
	case *ast.AssignStmt:
		return h.analyzeAssign(typed, state)
	case *ast.DeclStmt:
		return h.analyzeDecl(typed, state)
	case *ast.ExprStmt:
		state = h.walkExpr(typed.X, state)
		if state == nil {
			return nil
		}
		return h.classifyExprStmt(typed.X, state)
	case *ast.ReturnStmt:
		for _, result := range typed.Results {
			state = h.walkExpr(result, state)
			if state == nil {
				return nil
			}
		}
		return h.analyzeReturn(typed, state)
	case *ast.IfStmt:
		return h.analyzeIf(typed, state)
	case *ast.ForStmt:
		return h.analyzeFor(typed, state, "")
	case *ast.RangeStmt:
		return h.analyzeRange(typed, state, "")
	case *ast.SwitchStmt:
		return h.analyzeSwitch(typed, state, "")
	case *ast.TypeSwitchStmt:
		return h.analyzeTypeSwitch(typed, state, "")
	case *ast.SelectStmt:
		return h.analyzeSelect(typed, state, "")
	case *ast.LabeledStmt:
		return h.analyzeLabeledStmt(typed, state)
	default:
		return h.analyzeSimpleStmt(typed, state)
	}
}

func (h *handlerState) analyzeLabeledStmt(stmt *ast.LabeledStmt, state *flowState) *flowState {
	switch inner := stmt.Stmt.(type) {
	case *ast.ForStmt:
		return h.analyzeFor(inner, state, stmt.Label.Name)
	case *ast.RangeStmt:
		return h.analyzeRange(inner, state, stmt.Label.Name)
	case *ast.SwitchStmt:
		return h.analyzeSwitch(inner, state, stmt.Label.Name)
	case *ast.TypeSwitchStmt:
		return h.analyzeTypeSwitch(inner, state, stmt.Label.Name)
	case *ast.SelectStmt:
		return h.analyzeSelect(inner, state, stmt.Label.Name)
	default:
		return h.analyzeStmt(inner, state)
	}
}

func (h *handlerState) analyzeSimpleStmt(stmt ast.Stmt, state *flowState) *flowState {
	switch typed := stmt.(type) {
	case *ast.DeferStmt:
		return h.walkExpr(typed.Call, state)
	case *ast.GoStmt:
		return h.walkExpr(typed.Call, state)
	case *ast.SendStmt:
		state = h.walkExpr(typed.Chan, state)
		return h.walkExpr(typed.Value, state)
	case *ast.IncDecStmt:
		return h.walkExpr(typed.X, state)
	case *ast.BranchStmt:
		return h.analyzeBranch(typed, state)
	case *ast.EmptyStmt:
		return state
	}
	return state
}

func (h *handlerState) analyzeAssign(stmt *ast.AssignStmt, state *flowState) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	oldEnv := cloneDecoderEnv(state.env)
	for _, lhs := range stmt.Lhs {
		if _, ok := unparenExpr(lhs).(*ast.Ident); !ok {
			state = h.walkExpr(lhs, state)
			if state == nil {
				return nil
			}
		}
	}
	for _, rhs := range stmt.Rhs {
		state = h.walkExpr(rhs, state)
		if state == nil {
			return nil
		}
	}
	if len(stmt.Lhs) != len(stmt.Rhs) {
		for _, lhs := range stmt.Lhs {
			h.clearAssigned(lhs, state.env)
			h.clearNonNilError(lhs, state)
		}
		return state
	}
	for index, lhs := range stmt.Lhs {
		h.assignLHS(lhs, stmt.Rhs[index], state.env, oldEnv)
		h.clearNonNilError(lhs, state)
	}
	return state
}

func (h *handlerState) analyzeDecl(stmt *ast.DeclStmt, state *flowState) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return state
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		oldEnv := cloneDecoderEnv(state.env)
		for _, value := range valueSpec.Values {
			state = h.walkExpr(value, state)
			if state == nil {
				return nil
			}
		}
		if len(valueSpec.Names) != len(valueSpec.Values) {
			for _, name := range valueSpec.Names {
				h.clearAssigned(name, state.env)
				h.clearNonNilError(name, state)
			}
			continue
		}
		for index, name := range valueSpec.Names {
			h.assignLHS(name, valueSpec.Values[index], state.env, oldEnv)
			h.clearNonNilError(name, state)
		}
	}
	return state
}

func (h *handlerState) assignLHS(lhs ast.Expr, rhs ast.Expr, env, oldEnv *decoderEnv) {
	obj := h.assignedObject(lhs)
	if obj == nil || env == nil || oldEnv == nil {
		return
	}
	origins := h.decoderOriginsFromExpr(rhs, oldEnv)
	if len(origins) > 0 {
		env.decoders[obj] = origins
	} else {
		delete(env.decoders, obj)
	}
	decodeEvents := h.decodeEventsFromExpr(rhs, oldEnv)
	if len(decodeEvents) > 0 {
		env.decodeErrs[obj] = decodeEvents
	} else {
		delete(env.decodeErrs, obj)
	}
	moreEvents := h.moreEventsFromExpr(rhs, oldEnv)
	if len(moreEvents) > 0 {
		env.mores[obj] = moreEvents
	} else {
		delete(env.mores, obj)
	}
}

func (h *handlerState) clearAssigned(lhs ast.Expr, env *decoderEnv) {
	obj := h.assignedObject(lhs)
	if obj == nil || env == nil {
		return
	}
	delete(env.decoders, obj)
	delete(env.decodeErrs, obj)
	delete(env.mores, obj)
}

func (h *handlerState) clearNonNilError(lhs ast.Expr, state *flowState) {
	if state == nil {
		return
	}
	if obj := h.assignedObject(lhs); obj != nil {
		delete(state.nonNilErrs, obj)
	}
}

func (h *handlerState) assignedObject(expr ast.Expr) types.Object {
	if h == nil || h.pass == nil || h.pass.TypesInfo == nil {
		return nil
	}
	ident, ok := unparenExpr(expr).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" {
		return nil
	}
	if obj := h.pass.TypesInfo.Defs[ident]; obj != nil {
		return obj
	}
	return h.pass.TypesInfo.Uses[ident]
}

func (h *handlerState) analyzeIf(stmt *ast.IfStmt, state *flowState) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	if stmt.Init != nil {
		state = h.analyzeStmt(stmt.Init, state)
		if state == nil {
			return nil
		}
	}
	state = h.walkExpr(stmt.Cond, state)
	if state == nil {
		return nil
	}
	trueState, falseState := h.conditionStates(stmt.Cond, state)
	thenOut := h.analyzeBlock(stmt.Body.List, trueState)
	elseOut := falseState
	if stmt.Else != nil {
		elseOut = h.analyzeStmt(stmt.Else, falseState)
	}
	return mergeFlow(thenOut, elseOut)
}

func (h *handlerState) analyzeFor(stmt *ast.ForStmt, state *flowState, label string) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	startEvents := len(h.events)
	if stmt.Init != nil {
		state = h.analyzeStmt(stmt.Init, state)
		if state == nil {
			return nil
		}
	}
	frame := h.streamingLoopOrigins(stmt, state.env)
	h.loops = append(h.loops, frame)
	h.markStreamingFrom(startEvents, frame)
	control := &controlFrame{label: label, kind: controlLoop}
	h.control = append(h.control, control)
	defer func() {
		h.loops = h.loops[:len(h.loops)-1]
		h.control = h.control[:len(h.control)-1]
	}()

	header := state.clone()
	for iteration := 0; iteration < 8; iteration++ {
		iterState := header.clone()
		control.continues = nil
		if stmt.Cond != nil {
			iterState = h.walkExpr(stmt.Cond, iterState)
			if iterState == nil {
				break
			}
			trueState, _ := h.conditionStates(stmt.Cond, iterState)
			iterState = trueState
		}
		bodyOut := h.analyzeBlock(stmt.Body.List, iterState)
		contOut := mergeFlow(bodyOut, control.continues)
		control.continues = nil
		if stmt.Post != nil {
			contOut = h.analyzeStmt(stmt.Post, contOut)
		}
		nextHeader := mergeFlow(header, contOut)
		if sameFlow(nextHeader, header) {
			header = nextHeader
			break
		}
		header = nextHeader
	}

	var falseState *flowState
	if stmt.Cond != nil {
		condState := h.walkExpr(stmt.Cond, header.clone())
		if condState != nil {
			_, falseState = h.conditionStates(stmt.Cond, condState)
		}
	}
	return mergeFlow(falseState, control.breaks)
}

func (h *handlerState) analyzeRange(stmt *ast.RangeStmt, state *flowState, label string) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	state = h.walkExpr(stmt.X, state)
	if state == nil {
		return nil
	}
	loopState := state.clone()
	if stmt.Key != nil {
		h.clearAssigned(stmt.Key, loopState.env)
		h.clearNonNilError(stmt.Key, loopState)
	}
	if stmt.Value != nil {
		h.clearAssigned(stmt.Value, loopState.env)
		h.clearNonNilError(stmt.Value, loopState)
	}
	control := &controlFrame{label: label, kind: controlLoop}
	h.control = append(h.control, control)
	bodyOut := h.analyzeBlock(stmt.Body.List, loopState)
	h.control = h.control[:len(h.control)-1]
	contOut := mergeFlow(bodyOut, control.continues)
	return mergeFlow(mergeFlow(state, contOut), control.breaks)
}

func (h *handlerState) analyzeSwitch(stmt *ast.SwitchStmt, state *flowState, label string) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	if stmt.Init != nil {
		state = h.analyzeStmt(stmt.Init, state)
		if state == nil {
			return nil
		}
	}
	if stmt.Tag != nil {
		state = h.walkExpr(stmt.Tag, state)
		if state == nil {
			return nil
		}
	}
	control := &controlFrame{label: label, kind: controlSwitch}
	h.control = append(h.control, control)
	defer func() {
		h.control = h.control[:len(h.control)-1]
	}()
	if stmt.Body == nil {
		return state
	}

	var defaultClause *ast.CaseClause
	remaining := state
	var after *flowState
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if len(clause.List) == 0 {
			defaultClause = clause
			continue
		}
		for _, expr := range clause.List {
			remaining = h.walkExpr(expr, remaining)
			if remaining == nil {
				break
			}
		}
		if remaining == nil {
			continue
		}
		condition := switchCaseCondition(stmt.Tag, clause.List)
		trueState, falseState := h.conditionStates(condition, remaining)
		bodyIn := mergeFlow(trueState, control.fallthroughState)
		control.fallthroughState = nil
		bodyOut := h.analyzeBlock(clause.Body, bodyIn)
		after = mergeFlow(after, bodyOut)
		remaining = falseState
	}
	if defaultClause != nil {
		bodyIn := mergeFlow(remaining, control.fallthroughState)
		control.fallthroughState = nil
		bodyOut := h.analyzeBlock(defaultClause.Body, bodyIn)
		after = mergeFlow(after, bodyOut)
		remaining = nil
	}
	after = mergeFlow(after, remaining)
	return mergeFlow(after, control.breaks)
}

func switchCaseCondition(tag ast.Expr, exprs []ast.Expr) ast.Expr {
	var condition ast.Expr
	for _, expr := range exprs {
		var current ast.Expr
		if tag != nil {
			current = &ast.BinaryExpr{X: tag, Op: token.EQL, Y: expr}
		} else {
			current = expr
		}
		if condition == nil {
			condition = current
		} else {
			condition = &ast.BinaryExpr{X: condition, Op: token.LOR, Y: current}
		}
	}
	return condition
}

func (h *handlerState) analyzeTypeSwitch(stmt *ast.TypeSwitchStmt, state *flowState, label string) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	if stmt.Init != nil {
		state = h.analyzeStmt(stmt.Init, state)
		if state == nil {
			return nil
		}
	}
	if stmt.Assign != nil {
		state = h.analyzeStmt(stmt.Assign, state)
		if state == nil {
			return nil
		}
	}
	control := &controlFrame{label: label, kind: controlSwitch}
	h.control = append(h.control, control)
	defer func() {
		h.control = h.control[:len(h.control)-1]
	}()
	if stmt.Body == nil {
		return state
	}
	var after *flowState
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		caseState := state.clone()
		bodyOut := h.analyzeBlock(clause.Body, caseState)
		after = mergeFlow(after, bodyOut)
	}
	after = mergeFlow(after, state)
	return mergeFlow(after, control.breaks)
}

func (h *handlerState) analyzeSelect(stmt *ast.SelectStmt, state *flowState, label string) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	if stmt.Body == nil {
		return state
	}
	control := &controlFrame{label: label, kind: controlSelect}
	h.control = append(h.control, control)
	defer func() {
		h.control = h.control[:len(h.control)-1]
	}()
	var after *flowState
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		caseState := state.clone()
		if clause.Comm != nil {
			caseState = h.analyzeStmt(clause.Comm, caseState)
		}
		bodyOut := h.analyzeBlock(clause.Body, caseState)
		after = mergeFlow(after, bodyOut)
	}
	return mergeFlow(after, control.breaks)
}

func (h *handlerState) analyzeBranch(stmt *ast.BranchStmt, state *flowState) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	switch stmt.Tok {
	case token.BREAK:
		if frame := h.findBreakFrame(stmt.Label); frame != nil {
			frame.breaks = mergeFlow(frame.breaks, state)
		}
		return nil
	case token.CONTINUE:
		if frame := h.findContinueFrame(stmt.Label); frame != nil {
			frame.continues = mergeFlow(frame.continues, state)
		}
		return nil
	case token.FALLTHROUGH:
		if frame := h.findSwitchFrame(); frame != nil {
			frame.fallthroughState = mergeFlow(frame.fallthroughState, state)
		}
		return nil
	case token.GOTO:
		return state
	}
	return state
}

func (h *handlerState) findBreakFrame(label *ast.Ident) *controlFrame {
	if label != nil {
		for index := len(h.control) - 1; index >= 0; index-- {
			frame := h.control[index]
			if frame != nil && frame.label == label.Name {
				return frame
			}
		}
		return nil
	}
	if len(h.control) == 0 {
		return nil
	}
	return h.control[len(h.control)-1]
}

func (h *handlerState) findContinueFrame(label *ast.Ident) *controlFrame {
	for index := len(h.control) - 1; index >= 0; index-- {
		frame := h.control[index]
		if frame == nil || frame.kind != controlLoop {
			continue
		}
		if label == nil || frame.label == label.Name {
			return frame
		}
	}
	return nil
}

func (h *handlerState) findSwitchFrame() *controlFrame {
	for index := len(h.control) - 1; index >= 0; index-- {
		frame := h.control[index]
		if frame != nil && frame.kind == controlSwitch {
			return frame
		}
	}
	return nil
}

func (h *handlerState) classifyExprStmt(expr ast.Expr, state *flowState) *flowState {
	call, ok := unparenExpr(expr).(*ast.CallExpr)
	if !ok || call == nil {
		return state
	}
	if h.isHTTPError(call) {
		return nil
	}
	if h.isResponseWriterMethod(call, "WriteHeader") {
		if len(call.Args) > 0 {
			if status, ok := h.integerConst(call.Args[0]); ok {
				if isInformationalHTTPStatus(status) {
					return state
				}
				if status >= 400 {
					return nil
				}
			}
		}
		h.markAccepted(state)
		return nil
	}
	if h.isResponseWriterMethod(call, "Write") {
		h.markAccepted(state)
		return nil
	}
	return state
}

func (h *handlerState) analyzeReturn(stmt *ast.ReturnStmt, state *flowState) *flowState {
	if stmt == nil || state == nil {
		return state
	}
	if len(h.resultTypes) == 0 || len(stmt.Results) == 0 {
		h.markAccepted(state)
		return nil
	}
	if len(stmt.Results) != len(h.resultTypes) {
		h.markAccepted(state)
		return nil
	}
	for index, result := range stmt.Results {
		if !isErrorType(h.resultTypes[index]) {
			continue
		}
		if isNilExpr(h.pass, result) {
			continue
		}
		if h.exprDefinitelyNonNilError(result, state) {
			return nil
		}
		h.markAccepted(state)
		return nil
	}
	h.markAccepted(state)
	return nil
}

func (h *handlerState) exprDefinitelyNonNilError(expr ast.Expr, state *flowState) bool {
	if h == nil || h.pass == nil || h.pass.TypesInfo == nil {
		return false
	}
	expr = unparenExpr(expr)
	switch typed := expr.(type) {
	case *ast.CallExpr:
		if isNonNilableErrorType(h.pass.TypesInfo.TypeOf(typed)) {
			return true
		}
		return h.isKnownNonNilErrorConstructor(typed)
	case *ast.CompositeLit:
		return isErrorType(h.pass.TypesInfo.TypeOf(typed))
	case *ast.Ident:
		obj := objectForIdent(h.pass, typed)
		return obj != nil && state != nil && state.nonNilErrs[obj]
	}
	return false
}

func (h *handlerState) isKnownNonNilErrorConstructor(call *ast.CallExpr) bool {
	if call == nil || h == nil || h.pass == nil || h.pass.TypesInfo == nil {
		return false
	}
	obj := exprObject(h.pass, call.Fun)
	if fn, ok := obj.(*types.Func); ok && fn != nil && fn.Pkg() != nil {
		switch fn.Pkg().Path() {
		case "errors":
			return fn.Name() == "New"
		case "fmt":
			return fn.Name() == "Errorf"
		}
	}
	if builtin, ok := obj.(*types.Builtin); ok && builtin != nil {
		return builtin.Name() == "new"
	}
	return false
}

func isInformationalHTTPStatus(status int64) bool {
	return status >= 100 && status <= 199 && status != 101
}

func (h *handlerState) walkExpr(expr ast.Expr, state *flowState) *flowState {
	if expr == nil || state == nil {
		return state
	}
	switch typed := expr.(type) {
	case *ast.ParenExpr:
		return h.walkExpr(typed.X, state)
	case *ast.FuncLit:
		h.analyzeClosure(typed, state)
		return state
	case *ast.CallExpr:
		return h.walkCall(typed, state)
	case *ast.UnaryExpr:
		return h.walkExpr(typed.X, state)
	case *ast.BinaryExpr:
		state = h.walkExpr(typed.X, state)
		return h.walkExpr(typed.Y, state)
	default:
		return h.walkOtherExpr(expr, state)
	}
}

func (h *handlerState) walkOtherExpr(expr ast.Expr, state *flowState) *flowState {
	if expr == nil || state == nil {
		return state
	}
	switch typed := expr.(type) {
	case *ast.CompositeLit:
		state = h.walkExpr(typed.Type, state)
		for _, elt := range typed.Elts {
			state = h.walkExpr(elt, state)
		}
	case *ast.SelectorExpr:
		state = h.walkExpr(typed.X, state)
	case *ast.IndexExpr:
		state = h.walkExpr(typed.X, state)
		state = h.walkExpr(typed.Index, state)
	case *ast.IndexListExpr:
		state = h.walkExpr(typed.X, state)
		for _, index := range typed.Indices {
			state = h.walkExpr(index, state)
		}
	case *ast.SliceExpr:
		state = h.walkExpr(typed.X, state)
		state = h.walkExpr(typed.Low, state)
		state = h.walkExpr(typed.High, state)
		state = h.walkExpr(typed.Max, state)
	case *ast.TypeAssertExpr:
		state = h.walkExpr(typed.X, state)
	case *ast.StarExpr:
		state = h.walkExpr(typed.X, state)
	case *ast.KeyValueExpr:
		state = h.walkExpr(typed.Key, state)
		state = h.walkExpr(typed.Value, state)
	case *ast.ArrayType:
		state = h.walkExpr(typed.Len, state)
	case *ast.MapType:
		state = h.walkExpr(typed.Key, state)
		state = h.walkExpr(typed.Value, state)
	case *ast.ChanType:
		state = h.walkExpr(typed.Value, state)
	case *ast.Ellipsis:
		state = h.walkExpr(typed.Elt, state)
	case *ast.StructType:
		if typed.Fields != nil {
			for _, field := range typed.Fields.List {
				if field != nil {
					state = h.walkExpr(field.Type, state)
				}
			}
		}
	}
	return state
}

func (h *handlerState) walkCall(call *ast.CallExpr, state *flowState) *flowState {
	if call == nil || state == nil {
		return state
	}
	if out, handled := h.walkDecoderCall(call, state, "Decode"); handled {
		return out
	}
	if out, handled := h.walkDecoderCall(call, state, "More"); handled {
		return out
	}
	state = h.walkExpr(call.Fun, state)
	for _, arg := range call.Args {
		state = h.walkExpr(arg, state)
	}
	return state
}

func (h *handlerState) walkDecoderCall(call *ast.CallExpr, state *flowState, method string) (*flowState, bool) {
	if !h.isDecoderMethodCall(call, method) {
		return state, false
	}
	sel, _ := unparenExpr(call.Fun).(*ast.SelectorExpr)
	if sel == nil {
		return state, false
	}
	state = h.walkExpr(sel.X, state)
	if state == nil {
		return nil, true
	}
	origins := h.decoderOriginsFromExpr(sel.X, state.env)
	for _, arg := range call.Args {
		state = h.walkExpr(arg, state)
		if state == nil {
			return nil, true
		}
	}
	if method == "Decode" {
		if event := h.recordDecode(call, origins); event != nil {
			state.pending[event] = true
		}
	} else {
		h.recordMore(call, origins)
	}
	return state, true
}

func (h *handlerState) analyzeClosure(lit *ast.FuncLit, state *flowState) {
	if lit == nil || lit.Body == nil || state == nil {
		return
	}
	closureState := newFlowState(state.env)
	oldResults := h.resultTypes
	var sig *types.Signature
	if h.pass != nil && h.pass.TypesInfo != nil {
		sig, _ = h.pass.TypesInfo.TypeOf(lit).(*types.Signature)
	}
	h.resultTypes = signatureResultTypes(sig)
	out := h.analyzeBlock(lit.Body.List, closureState)
	if out != nil {
		h.markAccepted(out)
	}
	h.resultTypes = oldResults
}

func (h *handlerState) conditionStates(expr ast.Expr, state *flowState) (*flowState, *flowState) {
	if state == nil {
		return nil, nil
	}
	analyzer := newCondAnalyzer(h, expr, state.env)
	trueClasses, falseClasses := analyzer.outcomes()
	trueState := state.clone()
	analyzer.apply(trueClasses, trueState)
	falseState := state.clone()
	analyzer.apply(falseClasses, falseState)
	return trueState, falseState
}

type guardKind uint8

const (
	guardError guardKind = iota
	guardMore
)

const (
	errorClassNil = iota
	errorClassEOF
	errorClassOther
)

const (
	moreClassFalse = iota
	moreClassTrue
)

type guardGroup struct {
	key          string
	kind         guardKind
	decodeEvents map[*decodeEvent]bool
	moreEvents   map[*moreEvent]bool
}

func (group *guardGroup) classCount() int {
	if group == nil {
		return 0
	}
	if group.kind == guardMore {
		return 2
	}
	return 3
}

type guardAtom struct {
	group     int
	predicate func(int) bool
}

type condAnalyzer struct {
	h            *handlerState
	env          *decoderEnv
	expr         ast.Expr
	groups       []*guardGroup
	groupIndex   map[string]int
	errorObjects map[string]map[types.Object]bool
	atoms        map[ast.Expr]guardAtom
}

func newCondAnalyzer(h *handlerState, expr ast.Expr, env *decoderEnv) *condAnalyzer {
	analyzer := &condAnalyzer{
		h:            h,
		env:          env,
		expr:         expr,
		groupIndex:   make(map[string]int),
		errorObjects: make(map[string]map[types.Object]bool),
		atoms:        make(map[ast.Expr]guardAtom),
	}
	analyzer.collect(expr)
	return analyzer
}

func (analyzer *condAnalyzer) collect(expr ast.Expr) {
	expr = unparenExpr(expr)
	if expr == nil {
		return
	}
	switch typed := expr.(type) {
	case *ast.UnaryExpr:
		if typed.Op == token.NOT {
			analyzer.collect(typed.X)
		}
	case *ast.BinaryExpr:
		if atom, ok := analyzer.binaryAtom(typed); ok {
			analyzer.atoms[typed] = atom
			return
		}
		if typed.Op == token.LAND || typed.Op == token.LOR {
			analyzer.collect(typed.X)
			analyzer.collect(typed.Y)
		}
	case *ast.CallExpr:
		if atom, ok := analyzer.errorsIsAtom(typed); ok {
			analyzer.atoms[typed] = atom
			return
		}
		if atom, ok := analyzer.moreCallAtom(typed); ok {
			analyzer.atoms[typed] = atom
		}
	case *ast.Ident:
		if atom, ok := analyzer.moreIdentAtom(typed); ok {
			analyzer.atoms[typed] = atom
		}
	}
}

func (analyzer *condAnalyzer) binaryAtom(expr *ast.BinaryExpr) (guardAtom, bool) {
	if expr == nil || (expr.Op != token.EQL && expr.Op != token.NEQ) {
		return guardAtom{}, false
	}
	if atom, ok := analyzer.errorComparisonAtom(expr, errorClassEOF, func(target ast.Expr) bool {
		return isIOEOF(analyzer.h.pass, target)
	}); ok {
		return atom, true
	}
	if atom, ok := analyzer.errorComparisonAtom(expr, errorClassNil, func(target ast.Expr) bool {
		return isNilExpr(analyzer.h.pass, target)
	}); ok {
		return atom, true
	}
	return analyzer.moreComparisonAtom(expr)
}

func (analyzer *condAnalyzer) errorComparisonAtom(expr *ast.BinaryExpr, class int, matches func(ast.Expr) bool) (guardAtom, bool) {
	for _, pair := range []struct {
		target ast.Expr
		value  ast.Expr
	}{{expr.X, expr.Y}, {expr.Y, expr.X}} {
		if !matches(pair.target) {
			continue
		}
		events := analyzer.decodeEventsFromExpr(pair.value)
		if len(events) == 0 {
			continue
		}
		group := analyzer.groupForDecodeEvents(events)
		analyzer.recordErrorObject(group, pair.value)
		return guardAtom{group: group, predicate: func(actual int) bool {
			if expr.Op == token.EQL {
				return actual == class
			}
			return actual != class
		}}, true
	}
	return guardAtom{}, false
}

func (analyzer *condAnalyzer) moreComparisonAtom(expr *ast.BinaryExpr) (guardAtom, bool) {
	if value, ok := boolConst(analyzer.h.pass, expr.X); ok {
		if atom, ok := analyzer.moreComparisonWithConst(expr, value, expr.Y); ok {
			return atom, true
		}
	}
	if value, ok := boolConst(analyzer.h.pass, expr.Y); ok {
		return analyzer.moreComparisonWithConst(expr, value, expr.X)
	}
	return guardAtom{}, false
}

func (analyzer *condAnalyzer) moreComparisonWithConst(expr *ast.BinaryExpr, value bool, eventExpr ast.Expr) (guardAtom, bool) {
	events := analyzer.moreEventsFromExpr(eventExpr)
	if len(events) == 0 {
		return guardAtom{}, false
	}
	group := analyzer.groupForMoreEvents(events)
	return guardAtom{group: group, predicate: func(class int) bool {
		actual := class == moreClassTrue
		if expr.Op == token.EQL {
			return actual == value
		}
		return actual != value
	}}, true
}

func (analyzer *condAnalyzer) errorsIsAtom(call *ast.CallExpr) (guardAtom, bool) {
	if !analyzer.h.isErrorsIs(call) || len(call.Args) != 2 {
		return guardAtom{}, false
	}
	var target ast.Expr
	switch {
	case isIOEOF(analyzer.h.pass, call.Args[0]):
		target = call.Args[1]
	case isIOEOF(analyzer.h.pass, call.Args[1]):
		target = call.Args[0]
	default:
		return guardAtom{}, false
	}
	events := analyzer.decodeEventsFromExpr(target)
	if len(events) == 0 {
		return guardAtom{}, false
	}
	group := analyzer.groupForDecodeEvents(events)
	analyzer.recordErrorObject(group, target)
	return guardAtom{group: group, predicate: func(class int) bool {
		return class == errorClassEOF
	}}, true
}

func (analyzer *condAnalyzer) recordErrorObject(group int, expr ast.Expr) {
	if analyzer == nil || group < 0 || group >= len(analyzer.groups) {
		return
	}
	ident, ok := unparenExpr(expr).(*ast.Ident)
	if !ok || ident == nil {
		return
	}
	obj := objectForIdent(analyzer.h.pass, ident)
	if obj == nil {
		return
	}
	key := analyzer.groups[group].key
	if analyzer.errorObjects[key] == nil {
		analyzer.errorObjects[key] = make(map[types.Object]bool)
	}
	analyzer.errorObjects[key][obj] = true
}

func (analyzer *condAnalyzer) moreCallAtom(call *ast.CallExpr) (guardAtom, bool) {
	if !analyzer.h.isDecoderMethodCall(call, "More") {
		return guardAtom{}, false
	}
	event := analyzer.h.moreByCall[call]
	if event == nil {
		return guardAtom{}, false
	}
	group := analyzer.groupForMoreEvents(map[*moreEvent]bool{event: true})
	return guardAtom{group: group, predicate: func(class int) bool {
		return class == moreClassTrue
	}}, true
}

func (analyzer *condAnalyzer) moreIdentAtom(ident *ast.Ident) (guardAtom, bool) {
	if analyzer.env == nil {
		return guardAtom{}, false
	}
	obj := objectForIdent(analyzer.h.pass, ident)
	if obj == nil {
		return guardAtom{}, false
	}
	events := analyzer.env.mores[obj]
	if len(events) == 0 {
		return guardAtom{}, false
	}
	group := analyzer.groupForMoreEvents(events)
	return guardAtom{group: group, predicate: func(class int) bool {
		return class == moreClassTrue
	}}, true
}

func (analyzer *condAnalyzer) groupForDecodeEvents(events map[*decodeEvent]bool) int {
	ids := make([]int, 0, len(events))
	for event := range events {
		if event != nil {
			ids = append(ids, event.id)
		}
	}
	sort.Ints(ids)
	key := "e:" + joinIDs(ids)
	if index, ok := analyzer.groupIndex[key]; ok {
		for event := range events {
			analyzer.groups[index].decodeEvents[event] = true
		}
		return index
	}
	group := &guardGroup{
		key:          key,
		kind:         guardError,
		decodeEvents: cloneDecodeSet(events),
	}
	analyzer.groupIndex[key] = len(analyzer.groups)
	analyzer.groups = append(analyzer.groups, group)
	return len(analyzer.groups) - 1
}

func (analyzer *condAnalyzer) groupForMoreEvents(events map[*moreEvent]bool) int {
	ids := make([]int, 0, len(events))
	for event := range events {
		if event != nil {
			ids = append(ids, event.id)
		}
	}
	sort.Ints(ids)
	key := "m:" + joinIDs(ids)
	if index, ok := analyzer.groupIndex[key]; ok {
		for event := range events {
			analyzer.groups[index].moreEvents[event] = true
		}
		return index
	}
	group := &guardGroup{
		key:        key,
		kind:       guardMore,
		moreEvents: cloneMoreSet(events),
	}
	analyzer.groupIndex[key] = len(analyzer.groups)
	analyzer.groups = append(analyzer.groups, group)
	return len(analyzer.groups) - 1
}

func joinIDs(ids []int) string {
	var builder strings.Builder
	for index, id := range ids {
		if index > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.Itoa(id))
	}
	return builder.String()
}

func (analyzer *condAnalyzer) decodeEventsFromExpr(expr ast.Expr) map[*decodeEvent]bool {
	return analyzer.h.decodeEventsFromExpr(expr, analyzer.env)
}

func (analyzer *condAnalyzer) moreEventsFromExpr(expr ast.Expr) map[*moreEvent]bool {
	return analyzer.h.moreEventsFromExpr(expr, analyzer.env)
}

type triBool uint8

const (
	triFalse triBool = iota
	triTrue
	triBoth
)

func triNot(value triBool) triBool {
	switch value {
	case triFalse:
		return triTrue
	case triTrue:
		return triFalse
	default:
		return triBoth
	}
}

func triAnd(left, right triBool) triBool {
	if left == triFalse || right == triFalse {
		return triFalse
	}
	if left == triTrue && right == triTrue {
		return triTrue
	}
	return triBoth
}

func triOr(left, right triBool) triBool {
	if left == triTrue || right == triTrue {
		return triTrue
	}
	if left == triFalse && right == triFalse {
		return triFalse
	}
	return triBoth
}

func (analyzer *condAnalyzer) outcomes() (map[string]uint8, map[string]uint8) {
	trueSets := make(map[string]uint8)
	falseSets := make(map[string]uint8)
	if analyzer == nil || len(analyzer.groups) == 0 {
		return trueSets, falseSets
	}
	total := 1
	for _, group := range analyzer.groups {
		total *= group.classCount()
	}
	if total > 20000 {
		return trueSets, falseSets
	}
	assignment := make([]int, len(analyzer.groups))
	var enumerate func(int)
	enumerate = func(index int) {
		if index == len(analyzer.groups) {
			value := analyzer.eval(analyzer.expr, assignment)
			if value != triFalse {
				for groupIndex, group := range analyzer.groups {
					trueSets[group.key] |= 1 << assignment[groupIndex]
				}
			}
			if value != triTrue {
				for groupIndex, group := range analyzer.groups {
					falseSets[group.key] |= 1 << assignment[groupIndex]
				}
			}
			return
		}
		for class := 0; class < analyzer.groups[index].classCount(); class++ {
			assignment[index] = class
			enumerate(index + 1)
		}
	}
	enumerate(0)
	return trueSets, falseSets
}

func (analyzer *condAnalyzer) eval(expr ast.Expr, assignment []int) triBool {
	expr = unparenExpr(expr)
	if expr == nil {
		return triBoth
	}
	if atom, ok := analyzer.atoms[expr]; ok {
		if atom.predicate(assignment[atom.group]) {
			return triTrue
		}
		return triFalse
	}
	switch typed := expr.(type) {
	case *ast.UnaryExpr:
		if typed.Op == token.NOT {
			return triNot(analyzer.eval(typed.X, assignment))
		}
	case *ast.BinaryExpr:
		switch typed.Op {
		case token.LAND:
			return triAnd(analyzer.eval(typed.X, assignment), analyzer.eval(typed.Y, assignment))
		case token.LOR:
			return triOr(analyzer.eval(typed.X, assignment), analyzer.eval(typed.Y, assignment))
		}
	}
	return triBoth
}

func (analyzer *condAnalyzer) apply(classSets map[string]uint8, state *flowState) {
	if analyzer == nil || state == nil || len(classSets) == 0 {
		return
	}
	for _, group := range analyzer.groups {
		classes := classSets[group.key]
		switch group.kind {
		case guardError:
			nonNil := classes != 0 && classes&(1<<errorClassNil) == 0
			for obj := range analyzer.errorObjects[group.key] {
				if nonNil {
					state.nonNilErrs[obj] = true
				} else {
					delete(state.nonNilErrs, obj)
				}
			}
			if classes == 1<<errorClassEOF {
				analyzer.h.applyErrorGuard(group, state)
			}
		case guardMore:
			if classes == 1<<moreClassFalse {
				analyzer.h.applyMoreGuard(group, state)
			}
		}
	}
}

func (h *handlerState) applyErrorGuard(group *guardGroup, state *flowState) {
	origins, ok := h.commonOriginsForDecodeEvents(group.decodeEvents)
	if !ok || state == nil {
		return
	}
	trailingProbe := false
	for target := range group.decodeEvents {
		if target == nil || !state.pending[target] {
			continue
		}
		for pending := range state.pending {
			if pending != nil && pending != target && pending.pos < target.pos &&
				sameCallSet(pending.origins, origins) {
				trailingProbe = true
				break
			}
		}
		if trailingProbe {
			break
		}
	}
	if !trailingProbe {
		return
	}
	for pending := range state.pending {
		if pending != nil && sameCallSet(pending.origins, origins) {
			delete(state.pending, pending)
		}
	}
}

func (h *handlerState) applyMoreGuard(group *guardGroup, state *flowState) {
	origins, ok := h.commonOriginsForMoreEvents(group.moreEvents)
	if !ok || state == nil {
		return
	}
	for pending := range state.pending {
		if pending != nil && sameCallSet(pending.origins, origins) {
			delete(state.pending, pending)
		}
	}
}

func (h *handlerState) commonOriginsForDecodeEvents(events map[*decodeEvent]bool) (map[*ast.CallExpr]bool, bool) {
	var common map[*ast.CallExpr]bool
	for event := range events {
		if event == nil || len(event.origins) == 0 {
			return nil, false
		}
		if common == nil {
			common = cloneCallSet(event.origins)
			continue
		}
		if !sameCallSet(common, event.origins) {
			return nil, false
		}
	}
	return common, len(common) > 0
}

func (h *handlerState) commonOriginsForMoreEvents(events map[*moreEvent]bool) (map[*ast.CallExpr]bool, bool) {
	var common map[*ast.CallExpr]bool
	for event := range events {
		if event == nil || len(event.origins) == 0 {
			return nil, false
		}
		if common == nil {
			common = cloneCallSet(event.origins)
			continue
		}
		if !sameCallSet(common, event.origins) {
			return nil, false
		}
	}
	return common, len(common) > 0
}

func (h *handlerState) streamingLoopOrigins(stmt *ast.ForStmt, env *decoderEnv) map[*ast.CallExpr]bool {
	frame := make(map[*ast.CallExpr]bool)
	if stmt == nil {
		return frame
	}
	if h.loopIsFixedBound(stmt) || h.stmtsPreventBackedge(stmt.Body.List) {
		return frame
	}
	bodyEnv := h.aliasEnvInNode(stmt.Body, env)
	condDecode := h.methodOriginsInNode(stmt.Cond, env, "Decode")
	condMore := h.methodOriginsInNode(stmt.Cond, env, "More")
	initDecode := h.methodOriginsInNode(stmt.Init, env, "Decode")
	postDecode := h.methodOriginsInNode(stmt.Post, bodyEnv, "Decode")
	bodyDecode := h.methodOriginsInNode(stmt.Body, bodyEnv, "Decode")
	bodyMore := h.methodOriginsInNode(stmt.Body, bodyEnv, "More")
	errorExitOrigins := h.decoderErrorExitOrigins(stmt.Body, bodyEnv)

	for origin := range condDecode {
		frame[origin] = true
	}
	for origin := range condMore {
		frame[origin] = true
	}
	for origin := range initDecode {
		if condDecode[origin] || postDecode[origin] {
			frame[origin] = true
		}
	}
	for origin := range postDecode {
		if condDecode[origin] || postDecode[origin] {
			frame[origin] = true
		}
	}
	for origin := range bodyDecode {
		if bodyMore[origin] || errorExitOrigins[origin] {
			frame[origin] = true
		}
	}
	return frame
}

func (h *handlerState) loopIsFixedBound(stmt *ast.ForStmt) bool {
	if stmt == nil || stmt.Cond == nil {
		return false
	}
	if h.nodeHasDecoderMethod(stmt.Init) || h.nodeHasDecoderMethod(stmt.Cond) || h.nodeHasDecoderMethod(stmt.Post) {
		return false
	}
	binary, ok := unparenExpr(stmt.Cond).(*ast.BinaryExpr)
	if !ok || binary == nil {
		return false
	}
	switch binary.Op {
	case token.LSS, token.LEQ, token.GTR, token.GEQ, token.EQL, token.NEQ:
	default:
		return false
	}
	if _, ok := h.integerConst(binary.X); ok {
		return true
	}
	_, ok = h.integerConst(binary.Y)
	return ok
}

func (h *handlerState) nodeHasDecoderMethod(node ast.Node) bool {
	if node == nil {
		return false
	}
	found := false
	ast.Inspect(node, func(current ast.Node) bool {
		if found {
			return false
		}
		call, ok := current.(*ast.CallExpr)
		if !ok || call == nil {
			return true
		}
		if h.isDecoderMethodCall(call, "Decode") || h.isDecoderMethodCall(call, "More") {
			found = true
			return false
		}
		return true
	})
	return found
}

func (h *handlerState) stmtsPreventBackedge(stmts []ast.Stmt) bool {
	for _, stmt := range stmts {
		if h.stmtPreventsBackedge(stmt) {
			return true
		}
	}
	return false
}

func (h *handlerState) stmtPreventsBackedge(stmt ast.Stmt) bool {
	if stmt == nil {
		return false
	}
	switch typed := stmt.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return typed.Tok == token.BREAK || typed.Tok == token.GOTO || typed.Tok == token.FALLTHROUGH
	case *ast.BlockStmt:
		return h.stmtsPreventBackedge(typed.List)
	case *ast.LabeledStmt:
		return h.stmtPreventsBackedge(typed.Stmt)
	case *ast.IfStmt:
		if typed.Else == nil {
			return false
		}
		return h.stmtPreventsBackedge(typed.Body) && h.stmtPreventsBackedge(typed.Else)
	case *ast.SwitchStmt:
		return h.switchPreventsBackedge(typed.Body)
	case *ast.TypeSwitchStmt:
		return h.switchPreventsBackedge(typed.Body)
	}
	return false
}

func (h *handlerState) switchPreventsBackedge(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	hasDefault := false
	for _, item := range body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if len(clause.List) == 0 {
			hasDefault = true
		}
		if !h.stmtsPreventBackedge(clause.Body) {
			return false
		}
	}
	return hasDefault
}

func (h *handlerState) aliasEnvInNode(node ast.Node, env *decoderEnv) *decoderEnv {
	out := cloneDecoderEnv(env)
	if node == nil || out == nil {
		return out
	}
	ast.Inspect(node, func(current ast.Node) bool {
		switch typed := current.(type) {
		case *ast.AssignStmt:
			h.aliasAssignInEnv(typed, out)
		case *ast.DeclStmt:
			h.aliasDeclInEnv(typed, out)
		}
		return true
	})
	return out
}

func (h *handlerState) aliasAssignInEnv(stmt *ast.AssignStmt, env *decoderEnv) {
	if stmt == nil {
		return
	}
	oldEnv := cloneDecoderEnv(env)
	if len(stmt.Lhs) != len(stmt.Rhs) {
		for _, lhs := range stmt.Lhs {
			h.clearAssigned(lhs, env)
		}
		return
	}
	for index := range stmt.Lhs {
		h.assignLHS(stmt.Lhs[index], stmt.Rhs[index], env, oldEnv)
	}
}

func (h *handlerState) aliasDeclInEnv(stmt *ast.DeclStmt, env *decoderEnv) {
	if stmt == nil {
		return
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		oldEnv := cloneDecoderEnv(env)
		if len(valueSpec.Names) != len(valueSpec.Values) {
			for _, name := range valueSpec.Names {
				h.clearAssigned(name, env)
			}
			continue
		}
		for index := range valueSpec.Names {
			h.assignLHS(valueSpec.Names[index], valueSpec.Values[index], env, oldEnv)
		}
	}
}

func (h *handlerState) decoderErrorExitOrigins(node ast.Node, env *decoderEnv) map[*ast.CallExpr]bool {
	out := make(map[*ast.CallExpr]bool)
	if node == nil || env == nil {
		return out
	}
	resultOrigins := h.decodeResultOrigins(node, env)
	if len(resultOrigins) == 0 {
		return out
	}
	ast.Inspect(node, func(current ast.Node) bool {
		ifStmt, ok := current.(*ast.IfStmt)
		if !ok || ifStmt == nil {
			return true
		}
		if !h.conditionExitsOnDecodeError(ifStmt.Cond, env, resultOrigins) {
			return true
		}
		if !h.nodeContainsLoopExit(ifStmt.Body) && (ifStmt.Else == nil || !h.nodeContainsLoopExit(ifStmt.Else)) {
			return true
		}
		ast.Inspect(ifStmt.Cond, func(inner ast.Node) bool {
			switch typed := inner.(type) {
			case *ast.Ident:
				if obj := objectForIdent(h.pass, typed); obj != nil {
					addCallSet(out, resultOrigins[obj])
				}
			case *ast.CallExpr:
				addCallSet(out, h.decodeCallOrigins(typed, env))
			}
			return true
		})
		return true
	})
	return out
}

func (h *handlerState) decodeResultOrigins(node ast.Node, env *decoderEnv) map[types.Object]map[*ast.CallExpr]bool {
	out := make(map[types.Object]map[*ast.CallExpr]bool)
	ast.Inspect(node, func(current ast.Node) bool {
		switch typed := current.(type) {
		case *ast.AssignStmt:
			if typed != nil && len(typed.Lhs) == len(typed.Rhs) {
				for index := range typed.Lhs {
					h.recordDecodeResultOrigin(out, env, typed.Lhs[index], typed.Rhs[index])
				}
			}
		case *ast.DeclStmt:
			h.recordDecodeResultOriginsInDecl(out, env, typed)
		}
		return true
	})
	return out
}

func (h *handlerState) recordDecodeResultOrigin(out map[types.Object]map[*ast.CallExpr]bool, env *decoderEnv, lhs, rhs ast.Expr) {
	obj := h.assignedObject(lhs)
	if obj == nil {
		return
	}
	if origins := h.decodeCallOrigins(rhs, env); len(origins) > 0 {
		out[obj] = origins
		return
	}
	if ident, ok := unparenExpr(rhs).(*ast.Ident); ok {
		if source := objectForIdent(h.pass, ident); source != nil && len(out[source]) > 0 {
			out[obj] = cloneCallSet(out[source])
			return
		}
	}
	delete(out, obj)
}

func (h *handlerState) recordDecodeResultOriginsInDecl(out map[types.Object]map[*ast.CallExpr]bool, env *decoderEnv, stmt *ast.DeclStmt) {
	if stmt == nil {
		return
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil || len(valueSpec.Names) != len(valueSpec.Values) {
			continue
		}
		for index := range valueSpec.Names {
			h.recordDecodeResultOrigin(out, env, valueSpec.Names[index], valueSpec.Values[index])
		}
	}
}

func (h *handlerState) decodeCallOrigins(expr ast.Expr, env *decoderEnv) map[*ast.CallExpr]bool {
	call, ok := unparenExpr(expr).(*ast.CallExpr)
	if !ok || call == nil || !h.isDecoderMethodCall(call, "Decode") {
		return nil
	}
	sel, _ := unparenExpr(call.Fun).(*ast.SelectorExpr)
	if sel == nil {
		return nil
	}
	return h.decoderOriginsFromExpr(sel.X, env)
}

func (h *handlerState) conditionExitsOnDecodeError(expr ast.Expr, env *decoderEnv, resultOrigins map[types.Object]map[*ast.CallExpr]bool) bool {
	expr = unparenExpr(expr)
	if expr == nil {
		return false
	}
	switch typed := expr.(type) {
	case *ast.UnaryExpr:
		return h.negatedDecodeErrorCondition(typed, env, resultOrigins)
	case *ast.BinaryExpr:
		switch typed.Op {
		case token.LAND:
			return h.conditionExitsOnDecodeError(typed.X, env, resultOrigins) ||
				h.conditionExitsOnDecodeError(typed.Y, env, resultOrigins)
		case token.LOR:
			return h.conditionExitsOnDecodeError(typed.X, env, resultOrigins) &&
				h.conditionExitsOnDecodeError(typed.Y, env, resultOrigins)
		case token.NEQ:
			return h.decodeErrorComparison(typed, env, resultOrigins, func(target ast.Expr) bool {
				return isNilExpr(h.pass, target)
			})
		case token.EQL:
			return h.decodeErrorComparison(typed, env, resultOrigins, func(target ast.Expr) bool {
				return isIOEOF(h.pass, target)
			})
		}
	case *ast.CallExpr:
		return h.errorsIsDecodeError(typed, env, resultOrigins)
	}
	return false
}

func (h *handlerState) negatedDecodeErrorCondition(expr *ast.UnaryExpr, env *decoderEnv, resultOrigins map[types.Object]map[*ast.CallExpr]bool) bool {
	if expr.Op != token.NOT {
		return false
	}
	inner, ok := unparenExpr(expr.X).(*ast.BinaryExpr)
	if !ok || inner == nil || inner.Op != token.EQL {
		return false
	}
	return h.decodeErrorComparison(inner, env, resultOrigins, func(target ast.Expr) bool {
		return isNilExpr(h.pass, target)
	})
}

func (h *handlerState) decodeErrorComparison(expr *ast.BinaryExpr, env *decoderEnv, resultOrigins map[types.Object]map[*ast.CallExpr]bool, matches func(ast.Expr) bool) bool {
	if matches(expr.X) {
		return h.isDecodeErrorExpr(expr.Y, env, resultOrigins)
	}
	if matches(expr.Y) {
		return h.isDecodeErrorExpr(expr.X, env, resultOrigins)
	}
	return false
}

func (h *handlerState) errorsIsDecodeError(call *ast.CallExpr, env *decoderEnv, resultOrigins map[types.Object]map[*ast.CallExpr]bool) bool {
	if !h.isErrorsIs(call) || len(call.Args) != 2 {
		return false
	}
	if isIOEOF(h.pass, call.Args[0]) {
		return h.isDecodeErrorExpr(call.Args[1], env, resultOrigins)
	}
	if isIOEOF(h.pass, call.Args[1]) {
		return h.isDecodeErrorExpr(call.Args[0], env, resultOrigins)
	}
	return false
}

func (h *handlerState) isDecodeErrorExpr(expr ast.Expr, env *decoderEnv, resultOrigins map[types.Object]map[*ast.CallExpr]bool) bool {
	expr = unparenExpr(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		obj := objectForIdent(h.pass, typed)
		return obj != nil && len(resultOrigins[obj]) > 0
	case *ast.CallExpr:
		return len(h.decodeCallOrigins(typed, env)) > 0
	}
	return false
}

func (h *handlerState) nodeContainsLoopExit(node ast.Node) bool {
	if node == nil {
		return false
	}
	found := false
	ast.Inspect(node, func(current ast.Node) bool {
		if found {
			return false
		}
		switch typed := current.(type) {
		case *ast.ReturnStmt:
			found = true
			return false
		case *ast.BranchStmt:
			if typed.Tok == token.BREAK || typed.Tok == token.GOTO || typed.Tok == token.FALLTHROUGH {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func (h *handlerState) methodOriginsInNode(node ast.Node, env *decoderEnv, method string) map[*ast.CallExpr]bool {
	out := make(map[*ast.CallExpr]bool)
	if node == nil {
		return out
	}
	ast.Inspect(node, func(current ast.Node) bool {
		call, ok := current.(*ast.CallExpr)
		if !ok || call == nil || !h.isDecoderMethodCall(call, method) {
			return true
		}
		sel, _ := unparenExpr(call.Fun).(*ast.SelectorExpr)
		if sel == nil {
			return true
		}
		for origin := range h.decoderOriginsFromExpr(sel.X, env) {
			out[origin] = true
		}
		return true
	})
	return out
}

func (h *handlerState) decoderOriginsFromExpr(expr ast.Expr, env *decoderEnv) map[*ast.CallExpr]bool {
	if expr == nil || env == nil {
		return nil
	}
	expr = unparenExpr(expr)
	switch typed := expr.(type) {
	case *ast.CallExpr:
		if h.isJSONNewDecoder(typed) {
			return map[*ast.CallExpr]bool{typed: true}
		}
	case *ast.Ident:
		obj := objectForIdent(h.pass, typed)
		if obj != nil {
			return cloneCallSet(env.decoders[obj])
		}
	}
	return nil
}

func (h *handlerState) decodeEventsFromExpr(expr ast.Expr, env *decoderEnv) map[*decodeEvent]bool {
	if expr == nil || env == nil {
		return nil
	}
	expr = unparenExpr(expr)
	switch typed := expr.(type) {
	case *ast.CallExpr:
		if event := h.decodeByCall[typed]; event != nil {
			return map[*decodeEvent]bool{event: true}
		}
	case *ast.Ident:
		obj := objectForIdent(h.pass, typed)
		if obj != nil {
			return cloneDecodeSet(env.decodeErrs[obj])
		}
	}
	return nil
}

func (h *handlerState) moreEventsFromExpr(expr ast.Expr, env *decoderEnv) map[*moreEvent]bool {
	if expr == nil || env == nil {
		return nil
	}
	expr = unparenExpr(expr)
	switch typed := expr.(type) {
	case *ast.CallExpr:
		if event := h.moreByCall[typed]; event != nil {
			return map[*moreEvent]bool{event: true}
		}
	case *ast.Ident:
		obj := objectForIdent(h.pass, typed)
		if obj != nil {
			return cloneMoreSet(env.mores[obj])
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

func (h *handlerState) isJSONNewDecoder(call *ast.CallExpr) bool {
	if call == nil || h == nil || h.pass == nil || h.pass.TypesInfo == nil {
		return false
	}
	fn, ok := exprObject(h.pass, call.Fun).(*types.Func)
	return ok && fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "encoding/json" && fn.Name() == "NewDecoder"
}

func (h *handlerState) isDecoderMethodCall(call *ast.CallExpr, method string) bool {
	if call == nil || h == nil || h.pass == nil || h.pass.TypesInfo == nil {
		return false
	}
	sel, ok := unparenExpr(call.Fun).(*ast.SelectorExpr)
	if !ok || sel == nil || sel.Sel == nil || sel.Sel.Name != method {
		return false
	}
	selection := h.pass.TypesInfo.Selections[sel]
	if selection == nil {
		return false
	}
	fn, ok := selection.Obj().(*types.Func)
	if !ok || fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "encoding/json" || fn.Name() != method {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil {
		return false
	}
	recv := sig.Recv().Type()
	if ptr, ok := types.Unalias(recv).(*types.Pointer); ok && ptr != nil {
		recv = ptr.Elem()
	}
	named, ok := namedType(recv)
	return ok && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == "encoding/json" && named.Obj().Name() == "Decoder"
}

func (h *handlerState) isErrorsIs(call *ast.CallExpr) bool {
	if call == nil || h == nil || h.pass == nil || h.pass.TypesInfo == nil {
		return false
	}
	fn, ok := exprObject(h.pass, call.Fun).(*types.Func)
	return ok && fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "errors" && fn.Name() == "Is"
}

func (h *handlerState) isHTTPError(call *ast.CallExpr) bool {
	if call == nil || h == nil || h.pass == nil || h.pass.TypesInfo == nil {
		return false
	}
	fn, ok := exprObject(h.pass, call.Fun).(*types.Func)
	return ok && fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "net/http" && fn.Name() == "Error"
}

func (h *handlerState) isResponseWriterMethod(call *ast.CallExpr, method string) bool {
	if call == nil || h == nil || h.pass == nil || h.pass.TypesInfo == nil {
		return false
	}
	sel, ok := unparenExpr(call.Fun).(*ast.SelectorExpr)
	if !ok || sel == nil || sel.Sel == nil || sel.Sel.Name != method {
		return false
	}
	return isHTTPResponseWriter(h.pass.TypesInfo.TypeOf(sel.X))
}

func (h *handlerState) integerConst(expr ast.Expr) (int64, bool) {
	expr = unparenExpr(expr)
	if lit, ok := expr.(*ast.BasicLit); ok && lit != nil && lit.Kind == token.INT {
		value, err := strconv.ParseInt(lit.Value, 0, 64)
		return value, err == nil
	}
	if h == nil || h.pass == nil || h.pass.TypesInfo == nil {
		return 0, false
	}
	obj, ok := exprObject(h.pass, expr).(*types.Const)
	if !ok || obj == nil || obj.Val() == nil {
		return 0, false
	}
	return constant.Int64Val(obj.Val())
}

func exprObject(pass *analysis.Pass, expr ast.Expr) types.Object {
	if pass == nil || pass.TypesInfo == nil || expr == nil {
		return nil
	}
	expr = unparenExpr(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		return pass.TypesInfo.Uses[typed]
	case *ast.SelectorExpr:
		if typed.Sel == nil {
			return nil
		}
		return pass.TypesInfo.Uses[typed.Sel]
	case *ast.IndexExpr:
		return exprObject(pass, typed.X)
	case *ast.IndexListExpr:
		return exprObject(pass, typed.X)
	}
	return nil
}

func isIOEOF(pass *analysis.Pass, expr ast.Expr) bool {
	if pass == nil || expr == nil {
		return false
	}
	obj, ok := exprObject(pass, expr).(*types.Var)
	return ok && obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "io" && obj.Name() == "EOF"
}

func isNilExpr(pass *analysis.Pass, expr ast.Expr) bool {
	ident, ok := unparenExpr(expr).(*ast.Ident)
	if !ok || ident == nil || ident.Name != "nil" {
		return false
	}
	if pass == nil || pass.TypesInfo == nil {
		return true
	}
	if obj := pass.TypesInfo.Uses[ident]; obj != nil {
		_, ok := obj.(*types.Nil)
		return ok
	}
	return pass.TypesInfo.Uses[ident] == nil && pass.TypesInfo.Defs[ident] == nil
}

func boolConst(pass *analysis.Pass, expr ast.Expr) (bool, bool) {
	ident, ok := unparenExpr(expr).(*ast.Ident)
	if !ok || ident == nil || (ident.Name != "true" && ident.Name != "false") {
		return false, false
	}
	if pass != nil && pass.TypesInfo != nil {
		if obj, ok := pass.TypesInfo.Uses[ident].(*types.Const); ok && obj != nil && obj.Val() != nil {
			return constant.BoolVal(obj.Val()), true
		}
	}
	return ident.Name == "true", true
}

func isErrorType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	errorObject := types.Universe.Lookup("error")
	if errorObject == nil {
		return false
	}
	errorType := errorObject.Type()
	if types.Identical(types.Unalias(typ), types.Unalias(errorType)) {
		return true
	}
	iface, ok := errorType.Underlying().(*types.Interface)
	return ok && iface != nil && types.Implements(typ, iface)
}

func isNonNilableErrorType(typ types.Type) bool {
	if !isErrorType(typ) {
		return false
	}
	switch underlying := typ.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Signature, *types.Interface:
		return false
	case *types.Basic:
		return underlying.Kind() != types.UnsafePointer
	default:
		return true
	}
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
