package grpc_server_stream_send_concurrent

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"sort"
	"strconv"
	"strings"
)

const (
	maxFlowStates     = 128
	maxLoopIterations = 4
	maxGotoPasses     = 4
)

type state struct {
	locks  map[string]bool
	defers []*ast.CallExpr
}

type flowResult struct {
	normal           []state
	returns          []state
	breaks           []state
	continues        []state
	labeledBreaks    map[string][]state
	labeledContinues map[string][]state
	gotos            map[string][]state
}

func newState() state {
	return state{locks: make(map[string]bool)}
}

func initialStates() []state {
	return []state{newState()}
}

func (s state) clone() state {
	out := state{locks: make(map[string]bool, len(s.locks))}
	for key, value := range s.locks {
		out.locks[key] = value
	}
	if len(s.defers) > 0 {
		out.defers = append([]*ast.CallExpr(nil), s.defers...)
	}
	return out
}

func cloneStates(states []state) []state {
	if len(states) == 0 {
		return nil
	}
	out := make([]state, len(states))
	for index := range states {
		out[index] = states[index].clone()
	}
	return out
}

func lockKeys(held map[string]bool) []string {
	keys := make([]string, 0, len(held))
	for key := range held {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func stateKey(s state) string {
	parts := lockKeys(s.locks)
	if len(s.defers) > 0 {
		deferParts := make([]string, 0, len(s.defers))
		for _, call := range s.defers {
			if call == nil {
				deferParts = append(deferParts, "nil")
				continue
			}
			deferParts = append(deferParts, fmt.Sprintf("%d", call.Pos()))
		}
		parts = append(parts, "|"+strings.Join(deferParts, ","))
	}
	return strings.Join(parts, "\x00")
}

func dedupeStates(states []state) []state {
	if len(states) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(states))
	out := make([]state, 0, len(states))
	for _, current := range states {
		key := stateKey(current)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, current)
		if len(out) >= maxFlowStates {
			break
		}
	}
	return out
}

func mergeStates(groups ...[]state) []state {
	var combined []state
	for _, group := range groups {
		combined = append(combined, group...)
	}
	return dedupeStates(combined)
}

func anyUnlocked(states []state) bool {
	if len(states) == 0 {
		return false
	}
	for _, current := range states {
		if len(current.locks) == 0 {
			return true
		}
	}
	return false
}

func recursiveEdgeStates(states []state) []state {
	out := cloneStates(states)
	for _, current := range states {
		if len(current.locks) == 0 {
			continue
		}
		unlocked := current.clone()
		unlocked.locks = make(map[string]bool)
		out = append(out, unlocked)
	}
	return dedupeStates(out)
}

func lockStateSignature(states []state) []string {
	keys := make([]string, 0, len(states))
	for _, current := range states {
		keys = append(keys, strings.Join(lockKeys(current.locks), "\x00"))
	}
	sort.Strings(keys)
	return keys
}

func sameLockStates(left, right []state) bool {
	leftKeys := lockStateSignature(left)
	rightKeys := lockStateSignature(right)
	if len(leftKeys) != len(rightKeys) {
		return false
	}
	for index := range leftKeys {
		if leftKeys[index] != rightKeys[index] {
			return false
		}
	}
	return true
}

func (r *flowResult) absorb(other flowResult) {
	r.returns = append(r.returns, other.returns...)
	r.breaks = append(r.breaks, other.breaks...)
	r.continues = append(r.continues, other.continues...)
	appendLabeledMaps(&r.labeledBreaks, other.labeledBreaks)
	appendLabeledMaps(&r.labeledContinues, other.labeledContinues)
	r.gotos = mergeGotoMaps(r.gotos, other.gotos)
}

func appendLabeledMaps(dst *map[string][]state, src map[string][]state) {
	if len(src) == 0 {
		return
	}
	if *dst == nil {
		*dst = make(map[string][]state)
	}
	for label, states := range src {
		(*dst)[label] = append((*dst)[label], states...)
	}
}

func mergeGotoMaps(left, right map[string][]state) map[string][]state {
	if len(left) == 0 && len(right) == 0 {
		return nil
	}
	out := make(map[string][]state, len(left)+len(right))
	for label, states := range left {
		out[label] = append(out[label], states...)
	}
	for label, states := range right {
		out[label] = append(out[label], states...)
	}
	return out
}

func cloneGotoMap(src map[string][]state) map[string][]state {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string][]state, len(src))
	for label, states := range src {
		out[label] = cloneStates(states)
	}
	return out
}

func gotoMapsEqual(left, right map[string][]state) bool {
	if len(left) != len(right) {
		return false
	}
	for label, leftStates := range left {
		rightStates, ok := right[label]
		if !ok {
			return false
		}
		leftKeys := stateKeys(leftStates)
		rightKeys := stateKeys(rightStates)
		if len(leftKeys) != len(rightKeys) {
			return false
		}
		for index := range leftKeys {
			if leftKeys[index] != rightKeys[index] {
				return false
			}
		}
	}
	return true
}

func stateKeys(states []state) []string {
	keys := make([]string, 0, len(states))
	for _, current := range states {
		keys = append(keys, stateKey(current))
	}
	sort.Strings(keys)
	return keys
}

func blockLabelNames(stmts []ast.Stmt) map[string]bool {
	labels := make(map[string]bool)
	for _, stmt := range stmts {
		labeled, ok := stmt.(*ast.LabeledStmt)
		if !ok || labeled == nil || labeled.Label == nil {
			continue
		}
		labels[labeled.Label.Name] = true
	}
	return labels
}

func (c *checker) analyzeFuncBody(body *ast.BlockStmt, states []state, concurrent bool) flowResult {
	if body == nil {
		return flowResult{normal: states}
	}
	result := c.analyzeBlock(body.List, states, concurrent)
	result.normal = c.executeDefers(result.normal, concurrent)
	result.returns = c.executeDefers(result.returns, concurrent)
	return result
}

func (c *checker) analyzeFuncLitExit(lit *ast.FuncLit, states []state, concurrent bool, inherit bool) []state {
	if lit == nil || lit.Body == nil {
		return states
	}
	if c.activeFuncLits == nil {
		c.activeFuncLits = make(map[*ast.FuncLit]bool)
	}
	if c.activeFuncLits[lit] {
		return recursiveEdgeStates(states)
	}
	c.activeFuncLits[lit] = true
	defer delete(c.activeFuncLits, lit)

	if !inherit {
		result := c.analyzeFuncBody(lit.Body, initialStates(), concurrent)
		return mergeStates(result.normal, result.returns)
	}

	var out []state
	for _, caller := range states {
		callerDefers := append([]*ast.CallExpr(nil), caller.defers...)
		initial := caller.clone()
		initial.defers = nil
		result := c.analyzeFuncBody(lit.Body, []state{initial}, concurrent)
		exits := mergeStates(result.normal, result.returns)
		for _, exit := range exits {
			restored := exit.clone()
			restored.defers = append([]*ast.CallExpr(nil), callerDefers...)
			out = append(out, restored)
		}
	}
	return dedupeStates(out)
}

func (c *checker) executeDefers(states []state, concurrent bool) []state {
	var out []state
	for _, current := range states {
		out = append(out, c.executeDeferStack(current.clone(), len(current.defers)-1, concurrent)...)
	}
	return dedupeStates(out)
}

func (c *checker) executeDeferStack(current state, index int, concurrent bool) []state {
	if index < 0 {
		current.defers = nil
		return []state{current}
	}
	call := current.defers[index]
	if call == nil {
		return c.executeDeferStack(current, index-1, concurrent)
	}
	if lit, ok := unparen(call.Fun).(*ast.FuncLit); ok {
		base := current.clone()
		base.defers = nil
		exits := c.analyzeFuncLitExit(lit, []state{base}, concurrent, true)
		var out []state
		for _, exit := range exits {
			exit.defers = append([]*ast.CallExpr(nil), current.defers...)
			out = append(out, c.executeDeferStack(exit, index-1, concurrent)...)
		}
		return out
	}
	if lits := c.boundFuncLits(call.Fun); len(lits) > 0 {
		base := current.clone()
		base.defers = nil
		var out []state
		for _, lit := range lits {
			exits := c.analyzeFuncLitExit(lit, []state{base}, concurrent, true)
			for _, exit := range exits {
				exit.defers = append([]*ast.CallExpr(nil), current.defers...)
				out = append(out, c.executeDeferStack(exit, index-1, concurrent)...)
			}
		}
		return out
	}
	if c.isServerStreamSendCall(call) {
		c.checkSendCall(call, []state{current}, concurrent)
		return c.executeDeferStack(current, index-1, concurrent)
	}
	if op, ok := syncMutexOp(call, c.pass.TypesInfo); ok {
		current = c.applyMutexOpToState(current, call, op)
	}
	return c.executeDeferStack(current, index-1, concurrent)
}

func (c *checker) analyzeExpr(expr ast.Expr, states []state, concurrent bool) []state {
	if expr == nil || len(states) == 0 {
		return states
	}
	switch typed := expr.(type) {
	case *ast.CallExpr:
		return c.analyzeCall(typed, states, concurrent)
	case *ast.ParenExpr:
		return c.analyzeExpr(typed.X, states, concurrent)
	case *ast.SelectorExpr:
		return c.analyzeExpr(typed.X, states, concurrent)
	case *ast.IndexExpr:
		states = c.analyzeExpr(typed.X, states, concurrent)
		return c.analyzeExpr(typed.Index, states, concurrent)
	case *ast.IndexListExpr:
		states = c.analyzeExpr(typed.X, states, concurrent)
		for _, index := range typed.Indices {
			states = c.analyzeExpr(index, states, concurrent)
		}
		return states
	case *ast.SliceExpr:
		states = c.analyzeExpr(typed.X, states, concurrent)
		states = c.analyzeExpr(typed.Low, states, concurrent)
		states = c.analyzeExpr(typed.High, states, concurrent)
		return c.analyzeExpr(typed.Max, states, concurrent)
	case *ast.TypeAssertExpr:
		return c.analyzeExpr(typed.X, states, concurrent)
	case *ast.StarExpr:
		return c.analyzeExpr(typed.X, states, concurrent)
	case *ast.UnaryExpr:
		return c.analyzeExpr(typed.X, states, concurrent)
	case *ast.BinaryExpr:
		states = c.analyzeExpr(typed.X, states, concurrent)
		return c.analyzeExpr(typed.Y, states, concurrent)
	case *ast.KeyValueExpr:
		states = c.analyzeExpr(typed.Key, states, concurrent)
		return c.analyzeExpr(typed.Value, states, concurrent)
	case *ast.CompositeLit:
		for _, element := range typed.Elts {
			states = c.analyzeExpr(element, states, concurrent)
		}
		return states
	case *ast.Ellipsis:
		return c.analyzeExpr(typed.Elt, states, concurrent)
	default:
		return states
	}
}

func (c *checker) analyzeCall(call *ast.CallExpr, states []state, concurrent bool) []state {
	if call == nil || len(states) == 0 {
		return states
	}
	fun := unparen(call.Fun)
	states = c.analyzeCallee(fun, states, concurrent)
	states = c.analyzeCallArgs(call, states, concurrent)
	if lit, ok := fun.(*ast.FuncLit); ok {
		return c.analyzeFuncLitExit(lit, states, concurrent, true)
	}
	if lits := c.boundFuncLits(fun); len(lits) > 0 {
		var exits []state
		for _, lit := range lits {
			exits = append(exits, c.analyzeFuncLitExit(lit, states, concurrent, true)...)
		}
		return dedupeStates(exits)
	}
	return c.executeCall(call, states, concurrent)
}

func (c *checker) analyzeCallee(fun ast.Expr, states []state, concurrent bool) []state {
	fun = unparen(fun)
	switch typed := fun.(type) {
	case *ast.FuncLit:
		return states
	case *ast.SelectorExpr:
		return c.analyzeExpr(typed.X, states, concurrent)
	case *ast.IndexExpr:
		states = c.analyzeExpr(typed.X, states, concurrent)
		return c.analyzeExpr(typed.Index, states, concurrent)
	case *ast.IndexListExpr:
		states = c.analyzeExpr(typed.X, states, concurrent)
		for _, index := range typed.Indices {
			states = c.analyzeExpr(index, states, concurrent)
		}
		return states
	case *ast.StarExpr:
		return c.analyzeExpr(typed.X, states, concurrent)
	default:
		return c.analyzeExpr(fun, states, concurrent)
	}
}

func (c *checker) analyzeCallArgs(call *ast.CallExpr, states []state, concurrent bool) []state {
	for _, arg := range call.Args {
		if lit, ok := unparen(arg).(*ast.FuncLit); ok {
			c.analyzeFuncLitExit(lit, states, true, false)
			continue
		}
		if lits := c.boundFuncLits(arg); len(lits) > 0 {
			for _, lit := range lits {
				c.analyzeFuncLitExit(lit, states, true, false)
			}
			continue
		}
		states = c.analyzeExpr(arg, states, concurrent)
	}
	return states
}

func (c *checker) analyzeCallOperands(call *ast.CallExpr, states []state, concurrent bool) []state {
	if call == nil || len(states) == 0 {
		return states
	}
	states = c.analyzeCallee(unparen(call.Fun), states, concurrent)
	return c.analyzeCallArgs(call, states, concurrent)
}

func (c *checker) executeCall(call *ast.CallExpr, states []state, concurrent bool) []state {
	if c.isServerStreamSendCall(call) {
		c.checkSendCall(call, states, concurrent)
		return states
	}
	if op, ok := syncMutexOp(call, c.pass.TypesInfo); ok {
		return c.applyMutexOp(call, states, op)
	}
	return states
}

func (c *checker) checkSendCall(call *ast.CallExpr, states []state, concurrent bool) {
	if !concurrent || len(states) == 0 {
		return
	}
	if anyUnlocked(states) {
		c.reportSendCall(call)
	}
}

func (c *checker) applyMutexOp(call *ast.CallExpr, states []state, op mutexOp) []state {
	out := make([]state, 0, len(states))
	for _, current := range states {
		out = append(out, c.applyMutexOpToState(current, call, op))
	}
	return dedupeStates(out)
}

func (c *checker) applyMutexOpToState(current state, call *ast.CallExpr, op mutexOp) state {
	key := lockKeyForCall(call, c.pass.TypesInfo, c.aliases)
	if key == "" {
		key = fmt.Sprintf("unstable:%d", call.Pos())
	}
	next := current.clone()
	if op.acquire {
		next.locks[key] = true
	} else {
		delete(next.locks, key)
	}
	return next
}

func appendDefer(states []state, call *ast.CallExpr) []state {
	out := make([]state, len(states))
	for index, current := range states {
		next := current.clone()
		next.defers = append(next.defers, call)
		out[index] = next
	}
	return out
}

func (c *checker) analyzeBlock(stmts []ast.Stmt, states []state, concurrent bool) flowResult {
	var seed map[string][]state
	var result flowResult
	for pass := 0; pass < maxGotoPasses; pass++ {
		result = c.analyzeBlockPass(stmts, states, concurrent, seed)
		labels := blockLabelNames(stmts)
		nextSeed := make(map[string][]state)
		for label, gotos := range result.gotos {
			if labels[label] {
				nextSeed[label] = append(nextSeed[label], cloneStates(gotos)...)
			}
		}
		if len(nextSeed) == 0 || gotoMapsEqual(seed, nextSeed) {
			break
		}
		seed = nextSeed
	}
	return result
}

func (c *checker) analyzeBlockPass(stmts []ast.Stmt, states []state, concurrent bool, seed map[string][]state) flowResult {
	pending := cloneGotoMap(seed)
	if pending == nil {
		pending = make(map[string][]state)
	}
	current := cloneStates(states)
	var result flowResult
	for _, stmt := range stmts {
		if labeled, ok := stmt.(*ast.LabeledStmt); ok && labeled.Label != nil {
			if gotos := pending[labeled.Label.Name]; len(gotos) > 0 {
				current = mergeStates(current, gotos)
				delete(pending, labeled.Label.Name)
			}
		}
		if len(current) == 0 {
			continue
		}
		res := c.analyzeStmt(stmt, current, concurrent)
		result.absorb(res)
		for label, gotos := range res.gotos {
			pending[label] = append(pending[label], cloneStates(gotos)...)
		}
		current = res.normal
	}
	result.normal = current
	result.gotos = pending
	return result
}

func (c *checker) analyzeStmt(stmt ast.Stmt, states []state, concurrent bool) flowResult {
	if stmt == nil || len(states) == 0 {
		return flowResult{normal: states}
	}
	switch typed := stmt.(type) {
	case *ast.BlockStmt:
		return c.analyzeBlock(typed.List, states, concurrent)
	case *ast.ExprStmt:
		return c.analyzeExprStmt(typed, states, concurrent)
	case *ast.AssignStmt:
		return c.analyzeAssignStmt(typed, states, concurrent)
	case *ast.DeclStmt:
		return c.analyzeDeclStmt(typed, states, concurrent)
	case *ast.ReturnStmt:
		return c.analyzeReturnStmt(typed, states, concurrent)
	case *ast.IfStmt:
		return c.analyzeIfStmt(typed, states, concurrent)
	case *ast.ForStmt:
		return c.analyzeForStmt(typed, states, concurrent, "")
	case *ast.RangeStmt:
		return c.analyzeRangeStmt(typed, states, concurrent, "")
	case *ast.SwitchStmt:
		return c.analyzeSwitchStmt(typed, states, concurrent, "")
	case *ast.TypeSwitchStmt:
		return c.analyzeTypeSwitchStmt(typed, states, concurrent, "")
	case *ast.SelectStmt:
		return c.analyzeSelectStmt(typed, states, concurrent, "")
	case *ast.BranchStmt:
		return c.analyzeBranchStmt(typed, states)
	case *ast.LabeledStmt:
		return c.analyzeLabeledStmt(typed, states, concurrent)
	case *ast.DeferStmt:
		return c.analyzeDeferStmt(typed, states, concurrent)
	case *ast.GoStmt:
		return c.analyzeGoStmt(typed, states, concurrent)
	case *ast.SendStmt:
		states = c.analyzeExpr(typed.Chan, states, concurrent)
		states = c.analyzeExpr(typed.Value, states, concurrent)
		return flowResult{normal: states}
	case *ast.IncDecStmt:
		states = c.analyzeExpr(typed.X, states, concurrent)
		return flowResult{normal: states}
	default:
		return flowResult{normal: states}
	}
}

func (c *checker) analyzeExprStmt(stmt *ast.ExprStmt, states []state, concurrent bool) flowResult {
	if stmt == nil {
		return flowResult{normal: states}
	}
	states = c.analyzeExpr(stmt.X, states, concurrent)
	if call, ok := unparen(stmt.X).(*ast.CallExpr); ok && c.isBuiltinPanicCall(call) {
		c.executeDefers(states, concurrent)
		return flowResult{}
	}
	return flowResult{normal: states}
}

func (c *checker) isBuiltinPanicCall(call *ast.CallExpr) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return false
	}
	ident, ok := unparen(call.Fun).(*ast.Ident)
	if !ok || ident == nil {
		return false
	}
	builtin, ok := c.pass.TypesInfo.Uses[ident].(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == "panic"
}

func (c *checker) analyzeAssignStmt(stmt *ast.AssignStmt, states []state, concurrent bool) flowResult {
	if stmt == nil {
		return flowResult{normal: states}
	}
	for _, left := range stmt.Lhs {
		states = c.analyzeExpr(left, states, concurrent)
	}
	for _, right := range stmt.Rhs {
		states = c.analyzeExpr(right, states, concurrent)
	}
	return flowResult{normal: states}
}

func (c *checker) analyzeDeclStmt(stmt *ast.DeclStmt, states []state, concurrent bool) flowResult {
	if stmt == nil {
		return flowResult{normal: states}
	}
	decl, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || decl == nil || decl.Tok != token.VAR {
		return flowResult{normal: states}
	}
	for _, spec := range decl.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		for _, value := range valueSpec.Values {
			states = c.analyzeExpr(value, states, concurrent)
		}
	}
	return flowResult{normal: states}
}

func (c *checker) analyzeReturnStmt(stmt *ast.ReturnStmt, states []state, concurrent bool) flowResult {
	if stmt != nil {
		for _, result := range stmt.Results {
			states = c.analyzeExpr(result, states, concurrent)
		}
	}
	return flowResult{returns: states}
}

func (c *checker) analyzeIfStmt(stmt *ast.IfStmt, states []state, concurrent bool) flowResult {
	if stmt == nil {
		return flowResult{normal: states}
	}
	current := cloneStates(states)
	if stmt.Init != nil {
		initResult := c.analyzeStmt(stmt.Init, current, concurrent)
		current = initResult.normal
	}
	current = c.analyzeExpr(stmt.Cond, current, concurrent)
	thenResult := c.analyzeBlock(stmt.Body.List, cloneStates(current), concurrent)
	var elseResult flowResult
	if stmt.Else != nil {
		elseResult = c.analyzeStmt(stmt.Else, cloneStates(current), concurrent)
	} else {
		elseResult = flowResult{normal: cloneStates(current)}
	}
	out := flowResult{normal: mergeStates(thenResult.normal, elseResult.normal)}
	out.absorb(thenResult)
	out.absorb(elseResult)
	return out
}

func (c *checker) analyzeLabeledStmt(stmt *ast.LabeledStmt, states []state, concurrent bool) flowResult {
	if stmt == nil || stmt.Stmt == nil {
		return flowResult{normal: states}
	}
	label := ""
	if stmt.Label != nil {
		label = stmt.Label.Name
	}
	var result flowResult
	switch inner := stmt.Stmt.(type) {
	case *ast.ForStmt:
		result = c.analyzeForStmt(inner, states, concurrent, label)
	case *ast.RangeStmt:
		result = c.analyzeRangeStmt(inner, states, concurrent, label)
	case *ast.SwitchStmt:
		result = c.analyzeSwitchStmt(inner, states, concurrent, label)
	case *ast.TypeSwitchStmt:
		result = c.analyzeTypeSwitchStmt(inner, states, concurrent, label)
	case *ast.SelectStmt:
		result = c.analyzeSelectStmt(inner, states, concurrent, label)
	default:
		result = c.analyzeStmt(inner, states, concurrent)
	}
	if label != "" {
		if breaks := result.labeledBreaks[label]; len(breaks) > 0 {
			result.normal = mergeStates(result.normal, breaks)
			delete(result.labeledBreaks, label)
		}
		delete(result.labeledContinues, label)
	}
	return result
}

func (c *checker) analyzeBranchStmt(stmt *ast.BranchStmt, states []state) flowResult {
	if stmt == nil {
		return flowResult{normal: states}
	}
	cloned := cloneStates(states)
	switch stmt.Tok {
	case token.BREAK:
		if stmt.Label != nil {
			return flowResult{labeledBreaks: map[string][]state{stmt.Label.Name: cloned}}
		}
		return flowResult{breaks: cloned}
	case token.CONTINUE:
		if stmt.Label != nil {
			return flowResult{labeledContinues: map[string][]state{stmt.Label.Name: cloned}}
		}
		return flowResult{continues: cloned}
	case token.GOTO:
		if stmt.Label != nil {
			return flowResult{gotos: map[string][]state{stmt.Label.Name: cloned}}
		}
		return flowResult{}
	case token.FALLTHROUGH:
		return flowResult{normal: cloned}
	default:
		return flowResult{normal: cloned}
	}
}

func (c *checker) analyzeDeferStmt(stmt *ast.DeferStmt, states []state, concurrent bool) flowResult {
	if stmt == nil || stmt.Call == nil {
		return flowResult{normal: states}
	}
	states = c.analyzeCallOperands(stmt.Call, states, concurrent)
	return flowResult{normal: appendDefer(states, stmt.Call)}
}

func (c *checker) analyzeGoStmt(stmt *ast.GoStmt, states []state, concurrent bool) flowResult {
	if stmt == nil || stmt.Call == nil {
		return flowResult{normal: states}
	}
	call := stmt.Call
	fun := unparen(call.Fun)
	states = c.analyzeCallee(fun, states, concurrent)
	states = c.analyzeCallArgs(call, states, concurrent)
	if lit, ok := fun.(*ast.FuncLit); ok {
		c.analyzeFuncLitExit(lit, states, true, false)
		return flowResult{normal: states}
	}
	if lits := c.boundFuncLits(fun); len(lits) > 0 {
		for _, lit := range lits {
			c.analyzeFuncLitExit(lit, states, true, false)
		}
		return flowResult{normal: states}
	}
	if c.isServerStreamSendCall(call) {
		c.checkSendCall(call, initialStates(), true)
	}
	return flowResult{normal: states}
}

func (c *checker) analyzeForStmt(stmt *ast.ForStmt, states []state, concurrent bool, label string) flowResult {
	if stmt == nil {
		return flowResult{normal: states}
	}
	current := cloneStates(states)
	var result flowResult
	if stmt.Init != nil {
		initResult := c.analyzeStmt(stmt.Init, current, concurrent)
		current = initResult.normal
		result.absorb(initResult)
	}
	entry := cloneStates(current)
	var exits []state
	for iteration := 0; iteration < maxLoopIterations && len(entry) > 0; iteration++ {
		bodyEntry := cloneStates(entry)
		if stmt.Cond != nil {
			bodyEntry = c.analyzeExpr(stmt.Cond, bodyEntry, concurrent)
			exits = append(exits, cloneStates(bodyEntry)...)
		}
		bodyResult := c.analyzeBlock(stmt.Body.List, bodyEntry, concurrent)
		result.returns = append(result.returns, bodyResult.returns...)
		appendLabeledMaps(&result.labeledBreaks, bodyResult.labeledBreaks)
		appendLabeledMaps(&result.labeledContinues, bodyResult.labeledContinues)
		result.gotos = mergeGotoMaps(result.gotos, bodyResult.gotos)
		exits = append(exits, bodyResult.breaks...)
		if label != "" {
			if breaks := bodyResult.labeledBreaks[label]; len(breaks) > 0 {
				exits = append(exits, breaks...)
				delete(result.labeledBreaks, label)
			}
		}
		next := mergeStates(bodyResult.normal, bodyResult.continues)
		if label != "" {
			if continues := bodyResult.labeledContinues[label]; len(continues) > 0 {
				next = mergeStates(next, continues)
				delete(result.labeledContinues, label)
			}
		}
		if stmt.Post != nil && len(next) > 0 {
			postResult := c.analyzeStmt(stmt.Post, next, concurrent)
			next = postResult.normal
		}
		if len(next) == 0 || sameLockStates(entry, next) {
			break
		}
		entry = next
	}
	result.normal = dedupeStates(exits)
	return result
}

func (c *checker) analyzeRangeStmt(stmt *ast.RangeStmt, states []state, concurrent bool, label string) flowResult {
	if stmt == nil {
		return flowResult{normal: states}
	}
	current := cloneStates(states)
	current = c.analyzeExpr(stmt.X, current, concurrent)
	current = c.analyzeExpr(stmt.Key, current, concurrent)
	current = c.analyzeExpr(stmt.Value, current, concurrent)
	spec := c.rangeIterationSpec(stmt.X)
	if spec.exact() && spec.max == 0 {
		return flowResult{normal: current}
	}
	body := rangeBodyStatements(stmt.Body)
	entry := cloneStates(current)
	var result flowResult
	var exits []state
	if spec.zeroFeasible() {
		exits = append(exits, cloneStates(current)...)
	}
	limit := rangeIterationLimit(spec)
	var lastNext []state
	for iteration := 0; iteration < limit && len(entry) > 0; iteration++ {
		bodyResult := c.analyzeBlock(body, cloneStates(entry), concurrent)
		next := c.consumeRangeIteration(&result, &exits, bodyResult, label)
		lastNext = cloneStates(next)
		finalKnownIteration := spec.exact() && int64(iteration+1) == spec.max
		if !spec.exact() || finalKnownIteration {
			exits = append(exits, cloneStates(next)...)
		}
		if len(next) == 0 || sameLockStates(entry, next) {
			if !finalKnownIteration && len(next) > 0 {
				exits = append(exits, cloneStates(next)...)
			}
			break
		}
		entry = next
	}
	if spec.exact() && spec.max > int64(limit) && len(lastNext) > 0 {
		exits = append(exits, cloneStates(lastNext)...)
	}
	result.normal = dedupeStates(exits)
	return result
}

func rangeBodyStatements(body *ast.BlockStmt) []ast.Stmt {
	if body == nil {
		return nil
	}
	return body.List
}

func rangeIterationLimit(spec rangeIterationSpec) int {
	if spec.exact() && spec.max < int64(maxLoopIterations) {
		return int(spec.max)
	}
	return maxLoopIterations
}

func (c *checker) consumeRangeIteration(result *flowResult, exits *[]state, bodyResult flowResult, label string) []state {
	result.returns = append(result.returns, bodyResult.returns...)
	appendLabeledMaps(&result.labeledBreaks, bodyResult.labeledBreaks)
	appendLabeledMaps(&result.labeledContinues, bodyResult.labeledContinues)
	result.gotos = mergeGotoMaps(result.gotos, bodyResult.gotos)
	*exits = append(*exits, bodyResult.breaks...)
	if label != "" {
		if breaks := bodyResult.labeledBreaks[label]; len(breaks) > 0 {
			*exits = append(*exits, breaks...)
			delete(result.labeledBreaks, label)
		}
	}
	next := mergeStates(bodyResult.normal, bodyResult.continues)
	if label != "" {
		if continues := bodyResult.labeledContinues[label]; len(continues) > 0 {
			next = mergeStates(next, continues)
			delete(result.labeledContinues, label)
		}
	}
	return next
}

type rangeIterationSpec struct {
	min int64
	max int64
}

func (spec rangeIterationSpec) zeroFeasible() bool {
	return spec.min == 0
}

func (spec rangeIterationSpec) exact() bool {
	return spec.max >= 0
}

func exactRangeSpec(length int64) rangeIterationSpec {
	if length <= 0 {
		return rangeIterationSpec{min: 0, max: 0}
	}
	return rangeIterationSpec{min: length, max: length}
}

func (c *checker) rangeIterationSpec(expr ast.Expr) rangeIterationSpec {
	unknown := rangeIterationSpec{min: 0, max: -1}
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return unknown
	}
	expr = unparen(expr)
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil {
		if spec, ok := rangeSpecFromConstant(tv.Value); ok {
			return spec
		}
	}
	if spec, ok := rangeTypeSpec(c.pass.TypesInfo.TypeOf(expr), expr); ok {
		return spec
	}
	if spec, ok := rangeASTArraySpec(expr); ok {
		return spec
	}
	return unknown
}

func rangeTypeSpec(typ types.Type, expr ast.Expr) (rangeIterationSpec, bool) {
	typ = dereferenceType(typ)
	if typ == nil {
		return rangeIterationSpec{}, false
	}
	switch underlying := typ.Underlying().(type) {
	case *types.Array:
		return exactRangeSpec(underlying.Len()), true
	case *types.Slice, *types.Map:
		lit, ok := expr.(*ast.CompositeLit)
		if !ok || lit == nil {
			return rangeIterationSpec{}, false
		}
		return exactRangeSpec(int64(len(lit.Elts))), true
	case *types.Basic:
		return rangeStringLiteralSpec(underlying, expr)
	default:
		return rangeIterationSpec{}, false
	}
}

func rangeStringLiteralSpec(basic *types.Basic, expr ast.Expr) (rangeIterationSpec, bool) {
	if basic == nil || basic.Info()&types.IsString == 0 {
		return rangeIterationSpec{}, false
	}
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit == nil || lit.Kind != token.STRING {
		return rangeIterationSpec{}, false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return rangeIterationSpec{}, false
	}
	if value == "" {
		return rangeIterationSpec{min: 0, max: 0}, true
	}
	return rangeIterationSpec{min: 1, max: -1}, true
}

func rangeASTArraySpec(expr ast.Expr) (rangeIterationSpec, bool) {
	lit, ok := expr.(*ast.CompositeLit)
	if !ok || lit == nil {
		return rangeIterationSpec{}, false
	}
	array, ok := lit.Type.(*ast.ArrayType)
	if !ok || array == nil || array.Len == nil {
		return rangeIterationSpec{}, false
	}
	length, ok := astArrayLength(array.Len, lit.Elts)
	if !ok {
		return rangeIterationSpec{}, false
	}
	return exactRangeSpec(length), true
}

func rangeSpecFromConstant(value constant.Value) (rangeIterationSpec, bool) {
	if value == nil {
		return rangeIterationSpec{}, false
	}
	switch value.Kind() {
	case constant.Int:
		if constant.Sign(value) <= 0 {
			return rangeIterationSpec{min: 0, max: 0}, true
		}
		if length, ok := constant.Int64Val(value); ok {
			return exactRangeSpec(length), true
		}
		return rangeIterationSpec{min: 1, max: -1}, true
	case constant.String:
		if constant.StringVal(value) == "" {
			return rangeIterationSpec{min: 0, max: 0}, true
		}
		return rangeIterationSpec{min: 1, max: -1}, true
	default:
		return rangeIterationSpec{}, false
	}
}

func astArrayLength(expr ast.Expr, elts []ast.Expr) (int64, bool) {
	switch typed := unparen(expr).(type) {
	case *ast.BasicLit:
		if typed == nil || typed.Kind != token.INT {
			return 0, false
		}
		value, err := strconv.ParseInt(typed.Value, 0, 64)
		return value, err == nil
	case *ast.Ellipsis:
		return int64(len(elts)), true
	default:
		return 0, false
	}
}

func (c *checker) analyzeSwitchStmt(stmt *ast.SwitchStmt, states []state, concurrent bool, label string) flowResult {
	if stmt == nil {
		return flowResult{normal: states}
	}
	current := cloneStates(states)
	if stmt.Init != nil {
		current = c.analyzeStmt(stmt.Init, current, concurrent).normal
	}
	current = c.analyzeExpr(stmt.Tag, current, concurrent)
	if stmt.Body == nil {
		return flowResult{normal: current}
	}
	return c.analyzeCaseClauses(stmt.Body.List, current, concurrent, label, true)
}

func (c *checker) analyzeTypeSwitchStmt(stmt *ast.TypeSwitchStmt, states []state, concurrent bool, label string) flowResult {
	if stmt == nil {
		return flowResult{normal: states}
	}
	current := cloneStates(states)
	if stmt.Init != nil {
		current = c.analyzeStmt(stmt.Init, current, concurrent).normal
	}
	if stmt.Assign != nil {
		current = c.analyzeStmt(stmt.Assign, current, concurrent).normal
	}
	if stmt.Body == nil {
		return flowResult{normal: current}
	}
	return c.analyzeCaseClauses(stmt.Body.List, current, concurrent, label, false)
}

func (c *checker) analyzeCaseClauses(items []ast.Stmt, states []state, concurrent bool, label string, analyzeExprs bool) flowResult {
	var clauses []*ast.CaseClause
	for _, item := range items {
		clause, ok := item.(*ast.CaseClause)
		if ok && clause != nil {
			clauses = append(clauses, clause)
		}
	}
	if len(clauses) == 0 {
		return flowResult{normal: states}
	}
	hasDefault := false
	matchStates := cloneStates(states)
	for _, clause := range clauses {
		if len(clause.List) == 0 {
			hasDefault = true
			continue
		}
		if analyzeExprs {
			for _, expr := range clause.List {
				matchStates = c.analyzeExpr(expr, matchStates, concurrent)
			}
		}
	}
	var result flowResult
	var exits []state
	var fallthroughStates []state
	for _, clause := range clauses {
		entry := cloneStates(matchStates)
		if len(fallthroughStates) > 0 {
			entry = mergeStates(entry, fallthroughStates)
			fallthroughStates = nil
		}
		body, hasFallthrough := splitFallthrough(clause.Body)
		clauseResult := c.analyzeBlock(body, entry, concurrent)
		result.returns = append(result.returns, clauseResult.returns...)
		result.continues = append(result.continues, clauseResult.continues...)
		appendLabeledMaps(&result.labeledBreaks, clauseResult.labeledBreaks)
		appendLabeledMaps(&result.labeledContinues, clauseResult.labeledContinues)
		result.gotos = mergeGotoMaps(result.gotos, clauseResult.gotos)
		exits = append(exits, clauseResult.breaks...)
		if label != "" {
			if breaks := clauseResult.labeledBreaks[label]; len(breaks) > 0 {
				exits = append(exits, breaks...)
				delete(result.labeledBreaks, label)
			}
		}
		if hasFallthrough {
			fallthroughStates = clauseResult.normal
		} else {
			exits = append(exits, clauseResult.normal...)
		}
	}
	if len(fallthroughStates) > 0 {
		exits = append(exits, fallthroughStates...)
	}
	if !hasDefault {
		exits = append(exits, cloneStates(matchStates)...)
	}
	result.normal = dedupeStates(exits)
	return result
}

func splitFallthrough(body []ast.Stmt) ([]ast.Stmt, bool) {
	end := len(body)
	for end > 0 {
		if _, ok := body[end-1].(*ast.EmptyStmt); !ok {
			break
		}
		end--
	}
	if end == 0 {
		return body, false
	}
	branch, ok := body[end-1].(*ast.BranchStmt)
	if !ok || branch == nil || branch.Tok != token.FALLTHROUGH {
		return body, false
	}
	return body[:end-1], true
}

func (c *checker) analyzeSelectStmt(stmt *ast.SelectStmt, states []state, concurrent bool, label string) flowResult {
	if stmt == nil || stmt.Body == nil {
		return flowResult{normal: states}
	}
	var result flowResult
	var exits []state
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		entry := cloneStates(states)
		if clause.Comm != nil {
			entry = c.analyzeStmt(clause.Comm, entry, concurrent).normal
		}
		bodyResult := c.analyzeBlock(clause.Body, entry, concurrent)
		result.returns = append(result.returns, bodyResult.returns...)
		result.continues = append(result.continues, bodyResult.continues...)
		appendLabeledMaps(&result.labeledBreaks, bodyResult.labeledBreaks)
		appendLabeledMaps(&result.labeledContinues, bodyResult.labeledContinues)
		result.gotos = mergeGotoMaps(result.gotos, bodyResult.gotos)
		exits = append(exits, bodyResult.breaks...)
		exits = append(exits, bodyResult.normal...)
		if label != "" {
			if breaks := bodyResult.labeledBreaks[label]; len(breaks) > 0 {
				exits = append(exits, breaks...)
				delete(result.labeledBreaks, label)
			}
		}
	}
	result.normal = dedupeStates(exits)
	return result
}
