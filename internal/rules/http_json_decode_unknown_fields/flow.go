package http_json_decode_unknown_fields

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

const maxLoopPasses = 4

type env struct {
	requestBodies   map[types.Object]bool
	decoders        map[types.Object]*decoderState
	concreteTargets map[types.Object]types.Type
}

func newEnv() *env {
	return &env{
		requestBodies:   make(map[types.Object]bool),
		decoders:        make(map[types.Object]*decoderState),
		concreteTargets: make(map[types.Object]types.Type),
	}
}

func (e *env) clone() *env {
	out := newEnv()
	if e == nil {
		return out
	}
	for obj, value := range e.requestBodies {
		if value {
			out.requestBodies[obj] = true
		}
	}
	for obj, target := range e.concreteTargets {
		if target != nil {
			out.concreteTargets[obj] = target
		}
	}
	copies := make(map[*decoderState]*decoderState, len(e.decoders))
	for obj, state := range e.decoders {
		if state == nil {
			continue
		}
		copied := copies[state]
		if copied == nil {
			copied = &decoderState{disallowUnknownFields: state.disallowUnknownFields}
			copies[state] = copied
		}
		out.decoders[obj] = copied
	}
	return out
}

func (e *env) snapshot() *env {
	out := newEnv()
	if e == nil {
		return out
	}
	for obj, value := range e.requestBodies {
		out.requestBodies[obj] = value
	}
	for obj, target := range e.concreteTargets {
		out.concreteTargets[obj] = target
	}
	for obj, state := range e.decoders {
		out.decoders[obj] = state
	}
	return out
}

func mergeEnvs(a, b *env) *env {
	if a == nil && b == nil {
		return nil
	}
	if a == nil {
		return b.clone()
	}
	if b == nil {
		return a.clone()
	}
	out := newEnv()
	for obj := range a.requestBodies {
		out.requestBodies[obj] = true
	}
	for obj := range b.requestBodies {
		out.requestBodies[obj] = true
	}
	for obj, target := range a.concreteTargets {
		if target != nil {
			out.concreteTargets[obj] = target
		}
	}
	for obj, target := range b.concreteTargets {
		if target == nil {
			continue
		}
		if _, exists := out.concreteTargets[obj]; !exists {
			out.concreteTargets[obj] = target
		}
	}
	type statePair struct {
		a *decoderState
		b *decoderState
	}
	merged := make(map[statePair]*decoderState)
	aCopies := make(map[*decoderState]*decoderState)
	bCopies := make(map[*decoderState]*decoderState)
	cloneState := func(state *decoderState, copies map[*decoderState]*decoderState) *decoderState {
		if copied := copies[state]; copied != nil {
			return copied
		}
		copied := &decoderState{disallowUnknownFields: state.disallowUnknownFields}
		copies[state] = copied
		return copied
	}
	for obj, stateA := range a.decoders {
		stateB := b.decoders[obj]
		if stateA == nil && stateB == nil {
			continue
		}
		if stateA == nil {
			out.decoders[obj] = cloneState(stateB, bCopies)
			continue
		}
		if stateB == nil {
			out.decoders[obj] = cloneState(stateA, aCopies)
			continue
		}
		pair := statePair{a: stateA, b: stateB}
		state := merged[pair]
		if state == nil {
			state = &decoderState{
				disallowUnknownFields: stateA.disallowUnknownFields && stateB.disallowUnknownFields,
			}
			merged[pair] = state
		}
		out.decoders[obj] = state
	}
	for obj, stateB := range b.decoders {
		if _, exists := a.decoders[obj]; exists || stateB == nil {
			continue
		}
		out.decoders[obj] = cloneState(stateB, bCopies)
	}
	return out
}

func mergeExitEnvs(envs ...*env) *env {
	var out *env
	for _, candidate := range envs {
		if candidate == nil {
			continue
		}
		if out == nil {
			out = candidate.clone()
			continue
		}
		out = mergeEnvs(out, candidate)
	}
	return out
}

func envEqual(a, b *env) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if !equalBoolMaps(a.requestBodies, b.requestBodies) {
		return false
	}
	if !equalTypeMaps(a.concreteTargets, b.concreteTargets) {
		return false
	}
	if !equalDecoderObjects(a.decoders, b.decoders) {
		return false
	}
	return equalDecoderSharing(a.decoders, b.decoders)
}

func equalBoolMaps(a, b map[types.Object]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for obj, value := range a {
		if b[obj] != value {
			return false
		}
	}
	return true
}

func equalTypeMaps(a, b map[types.Object]types.Type) bool {
	if len(a) != len(b) {
		return false
	}
	for obj, targetA := range a {
		targetB, ok := b[obj]
		if !ok || !types.Identical(targetA, targetB) {
			return false
		}
	}
	return true
}

func equalDecoderObjects(a, b map[types.Object]*decoderState) bool {
	if len(a) != len(b) {
		return false
	}
	for obj, stateA := range a {
		stateB := b[obj]
		if stateA == nil || stateB == nil {
			if stateA != stateB {
				return false
			}
			continue
		}
		if stateA.disallowUnknownFields != stateB.disallowUnknownFields {
			return false
		}
	}
	return true
}

func equalDecoderSharing(a, b map[types.Object]*decoderState) bool {
	for objA, stateA := range a {
		stateB := b[objA]
		if stateA == nil || stateB == nil {
			continue
		}
		for objB, otherA := range a {
			otherB := b[objB]
			if otherA == nil || otherB == nil {
				continue
			}
			if (stateA == otherA) != (stateB == otherB) {
				return false
			}
		}
	}
	return true
}

type controlKind uint8

const (
	controlLoop controlKind = iota
	controlSwitch
	controlSelect
)

type controlFrame struct {
	kind         controlKind
	label        string
	breaks       []*env
	continues    []*env
	fallthroughs []*env
}

type controlStack []*controlFrame

func (s *controlStack) push(frame *controlFrame) {
	*s = append(*s, frame)
}

func (s *controlStack) pop() {
	if len(*s) > 0 {
		*s = (*s)[:len(*s)-1]
	}
}

func (s *controlStack) findBreakFrame(label string) *controlFrame {
	for index := len(*s) - 1; index >= 0; index-- {
		frame := (*s)[index]
		if frame == nil {
			continue
		}
		if label == "" {
			if frame.kind == controlLoop || frame.kind == controlSwitch || frame.kind == controlSelect {
				return frame
			}
			continue
		}
		if frame.label == label {
			return frame
		}
	}
	return nil
}

func (s *controlStack) findContinueFrame(label string) *controlFrame {
	for index := len(*s) - 1; index >= 0; index-- {
		frame := (*s)[index]
		if frame == nil || frame.kind != controlLoop {
			continue
		}
		if label == "" || frame.label == label {
			return frame
		}
	}
	return nil
}

func (s *controlStack) findFallthroughFrame() *controlFrame {
	for index := len(*s) - 1; index >= 0; index-- {
		frame := (*s)[index]
		if frame != nil && frame.kind == controlSwitch {
			return frame
		}
	}
	return nil
}

func (c *checker) analyzeStmts(stmts []ast.Stmt, current *env, stack *controlStack) *env {
	for _, stmt := range stmts {
		if current == nil {
			return nil
		}
		current = c.analyzeStmt(stmt, current, stack)
	}
	return current
}

func (c *checker) analyzeStmt(stmt ast.Stmt, current *env, stack *controlStack) *env {
	if stmt == nil || current == nil {
		return current
	}
	switch typed := stmt.(type) {
	case *ast.BlockStmt:
		return c.analyzeStmts(typed.List, current.clone(), stack)
	case *ast.AssignStmt:
		return c.analyzeAssign(typed, current)
	case *ast.DeclStmt:
		return c.analyzeDecl(typed, current)
	case *ast.ExprStmt:
		return c.analyzeExprStmt(typed, current)
	case *ast.DeferStmt:
		c.walkCall(typed.Call, current, true)
		return current
	case *ast.GoStmt:
		c.walkCall(typed.Call, current, true)
		return current
	case *ast.ReturnStmt:
		for _, result := range typed.Results {
			c.walkExpr(result, current, false)
		}
		return nil
	case *ast.IfStmt:
		return c.analyzeIf(typed, current, stack)
	case *ast.ForStmt:
		return c.analyzeFor(typed, current, stack, "")
	case *ast.RangeStmt:
		return c.analyzeRange(typed, current, stack, "")
	case *ast.SwitchStmt:
		return c.analyzeSwitch(typed, current, stack, "")
	case *ast.TypeSwitchStmt:
		return c.analyzeTypeSwitch(typed, current, stack, "")
	case *ast.SelectStmt:
		return c.analyzeSelect(typed, current, stack, "")
	case *ast.LabeledStmt:
		return c.analyzeLabeled(typed, current, stack)
	case *ast.BranchStmt:
		return c.analyzeBranch(typed, current, stack)
	case *ast.SendStmt:
		c.walkExpr(typed.Chan, current, false)
		c.walkExpr(typed.Value, current, false)
		return current
	case *ast.IncDecStmt:
		c.walkExpr(typed.X, current, false)
		return current
	default:
		return current
	}
}

func (c *checker) analyzeSimpleStmt(stmt ast.Stmt, current *env) *env {
	if stmt == nil || current == nil {
		return current
	}
	switch typed := stmt.(type) {
	case *ast.AssignStmt:
		return c.analyzeAssign(typed, current)
	case *ast.DeclStmt:
		return c.analyzeDecl(typed, current)
	case *ast.ExprStmt:
		return c.analyzeExprStmt(typed, current)
	case *ast.SendStmt:
		c.walkExpr(typed.Chan, current, false)
		c.walkExpr(typed.Value, current, false)
		return current
	case *ast.IncDecStmt:
		c.walkExpr(typed.X, current, false)
		return current
	default:
		return c.analyzeStmt(stmt, current, &controlStack{})
	}
}

func (c *checker) analyzeExprStmt(stmt *ast.ExprStmt, current *env) *env {
	if stmt == nil || current == nil {
		return current
	}
	if c.applyDisallowUnknownFields(stmt.X, current) {
		return current
	}
	c.walkExpr(stmt.X, current, false)
	return current
}

func (c *checker) analyzeAssign(stmt *ast.AssignStmt, current *env) *env {
	if stmt == nil || current == nil {
		return current
	}
	for _, lhs := range stmt.Lhs {
		c.walkExpr(lhs, current, false)
	}
	for _, rhs := range stmt.Rhs {
		c.walkExpr(rhs, current, false)
	}
	if len(stmt.Lhs) != len(stmt.Rhs) {
		for _, lhs := range stmt.Lhs {
			c.clearAssigned(lhs, current)
		}
		return current
	}
	old := current.snapshot()
	for index, lhs := range stmt.Lhs {
		c.assignValue(lhs, stmt.Rhs[index], current, old)
	}
	return current
}

func (c *checker) analyzeDecl(stmt *ast.DeclStmt, current *env) *env {
	if stmt == nil || current == nil {
		return current
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return current
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		for _, value := range valueSpec.Values {
			c.walkExpr(value, current, false)
		}
		if len(valueSpec.Names) != len(valueSpec.Values) {
			for _, name := range valueSpec.Names {
				c.clearAssigned(name, current)
			}
			continue
		}
		old := current.snapshot()
		for index, name := range valueSpec.Names {
			c.assignValue(name, valueSpec.Values[index], current, old)
		}
	}
	return current
}

func (c *checker) assignValue(lhs, rhs ast.Expr, current, old *env) {
	obj := c.assignedObject(lhs)
	if obj == nil || current == nil || old == nil {
		return
	}
	decoder := c.decoderStateFromExpr(rhs, old)
	if decoder != nil {
		current.decoders[obj] = decoder
	} else {
		delete(current.decoders, obj)
	}
	if c.isRequestBodyExpr(rhs, old) {
		current.requestBodies[obj] = true
	} else {
		delete(current.requestBodies, obj)
	}
	if target := c.concretePointerTarget(rhs, old); target != nil && tracksConcreteTarget(obj.Type()) {
		current.concreteTargets[obj] = target
	} else {
		delete(current.concreteTargets, obj)
	}
}

func (c *checker) clearAssigned(lhs ast.Expr, current *env) {
	obj := c.assignedObject(lhs)
	if obj == nil || current == nil {
		return
	}
	delete(current.decoders, obj)
	delete(current.requestBodies, obj)
	delete(current.concreteTargets, obj)
}

func (c *checker) analyzeIf(stmt *ast.IfStmt, current *env, stack *controlStack) *env {
	if stmt == nil || current == nil {
		return current
	}
	current = c.analyzeSimpleStmt(stmt.Init, current)
	if current == nil {
		return nil
	}
	c.walkExpr(stmt.Cond, current, false)
	thenEnv := c.analyzeStmts(blockStmts(stmt.Body), current.clone(), stack)
	elseEnv := current.clone()
	if stmt.Else != nil {
		elseEnv = c.analyzeStmt(stmt.Else, elseEnv, stack)
	}
	return mergeEnvs(thenEnv, elseEnv)
}

func (c *checker) analyzeFor(stmt *ast.ForStmt, current *env, stack *controlStack, label string) *env {
	if stmt == nil || current == nil {
		return current
	}
	entry := c.analyzeSimpleStmt(stmt.Init, current.clone())
	if entry == nil {
		return nil
	}
	if value, ok := boolConst(c.pass, stmt.Cond); ok && !value {
		return entry
	}
	frame := &controlFrame{kind: controlLoop, label: label}
	stack.push(frame)
	_, backEdge := c.analyzeLoopBody(entry, func(loopEnv *env) *env {
		c.walkExpr(stmt.Cond, loopEnv, false)
		out := c.analyzeStmts(blockStmts(stmt.Body), loopEnv.clone(), stack)
		if out != nil {
			out = c.analyzeSimpleStmt(stmt.Post, out)
		}
		continues := make([]*env, 0, len(frame.continues))
		for _, continueEnv := range frame.continues {
			if continueEnv != nil {
				continues = append(continues, c.analyzeSimpleStmt(stmt.Post, continueEnv))
			}
		}
		return mergeExitEnvs(append([]*env{out}, continues...)...)
	}, frame)
	stack.pop()
	hasCondition := true
	if stmt.Cond == nil {
		hasCondition = false
	} else if value, ok := boolConst(c.pass, stmt.Cond); ok && value {
		hasCondition = false
	}
	if hasCondition {
		return mergeExitEnvs(append([]*env{entry, backEdge}, frame.breaks...)...)
	}
	return mergeExitEnvs(frame.breaks...)
}

func (c *checker) analyzeLoopBody(entry *env, run func(*env) *env, frame *controlFrame) (*env, *env) {
	loopEntry := entry.clone()
	var bodyExit *env
	for pass := 0; pass < maxLoopPasses; pass++ {
		frame.breaks = nil
		frame.continues = nil
		bodyExit = run(loopEntry)
		nextEntry := bodyExit
		if nextEntry == nil || envEqual(loopEntry, nextEntry) {
			break
		}
		loopEntry = nextEntry
	}
	return loopEntry, bodyExit
}

func (c *checker) analyzeRange(stmt *ast.RangeStmt, current *env, stack *controlStack, label string) *env {
	if stmt == nil || current == nil {
		return current
	}
	c.walkExpr(stmt.X, current, false)
	entry := current.clone()
	if stmt.Tok == token.ASSIGN {
		c.clearAssigned(stmt.Key, entry)
		c.clearAssigned(stmt.Value, entry)
	}
	frame := &controlFrame{kind: controlLoop, label: label}
	stack.push(frame)
	_, backEdge := c.analyzeLoopBody(entry, func(loopEnv *env) *env {
		out := c.analyzeStmts(blockStmts(stmt.Body), loopEnv.clone(), stack)
		return mergeExitEnvs(append([]*env{out}, frame.continues...)...)
	}, frame)
	stack.pop()
	return mergeExitEnvs(append([]*env{entry, backEdge}, frame.breaks...)...)
}

func (c *checker) analyzeSwitch(stmt *ast.SwitchStmt, current *env, stack *controlStack, label string) *env {
	if stmt == nil || current == nil {
		return current
	}
	current = c.analyzeSimpleStmt(stmt.Init, current)
	if current == nil {
		return nil
	}
	c.walkExpr(stmt.Tag, current, false)
	frame := &controlFrame{kind: controlSwitch, label: label}
	stack.push(frame)
	var exits []*env
	var fallthroughEnv *env
	hasDefault := false
	for _, clause := range blockStmts(stmt.Body) {
		caseClause, ok := clause.(*ast.CaseClause)
		if !ok || caseClause == nil {
			continue
		}
		if caseClause.List == nil {
			hasDefault = true
		}
		entry := current.clone()
		if fallthroughEnv != nil {
			entry = mergeEnvs(entry, fallthroughEnv)
		}
		for _, expr := range caseClause.List {
			c.walkExpr(expr, entry, false)
		}
		fallthroughEnv = nil
		frame.breaks = nil
		frame.fallthroughs = nil
		exits = append(exits, c.analyzeStmts(caseClause.Body, entry, stack))
		if len(frame.fallthroughs) > 0 {
			fallthroughEnv = mergeExitEnvs(frame.fallthroughs...)
		}
		exits = append(exits, frame.breaks...)
	}
	stack.pop()
	if !hasDefault {
		exits = append(exits, current)
	}
	return mergeExitEnvs(exits...)
}

func (c *checker) analyzeTypeSwitch(stmt *ast.TypeSwitchStmt, current *env, stack *controlStack, label string) *env {
	if stmt == nil || current == nil {
		return current
	}
	current = c.analyzeSimpleStmt(stmt.Init, current)
	if current == nil {
		return nil
	}
	current = c.analyzeSimpleStmt(stmt.Assign, current)
	if current == nil {
		return nil
	}
	frame := &controlFrame{kind: controlSwitch, label: label}
	stack.push(frame)
	var exits []*env
	hasDefault := false
	for _, clause := range blockStmts(stmt.Body) {
		caseClause, ok := clause.(*ast.CaseClause)
		if !ok || caseClause == nil {
			continue
		}
		if caseClause.List == nil {
			hasDefault = true
		}
		frame.breaks = nil
		exits = append(exits, c.analyzeStmts(caseClause.Body, current.clone(), stack))
		exits = append(exits, frame.breaks...)
	}
	stack.pop()
	if !hasDefault {
		exits = append(exits, current)
	}
	return mergeExitEnvs(exits...)
}

func (c *checker) analyzeSelect(stmt *ast.SelectStmt, current *env, stack *controlStack, label string) *env {
	if stmt == nil || current == nil {
		return current
	}
	frame := &controlFrame{kind: controlSelect, label: label}
	stack.push(frame)
	var exits []*env
	for _, clause := range blockStmts(stmt.Body) {
		commClause, ok := clause.(*ast.CommClause)
		if !ok || commClause == nil {
			continue
		}
		entry := current.clone()
		if commClause.Comm != nil {
			entry = c.analyzeSimpleStmt(commClause.Comm, entry)
			if entry == nil {
				continue
			}
		}
		frame.breaks = nil
		exits = append(exits, c.analyzeStmts(commClause.Body, entry, stack))
		exits = append(exits, frame.breaks...)
	}
	stack.pop()
	return mergeExitEnvs(exits...)
}

func (c *checker) analyzeLabeled(stmt *ast.LabeledStmt, current *env, stack *controlStack) *env {
	if stmt == nil || current == nil {
		return current
	}
	label := ""
	if stmt.Label != nil {
		label = stmt.Label.Name
	}
	switch inner := stmt.Stmt.(type) {
	case *ast.ForStmt:
		return c.analyzeFor(inner, current, stack, label)
	case *ast.RangeStmt:
		return c.analyzeRange(inner, current, stack, label)
	case *ast.SwitchStmt:
		return c.analyzeSwitch(inner, current, stack, label)
	case *ast.TypeSwitchStmt:
		return c.analyzeTypeSwitch(inner, current, stack, label)
	case *ast.SelectStmt:
		return c.analyzeSelect(inner, current, stack, label)
	default:
		return c.analyzeStmt(stmt.Stmt, current, stack)
	}
}

func (c *checker) analyzeBranch(stmt *ast.BranchStmt, current *env, stack *controlStack) *env {
	if stmt == nil || current == nil {
		return current
	}
	label := ""
	if stmt.Label != nil {
		label = stmt.Label.Name
	}
	switch stmt.Tok {
	case token.BREAK:
		if frame := stack.findBreakFrame(label); frame != nil {
			frame.breaks = append(frame.breaks, current.clone())
		}
		return nil
	case token.CONTINUE:
		if frame := stack.findContinueFrame(label); frame != nil {
			frame.continues = append(frame.continues, current.clone())
		}
		return nil
	case token.FALLTHROUGH:
		if frame := stack.findFallthroughFrame(); frame != nil {
			frame.fallthroughs = append(frame.fallthroughs, current.clone())
		}
		return nil
	default:
		return current
	}
}

func boolConst(pass *analysis.Pass, expr ast.Expr) (bool, bool) {
	if expr == nil {
		return false, false
	}
	expr = unparenExpr(expr)
	if pass != nil && pass.TypesInfo != nil {
		if tv, ok := pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.Bool {
			return constant.BoolVal(tv.Value), true
		}
		return false, false
	}
	ident, ok := expr.(*ast.Ident)
	if ok && ident != nil && (ident.Name == "true" || ident.Name == "false") {
		return ident.Name == "true", true
	}
	return false, false
}

func blockStmts(body *ast.BlockStmt) []ast.Stmt {
	if body == nil {
		return nil
	}
	return body.List
}
