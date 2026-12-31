package locked_method_without_lock

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

const (
	maxFlowStates     = 64
	maxLoopIterations = 16
)

type lockState struct {
	held map[string]bool
}

func newLockState() lockState {
	return lockState{held: make(map[string]bool)}
}

func (s lockState) clone() lockState {
	clone := lockState{held: make(map[string]bool, len(s.held))}
	for key, value := range s.held {
		if value {
			clone.held[key] = true
		}
	}
	return clone
}

func (s lockState) acquire(key string) lockState {
	clone := s.clone()
	if key != "" {
		clone.held[key] = true
	}
	return clone
}

func (s lockState) release(key string) lockState {
	clone := s.clone()
	if key != "" {
		delete(clone.held, key)
	}
	return clone
}

func (s lockState) holdsAny(keys []string) bool {
	for _, key := range keys {
		if s.held[key] {
			return true
		}
	}
	return false
}

func (s lockState) signature() string {
	keys := make([]string, 0, len(s.held))
	for key, value := range s.held {
		if value {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return strings.Join(keys, "\x00")
}

func dedupeStates(states []lockState) []lockState {
	if len(states) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(states))
	out := make([]lockState, 0, len(states))
	for _, state := range states {
		key := state.signature()
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, state.clone())
		if len(out) >= maxFlowStates {
			break
		}
	}
	return out
}

func mergeStates(groups ...[]lockState) []lockState {
	total := 0
	for _, group := range groups {
		total += len(group)
	}
	if total == 0 {
		return nil
	}
	combined := make([]lockState, 0, total)
	for _, group := range groups {
		combined = append(combined, group...)
	}
	return dedupeStates(combined)
}

func sameStateSets(left, right []lockState) bool {
	leftKeys := make([]string, 0, len(left))
	for _, state := range left {
		leftKeys = append(leftKeys, state.signature())
	}
	sort.Strings(leftKeys)
	rightKeys := make([]string, 0, len(right))
	for _, state := range right {
		rightKeys = append(rightKeys, state.signature())
	}
	sort.Strings(rightKeys)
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

type flowResult struct {
	normal       []lockState
	returns      []lockState
	fallsThrough []lockState
	breaks       map[string][]lockState
	continues    map[string][]lockState
}

func (r *flowResult) absorbTerminated(other flowResult) {
	r.returns = append(r.returns, other.returns...)
	r.fallsThrough = append(r.fallsThrough, other.fallsThrough...)
	r.breaks = appendStateMap(r.breaks, other.breaks)
	r.continues = appendStateMap(r.continues, other.continues)
}

func appendStateMap(dst, src map[string][]lockState) map[string][]lockState {
	if len(src) == 0 {
		return dst
	}
	if dst == nil {
		dst = make(map[string][]lockState, len(src))
	}
	for label, states := range src {
		dst[label] = append(dst[label], states...)
	}
	return dst
}

func takeStates(states map[string][]lockState, label string) []lockState {
	if len(states) == 0 {
		return nil
	}
	taken := states[label]
	if len(taken) == 0 {
		return nil
	}
	delete(states, label)
	return dedupeStates(taken)
}

func (c *checker) analyzeBlock(statements []ast.Stmt, states []lockState) flowResult {
	normal := dedupeStates(states)
	result := flowResult{}
	for _, statement := range statements {
		if len(normal) == 0 {
			break
		}
		next := c.analyzeStmt(statement, normal, "")
		result.absorbTerminated(next)
		normal = next.normal
	}
	result.normal = normal
	return result
}

func (c *checker) analyzeStmt(stmt ast.Stmt, states []lockState, label string) flowResult {
	if stmt == nil || len(states) == 0 {
		return flowResult{normal: states}
	}
	switch typed := stmt.(type) {
	case *ast.BlockStmt:
		return c.analyzeBlock(typed.List, states)
	case *ast.LabeledStmt:
		result := c.analyzeStmt(typed.Stmt, states, typed.Label.Name)
		result.normal = mergeStates(result.normal, takeStates(result.breaks, typed.Label.Name))
		return result
	case *ast.ExprStmt:
		return flowResult{normal: c.walkExpr(typed.X, states)}
	case *ast.AssignStmt:
		return flowResult{normal: c.analyzeAssign(typed, states)}
	case *ast.DeclStmt:
		return flowResult{normal: c.analyzeDecl(typed, states)}
	case *ast.IncDecStmt:
		return flowResult{normal: c.walkExpr(typed.X, states)}
	case *ast.SendStmt:
		next := c.walkExpr(typed.Chan, states)
		next = c.walkExpr(typed.Value, next)
		return flowResult{normal: next}
	case *ast.DeferStmt:
		return flowResult{normal: c.analyzeCall(typed.Call, states, callDeferred)}
	case *ast.GoStmt:
		return flowResult{normal: c.analyzeCall(typed.Call, states, callGo)}
	case *ast.ReturnStmt:
		next := states
		for _, result := range typed.Results {
			next = c.walkExpr(result, next)
		}
		return flowResult{returns: next}
	case *ast.BranchStmt:
		return c.analyzeBranch(typed, states)
	case *ast.IfStmt:
		return c.analyzeIf(typed, states)
	case *ast.SwitchStmt:
		return c.analyzeSwitch(typed, states)
	case *ast.TypeSwitchStmt:
		return c.analyzeTypeSwitch(typed, states)
	case *ast.SelectStmt:
		return c.analyzeSelect(typed, states)
	case *ast.ForStmt:
		return c.analyzeFor(typed, states, label)
	case *ast.RangeStmt:
		return c.analyzeRange(typed, states, label)
	case *ast.EmptyStmt:
		return flowResult{normal: states}
	default:
		return flowResult{normal: states}
	}
}

func (c *checker) analyzeBranch(stmt *ast.BranchStmt, states []lockState) flowResult {
	var result flowResult
	switch stmt.Tok {
	case token.BREAK:
		label := ""
		if stmt.Label != nil {
			label = stmt.Label.Name
		}
		result.breaks = map[string][]lockState{label: states}
	case token.CONTINUE:
		label := ""
		if stmt.Label != nil {
			label = stmt.Label.Name
		}
		result.continues = map[string][]lockState{label: states}
	case token.FALLTHROUGH:
		result.fallsThrough = states
	default:
		// GOTO makes the remaining linear flow unreachable.
	}
	return result
}

func (c *checker) analyzeAssign(stmt *ast.AssignStmt, states []lockState) []lockState {
	next := states
	for _, left := range stmt.Lhs {
		next = c.walkExpr(left, next)
	}
	for _, right := range stmt.Rhs {
		next = c.walkExpr(right, next)
	}
	return next
}

func (c *checker) analyzeDecl(stmt *ast.DeclStmt, states []lockState) []lockState {
	decl, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || decl == nil {
		return states
	}
	next := states
	for _, spec := range decl.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		for _, value := range valueSpec.Values {
			next = c.walkExpr(value, next)
		}
	}
	return next
}

func (c *checker) analyzeIf(stmt *ast.IfStmt, states []lockState) flowResult {
	facts := make(map[types.Object]string)
	next := c.analyzeIfInit(stmt.Init, states, facts)
	trueStates, falseStates := c.evalCondition(stmt.Cond, next, facts)
	thenResult := c.analyzeBlock(stmt.Body.List, trueStates)

	var elseResult flowResult
	if stmt.Else != nil {
		elseResult = c.analyzeStmt(stmt.Else, falseStates, "")
	} else {
		elseResult.normal = falseStates
	}

	result := flowResult{normal: mergeStates(thenResult.normal, elseResult.normal)}
	result.absorbTerminated(thenResult)
	result.absorbTerminated(elseResult)
	return result
}

func (c *checker) analyzeIfInit(init ast.Stmt, states []lockState, facts map[types.Object]string) []lockState {
	if init == nil {
		return states
	}
	assign, ok := init.(*ast.AssignStmt)
	if ok && assign != nil && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 {
		call, isCall := unwrapParens(assign.Rhs[0]).(*ast.CallExpr)
		if isCall {
			action, isAction := c.lockActionForCall(call)
			if isAction && action.kind == lockActionTryAcquire {
				next := c.walkCallOperands(call, states)
				if ident, isIdent := unwrapParens(assign.Lhs[0]).(*ast.Ident); isIdent {
					object := c.pass.TypesInfo.Defs[ident]
					if object == nil {
						object = c.pass.TypesInfo.Uses[ident]
					}
					if object != nil {
						facts[object] = action.key
					}
				}
				return next
			}
		}
	}
	return c.analyzeSimpleStmt(init, states)
}

func (c *checker) analyzeSimpleStmt(stmt ast.Stmt, states []lockState) []lockState {
	switch typed := stmt.(type) {
	case *ast.ExprStmt:
		return c.walkExpr(typed.X, states)
	case *ast.AssignStmt:
		return c.analyzeAssign(typed, states)
	case *ast.DeclStmt:
		return c.analyzeDecl(typed, states)
	case *ast.IncDecStmt:
		return c.walkExpr(typed.X, states)
	case *ast.SendStmt:
		next := c.walkExpr(typed.Chan, states)
		return c.walkExpr(typed.Value, next)
	case *ast.EmptyStmt:
		return states
	default:
		return states
	}
}

func (c *checker) evalCondition(expr ast.Expr, states []lockState, facts map[types.Object]string) ([]lockState, []lockState) {
	if expr == nil {
		return states, states
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		object := c.pass.TypesInfo.Uses[typed]
		if object == nil {
			object = c.pass.TypesInfo.Defs[typed]
		}
		if constant, ok := object.(*types.Const); ok && constant.Pkg() == nil {
			switch constant.Name() {
			case "true":
				return dedupeStates(states), nil
			case "false":
				return nil, dedupeStates(states)
			}
		}
		if key, ok := facts[object]; ok {
			trueStates := make([]lockState, 0, len(states))
			for _, state := range states {
				trueStates = append(trueStates, state.acquire(key))
			}
			return dedupeStates(trueStates), dedupeStates(states)
		}
	case *ast.UnaryExpr:
		if typed.Op == token.NOT {
			trueStates, falseStates := c.evalCondition(typed.X, states, facts)
			return falseStates, trueStates
		}
	case *ast.BinaryExpr:
		switch typed.Op {
		case token.LAND:
			leftTrue, leftFalse := c.evalCondition(typed.X, states, facts)
			rightTrue, rightFalse := c.evalCondition(typed.Y, leftTrue, facts)
			return rightTrue, mergeStates(leftFalse, rightFalse)
		case token.LOR:
			leftTrue, leftFalse := c.evalCondition(typed.X, states, facts)
			rightTrue, rightFalse := c.evalCondition(typed.Y, leftFalse, facts)
			return mergeStates(leftTrue, rightTrue), rightFalse
		}
	case *ast.CallExpr:
		if action, ok := c.lockActionForCall(typed); ok && action.kind == lockActionTryAcquire {
			evaluated := c.walkCallOperands(typed, states)
			trueStates := make([]lockState, 0, len(evaluated))
			for _, state := range evaluated {
				trueStates = append(trueStates, state.acquire(action.key))
			}
			return dedupeStates(trueStates), evaluated
		}
	case *ast.BasicLit:
		if typed.Kind == token.INT {
			switch typed.Value {
			case "0":
				return nil, dedupeStates(states)
			case "1":
				return dedupeStates(states), nil
			}
		}
	}

	next := c.walkExpr(expr, states)
	return next, next
}

func (c *checker) analyzeSwitch(stmt *ast.SwitchStmt, states []lockState) flowResult {
	entry := c.analyzeSimpleStmt(stmt.Init, states)
	if stmt.Tag != nil {
		entry = c.walkExpr(stmt.Tag, entry)
	}
	entry = dedupeStates(entry)

	result := flowResult{}
	var exitStates []lockState
	var pending []lockState
	hasDefault := false
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if len(clause.List) == 0 {
			hasDefault = true
		}
		clauseStates := mergeStates(entry, pending)
		for _, condition := range clause.List {
			clauseStates = mergeStates(clauseStates, c.walkExpr(condition, entry))
		}
		bodyResult := c.analyzeBlock(clause.Body, clauseStates)
		result.absorbTerminated(bodyResult)
		exitStates = mergeStates(exitStates, bodyResult.normal)
		pending = dedupeStates(bodyResult.fallsThrough)
	}
	if !hasDefault {
		exitStates = mergeStates(exitStates, entry)
	}
	result.normal = mergeStates(exitStates, takeStates(result.breaks, ""))
	return result
}

func (c *checker) analyzeTypeSwitch(stmt *ast.TypeSwitchStmt, states []lockState) flowResult {
	entry := c.analyzeSimpleStmt(stmt.Init, states)
	if stmt.Assign != nil {
		entry = c.analyzeSimpleStmt(stmt.Assign, entry)
	}
	entry = dedupeStates(entry)

	result := flowResult{}
	var exitStates []lockState
	hasDefault := false
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if len(clause.List) == 0 {
			hasDefault = true
		}
		bodyResult := c.analyzeBlock(clause.Body, entry)
		result.absorbTerminated(bodyResult)
		exitStates = mergeStates(exitStates, bodyResult.normal)
	}
	if !hasDefault {
		exitStates = mergeStates(exitStates, entry)
	}
	result.normal = mergeStates(exitStates, takeStates(result.breaks, ""))
	return result
}

func (c *checker) analyzeSelect(stmt *ast.SelectStmt, states []lockState) flowResult {
	entry := dedupeStates(states)
	if len(stmt.Body.List) == 0 {
		return flowResult{}
	}
	result := flowResult{}
	var exitStates []lockState
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		clauseStates := entry
		if clause.Comm != nil {
			clauseStates = c.analyzeSimpleStmt(clause.Comm, entry)
		}
		bodyResult := c.analyzeBlock(clause.Body, clauseStates)
		result.absorbTerminated(bodyResult)
		exitStates = mergeStates(exitStates, bodyResult.normal)
	}
	result.normal = mergeStates(exitStates, takeStates(result.breaks, ""))
	return result
}

func (c *checker) analyzeFor(stmt *ast.ForStmt, states []lockState, label string) flowResult {
	entryBase := states
	if stmt.Init != nil {
		entryBase = c.analyzeSimpleStmt(stmt.Init, states)
	}
	entryBase = dedupeStates(entryBase)
	allEntries := entryBase
	result := flowResult{}
	var exits []lockState
	for iteration := 0; iteration < maxLoopIterations; iteration++ {
		bodyStates, conditionFalse := allEntries, []lockState(nil)
		if stmt.Cond != nil {
			bodyStates, conditionFalse = c.evalCondition(stmt.Cond, allEntries, nil)
		}
		bodyResult := c.analyzeBlock(stmt.Body.List, bodyStates)
		unlabeledBreaks := takeStates(bodyResult.breaks, "")
		unlabeledContinues := takeStates(bodyResult.continues, "")
		var labeledContinues []lockState
		if label != "" {
			labeledContinues = takeStates(bodyResult.continues, label)
		}
		result.absorbTerminated(bodyResult)

		exits = mergeStates(exits, conditionFalse, unlabeledBreaks)
		postStates := mergeStates(bodyResult.normal, unlabeledContinues, labeledContinues)
		if stmt.Post != nil {
			postStates = c.analyzeSimpleStmt(stmt.Post, postStates)
		}
		nextEntries := mergeStates(entryBase, postStates)
		if sameStateSets(nextEntries, allEntries) {
			break
		}
		allEntries = nextEntries
	}
	result.normal = dedupeStates(exits)
	return result
}

func (c *checker) analyzeRange(stmt *ast.RangeStmt, states []lockState, label string) flowResult {
	entryBase := dedupeStates(c.walkExpr(stmt.X, states))
	allEntries := entryBase
	result := flowResult{}
	exits := append([]lockState(nil), entryBase...)
	for iteration := 0; iteration < maxLoopIterations; iteration++ {
		bodyResult := c.analyzeBlock(stmt.Body.List, allEntries)
		unlabeledBreaks := takeStates(bodyResult.breaks, "")
		unlabeledContinues := takeStates(bodyResult.continues, "")
		var labeledContinues []lockState
		if label != "" {
			labeledContinues = takeStates(bodyResult.continues, label)
		}
		result.absorbTerminated(bodyResult)

		exits = mergeStates(exits, unlabeledBreaks, bodyResult.normal)
		nextEntries := mergeStates(entryBase, bodyResult.normal, unlabeledContinues, labeledContinues)
		if sameStateSets(nextEntries, allEntries) {
			break
		}
		allEntries = nextEntries
	}
	result.normal = dedupeStates(exits)
	return result
}

type callMode int

const (
	callImmediate callMode = iota
	callDeferred
	callGo
)

func (c *checker) analyzeCall(call *ast.CallExpr, states []lockState, mode callMode) []lockState {
	if call == nil || len(states) == 0 {
		return states
	}
	if lit, ok := unwrapParens(call.Fun).(*ast.FuncLit); ok {
		argsStates := states
		for _, arg := range call.Args {
			argsStates = c.walkExpr(arg, argsStates)
		}
		switch mode {
		case callImmediate:
			return c.analyzeInvokedFuncLit(lit, argsStates, true)
		case callDeferred:
			_ = c.analyzeInvokedFuncLit(lit, argsStates, true)
			return argsStates
		case callGo:
			c.analyzeConcurrentFuncLit(lit)
			return argsStates
		}
	}

	next := c.walkCallOperands(call, states)
	if receiver, fn, _, ok := c.selectedMethod(call); ok && receiver != nil {
		if method, exists := c.lockedMethods[fn]; exists {
			checkStates := next
			if mode == callGo {
				// A goroutine runs independently of the launcher: a lock held
				// only by the launching function does not protect the callee.
				checkStates = []lockState{newLockState()}
			}
			c.checkLockedCall(call, checkStates, method)
			return next
		}
	}
	action, ok := c.lockActionForCall(call)
	if !ok {
		return next
	}
	if mode != callImmediate {
		return next
	}
	switch action.kind {
	case lockActionAcquire:
		result := make([]lockState, 0, len(next))
		for _, state := range next {
			result = append(result, state.acquire(action.key))
		}
		return dedupeStates(result)
	case lockActionRelease:
		result := make([]lockState, 0, len(next))
		for _, state := range next {
			result = append(result, state.release(action.key))
		}
		return dedupeStates(result)
	case lockActionTryAcquire:
		held := make([]lockState, 0, len(next))
		for _, state := range next {
			held = append(held, state.acquire(action.key))
		}
		return mergeStates(next, held)
	default:
		return next
	}
}

func (c *checker) walkCallOperands(call *ast.CallExpr, states []lockState) []lockState {
	if call == nil || len(states) == 0 {
		return states
	}
	next := states
	if sel, ok := calleeSelector(call.Fun); ok && sel != nil {
		next = c.walkExpr(sel.X, next)
	} else {
		next = c.walkExpr(call.Fun, next)
	}
	for _, arg := range call.Args {
		next = c.walkExpr(arg, next)
	}
	return next
}

func (c *checker) walkExpr(expr ast.Expr, states []lockState) []lockState {
	if expr == nil || len(states) == 0 {
		return states
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.CallExpr:
		return c.analyzeCall(typed, states, callImmediate)
	case *ast.SelectorExpr:
		return c.walkExpr(typed.X, states)
	case *ast.IndexExpr:
		next := c.walkExpr(typed.X, states)
		return c.walkExpr(typed.Index, next)
	case *ast.IndexListExpr:
		next := c.walkExpr(typed.X, states)
		for _, index := range typed.Indices {
			next = c.walkExpr(index, next)
		}
		return next
	case *ast.SliceExpr:
		next := c.walkExpr(typed.X, states)
		next = c.walkExpr(typed.Low, next)
		next = c.walkExpr(typed.High, next)
		return c.walkExpr(typed.Max, next)
	case *ast.StarExpr:
		return c.walkExpr(typed.X, states)
	case *ast.UnaryExpr:
		return c.walkExpr(typed.X, states)
	case *ast.BinaryExpr:
		if typed.Op == token.LAND || typed.Op == token.LOR {
			trueStates, falseStates := c.evalCondition(typed, states, nil)
			return mergeStates(trueStates, falseStates)
		}
		next := c.walkExpr(typed.X, states)
		return c.walkExpr(typed.Y, next)
	case *ast.TypeAssertExpr:
		return c.walkExpr(typed.X, states)
	case *ast.CompositeLit:
		next := states
		for _, element := range typed.Elts {
			next = c.walkExpr(element, next)
		}
		return next
	case *ast.KeyValueExpr:
		next := c.walkExpr(typed.Key, states)
		return c.walkExpr(typed.Value, next)
	case *ast.Ellipsis:
		return c.walkExpr(typed.Elt, states)
	case *ast.FuncLit:
		// Non-invoked closures are analyzed only when invoked through a call
		// site that the surrounding flow can model.
		return states
	default:
		return states
	}
}
