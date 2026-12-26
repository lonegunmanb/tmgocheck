package nondeterministic_map_first

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

func (a *rangeFlow) execBlock(stmts []ast.Stmt, st *flowState) []flow {
	current := []*flowState{st}
	var done []flow
	for _, stmt := range stmts {
		var next []*flowState
		for _, state := range current {
			for _, result := range a.execStmt(stmt, state) {
				if result.kind == flowNormal {
					next = append(next, result.state)
				} else {
					done = append(done, result)
				}
			}
		}
		current = a.dedupStates(next)
		if len(current) == 0 {
			break
		}
	}
	for _, state := range current {
		done = append(done, flow{state: state, kind: flowNormal})
	}
	return done
}

func (a *rangeFlow) execStmt(stmt ast.Stmt, st *flowState) []flow {
	if stmt == nil || st == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	switch typed := stmt.(type) {
	case *ast.BlockStmt:
		return a.execBlock(typed.List, st)
	case *ast.LabeledStmt:
		return a.execStmt(typed.Stmt, st)
	case *ast.ExprStmt:
		return a.execExprStmt(typed, st)
	case *ast.AssignStmt:
		return a.execAssign(typed, st)
	case *ast.DeclStmt:
		return a.execDecl(typed, st)
	case *ast.IncDecStmt:
		return a.execIncDec(typed, st)
	case *ast.ReturnStmt:
		return []flow{{state: st, kind: flowReturn, ret: typed}}
	case *ast.BranchStmt:
		return a.execBranch(typed, st)
	case *ast.IfStmt:
		return a.execIf(typed, st)
	case *ast.SwitchStmt:
		return a.execSwitch(typed, st)
	case *ast.TypeSwitchStmt:
		return a.execTypeSwitch(typed, st)
	case *ast.ForStmt:
		return a.execFor(typed, st)
	case *ast.RangeStmt:
		return a.execRangeLoop(typed, st)
	case *ast.SelectStmt:
		return a.execSelect(typed, st)
	case *ast.SendStmt:
		a.execSend(typed, st)
		return []flow{{state: st, kind: flowNormal}}
	case *ast.GoStmt:
		if typed.Call != nil {
			a.execCallEffect(typed.Call, st)
		}
		return []flow{{state: st, kind: flowNormal}}
	case *ast.DeferStmt:
		if typed.Call != nil {
			a.execCallEffect(typed.Call, st)
		}
		return []flow{{state: st, kind: flowNormal}}
	default:
		return []flow{{state: st, kind: flowNormal}}
	}
}

func (a *rangeFlow) execBranch(branch *ast.BranchStmt, st *flowState) []flow {
	if branch == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	switch branch.Tok {
	case token.BREAK:
		return []flow{{state: st, kind: flowBreak, branch: branch, target: a.branchTarget(branch)}}
	case token.CONTINUE:
		return []flow{{state: st, kind: flowContinue, branch: branch, target: a.branchTarget(branch)}}
	case token.GOTO:
		return []flow{{state: st, kind: flowGoto, branch: branch}}
	case token.FALLTHROUGH:
		return []flow{{state: st, kind: flowGoto, branch: branch}}
	default:
		return []flow{{state: st, kind: flowNormal}}
	}
}

func (a *rangeFlow) execExprStmt(stmt *ast.ExprStmt, st *flowState) []flow {
	if stmt == nil || stmt.X == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	if call, ok := unparen(stmt.X).(*ast.CallExpr); ok {
		if a.c.isBuiltin(call.Fun, "panic") {
			return []flow{{state: st, kind: flowTerminate}}
		}
		a.execCallEffect(call, st)
		return []flow{{state: st, kind: flowNormal}}
	}
	return []flow{{state: st, kind: flowNormal}}
}

func (a *rangeFlow) execCallEffect(call *ast.CallExpr, st *flowState) {
	if call == nil || st == nil {
		return
	}
	if a.c.isBuiltin(call.Fun, "delete") {
		if len(call.Args) >= 2 {
			mapDep, mapSig := a.exprEffectSig(call.Args[0], st)
			keyDep, keySig := a.exprEffectSig(call.Args[1], st)
			a.recordEffect(st, "delete", mapDep || keyDep, "delete:"+mapSig+":"+keySig)
		}
		return
	}
	if a.c.isBuiltin(call.Fun, "clear") {
		if len(call.Args) == 1 {
			dep, sig := a.exprEffectSig(call.Args[0], st)
			a.recordEffect(st, "clear", dep, "clear:"+sig)
		}
		return
	}
	if a.c.isBuiltin(call.Fun, "len") || a.c.isBuiltin(call.Fun, "cap") || a.c.isBuiltin(call.Fun, "min") || a.c.isBuiltin(call.Fun, "max") {
		return
	}
	dep := false
	var b []string
	if selector, ok := unparen(call.Fun).(*ast.SelectorExpr); ok {
		if value := a.evalExpr(selector.X, st); value.entryLike() || value.keyAlias {
			dep = true
			b = append(b, "recv:entry")
		}
	}
	for _, arg := range call.Args {
		argDep, argSig := a.exprEffectSig(arg, st)
		if argDep {
			dep = true
		}
		b = append(b, argSig)
	}
	a.recordEffect(st, "call", dep, "call:"+a.stableExprKey(call.Fun, st)+"("+joinStrings(b, ",")+")")
}

func (a *rangeFlow) execSend(send *ast.SendStmt, st *flowState) {
	if send == nil || st == nil {
		return
	}
	chanDep, chanSig := a.exprEffectSig(send.Chan, st)
	valDep, valSig := a.exprEffectSig(send.Value, st)
	a.recordEffect(st, "send", chanDep || valDep, "send:"+chanSig+":"+valSig)
}

func (a *rangeFlow) execAssign(stmt *ast.AssignStmt, st *flowState) []flow {
	if stmt == nil || st == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	values := make([]abstractValue, len(stmt.Lhs))
	if len(stmt.Rhs) == 1 && len(stmt.Lhs) > 1 {
		value := a.evalExpr(stmt.Rhs[0], st)
		for i := range values {
			values[i] = value
		}
	} else {
		for i := range stmt.Lhs {
			if i < len(stmt.Rhs) {
				values[i] = a.evalExpr(stmt.Rhs[i], st)
			} else {
				values[i] = independentValue()
			}
		}
	}
	for i, lhs := range stmt.Lhs {
		var rhs ast.Expr
		if i < len(stmt.Rhs) {
			rhs = stmt.Rhs[i]
		} else if len(stmt.Rhs) == 1 {
			rhs = stmt.Rhs[0]
		}
		a.assignTarget(lhs, rhs, values[i], stmt.Tok, stmt, st)
	}
	return []flow{{state: st, kind: flowNormal}}
}

func (a *rangeFlow) execDecl(decl *ast.DeclStmt, st *flowState) []flow {
	if decl == nil || st == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	gen, ok := decl.Decl.(*ast.GenDecl)
	if !ok || gen == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		if len(valueSpec.Values) == 0 {
			for _, name := range valueSpec.Names {
				if name == nil || name.Name == "_" {
					continue
				}
				obj := a.c.assignedObject(name)
				if obj != nil {
					st.env[obj] = zeroValueForType(obj.Type())
				}
			}
			continue
		}
		if len(valueSpec.Values) == 1 && len(valueSpec.Names) > 1 {
			value := a.evalExpr(valueSpec.Values[0], st)
			for _, name := range valueSpec.Names {
				if name == nil || name.Name == "_" {
					continue
				}
				if obj := a.c.assignedObject(name); obj != nil {
					st.env[obj] = value
				}
			}
			continue
		}
		for i, name := range valueSpec.Names {
			if name == nil || name.Name == "_" || i >= len(valueSpec.Values) {
				continue
			}
			obj := a.c.assignedObject(name)
			if obj == nil {
				continue
			}
			rhs := valueSpec.Values[i]
			value := a.evalExpr(rhs, st)
			if aggregate, ok := a.aggregateUpdateValue(name, rhs, token.ASSIGN, valueSpec, st); ok {
				value = aggregate
			}
			st.env[obj] = value
			a.copyStructFields(obj, rhs, st)
		}
	}
	return []flow{{state: st, kind: flowNormal}}
}

func (a *rangeFlow) execIncDec(stmt *ast.IncDecStmt, st *flowState) []flow {
	if stmt == nil || st == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	switch target := unparen(stmt.X).(type) {
	case *ast.Ident:
		if obj := a.c.assignedObject(target); obj != nil {
			st.env[obj] = abstractValue{kind: valAggregate, aggKind: aggCount, unsigned: isUnsignedType(obj.Type())}
		}
	case *ast.SelectorExpr:
		if key, ok := a.fieldKeyFor(target, st); ok {
			st.fields[key] = abstractValue{kind: valAggregate, aggKind: aggCount, unsigned: isUnsignedType(a.exprType(target))}
		}
	}
	return []flow{{state: st, kind: flowNormal}}
}

func (a *rangeFlow) assignTarget(lhs ast.Expr, rhs ast.Expr, value abstractValue, op token.Token, stmtNode ast.Node, st *flowState) {
	if lhs == nil || st == nil {
		return
	}
	lhs = unparen(lhs)
	if id, ok := lhs.(*ast.Ident); ok && id.Name == "_" {
		return
	}
	if op != token.ASSIGN && op != token.DEFINE {
		if aggregate, ok := a.aggregateUpdateValue(lhs, rhs, op, stmtNode, st); ok {
			value = aggregate
		} else if value.entryLike() {
			value = entryValue()
		}
	}
	if aggregate, ok := a.aggregateUpdateValue(lhs, rhs, op, stmtNode, st); ok && (op == token.ASSIGN || op == token.DEFINE) {
		value = aggregate
	}
	switch target := lhs.(type) {
	case *ast.Ident:
		obj := a.c.assignedObject(target)
		if obj == nil {
			return
		}
		if op == token.DEFINE || op == token.ASSIGN {
			if rhs != nil {
				a.copyStructFields(obj, rhs, st)
			}
		}
		st.env[obj] = value
	case *ast.SelectorExpr:
		key, ok := a.fieldKeyFor(target, st)
		if !ok {
			return
		}
		baseValue := a.evalExpr(target.X, st)
		baseObj, _ := a.resolveBaseObject(target.X, st)
		baseDep := baseValue.entryLike() || baseValue.keyAlias
		if baseDep || (a.isCallerOwnedPointer(baseObj) && value.entryLike()) {
			dep, sig := a.targetWriteSignature(target, value, baseDep, st)
			a.recordEffect(st, "write", dep, "write:"+sig)
		}
		st.fields[key] = value
	case *ast.IndexExpr:
		if a.c.pass.TypesInfo != nil {
			if _, isMap := typeMapCore(a.c.pass.TypesInfo.TypeOf(target.X)); isMap {
				baseObj, _ := a.resolveBaseObject(target.X, st)
				if baseObj != nil {
					if a.isCallerOwnedPointer(baseObj) {
						keyDep, keySig := a.exprEffectSig(target.Index, st)
						valDep, valSig := a.effectValueSignature(target, value, st)
						a.recordEffect(st, "mapwrite", keyDep || valDep, "mapwrite:"+objectKey(baseObj)+":"+keySig+":"+valSig)
					} else {
						st.env[baseObj] = abstractValue{kind: valCollection, collectionUpdated: true}
					}
				}
				return
			}
		}
		if key, ok := a.elementKeyFor(target, st); ok {
			baseValue := a.evalExpr(target.X, st)
			baseObj, _ := a.resolveBaseObject(target.X, st)
			baseDep := baseValue.entryLike() || baseValue.keyAlias
			if baseDep || (a.isCallerOwnedPointer(baseObj) && value.entryLike()) {
				dep, sig := a.targetWriteSignature(target, value, baseDep, st)
				a.recordEffect(st, "write", dep, "write:"+sig)
			}
			st.fields[key] = value
		}
	case *ast.StarExpr:
		if obj := a.pointerAliasObject(target.X, st); obj != nil {
			st.env[obj] = value
			return
		}
		baseObj := a.rootIdentObject(target.X)
		baseValue := a.evalExpr(target.X, st)
		baseDep := baseValue.entryLike() || baseValue.keyAlias
		if baseDep || a.isCallerOwnedPointer(baseObj) {
			dep, sig := a.targetWriteSignature(target, value, baseDep, st)
			a.recordEffect(st, "write", dep, "write:"+sig)
		}
	}
}

func (a *rangeFlow) targetWriteSignature(target ast.Expr, value abstractValue, baseDep bool, st *flowState) (bool, string) {
	valueDep, valueSig := a.effectValueSignature(target, value, st)
	targetSig := "base:i:" + a.stableExprKey(target, st)
	if baseDep {
		targetSig = "base:entry"
	}
	return baseDep || valueDep, targetSig + ":" + valueSig
}

func (a *rangeFlow) copyStructFields(target types.Object, rhs ast.Expr, st *flowState) {
	if target == nil || rhs == nil || st == nil {
		return
	}
	rhs = unparen(rhs)
	switch typed := rhs.(type) {
	case *ast.Ident:
		from := a.c.identObject(typed)
		if from == nil || from == target {
			return
		}
		for key, value := range st.fields {
			if key.base == from {
				st.fields[fieldKey{base: target, field: key.field}] = value
			}
		}
	case *ast.CompositeLit:
		typ := a.exprType(typed)
		if typ == nil {
			return
		}
		structure, ok := types.Unalias(typ).Underlying().(*types.Struct)
		if !ok || structure == nil {
			return
		}
		for i := 0; i < structure.NumFields(); i++ {
			field := structure.Field(i)
			if field == nil {
				continue
			}
			key := fieldKey{base: target, field: field.Name()}
			if _, exists := st.fields[key]; !exists {
				st.fields[key] = zeroValueForType(field.Type())
			}
		}
		for _, elt := range typed.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok || kv == nil {
				continue
			}
			ident, ok := unparen(kv.Key).(*ast.Ident)
			if !ok || ident == nil {
				continue
			}
			st.fields[fieldKey{base: target, field: ident.Name}] = a.evalExpr(kv.Value, st)
		}
	}
}

func (a *rangeFlow) execIf(stmt *ast.IfStmt, st *flowState) []flow {
	if stmt == nil || st == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	current := []*flowState{st}
	if stmt.Init != nil {
		var next []*flowState
		for _, state := range current {
			for _, result := range a.execStmt(stmt.Init, state) {
				if result.kind == flowNormal {
					next = append(next, result.state)
				}
			}
		}
		current = a.dedupStates(next)
	}
	var out []flow
	for _, state := range current {
		for _, thenState := range a.assume(stmt.Cond, true, state) {
			out = append(out, a.execStmt(stmt.Body, thenState)...)
		}
		for _, elseState := range a.assume(stmt.Cond, false, state) {
			if stmt.Else != nil {
				out = append(out, a.execStmt(stmt.Else, elseState)...)
			} else {
				out = append(out, flow{state: elseState, kind: flowNormal})
			}
		}
	}
	return out
}

func (a *rangeFlow) execSwitch(stmt *ast.SwitchStmt, st *flowState) []flow {
	if stmt == nil || st == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	current := []*flowState{st}
	if stmt.Init != nil {
		var next []*flowState
		for _, state := range current {
			for _, result := range a.execStmt(stmt.Init, state) {
				if result.kind == flowNormal {
					next = append(next, result.state)
				}
			}
		}
		current = a.dedupStates(next)
	}
	if stmt.Body == nil || len(stmt.Body.List) == 0 {
		var out []flow
		for _, state := range current {
			out = append(out, flow{state: state, kind: flowNormal})
		}
		return out
	}
	clauses := make([]*ast.CaseClause, 0, len(stmt.Body.List))
	for _, candidate := range stmt.Body.List {
		if clause, ok := candidate.(*ast.CaseClause); ok && clause != nil {
			clauses = append(clauses, clause)
		}
	}
	base := current
	var out []flow
	var fallthroughStates []*flowState
	for _, clause := range clauses {
		direct := base
		if clause.List != nil {
			direct = nil
			for _, expr := range clause.List {
				var cond ast.Expr
				if stmt.Tag != nil {
					cond = &ast.BinaryExpr{X: stmt.Tag, Op: token.EQL, Y: expr}
				} else {
					cond = expr
				}
				var matched []*flowState
				for _, state := range base {
					matched = append(matched, a.assume(cond, true, state)...)
				}
				direct = append(direct, matched...)
			}
		} else {
			direct = append([]*flowState(nil), base...)
		}
		entry := a.dedupStates(append(direct, fallthroughStates...))
		fallthroughStates = nil
		body := clause.Body
		hasFallthrough := false
		if len(body) > 0 {
			if branch, ok := body[len(body)-1].(*ast.BranchStmt); ok && branch.Tok == token.FALLTHROUGH {
				hasFallthrough = true
				body = body[:len(body)-1]
			}
		}
		for _, state := range entry {
			results := a.execBlock(body, state)
			for _, result := range results {
				if result.kind == flowNormal {
					if hasFallthrough {
						fallthroughStates = append(fallthroughStates, result.state)
					} else {
						out = append(out, result)
					}
					continue
				}
				if result.kind == flowBreak && a.targetMatchesNode(result.target, stmt) {
					out = append(out, flow{state: result.state, kind: flowNormal})
					continue
				}
				out = append(out, result)
			}
		}
		if clause.List != nil {
			nextBase := base
			for _, expr := range clause.List {
				var cond ast.Expr
				if stmt.Tag != nil {
					cond = &ast.BinaryExpr{X: stmt.Tag, Op: token.EQL, Y: expr}
				} else {
					cond = expr
				}
				var unmatched []*flowState
				for _, state := range nextBase {
					unmatched = append(unmatched, a.assume(cond, false, state)...)
				}
				nextBase = unmatched
			}
			base = a.dedupStates(nextBase)
		}
	}
	for _, state := range base {
		out = append(out, flow{state: state, kind: flowNormal})
	}
	return out
}

func (a *rangeFlow) execTypeSwitch(stmt *ast.TypeSwitchStmt, st *flowState) []flow {
	if stmt == nil || st == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	current := []*flowState{st}
	if stmt.Init != nil {
		var next []*flowState
		for _, state := range current {
			for _, result := range a.execStmt(stmt.Init, state) {
				if result.kind == flowNormal {
					next = append(next, result.state)
				}
			}
		}
		current = a.dedupStates(next)
	}
	var asserted ast.Expr
	switch assign := stmt.Assign.(type) {
	case *ast.AssignStmt:
		if len(assign.Rhs) == 1 {
			if assertion, ok := unparen(assign.Rhs[0]).(*ast.TypeAssertExpr); ok {
				asserted = assertion.X
			}
		}
	case *ast.ExprStmt:
		if assertion, ok := unparen(assign.X).(*ast.TypeAssertExpr); ok {
			asserted = assertion.X
		}
	}
	var out []flow
	if stmt.Body == nil || len(stmt.Body.List) == 0 {
		for _, state := range current {
			out = append(out, flow{state: state, kind: flowNormal})
		}
		return out
	}
	for _, candidate := range stmt.Body.List {
		clause, ok := candidate.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		for _, state := range current {
			next := state.clone()
			if asserted != nil && a.c.pass.TypesInfo != nil {
				if variable, ok := a.c.pass.TypesInfo.Implicits[clause].(*types.Var); ok && variable != nil {
					next.env[variable] = a.evalExpr(asserted, state)
				}
			}
			results := a.execBlock(clause.Body, next)
			for _, result := range results {
				if result.kind == flowBreak && a.targetMatchesNode(result.target, stmt) {
					out = append(out, flow{state: result.state, kind: flowNormal})
					continue
				}
				out = append(out, result)
			}
		}
	}
	for _, state := range current {
		out = append(out, flow{state: state, kind: flowNormal})
	}
	return out
}

func (a *rangeFlow) execFor(stmt *ast.ForStmt, st *flowState) []flow {
	if stmt == nil || st == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	initial := []*flowState{st}
	if stmt.Init != nil {
		var next []*flowState
		for _, state := range initial {
			for _, result := range a.execStmt(stmt.Init, state) {
				if result.kind == flowNormal {
					next = append(next, result.state)
				}
			}
		}
		initial = a.dedupStates(next)
	}
	var done []flow
	current := initial
	for iteration := 0; iteration < 3 && len(current) > 0; iteration++ {
		var next []*flowState
		for _, state := range current {
			bodyStates := []*flowState{state}
			if stmt.Cond != nil {
				bodyStates = nil
				bodyStates = append(bodyStates, a.assume(stmt.Cond, true, state)...)
				for _, exitState := range a.assume(stmt.Cond, false, state) {
					done = append(done, flow{state: exitState, kind: flowNormal})
				}
			}
			for _, bodyState := range bodyStates {
				for _, result := range a.execStmt(stmt.Body, bodyState) {
					switch result.kind {
					case flowNormal, flowContinue:
						if result.kind == flowContinue && !a.targetMatchesNode(result.target, stmt) {
							done = append(done, result)
							continue
						}
						after := []*flowState{result.state}
						if stmt.Post != nil {
							var posted []*flowState
							for _, nextState := range after {
								for _, postResult := range a.execStmt(stmt.Post, nextState) {
									if postResult.kind == flowNormal {
										posted = append(posted, postResult.state)
									} else {
										done = append(done, postResult)
									}
								}
							}
							after = posted
						}
						next = append(next, after...)
					case flowBreak:
						if a.targetMatchesNode(result.target, stmt) {
							done = append(done, flow{state: result.state, kind: flowNormal})
						} else {
							done = append(done, result)
						}
					default:
						done = append(done, result)
					}
				}
			}
		}
		current = a.dedupStates(next)
	}
	for _, state := range current {
		done = append(done, flow{state: state, kind: flowNormal})
	}
	return done
}

func (a *rangeFlow) execRangeLoop(stmt *ast.RangeStmt, st *flowState) []flow {
	if stmt == nil || st == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	xValue := a.evalExpr(stmt.X, st)
	keyValue := independentValue()
	valueValue := independentValue()
	if _, isMap := typeMapCore(a.exprType(stmt.X)); isMap || xValue.entryLike() {
		keyValue = entryValue()
		keyValue.keyAlias = false
		valueValue = entryValue()
	}
	var done []flow
	current := []*flowState{st}
	for iteration := 0; iteration < 3 && len(current) > 0; iteration++ {
		var next []*flowState
		for _, state := range current {
			iterState := state.clone()
			if stmt.Key != nil {
				a.assignRangeTarget(stmt.Key, keyValue, iterState)
			}
			if stmt.Value != nil {
				a.assignRangeTarget(stmt.Value, valueValue, iterState)
			}
			for _, result := range a.execStmt(stmt.Body, iterState) {
				switch result.kind {
				case flowNormal, flowContinue:
					if result.kind == flowContinue && !a.targetMatchesNode(result.target, stmt) {
						done = append(done, result)
						continue
					}
					next = append(next, result.state)
				case flowBreak:
					if a.targetMatchesNode(result.target, stmt) {
						done = append(done, flow{state: result.state, kind: flowNormal})
					} else {
						done = append(done, result)
					}
				default:
					done = append(done, result)
				}
			}
		}
		current = a.dedupStates(next)
	}
	for _, state := range current {
		done = append(done, flow{state: state, kind: flowNormal})
	}
	return done
}

func (a *rangeFlow) execSelect(stmt *ast.SelectStmt, st *flowState) []flow {
	if stmt == nil || st == nil || stmt.Body == nil {
		return []flow{{state: st, kind: flowNormal}}
	}
	var out []flow
	for _, candidate := range stmt.Body.List {
		clause, ok := candidate.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		next := st.clone()
		if clause.Comm != nil {
			if assign, ok := clause.Comm.(*ast.AssignStmt); ok {
				for i, lhs := range assign.Lhs {
					value := independentValue()
					if i < len(assign.Rhs) {
						value = a.evalExpr(assign.Rhs[i], next)
					}
					a.assignTarget(lhs, nil, value, token.ASSIGN, clause, next)
				}
			}
		}
		for _, result := range a.execBlock(clause.Body, next) {
			if result.kind == flowBreak && a.targetMatchesNode(result.target, stmt) {
				out = append(out, flow{state: result.state, kind: flowNormal})
				continue
			}
			out = append(out, result)
		}
	}
	return out
}

func (a *rangeFlow) assignRangeTarget(target ast.Expr, value abstractValue, st *flowState) {
	if target == nil || st == nil {
		return
	}
	a.assignTarget(target, nil, value, token.ASSIGN, a.stmt, st)
}

func (a *rangeFlow) branchTarget(branch *ast.BranchStmt) ast.Node {
	if branch == nil {
		return nil
	}
	if branch.Label != nil {
		for node := ast.Node(branch); node != nil; node = a.c.parents[node] {
			if labeled, ok := node.(*ast.LabeledStmt); ok && labeled != nil && labeled.Label != nil && labeled.Label.Name == branch.Label.Name {
				return labeled
			}
		}
		return nil
	}
	if branch.Tok != token.BREAK && branch.Tok != token.CONTINUE {
		return nil
	}
	for node := ast.Node(branch); node != nil; node = a.c.parents[node] {
		switch node.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			return node
		case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			if branch.Tok == token.BREAK {
				return node
			}
		}
	}
	return nil
}

func (a *rangeFlow) targetMatchesNode(target ast.Node, node ast.Node) bool {
	if target == nil || node == nil {
		return false
	}
	return unwrapLabeledNode(target) == node
}

func unwrapLabeledNode(node ast.Node) ast.Node {
	if labeled, ok := node.(*ast.LabeledStmt); ok && labeled != nil {
		return labeled.Stmt
	}
	return node
}

func (a *rangeFlow) nodeIsAncestorOf(ancestor ast.Node, node ast.Node) bool {
	if ancestor == nil || node == nil {
		return false
	}
	for current := node; current != nil; current = a.c.parents[current] {
		if current == ancestor {
			return true
		}
	}
	return false
}

func (a *rangeFlow) recordEffect(st *flowState, kind string, dep bool, sig string) {
	if st == nil {
		return
	}
	for _, existing := range st.effects {
		if existing.kind == kind && existing.sig == sig {
			return
		}
	}
	st.effects = append(st.effects, effectRecord{kind: kind, dep: dep, sig: sig})
}

func (a *rangeFlow) exprEffectSig(expr ast.Expr, st *flowState) (bool, string) {
	value := a.evalExpr(expr, st)
	if value.hasConst {
		return false, "c:" + value.constKey
	}
	if value.keyAlias && st != nil && st.keyExact != "" {
		return false, "key:" + st.keyExact
	}
	if value.entryLike() || value.keyAlias {
		return true, "entry"
	}
	if value.constKey != "" {
		return false, "i:" + value.constKey
	}
	return false, "i:" + a.stableExprKey(expr, st)
}

func (a *rangeFlow) effectValueSignature(expr ast.Expr, value abstractValue, st *flowState) (bool, string) {
	if value.hasConst {
		return false, "c:" + value.constKey
	}
	if value.keyAlias && st != nil && st.keyExact != "" {
		return false, "key:" + st.keyExact
	}
	if value.entryLike() || value.keyAlias {
		return true, "entry"
	}
	if value.constKey != "" {
		return false, "i:" + value.constKey
	}
	return false, "i:" + a.stableExprKey(expr, st)
}

func zeroValueForType(typ types.Type) abstractValue {
	if typ == nil {
		return independentValue()
	}
	typ = types.Unalias(typ)
	switch underlying := typ.Underlying().(type) {
	case *types.Basic:
		switch {
		case underlying.Info()&types.IsBoolean != 0:
			return constValue("false")
		case underlying.Info()&types.IsString != 0:
			return constValue("v:\"\"")
		case underlying.Info()&(types.IsInteger|types.IsFloat|types.IsComplex) != 0:
			return constValue("v:0")
		default:
			return constValue("nil")
		}
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Signature, *types.Interface:
		return constValue("nil")
	default:
		value := independentValue()
		value.constKey = "zero:" + types.TypeString(typ, func(p *types.Package) string { return p.Path() })
		return value
	}
}

func joinStrings(values []string, sep string) string {
	if len(values) == 0 {
		return ""
	}
	out := values[0]
	for _, value := range values[1:] {
		out += sep + value
	}
	return out
}

func (a *rangeFlow) describeState(st *flowState) string {
	if st == nil {
		return "nil"
	}
	return fmt.Sprintf("env=%d fields=%d effects=%d", len(st.env), len(st.fields), len(st.effects))
}
