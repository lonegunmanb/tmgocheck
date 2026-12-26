package nondeterministic_map_first

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

const maxFlowStates = 64

type rangeFlow struct {
	c             *checker
	stmt          *ast.RangeStmt
	keyObj        types.Object
	valueObj      types.Object
	namedResults  []types.Object
	mutatedInLoop map[types.Object]bool
	liveCache     map[ast.Node][]types.Object
}

func newFlowAnalysis(c *checker, stmt *ast.RangeStmt) *rangeFlow {
	if c == nil || stmt == nil {
		return nil
	}
	flow := &rangeFlow{
		c:             c,
		stmt:          stmt,
		keyObj:        c.rangeVarObject(stmt.Key),
		valueObj:      c.rangeVarObject(stmt.Value),
		mutatedInLoop: make(map[types.Object]bool),
		liveCache:     make(map[ast.Node][]types.Object),
	}
	flow.collectNamedResults()
	flow.collectMutatedObjects()
	return flow
}

func (a *rangeFlow) collectNamedResults() {
	if a == nil || a.c == nil || a.c.pass == nil || a.c.pass.TypesInfo == nil {
		return
	}
	var signature *types.Signature
	for node := ast.Node(a.stmt); node != nil; node = a.c.parents[node] {
		switch fn := node.(type) {
		case *ast.FuncDecl:
			if fn.Name != nil {
				if obj, ok := a.c.pass.TypesInfo.Defs[fn.Name].(*types.Func); ok && obj != nil {
					signature, _ = obj.Type().(*types.Signature)
				}
			}
		case *ast.FuncLit:
			signature, _ = a.c.pass.TypesInfo.TypeOf(fn).(*types.Signature)
		}
		if signature != nil {
			break
		}
	}
	if signature == nil || signature.Results() == nil {
		return
	}
	for i := 0; i < signature.Results().Len(); i++ {
		if variable := signature.Results().At(i); variable != nil {
			a.namedResults = append(a.namedResults, variable)
		}
	}
}

func (a *rangeFlow) collectMutatedObjects() {
	if a == nil || a.stmt == nil || a.stmt.Body == nil {
		return
	}
	if a.keyObj != nil {
		a.mutatedInLoop[a.keyObj] = true
	}
	if a.valueObj != nil {
		a.mutatedInLoop[a.valueObj] = true
	}
	markTarget := func(expr ast.Expr) {
		if expr == nil {
			return
		}
		switch typed := unparen(expr).(type) {
		case *ast.Ident:
			if obj := a.c.assignedObject(typed); obj != nil {
				a.mutatedInLoop[obj] = true
			}
		case *ast.SelectorExpr:
			if obj := a.rootIdentObject(typed.X); obj != nil {
				a.mutatedInLoop[obj] = true
			}
		case *ast.IndexExpr:
			if obj := a.rootIdentObject(typed.X); obj != nil {
				a.mutatedInLoop[obj] = true
			}
		case *ast.StarExpr:
			if obj := a.rootIdentObject(typed.X); obj != nil {
				a.mutatedInLoop[obj] = true
			}
		}
	}
	ast.Inspect(a.stmt.Body, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}
		switch typed := node.(type) {
		case *ast.AssignStmt:
			for _, lhs := range typed.Lhs {
				markTarget(lhs)
			}
		case *ast.ValueSpec:
			for _, name := range typed.Names {
				if obj := a.c.assignedObject(name); obj != nil {
					a.mutatedInLoop[obj] = true
				}
			}
		case *ast.IncDecStmt:
			markTarget(typed.X)
		case *ast.RangeStmt:
			if typed != a.stmt {
				if typed.Key != nil {
					markTarget(typed.Key)
				}
				if typed.Value != nil {
					markTarget(typed.Value)
				}
			}
		}
		return true
	})
}

func (a *rangeFlow) initialState() *flowState {
	state := newFlowState()
	for _, obj := range a.namedResults {
		state.env[obj] = zeroValueForType(obj.Type())
	}
	funcNode := a.enclosingFuncNode()
	if funcNode == nil {
		return state
	}
	var walk func(ast.Node) bool
	walk = func(node ast.Node) bool {
		if node == nil {
			return false
		}
		if node != funcNode {
			if _, ok := node.(*ast.FuncLit); ok {
				return false
			}
		}
		if node.Pos() >= a.stmt.Pos() {
			return false
		}
		switch typed := node.(type) {
		case *ast.ValueSpec:
			for i, name := range typed.Names {
				if name == nil || name.Name == "_" {
					continue
				}
				obj := a.c.assignedObject(name)
				if obj == nil {
					continue
				}
				if len(typed.Values) == 0 {
					state.env[obj] = zeroValueForType(obj.Type())
					continue
				}
				if len(typed.Values) == 1 && len(typed.Names) > 1 {
					value := a.preLoopValue(typed.Values[0], state)
					for _, other := range typed.Names {
						if other == nil || other.Name == "_" {
							continue
						}
						if target := a.c.assignedObject(other); target != nil {
							state.env[target] = value
						}
					}
					continue
				}
				if i < len(typed.Values) {
					rhs := typed.Values[i]
					state.env[obj] = a.preLoopValue(rhs, state)
					a.copyStructFields(obj, rhs, state)
				}
			}
		case *ast.AssignStmt:
			if typed.Tok != token.ASSIGN && typed.Tok != token.DEFINE {
				return true
			}
			if len(typed.Lhs) == len(typed.Rhs) {
				for i, lhs := range typed.Lhs {
					if id, ok := unparen(lhs).(*ast.Ident); ok && id.Name != "_" {
						if obj := a.c.assignedObject(id); obj != nil {
							state.env[obj] = a.preLoopValue(typed.Rhs[i], state)
							a.copyStructFields(obj, typed.Rhs[i], state)
						}
					}
				}
			} else if len(typed.Rhs) == 1 && len(typed.Lhs) > 1 {
				value := a.preLoopValue(typed.Rhs[0], state)
				for _, lhs := range typed.Lhs {
					if id, ok := unparen(lhs).(*ast.Ident); ok && id.Name != "_" {
						if obj := a.c.assignedObject(id); obj != nil {
							state.env[obj] = value
						}
					}
				}
			}
		}
		return true
	}
	ast.Inspect(funcNode, walk)
	return state
}

func (a *rangeFlow) preLoopValue(expr ast.Expr, st *flowState) abstractValue {
	if expr == nil {
		return independentValue()
	}
	if a.c.pass.TypesInfo != nil {
		if tv, ok := a.c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil {
			return constValue("v:" + tv.Value.ExactString())
		}
	}
	return a.evalExpr(expr, st)
}

func (a *rangeFlow) dedupStates(states []*flowState) []*flowState {
	if len(states) <= 1 {
		return states
	}
	seen := make(map[string]bool, len(states))
	out := make([]*flowState, 0, len(states))
	for _, state := range states {
		if state == nil {
			continue
		}
		key := a.stateDedupKey(state)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, state)
		if len(out) >= maxFlowStates {
			return []*flowState{mergeFlowStates(out)}
		}
	}
	return out
}

func (a *rangeFlow) stateDedupKey(st *flowState) string {
	if st == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("k=")
	b.WriteString(st.keyExact)
	if st.keyNonInvariant {
		b.WriteString("!n")
	}
	if st.entryConditional {
		b.WriteString("!e")
	}
	for key := range st.keyExcluded {
		b.WriteString("!x")
		b.WriteString(key)
	}
	objects := make([]types.Object, 0, len(st.env))
	for obj := range st.env {
		objects = append(objects, obj)
	}
	sort.Slice(objects, func(i, j int) bool { return objectKey(objects[i]) < objectKey(objects[j]) })
	for _, obj := range objects {
		b.WriteString("|v")
		b.WriteString(objectKey(obj))
		b.WriteByte('=')
		writeValueKey(&b, st.env[obj])
	}
	fields := make([]fieldKey, 0, len(st.fields))
	for key := range st.fields {
		fields = append(fields, key)
	}
	sort.Slice(fields, func(i, j int) bool {
		return objectKey(fields[i].base)+"."+fields[i].field < objectKey(fields[j].base)+"."+fields[j].field
	})
	for _, key := range fields {
		b.WriteString("|f")
		b.WriteString(objectKey(key.base))
		b.WriteByte('.')
		b.WriteString(key.field)
		b.WriteByte('=')
		writeValueKey(&b, st.fields[key])
	}
	for _, effect := range st.effects {
		b.WriteString("|e")
		b.WriteString(effect.kind)
		b.WriteByte(':')
		b.WriteString(effect.sig)
	}
	return b.String()
}

func writeValueKey(b *strings.Builder, value abstractValue) {
	b.WriteString(fmt.Sprintf("%d:%t:%s:%t:%d:%t:%t:%s", value.kind, value.hasConst, value.constKey, value.keyAlias, value.aggKind, value.unsigned, value.collectionUpdated, objectKey(value.aliasObj)))
}

func (a *rangeFlow) run() {
	if a == nil || a.c == nil || a.stmt == nil || a.stmt.Body == nil {
		return
	}
	initial := a.initialState()
	current := []*flowState{initial}
	var exits []*exitObservation
	for iteration := 0; iteration < 3 && len(current) > 0; iteration++ {
		var next []*flowState
		for _, state := range current {
			iterState := state.clone()
			iterState.keyExact = ""
			iterState.keyNonInvariant = false
			iterState.keyExcluded = make(map[string]bool)
			keyValue := entryValue()
			keyValue.keyAlias = true
			valueValue := entryValue()
			if a.stmt.Key != nil {
				a.assignRangeTarget(a.stmt.Key, keyValue, iterState)
			}
			if a.stmt.Value != nil {
				a.assignRangeTarget(a.stmt.Value, valueValue, iterState)
			}
			for _, result := range a.execBlock(a.stmt.Body.List, iterState) {
				switch result.kind {
				case flowNormal:
					next = append(next, result.state)
				case flowContinue:
					target := unwrapLabeledNode(result.target)
					if target == a.stmt {
						next = append(next, result.state)
					} else if target != nil && a.nodeIsAncestorOf(target, a.stmt) {
						exits = append(exits, a.observeBreak(result.branch, target, result.state))
					}
				case flowBreak:
					target := unwrapLabeledNode(result.target)
					if target == a.stmt || (target != nil && a.nodeIsAncestorOf(target, a.stmt)) {
						exits = append(exits, a.observeBreak(result.branch, target, result.state))
					}
				case flowReturn:
					exits = append(exits, a.observeReturn(result.ret, result.state))
				case flowTerminate, flowGoto:
				}
			}
		}
		current = a.dedupStates(next)
	}
	if a.shouldReport(exits) {
		conditional := a.hasConditionalExit()
		if conditional {
			a.c.report(a.stmt, conditionalMessage)
		} else {
			a.c.report(a.stmt, unconditionalMessage)
		}
	}
}

func (a *rangeFlow) hasConditionalExit() bool {
	return !blockTerminates(a.stmt.Body)
}

func (a *rangeFlow) observeReturn(ret *ast.ReturnStmt, st *flowState) *exitObservation {
	obs := &exitObservation{
		kind:             exitReturn,
		state:            st,
		ret:              ret,
		exactKey:         st.keyExact,
		entryConditional: st.entryConditional,
		singleton:        a.c.singletonAtExit(ret, a.stmt),
		effects:          append([]effectRecord(nil), st.effects...),
	}
	var signatures []string
	if ret != nil && len(ret.Results) > 0 {
		for _, expr := range ret.Results {
			value := a.evalExpr(expr, st)
			obs.values = append(obs.values, value)
			sig, entry, agg, coll := a.inspectValue(expr, value, st)
			obs.valueKeys = append(obs.valueKeys, sig)
			signatures = append(signatures, sig)
			obs.entryDependent = obs.entryDependent || entry
			obs.aggregatePartial = obs.aggregatePartial || agg
			obs.collectionPartial = obs.collectionPartial || coll
		}
	} else {
		for _, obj := range a.namedResults {
			value := a.wholeObjectValue(obj, st)
			obs.values = append(obs.values, value)
			sig, entry, agg, coll := a.inspectValue(nil, value, st)
			obs.valueKeys = append(obs.valueKeys, sig)
			signatures = append(signatures, sig)
			obs.entryDependent = obs.entryDependent || entry
			obs.aggregatePartial = obs.aggregatePartial || agg
			obs.collectionPartial = obs.collectionPartial || coll
		}
	}
	for _, effect := range obs.effects {
		signatures = append(signatures, "effect:"+effect.kind+":"+effect.sig)
		if effect.dep {
			obs.entryDependent = true
		}
	}
	obs.signature = strings.Join(signatures, "|")
	return obs
}

func (a *rangeFlow) observeBreak(branch *ast.BranchStmt, target ast.Node, st *flowState) *exitObservation {
	obs := &exitObservation{
		kind:             exitBreak,
		state:            st,
		branch:           branch,
		target:           target,
		exactKey:         st.keyExact,
		entryConditional: st.entryConditional,
		singleton:        a.c.singletonAtExit(branch, a.stmt),
		effects:          append([]effectRecord(nil), st.effects...),
	}
	var signatures []string
	live := a.liveObjectsAfter(target)
	for _, obj := range live {
		value := a.wholeObjectValue(obj, st)
		obs.values = append(obs.values, value)
		sig, entry, agg, coll := a.liveObjectSignature(obj, st)
		obs.valueKeys = append(obs.valueKeys, sig)
		signatures = append(signatures, sig)
		obs.entryDependent = obs.entryDependent || entry
		obs.aggregatePartial = obs.aggregatePartial || agg
		obs.collectionPartial = obs.collectionPartial || coll
	}
	for _, effect := range obs.effects {
		signatures = append(signatures, "effect:"+effect.kind+":"+effect.sig)
		if effect.dep {
			obs.entryDependent = true
		}
	}
	obs.signature = strings.Join(signatures, "|")
	return obs
}

func (a *rangeFlow) inspectValue(expr ast.Expr, value abstractValue, st *flowState) (string, bool, bool, bool) {
	sig := a.valueSignature(expr, value, st)
	entryDep := false
	aggPartial := false
	collPartial := false
	if value.kind == valEntry && !value.hasConst {
		entryDep = true
	}
	if value.kind == valAggregate {
		if !value.hasConst || !a.aggregateExitSafe(value) {
			aggPartial = true
		}
	}
	if value.kind == valCollection && value.collectionUpdated {
		collPartial = true
	}
	return sig, entryDep, aggPartial, collPartial
}

func (a *rangeFlow) liveObjectSignature(obj types.Object, st *flowState) (string, bool, bool, bool) {
	if obj == nil || st == nil {
		return "", false, false, false
	}
	var fields []fieldKey
	for key := range st.fields {
		if key.base == obj {
			fields = append(fields, key)
		}
	}
	if len(fields) == 0 {
		value := a.wholeObjectValue(obj, st)
		return a.inspectValue(nil, value, st)
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i].field < fields[j].field })
	var signatures []string
	entryDep := false
	aggPartial := false
	collPartial := false
	for _, key := range fields {
		value := st.fields[key]
		sig := a.valueSignature(nil, value, st)
		signatures = append(signatures, key.field+"="+sig)
		if value.kind == valEntry && !value.hasConst {
			entryDep = true
		}
		if value.kind == valAggregate && (!value.hasConst || !a.aggregateExitSafe(value)) {
			aggPartial = true
		}
		if value.kind == valCollection && value.collectionUpdated {
			collPartial = true
		}
	}
	return strings.Join(signatures, ","), entryDep, aggPartial, collPartial
}

func (a *rangeFlow) aggregateExitSafe(value abstractValue) bool {
	if !value.hasConst {
		return false
	}
	switch value.aggKind {
	case aggCount:
		return true
	case aggMin:
		if value.unsigned {
			return isZeroConstKey(value.constKey)
		}
		return isMinSignedConst(value.constKey)
	case aggMax:
		if value.unsigned {
			return isMaxUnsignedConst(value.constKey)
		}
		return isMaxSignedConst(value.constKey)
	default:
		return false
	}
}

func isZeroConstKey(key string) bool {
	return key == "v:0" || key == "v:0x0" || key == "0"
}

func isMinSignedConst(key string) bool {
	clean := strings.TrimPrefix(key, "v:")
	for _, name := range []string{"-9223372036854775808", "-2147483648", "-32768", "-128"} {
		if clean == name {
			return true
		}
	}
	return false
}

func isMaxSignedConst(key string) bool {
	clean := strings.TrimPrefix(key, "v:")
	for _, name := range []string{"9223372036854775807", "2147483647", "32767", "127"} {
		if clean == name {
			return true
		}
	}
	return false
}

func isMaxUnsignedConst(key string) bool {
	clean := strings.TrimPrefix(key, "v:")
	return strings.HasPrefix(clean, "18446744073709551615") || strings.HasPrefix(clean, "4294967295")
}

func (a *rangeFlow) shouldReport(exits []*exitObservation) bool {
	if len(exits) == 0 {
		return false
	}
	var active []*exitObservation
	for _, obs := range exits {
		if obs == nil || obs.singleton {
			continue
		}
		active = append(active, obs)
	}
	if len(active) == 0 {
		return false
	}

	anyEntryDependent := false
	anyPartial := false
	for _, obs := range active {
		if obs.entryDependent {
			anyEntryDependent = true
		}
		if obs.aggregatePartial || obs.collectionPartial {
			anyPartial = true
		}
	}

	if anyPartial {
		return true
	}

	if !anyEntryDependent {
		first := active[0].signature
		different := false
		conditional := false
		for _, obs := range active[1:] {
			if obs.signature != first {
				different = true
			}
		}
		for _, obs := range active {
			if obs.entryConditional {
				conditional = true
			}
		}
		return different && conditional
	}

	exactKey := ""
	allCovered := true
	for _, obs := range active {
		if !obs.entryDependent {
			continue
		}
		if obs.exactKey == "" {
			allCovered = false
			break
		}
		if exactKey == "" {
			exactKey = obs.exactKey
		} else if exactKey != obs.exactKey {
			allCovered = false
			break
		}
	}
	if allCovered && exactKey != "" {
		return false
	}
	return true
}

func (a *rangeFlow) liveObjectsAfter(target ast.Node) []types.Object {
	if target == nil {
		return append([]types.Object(nil), a.namedResults...)
	}
	if cached, ok := a.liveCache[target]; ok {
		return cached
	}
	seen := make(map[types.Object]bool)
	for _, obj := range a.namedResults {
		seen[obj] = true
	}
	funcNode := a.enclosingFuncNode()
	if funcNode != nil {
		after := target.End()
		ast.Inspect(funcNode, func(node ast.Node) bool {
			if node == nil {
				return false
			}
			if node != funcNode {
				if _, ok := node.(*ast.FuncLit); ok {
					return false
				}
			}
			if node.Pos() <= after {
				return true
			}
			if id, ok := node.(*ast.Ident); ok {
				if obj := a.c.identObject(id); obj != nil {
					if _, ok := obj.(*types.Var); ok {
						seen[obj] = true
					}
				}
			}
			return true
		})
	}
	out := make([]types.Object, 0, len(seen))
	for obj := range seen {
		out = append(out, obj)
	}
	sort.Slice(out, func(i, j int) bool { return objectKey(out[i]) < objectKey(out[j]) })
	a.liveCache[target] = out
	return out
}

func (c *checker) singletonAtExit(node ast.Node, stmt *ast.RangeStmt) bool {
	if c == nil || node == nil || stmt == nil {
		return false
	}
	if c.singletonAt(node, stmt) {
		return true
	}
	// A guard can also be the case expression of a tagless switch.
	child := node
	for parent := c.parents[child]; parent != nil; child, parent = parent, c.parents[parent] {
		clause, ok := parent.(*ast.CaseClause)
		if !ok || clause == nil || clause.List == nil {
			continue
		}
		for _, expr := range clause.List {
			if c.conditionAtMostOne(expr, stmt.X, true, 0) {
				if c.atMostOneExitProof(expr, true, stmt, node) {
					return true
				}
			}
		}
	}
	return false
}

func (c *checker) atMostOneExitProof(cond ast.Expr, wantTruth bool, stmt *ast.RangeStmt, node ast.Node) bool {
	funcNode := c.enclosingFunc(stmt)
	for _, proof := range c.atMostOneProofs(cond, wantTruth, cond.Pos(), 0) {
		if c.proofValidForRange(proof, stmt, node.Pos(), funcNode) {
			return true
		}
	}
	return false
}

func (a *rangeFlow) debugExits(exits []*exitObservation) string {
	var b strings.Builder
	for i, obs := range exits {
		fmt.Fprintf(&b, "#%d kind=%d exact=%s entry=%t cond=%t single=%t agg=%t coll=%t sig=%s;", i, obs.kind, obs.exactKey, obs.entryDependent, obs.entryConditional, obs.singleton, obs.aggregatePartial, obs.collectionPartial, obs.signature)
	}
	return b.String()
}

var _ = constant.MakeInt64
