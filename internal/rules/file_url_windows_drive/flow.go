package file_url_windows_drive

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

type proofEnv map[string]map[types.Object]bool

type flowState struct {
	guards         proofEnv
	rooted         proofEnv
	facts          varFacts
	addressTaken   map[types.Object]bool
	closureMutated map[types.Object]bool
}

func (s flowState) clone() flowState {
	return flowState{
		guards:         cloneProofs(s.guards),
		rooted:         cloneProofs(s.rooted),
		facts:          cloneFacts(s.facts),
		addressTaken:   s.addressTaken,
		closureMutated: s.closureMutated,
	}
}

func cloneProofs(proofs proofEnv) proofEnv {
	out := make(proofEnv, len(proofs))
	for key, deps := range proofs {
		copied := make(map[types.Object]bool, len(deps))
		for obj := range deps {
			copied[obj] = true
		}
		out[key] = copied
	}
	return out
}

func addProofs(dst, src proofEnv) {
	for key, deps := range src {
		copied := make(map[types.Object]bool, len(deps))
		for obj := range deps {
			copied[obj] = true
		}
		dst[key] = copied
	}
}

func unionProofs(a, b proofEnv) proofEnv {
	out := make(proofEnv, len(a)+len(b))
	addProofs(out, a)
	addProofs(out, b)
	return out
}

func intersectProofs(a, b proofEnv) proofEnv {
	out := make(proofEnv)
	for key, deps := range a {
		if _, ok := b[key]; !ok {
			continue
		}
		copied := make(map[types.Object]bool, len(deps))
		for obj := range deps {
			copied[obj] = true
		}
		out[key] = copied
	}
	return out
}

func (c *checker) addGuard(env proofEnv, expr ast.Expr) {
	expr = unparen(expr)
	if env == nil || expr == nil {
		return
	}
	key := c.exprKey(expr)
	if key == "" {
		return
	}
	env[key] = c.exprDeps(expr)
	if call, ok := expr.(*ast.CallExpr); ok && c.isFilepathNormalizeCall(call) && len(call.Args) == 1 {
		c.addGuard(env, call.Args[0])
	}
}

func (c *checker) addConditionProofs(state *flowState, proofs proofEnv) {
	if state == nil || len(proofs) == 0 {
		return
	}
	if state.guards == nil {
		state.guards = make(proofEnv)
	}
	if state.rooted == nil {
		state.rooted = make(proofEnv)
	}
	addProofs(state.guards, proofs)
	addProofs(state.rooted, proofs)
}

func invalidateProofObject(env proofEnv, obj types.Object) {
	if obj == nil {
		return
	}
	for key, deps := range env {
		if deps[obj] {
			delete(env, key)
		}
	}
}

func invalidateObject(state *flowState, obj types.Object) {
	if state == nil || obj == nil {
		return
	}
	invalidateProofObject(state.guards, obj)
	invalidateProofObject(state.rooted, obj)
	delete(state.facts, obj)
}

func clearProofState(state flowState) flowState {
	return flowState{
		guards:         make(proofEnv),
		rooted:         make(proofEnv),
		facts:          make(varFacts),
		addressTaken:   state.addressTaken,
		closureMutated: state.closureMutated,
	}
}

func mergeFlowState(a, b flowState) flowState {
	return flowState{
		guards:         intersectProofs(a.guards, b.guards),
		rooted:         intersectProofs(a.rooted, b.rooted),
		facts:          intersectFacts(a.facts, b.facts),
		addressTaken:   a.addressTaken,
		closureMutated: a.closureMutated,
	}
}

func mergeStates(states []flowState) flowState {
	out := states[0].clone()
	for _, state := range states[1:] {
		out = mergeFlowState(out, state)
	}
	return out
}

func mergeOptionalStates(a, b *flowState) *flowState {
	if a == nil {
		if b == nil {
			return nil
		}
		copied := b.clone()
		return &copied
	}
	if b == nil {
		copied := a.clone()
		return &copied
	}
	merged := mergeFlowState(*a, *b)
	return &merged
}

type guardSet struct {
	whenTrue  proofEnv
	whenFalse proofEnv
}

func newGuardSet() guardSet {
	return guardSet{whenTrue: make(proofEnv), whenFalse: make(proofEnv)}
}

func (c *checker) conditionGuards(expr ast.Expr, state flowState) guardSet {
	expr = unparen(expr)
	if expr == nil {
		return newGuardSet()
	}
	switch e := expr.(type) {
	case *ast.UnaryExpr:
		if e.Op == token.NOT {
			inner := c.conditionGuards(e.X, state)
			return guardSet{whenTrue: inner.whenFalse, whenFalse: inner.whenTrue}
		}
	case *ast.BinaryExpr:
		return c.binaryConditionGuards(e, state)
	case *ast.CallExpr:
		if c.isStringsHasPrefixCall(e) && len(e.Args) == 2 {
			if prefix, ok := c.evalString(e.Args[1], state.facts); ok && strings.HasPrefix(prefix, "/") {
				guards := newGuardSet()
				c.addGuard(guards.whenTrue, e.Args[0])
				return guards
			}
		}
	}
	return newGuardSet()
}

func (c *checker) binaryConditionGuards(expr *ast.BinaryExpr, state flowState) guardSet {
	switch expr.Op {
	case token.LAND:
		left := c.conditionGuards(expr.X, state)
		right := c.conditionGuards(expr.Y, state)
		return guardSet{
			whenTrue:  unionProofs(left.whenTrue, right.whenTrue),
			whenFalse: intersectProofs(left.whenFalse, right.whenFalse),
		}
	case token.LOR:
		left := c.conditionGuards(expr.X, state)
		right := c.conditionGuards(expr.Y, state)
		return guardSet{
			whenTrue:  intersectProofs(left.whenTrue, right.whenTrue),
			whenFalse: unionProofs(left.whenFalse, right.whenFalse),
		}
	case token.EQL, token.NEQ:
		if guards, ok := c.comparisonGuards(expr, state); ok {
			return guards
		}
	}
	return newGuardSet()
}

func (c *checker) comparisonGuards(expr *ast.BinaryExpr, state flowState) (guardSet, bool) {
	equal := expr.Op == token.EQL
	if value, ok := c.boolConst(expr.X); ok {
		return c.boolComparisonGuards(value, equal, expr.Y, state), true
	}
	if value, ok := c.boolConst(expr.Y); ok {
		return c.boolComparisonGuards(value, equal, expr.X, state), true
	}
	if guards, ok := c.slashByteComparisonGuards(expr, state); ok {
		return guards, true
	}
	return guardSet{}, false
}

func (c *checker) boolComparisonGuards(value, equal bool, other ast.Expr, state flowState) guardSet {
	inner := c.conditionGuards(other, state)
	if value == equal {
		return inner
	}
	return guardSet{whenTrue: inner.whenFalse, whenFalse: inner.whenTrue}
}

func (c *checker) slashByteComparisonGuards(expr *ast.BinaryExpr, state flowState) (guardSet, bool) {
	if base, ok := c.slashIndexBase(expr.X, state); ok && c.isSlashConst(expr.Y, state) {
		return c.slashComparisonResult(base, expr.Op == token.EQL), true
	}
	if base, ok := c.slashIndexBase(expr.Y, state); ok && c.isSlashConst(expr.X, state) {
		return c.slashComparisonResult(base, expr.Op == token.EQL), true
	}
	return guardSet{}, false
}

func (c *checker) slashComparisonResult(base ast.Expr, equal bool) guardSet {
	guards := newGuardSet()
	if equal {
		c.addGuard(guards.whenTrue, base)
	} else {
		c.addGuard(guards.whenFalse, base)
	}
	return guards
}

func (c *checker) slashIndexBase(expr ast.Expr, state flowState) (ast.Expr, bool) {
	index, ok := unparen(expr).(*ast.IndexExpr)
	if !ok || index == nil {
		return nil, false
	}
	value, ok := c.intConst(index.Index)
	if !ok || value != 0 {
		return nil, false
	}
	typ := c.exprType(index.X)
	if typ == nil {
		return nil, false
	}
	basic, ok := types.Unalias(typ).Underlying().(*types.Basic)
	if !ok || basic.Info()&types.IsString == 0 {
		return nil, false
	}
	return index.X, true
}

func (c *checker) boolConst(expr ast.Expr) (bool, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return false, false
	}
	tv, ok := c.pass.TypesInfo.Types[unparen(expr)]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Bool {
		return false, false
	}
	return constant.BoolVal(tv.Value), true
}

func (c *checker) intConst(expr ast.Expr) (int64, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return 0, false
	}
	tv, ok := c.pass.TypesInfo.Types[unparen(expr)]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	value, ok := constant.Int64Val(constant.ToInt(tv.Value))
	return value, ok
}

func (c *checker) isSlashConst(expr ast.Expr, state flowState) bool {
	if value, ok := c.intConst(expr); ok {
		return value == int64('/')
	}
	value, ok := c.evalString(expr, state.facts)
	return ok && value == "/"
}

type flowOut struct {
	normal       *flowState
	breaks       []flowState
	continues    []flowState
	fallthroughs []flowState
	returned     bool
}

func combineFlowOuts(a, b flowOut) flowOut {
	return flowOut{
		normal:       mergeOptionalStates(a.normal, b.normal),
		breaks:       append(append([]flowState{}, a.breaks...), b.breaks...),
		continues:    append(append([]flowState{}, a.continues...), b.continues...),
		fallthroughs: append(append([]flowState{}, a.fallthroughs...), b.fallthroughs...),
		returned:     a.returned || b.returned,
	}
}

func (c *checker) collectGotoLabels(body *ast.BlockStmt) map[string]bool {
	labels := make(map[string]bool)
	if body == nil {
		return labels
	}
	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		switch n := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BranchStmt:
			if n.Tok == token.GOTO && n.Label != nil {
				labels[n.Label.Name] = true
			}
		}
		return true
	})
	return labels
}

func (c *checker) nextGotoTargetIndex(stmts []ast.Stmt, start int) int {
	for i := start; i < len(stmts); i++ {
		label, ok := stmts[i].(*ast.LabeledStmt)
		if !ok || label == nil || label.Label == nil {
			continue
		}
		if c.gotoLabels[label.Label.Name] {
			return i
		}
	}
	return -1
}

func (c *checker) walkBlockOut(stmts []ast.Stmt, state flowState) flowOut {
	acc := flowOut{}
	baseMeta := state
	cur := &state
	for i := 0; i < len(stmts); i++ {
		if cur == nil {
			target := c.nextGotoTargetIndex(stmts, i)
			if target < 0 {
				break
			}
			cleared := clearProofState(baseMeta)
			cur = &cleared
			i = target
		}
		out := c.walkStmt(stmts[i], *cur)
		acc.breaks = append(acc.breaks, out.breaks...)
		acc.continues = append(acc.continues, out.continues...)
		acc.fallthroughs = append(acc.fallthroughs, out.fallthroughs...)
		acc.returned = acc.returned || out.returned
		cur = out.normal
	}
	acc.normal = cur
	return acc
}

func (c *checker) walkStmt(stmt ast.Stmt, state flowState) flowOut {
	switch s := stmt.(type) {
	case nil:
		return flowOut{normal: &state}
	case *ast.BlockStmt:
		return c.walkBlockOut(s.List, state)
	case *ast.ReturnStmt:
		if c.collectingReturns {
			c.recordReturn(s.Results, state)
			return flowOut{returned: true}
		}
		for _, result := range s.Results {
			c.walkExpr(result, state)
		}
		return flowOut{returned: true}
	case *ast.IfStmt:
		return c.walkIfStmt(s, state)
	case *ast.AssignStmt:
		c.walkAssignStmt(s, &state)
		return flowOut{normal: &state}
	case *ast.DeclStmt:
		c.walkDeclStmt(s, &state)
		return flowOut{normal: &state}
	case *ast.ExprStmt:
		c.walkExpr(s.X, state)
		if c.isTerminatingExpr(s.X) {
			return flowOut{returned: true}
		}
		return flowOut{normal: &state}
	case *ast.DeferStmt:
		c.walkExpr(s.Call, state)
		return flowOut{normal: &state}
	case *ast.GoStmt:
		c.walkExpr(s.Call, state)
		return flowOut{normal: &state}
	case *ast.SendStmt:
		c.walkExpr(s.Chan, state)
		c.walkExpr(s.Value, state)
		return flowOut{normal: &state}
	case *ast.IncDecStmt:
		c.walkExpr(s.X, state)
		if obj := c.assignedObject(s.X); obj != nil {
			invalidateObject(&state, obj)
		}
		return flowOut{normal: &state}
	case *ast.ForStmt:
		return c.walkForStmt(s, state)
	case *ast.RangeStmt:
		return c.walkRangeStmt(s, state)
	case *ast.SwitchStmt:
		return c.walkSwitchStmt(s, state)
	case *ast.TypeSwitchStmt:
		return c.walkTypeSwitchStmt(s, state)
	case *ast.SelectStmt:
		return c.walkSelectStmt(s, state)
	case *ast.LabeledStmt:
		if s.Label != nil && c.gotoLabels[s.Label.Name] {
			state = clearProofState(state)
		}
		return c.walkStmt(s.Stmt, state)
	case *ast.BranchStmt:
		switch s.Tok {
		case token.BREAK:
			return flowOut{breaks: []flowState{state}}
		case token.CONTINUE:
			return flowOut{continues: []flowState{state}}
		case token.FALLTHROUGH:
			return flowOut{fallthroughs: []flowState{state}}
		default:
			return flowOut{}
		}
	default:
		return flowOut{normal: &state}
	}
}

func (c *checker) walkIfStmt(stmt *ast.IfStmt, state flowState) flowOut {
	if stmt.Init != nil {
		initOut := c.walkStmt(stmt.Init, state)
		if initOut.normal == nil {
			return initOut
		}
		state = *initOut.normal
	}
	c.walkExpr(stmt.Cond, state)
	conds := c.conditionGuards(stmt.Cond, state)

	thenState := state.clone()
	c.addConditionProofs(&thenState, conds.whenTrue)
	thenOut := c.walkStmt(stmt.Body, thenState)

	elseState := state.clone()
	c.addConditionProofs(&elseState, conds.whenFalse)
	var elseOut flowOut
	if stmt.Else != nil {
		elseOut = c.walkStmt(stmt.Else, elseState)
	} else {
		elseOut = flowOut{normal: &elseState}
	}
	return combineFlowOuts(thenOut, elseOut)
}

func (c *checker) walkAssignStmt(stmt *ast.AssignStmt, state *flowState) {
	if stmt.Tok == token.ADD_ASSIGN {
		c.walkAddAssign(stmt, state)
		return
	}
	for _, rhs := range stmt.Rhs {
		c.walkExpr(rhs, *state)
	}
	for _, lhs := range stmt.Lhs {
		if _, ok := unparen(lhs).(*ast.Ident); !ok {
			c.walkExpr(lhs, *state)
		}
	}
	if len(stmt.Lhs) != len(stmt.Rhs) {
		for _, lhs := range stmt.Lhs {
			c.clearAssigned(lhs, state)
		}
		return
	}
	type pendingAssign struct {
		lhs    ast.Expr
		val    string
		has    bool
		safe   bool
		rooted bool
	}
	pending := make([]pendingAssign, len(stmt.Lhs))
	for i := range stmt.Lhs {
		value, hasValue := c.evalString(stmt.Rhs[i], state.facts)
		pending[i] = pendingAssign{
			lhs:    stmt.Lhs[i],
			val:    value,
			has:    hasValue,
			safe:   c.driveSafeExpr(stmt.Rhs[i], *state),
			rooted: c.slashRootedExpr(stmt.Rhs[i], *state),
		}
	}
	for _, item := range pending {
		c.applyAssigned(item.lhs, item.val, item.has, item.safe, item.rooted, state)
	}
}

func (c *checker) walkAddAssign(stmt *ast.AssignStmt, state *flowState) {
	if len(stmt.Lhs) != len(stmt.Rhs) {
		return
	}
	for i := range stmt.Lhs {
		lhs := stmt.Lhs[i]
		rhs := stmt.Rhs[i]
		c.walkExpr(rhs, *state)
		if _, ok := unparen(lhs).(*ast.Ident); !ok {
			c.walkExpr(lhs, *state)
		}
		obj := c.assignedObject(lhs)
		previous, hadPrevious := state.facts[obj]
		resultSafe := false
		resultRooted := false
		if hadPrevious {
			if previous == "" {
				resultSafe = c.driveSafeExpr(rhs, *state)
				resultRooted = c.slashRootedExpr(rhs, *state)
			} else {
				resultSafe = constantDriveSafe(previous)
				resultRooted = strings.HasPrefix(previous, "/")
			}
		}
		if obj != nil && hadPrevious {
			parts := append([]part{{known: true, value: previous}}, c.concatParts(rhs, *state)...)
			if hasFileURLRisk(parts) {
				c.report(stmt.Pos(), diagnosticMessage)
			}
		}
		if obj != nil {
			invalidateObject(state, obj)
			if hadPrevious {
				if value, ok := c.evalString(rhs, state.facts); ok {
					state.facts[obj] = previous + value
				} else {
					delete(state.facts, obj)
				}
			}
		}
		ident, ok := unparen(lhs).(*ast.Ident)
		if !ok || ident == nil || ident.Name == "_" {
			continue
		}
		identObj := c.identObject(ident)
		if identObj != nil && (state.addressTaken[identObj] || state.closureMutated[identObj]) {
			delete(state.facts, identObj)
			continue
		}
		if resultSafe {
			c.addGuard(state.guards, ident)
		}
		if resultRooted {
			c.addGuard(state.rooted, ident)
		}
	}
}

func (c *checker) assignValue(lhs, rhs ast.Expr, state *flowState) {
	value, hasValue := c.evalString(rhs, state.facts)
	safe := c.driveSafeExpr(rhs, *state)
	rooted := c.slashRootedExpr(rhs, *state)
	c.applyAssigned(lhs, value, hasValue, safe, rooted, state)
}

func (c *checker) applyAssigned(lhs ast.Expr, value string, hasValue, safe, rooted bool, state *flowState) {
	obj := c.assignedObject(lhs)
	if obj != nil {
		invalidateObject(state, obj)
	}
	ident, ok := unparen(lhs).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" {
		return
	}
	identObj := c.identObject(ident)
	if identObj == nil || state.addressTaken[identObj] || state.closureMutated[identObj] {
		if identObj != nil {
			delete(state.facts, identObj)
		}
		return
	}
	if hasValue {
		state.facts[identObj] = value
	} else {
		delete(state.facts, identObj)
	}
	if safe {
		c.addGuard(state.guards, ident)
	}
	if rooted {
		c.addGuard(state.rooted, ident)
	}
}

func (c *checker) clearAssigned(lhs ast.Expr, state *flowState) {
	if obj := c.assignedObject(lhs); obj != nil {
		invalidateObject(state, obj)
	}
}

func (c *checker) walkDeclStmt(stmt *ast.DeclStmt, state *flowState) {
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil {
		return
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		for _, value := range valueSpec.Values {
			c.walkExpr(value, *state)
		}
		if len(valueSpec.Names) != len(valueSpec.Values) {
			for _, name := range valueSpec.Names {
				c.clearAssigned(name, state)
			}
			continue
		}
		for i, name := range valueSpec.Names {
			c.assignValue(name, valueSpec.Values[i], state)
		}
	}
}

func (c *checker) walkForStmt(stmt *ast.ForStmt, state flowState) flowOut {
	if stmt.Init != nil {
		initOut := c.walkStmt(stmt.Init, state)
		if initOut.normal == nil {
			return initOut
		}
		state = *initOut.normal
	}
	assigned := make(map[types.Object]bool)
	for obj := range collectAssigned(c.pass, stmt.Cond) {
		assigned[obj] = true
	}
	for obj := range collectAssigned(c.pass, stmt.Body) {
		assigned[obj] = true
	}
	for obj := range collectAssigned(c.pass, stmt.Post) {
		assigned[obj] = true
	}
	loopEntry := state.clone()
	c.invalidateAssigned(&loopEntry, assigned)

	var conds guardSet
	if stmt.Cond != nil {
		c.walkExpr(stmt.Cond, loopEntry)
		conds = c.conditionGuards(stmt.Cond, loopEntry)
	}
	bodyEntry := loopEntry.clone()
	if stmt.Cond != nil {
		c.addConditionProofs(&bodyEntry, conds.whenTrue)
	}
	bodyOut := c.walkStmt(stmt.Body, bodyEntry)
	if stmt.Post != nil {
		postOut := c.walkStmt(stmt.Post, loopEntry.clone())
		bodyOut.returned = bodyOut.returned || postOut.returned
	}

	var exits []flowState
	if stmt.Cond != nil {
		normalExit := loopEntry.clone()
		c.addConditionProofs(&normalExit, conds.whenFalse)
		exits = append(exits, normalExit)
	}
	exits = append(exits, bodyOut.breaks...)
	var normal *flowState
	if len(exits) > 0 {
		merged := mergeStates(exits)
		normal = &merged
	}
	return flowOut{normal: normal, returned: bodyOut.returned}
}

func (c *checker) walkRangeStmt(stmt *ast.RangeStmt, state flowState) flowOut {
	c.walkExpr(stmt.X, state)
	assigned := collectAssigned(c.pass, stmt.Body)
	if stmt.Key != nil {
		if obj := c.assignedObject(stmt.Key); obj != nil {
			assigned[obj] = true
		}
	}
	if stmt.Value != nil {
		if obj := c.assignedObject(stmt.Value); obj != nil {
			assigned[obj] = true
		}
	}
	loopEntry := state.clone()
	c.invalidateAssigned(&loopEntry, assigned)
	bodyOut := c.walkStmt(stmt.Body, loopEntry.clone())
	exits := append([]flowState{}, bodyOut.breaks...)
	exits = append(exits, loopEntry)
	merged := mergeStates(exits)
	return flowOut{normal: &merged, returned: bodyOut.returned}
}

func (c *checker) walkSwitchStmt(stmt *ast.SwitchStmt, state flowState) flowOut {
	if stmt.Init != nil {
		initOut := c.walkStmt(stmt.Init, state)
		if initOut.normal == nil {
			return initOut
		}
		state = *initOut.normal
	}
	if stmt.Tag != nil {
		c.walkExpr(stmt.Tag, state)
	}
	hasDefault := false
	var fallthroughStates []flowState
	var normalStates []flowState
	returned := false
	for _, clause := range stmt.Body.List {
		caseClause, ok := clause.(*ast.CaseClause)
		if !ok || caseClause == nil {
			continue
		}
		if len(caseClause.List) == 0 {
			hasDefault = true
		}
		var guaranteed proofEnv
		if stmt.Tag == nil && len(caseClause.List) > 0 {
			for i, expr := range caseClause.List {
				c.walkExpr(expr, state)
				guards := c.conditionGuards(expr, state)
				if i == 0 {
					guaranteed = cloneProofs(guards.whenTrue)
				} else {
					guaranteed = intersectProofs(guaranteed, guards.whenTrue)
				}
			}
		} else {
			for _, expr := range caseClause.List {
				c.walkExpr(expr, state)
			}
		}
		entry := state.clone()
		if len(guaranteed) > 0 {
			c.addConditionProofs(&entry, guaranteed)
		}
		if len(fallthroughStates) > 0 {
			ft := mergeStates(fallthroughStates)
			entry = mergeFlowState(entry, ft)
			fallthroughStates = nil
		}
		clauseOut := c.walkBlockOut(caseClause.Body, entry)
		returned = returned || clauseOut.returned
		if clauseOut.normal != nil {
			normalStates = append(normalStates, *clauseOut.normal)
		}
		normalStates = append(normalStates, clauseOut.breaks...)
		fallthroughStates = clauseOut.fallthroughs
	}
	if !hasDefault {
		normalStates = append(normalStates, state)
	}
	var normal *flowState
	if len(normalStates) > 0 {
		merged := mergeStates(normalStates)
		normal = &merged
	}
	return flowOut{normal: normal, returned: returned}
}

func (c *checker) walkTypeSwitchStmt(stmt *ast.TypeSwitchStmt, state flowState) flowOut {
	if stmt.Init != nil {
		initOut := c.walkStmt(stmt.Init, state)
		if initOut.normal == nil {
			return initOut
		}
		state = *initOut.normal
	}
	if stmt.Assign != nil {
		assignOut := c.walkStmt(stmt.Assign, state)
		if assignOut.normal == nil {
			return assignOut
		}
		state = *assignOut.normal
	}
	hasDefault := false
	var normalStates []flowState
	returned := false
	for _, clause := range stmt.Body.List {
		caseClause, ok := clause.(*ast.CaseClause)
		if !ok || caseClause == nil {
			continue
		}
		if len(caseClause.List) == 0 {
			hasDefault = true
		}
		clauseOut := c.walkBlockOut(caseClause.Body, state.clone())
		returned = returned || clauseOut.returned
		if clauseOut.normal != nil {
			normalStates = append(normalStates, *clauseOut.normal)
		}
		normalStates = append(normalStates, clauseOut.breaks...)
	}
	if !hasDefault {
		normalStates = append(normalStates, state)
	}
	var normal *flowState
	if len(normalStates) > 0 {
		merged := mergeStates(normalStates)
		normal = &merged
	}
	return flowOut{normal: normal, returned: returned}
}

func (c *checker) walkSelectStmt(stmt *ast.SelectStmt, state flowState) flowOut {
	var normalStates []flowState
	returned := false
	for _, clause := range stmt.Body.List {
		commClause, ok := clause.(*ast.CommClause)
		if !ok || commClause == nil {
			continue
		}
		branch := state.clone()
		if commClause.Comm != nil {
			commOut := c.walkStmt(commClause.Comm, branch)
			returned = returned || commOut.returned
			normalStates = append(normalStates, commOut.breaks...)
			if commOut.normal == nil {
				continue
			}
			branch = *commOut.normal
		}
		clauseOut := c.walkBlockOut(commClause.Body, branch)
		returned = returned || clauseOut.returned
		if clauseOut.normal != nil {
			normalStates = append(normalStates, *clauseOut.normal)
		}
		normalStates = append(normalStates, clauseOut.breaks...)
	}
	var normal *flowState
	if len(normalStates) > 0 {
		merged := mergeStates(normalStates)
		normal = &merged
	}
	return flowOut{normal: normal, returned: returned}
}

func (c *checker) walkExpr(expr ast.Expr, state flowState) {
	expr = unparen(expr)
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			c.checkConcat(e, state)
			return
		}
		if e.Op == token.LAND || e.Op == token.LOR {
			c.walkExpr(e.X, state)
			rhsState := state.clone()
			guards := c.conditionGuards(e.X, state)
			if e.Op == token.LAND {
				c.addConditionProofs(&rhsState, guards.whenTrue)
			} else {
				c.addConditionProofs(&rhsState, guards.whenFalse)
			}
			c.walkExpr(e.Y, rhsState)
			return
		}
		c.walkExpr(e.X, state)
		c.walkExpr(e.Y, state)
	case *ast.CallExpr:
		c.walkCallExpr(e, state)
	case *ast.FuncLit:
		c.walkFuncLit(e, state)
		c.invalidateAssigned(&state, collectAssigned(c.pass, e.Body))
	default:
		c.walkCompoundExpr(expr, state)
	}
}

func (c *checker) walkCompoundExpr(expr ast.Expr, state flowState) {
	switch e := expr.(type) {
	case *ast.CompositeLit:
		if e.Type != nil {
			c.walkExpr(e.Type, state)
		}
		for _, elt := range e.Elts {
			c.walkExpr(elt, state)
		}
	case *ast.KeyValueExpr:
		c.walkExpr(e.Key, state)
		c.walkExpr(e.Value, state)
	case *ast.UnaryExpr:
		c.walkExpr(e.X, state)
	case *ast.StarExpr:
		c.walkExpr(e.X, state)
	case *ast.SelectorExpr:
		c.walkExpr(e.X, state)
	case *ast.IndexExpr:
		c.walkExpr(e.X, state)
		c.walkExpr(e.Index, state)
	case *ast.IndexListExpr:
		c.walkExpr(e.X, state)
		for _, index := range e.Indices {
			c.walkExpr(index, state)
		}
	case *ast.SliceExpr:
		c.walkExpr(e.X, state)
		c.walkExpr(e.Low, state)
		c.walkExpr(e.High, state)
		c.walkExpr(e.Max, state)
	case *ast.TypeAssertExpr:
		c.walkExpr(e.X, state)
	case *ast.ArrayType:
		c.walkExpr(e.Len, state)
		c.walkExpr(e.Elt, state)
	case *ast.MapType:
		c.walkExpr(e.Key, state)
		c.walkExpr(e.Value, state)
	case *ast.ChanType:
		c.walkExpr(e.Value, state)
	}
}

func (c *checker) checkConcat(bin *ast.BinaryExpr, state flowState) {
	parts := c.concatParts(bin, state)
	if hasFileURLRisk(parts) {
		c.report(bin.Pos(), diagnosticMessage)
	}
	var leaves []ast.Expr
	c.collectConcatLeaves(bin, &leaves)
	for _, leaf := range leaves {
		if _, ok := c.evalString(leaf, state.facts); ok {
			continue
		}
		c.walkExpr(leaf, state)
	}
}

func (c *checker) walkCallExpr(call *ast.CallExpr, state flowState) {
	kind, formatIndex, isFmt := c.fmtCallKind(call)
	if isFmt {
		if kind == fmtModeFormat {
			c.checkFormatCall(call, formatIndex, state)
			c.walkFmtArgs(call, formatIndex, state)
		} else {
			c.checkSprintCall(call, state)
			c.walkSprintArgs(call, state)
		}
		c.walkExpr(call.Fun, state)
		c.invalidateMutableForCall(call, &state)
		return
	}
	c.walkExpr(call.Fun, state)
	for _, arg := range call.Args {
		c.walkExpr(arg, state)
	}
	c.invalidateMutableForCall(call, &state)
}

func (c *checker) isPureCall(call *ast.CallExpr) bool {
	fn := c.calledFunc(call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	switch fn.Pkg().Path() {
	case "strings", "path", "path/filepath":
		return true
	default:
		return false
	}
}

func (c *checker) invalidateMutableForCall(call *ast.CallExpr, state *flowState) {
	if state == nil || c.isPureCall(call) {
		return
	}
	for obj := range state.addressTaken {
		invalidateObject(state, obj)
	}
	for obj := range state.closureMutated {
		invalidateObject(state, obj)
	}
}

func (c *checker) walkFuncLit(lit *ast.FuncLit, state flowState) {
	if lit == nil || lit.Body == nil {
		return
	}
	previousLabels := c.gotoLabels
	c.gotoLabels = c.collectGotoLabels(lit.Body)
	defer func() { c.gotoLabels = previousLabels }()
	previousBody := c.currentBody
	c.currentBody = lit.Body
	defer func() { c.currentBody = previousBody }()

	addressTaken, closureMutated := c.functionMetadata(lit.Body)
	inner := state.clone()
	mutable := make(map[types.Object]bool)
	for obj := range state.addressTaken {
		mutable[obj] = true
	}
	for obj := range state.closureMutated {
		mutable[obj] = true
	}
	for obj := range addressTaken {
		mutable[obj] = true
	}
	for obj := range closureMutated {
		mutable[obj] = true
	}
	if previousBody != nil {
		for obj := range c.assignedAfter(previousBody, lit.Pos()) {
			mutable[obj] = true
		}
	}
	for obj := range mutable {
		invalidateObject(&inner, obj)
	}
	inner.addressTaken = mergeObjectSets(state.addressTaken, addressTaken)
	inner.closureMutated = mergeObjectSets(state.closureMutated, closureMutated)
	c.walkBlockOut(lit.Body.List, inner)
}

func mergeObjectSets(a, b map[types.Object]bool) map[types.Object]bool {
	out := make(map[types.Object]bool, len(a)+len(b))
	for obj := range a {
		out[obj] = true
	}
	for obj := range b {
		out[obj] = true
	}
	return out
}

func (c *checker) functionMetadata(body *ast.BlockStmt) (map[types.Object]bool, map[types.Object]bool) {
	addressTaken := make(map[types.Object]bool)
	closureMutated := make(map[types.Object]bool)
	if body == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return addressTaken, closureMutated
	}
	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				if obj := c.assignedObject(n.X); obj != nil {
					addressTaken[obj] = true
				}
			}
		case *ast.FuncLit:
			for obj := range collectAssigned(c.pass, n.Body) {
				closureMutated[obj] = true
			}
		}
		return true
	})
	return addressTaken, closureMutated
}

func collectAssigned(pass *analysis.Pass, node ast.Node) map[types.Object]bool {
	out := make(map[types.Object]bool)
	if pass == nil || node == nil {
		return out
	}
	ast.Inspect(node, func(current ast.Node) bool {
		markAssignedNode(pass, current, out)
		return true
	})
	return out
}

func (c *checker) assignedAfter(body *ast.BlockStmt, pos token.Pos) map[types.Object]bool {
	out := make(map[types.Object]bool)
	if c == nil || c.pass == nil || body == nil {
		return out
	}
	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}
		if node.Pos() > pos {
			markAssignedNode(c.pass, node, out)
		}
		return true
	})
	return out
}

func markAssignedNode(pass *analysis.Pass, node ast.Node, assigned map[types.Object]bool) {
	switch n := node.(type) {
	case *ast.AssignStmt:
		for _, lhs := range n.Lhs {
			markAssigned(pass, lhs, assigned)
		}
	case *ast.IncDecStmt:
		markAssigned(pass, n.X, assigned)
	case *ast.ValueSpec:
		for _, name := range n.Names {
			if obj := identObject(pass, name); obj != nil {
				assigned[obj] = true
			}
		}
	case *ast.RangeStmt:
		markAssigned(pass, n.Key, assigned)
		markAssigned(pass, n.Value, assigned)
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			markAssigned(pass, n.X, assigned)
		}
	}
}

func (c *checker) invalidateAssigned(state *flowState, assigned map[types.Object]bool) {
	for obj := range assigned {
		invalidateObject(state, obj)
	}
}

func (c *checker) recordReturn(results []ast.Expr, state flowState) {
	if !c.collectingReturns {
		return
	}
	c.returnCount++
	if len(results) != 1 || !c.slashRootedExpr(results[0], state) {
		c.allReturnsRooted = false
	}
}

func (c *checker) collectSlashHelperSummaries() map[*types.Func]bool {
	summaries := make(map[*types.Func]bool)
	decls := make(map[*types.Func]*ast.FuncDecl)
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return summaries
	}
	for _, file := range c.pass.Files {
		for _, decl := range file.Decls {
			fnDecl, ok := decl.(*ast.FuncDecl)
			if !ok || fnDecl == nil || fnDecl.Body == nil || fnDecl.Name == nil {
				continue
			}
			obj, ok := c.pass.TypesInfo.Defs[fnDecl.Name].(*types.Func)
			if !ok || obj == nil || !hasSingleStringResult(obj.Type()) {
				continue
			}
			decls[obj] = fnDecl
		}
	}
	changed := true
	for changed {
		changed = false
		for fn, decl := range decls {
			if summaries[fn] {
				continue
			}
			if c.functionReturnsSlashRooted(decl.Body, summaries) {
				summaries[fn] = true
				changed = true
			}
		}
	}
	return summaries
}

func hasSingleStringResult(typ types.Type) bool {
	sig, ok := typ.(*types.Signature)
	if !ok || sig == nil || sig.Results().Len() != 1 {
		return false
	}
	basic, ok := types.Unalias(sig.Results().At(0).Type()).Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsString != 0
}

func (c *checker) functionReturnsSlashRooted(body *ast.BlockStmt, summaries map[*types.Func]bool) bool {
	sub := &checker{
		pass:              c.pass,
		pkgFacts:          c.pkgFacts,
		summaries:         summaries,
		suppressReports:   true,
		collectingReturns: true,
		allReturnsRooted:  true,
		currentBody:       body,
	}
	addressTaken, closureMutated := sub.functionMetadata(body)
	state := flowState{
		guards:         make(proofEnv),
		rooted:         make(proofEnv),
		facts:          cloneFacts(sub.pkgFacts),
		addressTaken:   addressTaken,
		closureMutated: closureMutated,
	}
	sub.gotoLabels = sub.collectGotoLabels(body)
	sub.walkBlockOut(body.List, state)
	return sub.returnCount > 0 && sub.allReturnsRooted
}
