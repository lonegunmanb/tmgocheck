package nondeterministic_map_first

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

func (a *rangeFlow) evalExpr(expr ast.Expr, st *flowState) abstractValue {
	if expr == nil || st == nil {
		return independentValue()
	}
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.BasicLit:
		return constValue("v:" + typed.Value)
	case *ast.Ident:
		return a.evalIdent(typed, st)
	case *ast.SelectorExpr:
		return a.evalSelector(typed, st)
	case *ast.StarExpr:
		return a.evalStar(typed, st)
	case *ast.UnaryExpr:
		return a.evalUnary(typed, st)
	case *ast.BinaryExpr:
		return a.evalBinary(typed, st)
	case *ast.CallExpr:
		return a.evalCall(typed, st)
	case *ast.IndexExpr:
		return a.evalIndex(typed, st)
	case *ast.SliceExpr:
		value := a.evalExpr(typed.X, st)
		if value.entryLike() {
			return entryValue()
		}
		return value
	case *ast.TypeAssertExpr:
		value := a.evalExpr(typed.X, st)
		if value.entryLike() {
			return entryValue()
		}
		return independentValue()
	case *ast.CompositeLit:
		return independentValue()
	case *ast.FuncLit:
		return independentValue()
	default:
		return independentValue()
	}
}

func (a *rangeFlow) evalIdent(id *ast.Ident, st *flowState) abstractValue {
	if id == nil {
		return independentValue()
	}
	if id.Name == "true" {
		return constValue("true")
	}
	if id.Name == "false" {
		return constValue("false")
	}
	if id.Name == "nil" {
		return constValue("nil")
	}
	obj := a.c.identObject(id)
	if obj == nil {
		return independentValue()
	}
	if value, ok := st.env[obj]; ok {
		if value.aliasObj != nil {
			return independentValue()
		}
		if value.kind == valEntry || value.kind == valAggregate || value.kind == valCollection {
			return value
		}
		if a.hasDependentField(obj, st) {
			return entryValue()
		}
		return value
	}
	if obj == a.keyObj {
		value := entryValue()
		value.keyAlias = true
		return value
	}
	if obj == a.valueObj {
		return entryValue()
	}
	if a.hasDependentField(obj, st) {
		return entryValue()
	}
	if tv, ok := a.c.pass.TypesInfo.Types[id]; ok && tv.Value != nil {
		return constValue("v:" + tv.Value.ExactString())
	}
	if _, ok := obj.(*types.Const); ok {
		if tv, ok := a.c.pass.TypesInfo.Types[id]; ok && tv.Value != nil {
			return constValue("v:" + tv.Value.ExactString())
		}
	}
	value := independentValue()
	value.constKey = "obj:" + objectKey(obj)
	return value
}

func (a *rangeFlow) evalSelector(sel *ast.SelectorExpr, st *flowState) abstractValue {
	if sel == nil {
		return independentValue()
	}
	if key, ok := a.fieldKeyFor(sel, st); ok {
		if value, ok := st.fields[key]; ok {
			return value
		}
	}
	base := a.evalExpr(sel.X, st)
	if base.aliasObj != nil {
		if key, ok := a.fieldKeyFor(sel, st); ok {
			if value, ok := st.fields[key]; ok {
				return value
			}
		}
	}
	if base.entryLike() || base.keyAlias {
		return entryValue()
	}
	if a.c.pass.TypesInfo != nil {
		if selection, ok := a.c.pass.TypesInfo.Selections[sel]; ok && selection != nil && selection.Kind() == types.MethodVal {
			return independentValue()
		}
	}
	value := independentValue()
	value.constKey = "expr:" + a.stableExprKey(sel, st)
	return value
}

func (a *rangeFlow) evalStar(star *ast.StarExpr, st *flowState) abstractValue {
	if star == nil {
		return independentValue()
	}
	if obj := a.pointerAliasObject(star.X, st); obj != nil {
		return a.wholeObjectValue(obj, st)
	}
	value := a.evalExpr(star.X, st)
	if value.entryLike() || value.keyAlias {
		return entryValue()
	}
	return independentValue()
}

func (a *rangeFlow) evalUnary(unary *ast.UnaryExpr, st *flowState) abstractValue {
	if unary == nil {
		return independentValue()
	}
	switch unary.Op {
	case token.AND:
		if obj := a.aliasableObject(unary.X, st); obj != nil {
			value := independentValue()
			value.aliasObj = obj
			return value
		}
		return independentValue()
	case token.NOT:
		value := a.evalExpr(unary.X, st)
		if value.hasConst {
			if parsed, ok := parseBoolConst(value.constKey); ok {
				return boolConstValue(!parsed)
			}
		}
		if value.entryLike() || value.keyAlias {
			return entryValue()
		}
		return independentValue()
	default:
		value := a.evalExpr(unary.X, st)
		if value.hasConst {
			if tv, ok := a.c.pass.TypesInfo.Types[unary]; ok && tv.Value != nil {
				return constValue("v:" + tv.Value.ExactString())
			}
			return value
		}
		if value.entryLike() || value.keyAlias {
			return entryValue()
		}
		return independentValue()
	}
}

func (a *rangeFlow) evalBinary(binary *ast.BinaryExpr, st *flowState) abstractValue {
	if binary == nil {
		return independentValue()
	}
	left := a.evalExpr(binary.X, st)
	right := a.evalExpr(binary.Y, st)
	if left.entryLike() || right.entryLike() || left.keyAlias || right.keyAlias {
		if binary.Op == token.LAND || binary.Op == token.LOR {
			if left.hasConst && right.hasConst {
				if lv, ok := parseBoolConst(left.constKey); ok {
					if rv, ok := parseBoolConst(right.constKey); ok {
						if binary.Op == token.LAND {
							return boolConstValue(lv && rv)
						}
						return boolConstValue(lv || rv)
					}
				}
			}
		}
		return entryValue()
	}
	if left.hasConst && right.hasConst {
		if tv, ok := a.c.pass.TypesInfo.Types[binary]; ok && tv.Value != nil {
			return constValue("v:" + tv.Value.ExactString())
		}
		if binary.Op == token.EQL || binary.Op == token.NEQ {
			if left.constKey == right.constKey {
				return boolConstValue(binary.Op == token.EQL)
			}
		}
	}
	value := independentValue()
	value.constKey = "expr:" + a.stableExprKey(binary, st)
	return value
}

func (a *rangeFlow) evalCall(call *ast.CallExpr, st *flowState) abstractValue {
	if call == nil {
		return independentValue()
	}
	if a.c.isBuiltin(call.Fun, "len") || a.c.isBuiltin(call.Fun, "cap") {
		if len(call.Args) == 1 {
			arg := a.evalExpr(call.Args[0], st)
			if arg.kind == valEntry {
				return entryValue()
			}
		}
		return independentValue()
	}
	if a.c.isBuiltin(call.Fun, "append") {
		return abstractValue{kind: valCollection, collectionUpdated: true}
	}
	if a.c.isBuiltin(call.Fun, "min") || a.c.isBuiltin(call.Fun, "max") {
		kind := aggMin
		if a.c.isBuiltin(call.Fun, "max") {
			kind = aggMax
		}
		for _, arg := range call.Args {
			value := a.evalExpr(arg, st)
			if value.kind == valAggregate && value.aggKind == kind {
				return value
			}
		}
		for _, arg := range call.Args {
			if a.evalExpr(arg, st).entryLike() {
				return entryValue()
			}
		}
		return independentValue()
	}
	for _, name := range []string{"make", "new", "copy", "complex", "real", "imag", "delete", "clear", "close", "panic", "recover"} {
		if a.c.isBuiltin(call.Fun, name) {
			return independentValue()
		}
	}
	if a.c.pass.TypesInfo != nil {
		if tv, ok := a.c.pass.TypesInfo.Types[call.Fun]; ok && tv.IsType() && len(call.Args) == 1 {
			return a.evalExpr(call.Args[0], st)
		}
	}
	depends := false
	if selector, ok := unparen(call.Fun).(*ast.SelectorExpr); ok {
		if base := a.evalExpr(selector.X, st); base.entryLike() || base.keyAlias {
			depends = true
		}
	}
	for _, arg := range call.Args {
		if value := a.evalExpr(arg, st); value.entryLike() || value.keyAlias {
			depends = true
		}
	}
	if depends {
		return entryValue()
	}
	value := independentValue()
	value.constKey = "call:" + a.stableExprKey(call, st)
	return value
}

func (a *rangeFlow) evalIndex(index *ast.IndexExpr, st *flowState) abstractValue {
	if index == nil {
		return independentValue()
	}
	if key, ok := a.elementKeyFor(index, st); ok {
		if value, ok := st.fields[key]; ok {
			return value
		}
	}
	base := a.evalExpr(index.X, st)
	if base.entryLike() || base.keyAlias {
		return entryValue()
	}
	return independentValue()
}

func (a *rangeFlow) wholeObjectValue(obj types.Object, st *flowState) abstractValue {
	if obj == nil || st == nil {
		return independentValue()
	}
	if value, ok := st.env[obj]; ok {
		if value.aliasObj != nil {
			return independentValue()
		}
		if value.kind == valEntry || value.kind == valAggregate || value.kind == valCollection {
			return value
		}
		if a.hasDependentField(obj, st) {
			return entryValue()
		}
		return value
	}
	if a.hasDependentField(obj, st) {
		return entryValue()
	}
	value := independentValue()
	value.constKey = "obj:" + objectKey(obj)
	return value
}

func (a *rangeFlow) hasDependentField(obj types.Object, st *flowState) bool {
	if obj == nil || st == nil {
		return false
	}
	for key, value := range st.fields {
		if key.base == obj && value.entryLike() {
			return true
		}
	}
	return false
}

func (a *rangeFlow) resolveBaseObject(expr ast.Expr, st *flowState) (types.Object, bool) {
	if expr == nil {
		return nil, false
	}
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		obj := a.c.identObject(typed)
		if obj == nil {
			return nil, false
		}
		if value, ok := st.env[obj]; ok && value.aliasObj != nil {
			return value.aliasObj, true
		}
		return obj, true
	case *ast.StarExpr:
		return a.resolveBaseObject(typed.X, st)
	default:
		return nil, false
	}
}

func (a *rangeFlow) fieldKeyFor(sel *ast.SelectorExpr, st *flowState) (fieldKey, bool) {
	if sel == nil {
		return fieldKey{}, false
	}
	field := sel.Sel.Name
	expr := unparen(sel.X)
	for {
		switch typed := expr.(type) {
		case *ast.Ident:
			base, ok := a.resolveBaseObject(typed, st)
			if !ok {
				return fieldKey{}, false
			}
			return fieldKey{base: base, field: field}, true
		case *ast.SelectorExpr:
			field = typed.Sel.Name + "." + field
			expr = unparen(typed.X)
		case *ast.StarExpr:
			expr = unparen(typed.X)
		default:
			return fieldKey{}, false
		}
	}
}

func (a *rangeFlow) elementKeyFor(index *ast.IndexExpr, st *flowState) (fieldKey, bool) {
	if index == nil || a.c.pass.TypesInfo == nil {
		return fieldKey{}, false
	}
	if _, ok := typeMapCore(a.c.pass.TypesInfo.TypeOf(index.X)); ok {
		return fieldKey{}, false
	}
	base, ok := a.resolveBaseObject(index.X, st)
	if !ok {
		return fieldKey{}, false
	}
	return fieldKey{base: base, field: "[" + a.stableExprKey(index.Index, st) + "]"}, true
}

func (a *rangeFlow) aliasableObject(expr ast.Expr, st *flowState) types.Object {
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		obj := a.c.identObject(typed)
		if obj == nil {
			return nil
		}
		if value, ok := st.env[obj]; ok && value.aliasObj != nil {
			return value.aliasObj
		}
		return obj
	case *ast.StarExpr:
		return a.pointerAliasObject(typed.X, st)
	case *ast.SelectorExpr:
		base := a.rootIdentObject(typed.X)
		return base
	default:
		return nil
	}
}

func (a *rangeFlow) pointerAliasObject(expr ast.Expr, st *flowState) types.Object {
	expr = unparen(expr)
	id, ok := expr.(*ast.Ident)
	if !ok {
		return nil
	}
	obj := a.c.identObject(id)
	if obj == nil {
		return nil
	}
	if value, ok := st.env[obj]; ok {
		return value.aliasObj
	}
	return nil
}

func (a *rangeFlow) rootIdentObject(expr ast.Expr) types.Object {
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		return a.c.identObject(typed)
	case *ast.StarExpr:
		return a.rootIdentObject(typed.X)
	case *ast.SelectorExpr:
		return a.rootIdentObject(typed.X)
	default:
		return nil
	}
}

func (a *rangeFlow) knownBool(expr ast.Expr, st *flowState) (bool, bool) {
	if expr == nil || st == nil {
		return false, false
	}
	expr = unparen(expr)
	if a.c.pass.TypesInfo != nil {
		if tv, ok := a.c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.Bool {
			return constant.BoolVal(tv.Value), true
		}
	}
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed.Name == "true" {
			return true, true
		}
		if typed.Name == "false" {
			return false, true
		}
		obj := a.c.identObject(typed)
		if obj != nil {
			if value, ok := st.env[obj]; ok && value.hasConst {
				return parseBoolConst(value.constKey)
			}
		}
	case *ast.SelectorExpr:
		if key, ok := a.fieldKeyFor(typed, st); ok {
			if value, ok := st.fields[key]; ok && value.hasConst {
				return parseBoolConst(value.constKey)
			}
		}
	case *ast.UnaryExpr:
		if typed.Op == token.NOT {
			if value, ok := a.knownBool(typed.X, st); ok {
				return !value, true
			}
		}
	case *ast.BinaryExpr:
		if typed.Op == token.LAND || typed.Op == token.LOR {
			left, lok := a.knownBool(typed.X, st)
			right, rok := a.knownBool(typed.Y, st)
			if lok && rok {
				if typed.Op == token.LAND {
					return left && right, true
				}
				return left || right, true
			}
		}
	}
	return false, false
}

func (a *rangeFlow) assume(cond ast.Expr, truth bool, st *flowState) []*flowState {
	if cond == nil || st == nil {
		return nil
	}
	cond = unparen(cond)
	if known, ok := a.knownBool(cond, st); ok {
		if known != truth {
			return nil
		}
		return []*flowState{st}
	}
	st = st.clone()
	if a.conditionDependsOnEntry(cond, st) {
		st.entryConditional = true
	}
	switch typed := cond.(type) {
	case *ast.UnaryExpr:
		if typed.Op == token.NOT {
			return a.assume(typed.X, !truth, st)
		}
	case *ast.BinaryExpr:
		switch typed.Op {
		case token.LAND:
			if truth {
				states := a.assume(typed.X, true, st)
				var out []*flowState
				for _, next := range states {
					out = append(out, a.assume(typed.Y, true, next)...)
				}
				return out
			}
			out := a.assume(typed.X, false, st)
			for _, next := range a.assume(typed.X, true, st) {
				out = append(out, a.assume(typed.Y, false, next)...)
			}
			return out
		case token.LOR:
			if !truth {
				states := a.assume(typed.X, false, st)
				var out []*flowState
				for _, next := range states {
					out = append(out, a.assume(typed.Y, false, next)...)
				}
				return out
			}
			out := a.assume(typed.X, true, st)
			for _, next := range a.assume(typed.X, false, st) {
				out = append(out, a.assume(typed.Y, true, next)...)
			}
			return out
		case token.EQL, token.NEQ:
			if out := a.assumeKeyComparison(typed, truth, st); out != nil {
				return out
			}
			if out := a.assumeEquality(typed, truth, st); out != nil {
				return out
			}
		}
	case *ast.Ident:
		if a.isBoolExpr(typed) {
			if obj := a.c.identObject(typed); obj != nil {
				a.refineEnvConst(st, obj, boolConstKey(truth))
				return []*flowState{st}
			}
		}
	case *ast.SelectorExpr:
		if a.isBoolExpr(typed) {
			if key, ok := a.fieldKeyFor(typed, st); ok {
				a.refineFieldConst(st, key, boolConstKey(truth))
				return []*flowState{st}
			}
		}
	}
	return []*flowState{st}
}

func (a *rangeFlow) conditionDependsOnEntry(cond ast.Expr, st *flowState) bool {
	value := a.evalExpr(cond, st)
	return value.entryLike() || value.keyAlias
}

func (a *rangeFlow) assumeKeyComparison(binary *ast.BinaryExpr, truth bool, st *flowState) []*flowState {
	leftKey := a.isKeyExpr(binary.X, st)
	rightKey := a.isKeyExpr(binary.Y, st)
	if !leftKey && !rightKey {
		return nil
	}
	if leftKey && rightKey {
		st.keyNonInvariant = true
		return []*flowState{st}
	}
	var other ast.Expr
	if leftKey {
		other = binary.Y
	} else {
		other = binary.X
	}
	exact := (binary.Op == token.EQL && truth) || (binary.Op == token.NEQ && !truth)
	invariant := a.loopInvariant(other, st)
	key := ""
	if invariant {
		key = a.canonicalKeyExpr(other, st)
	}
	if !exact {
		if key != "" {
			if st.keyExact == key {
				return nil
			}
			st.keyExcluded[key] = true
		}
		return []*flowState{st}
	}
	if !invariant || key == "" {
		if st.keyExact == "" {
			st.keyNonInvariant = true
		}
		return []*flowState{st}
	}
	if st.keyExcluded[key] {
		return nil
	}
	if st.keyExact != "" && st.keyExact != key {
		return nil
	}
	st.keyExact = key
	return []*flowState{st}
}

func (a *rangeFlow) assumeEquality(binary *ast.BinaryExpr, truth bool, st *flowState) []*flowState {
	equality := (binary.Op == token.EQL && truth) || (binary.Op == token.NEQ && !truth)
	inequality := (binary.Op == token.NEQ && truth) || (binary.Op == token.EQL && !truth)
	if !equality && !inequality {
		return nil
	}
	leftRefinable := a.refinableExpr(binary.X, st)
	rightRefinable := a.refinableExpr(binary.Y, st)
	if !leftRefinable && !rightRefinable {
		return nil
	}
	var target ast.Expr
	var other ast.Expr
	if leftRefinable {
		target, other = binary.X, binary.Y
	} else {
		target, other = binary.Y, binary.X
	}
	otherValue := a.evalExpr(other, st)
	if equality {
		if otherValue.hasConst || (otherValue.kind == valIndependent && otherValue.constKey != "") {
			key := otherValue.constKey
			if key == "" {
				key = "expr:" + a.stableExprKey(other, st)
			}
			a.refineExprValue(st, target, key, true)
			return []*flowState{st}
		}
		return []*flowState{st}
	}
	if otherValue.hasConst {
		if otherBool, ok := parseBoolConst(otherValue.constKey); ok && a.isBoolExpr(target) {
			a.refineExprValue(st, target, boolConstKey(!otherBool), true)
		}
	}
	return []*flowState{st}
}

func (a *rangeFlow) refinableExpr(expr ast.Expr, st *flowState) bool {
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		obj := a.c.identObject(typed)
		return obj != nil && obj != a.keyObj
	case *ast.SelectorExpr:
		_, ok := a.fieldKeyFor(typed, st)
		return ok
	case *ast.StarExpr:
		return a.pointerAliasObject(typed.X, st) != nil
	case *ast.IndexExpr:
		_, ok := a.elementKeyFor(typed, st)
		return ok
	default:
		return false
	}
}

func (a *rangeFlow) refineExprValue(st *flowState, expr ast.Expr, key string, hasConst bool) {
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if obj := a.c.identObject(typed); obj != nil {
			a.refineEnvConst(st, obj, key)
			if value, ok := st.env[obj]; ok {
				value.hasConst = hasConst
				st.env[obj] = value
			}
		}
	case *ast.SelectorExpr:
		if field, ok := a.fieldKeyFor(typed, st); ok {
			a.refineFieldConst(st, field, key)
			if value, ok := st.fields[field]; ok {
				value.hasConst = hasConst
				st.fields[field] = value
			}
		}
	case *ast.StarExpr:
		if obj := a.pointerAliasObject(typed.X, st); obj != nil {
			a.refineEnvConst(st, obj, key)
			if value, ok := st.env[obj]; ok {
				value.hasConst = hasConst
				st.env[obj] = value
			}
		}
	case *ast.IndexExpr:
		if field, ok := a.elementKeyFor(typed, st); ok {
			a.refineFieldConst(st, field, key)
			if value, ok := st.fields[field]; ok {
				value.hasConst = hasConst
				st.fields[field] = value
			}
		}
	}
}

func (a *rangeFlow) refineEnvConst(st *flowState, obj types.Object, key string) {
	if obj == nil || st == nil {
		return
	}
	value, ok := st.env[obj]
	if !ok {
		value = a.evalIdent(a.identForObject(obj), st)
	}
	value.hasConst = true
	value.constKey = key
	if value.kind != valAggregate && value.kind != valCollection {
		value.kind = valIndependent
	}
	st.env[obj] = value
}

func (a *rangeFlow) refineFieldConst(st *flowState, key fieldKey, constKey string) {
	value := st.fields[key]
	value.hasConst = true
	value.constKey = constKey
	if value.kind != valAggregate && value.kind != valCollection {
		value.kind = valIndependent
	}
	st.fields[key] = value
}

func (a *rangeFlow) identForObject(obj types.Object) *ast.Ident {
	if obj == nil {
		return nil
	}
	return &ast.Ident{Name: obj.Name()}
}

func (a *rangeFlow) isKeyExpr(expr ast.Expr, st *flowState) bool {
	expr = unparen(expr)
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	obj := a.c.identObject(id)
	if obj == nil {
		return false
	}
	if obj == a.keyObj {
		return true
	}
	value, ok := st.env[obj]
	return ok && value.keyAlias
}

func (a *rangeFlow) loopInvariant(expr ast.Expr, st *flowState) bool {
	if expr == nil {
		return false
	}
	invariant := true
	ast.Inspect(expr, func(node ast.Node) bool {
		if !invariant || node == nil {
			return false
		}
		switch typed := node.(type) {
		case *ast.CallExpr:
			invariant = false
			return false
		case *ast.FuncLit:
			invariant = false
			return false
		case *ast.Ident:
			obj := a.c.identObject(typed)
			if obj == nil {
				return true
			}
			if obj == a.keyObj || obj == a.valueObj || a.mutatedInLoop[obj] {
				invariant = false
				return false
			}
		}
		return true
	})
	return invariant
}

func (a *rangeFlow) canonicalKeyExpr(expr ast.Expr, st *flowState) string {
	expr = unparen(expr)
	if id, ok := expr.(*ast.Ident); ok {
		if obj := a.c.identObject(id); obj != nil {
			if value, ok := st.env[obj]; ok && value.constKey != "" && !value.entryLike() {
				return value.constKey
			}
			return objectKey(obj)
		}
	}
	if value := a.evalExpr(expr, st); value.hasConst && value.constKey != "" {
		return value.constKey
	}
	return a.stableExprKey(expr, st)
}

func (a *rangeFlow) stableExprKey(expr ast.Expr, st *flowState) string {
	if expr == nil {
		return ""
	}
	expr = unparen(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if obj := a.c.identObject(typed); obj != nil {
			return objectKey(obj)
		}
		return typed.Name
	case *ast.BasicLit:
		return typed.Value
	case *ast.SelectorExpr:
		return a.stableExprKey(typed.X, st) + "." + typed.Sel.Name
	case *ast.StarExpr:
		return "*" + a.stableExprKey(typed.X, st)
	case *ast.UnaryExpr:
		return typed.Op.String() + a.stableExprKey(typed.X, st)
	case *ast.BinaryExpr:
		return a.stableExprKey(typed.X, st) + typed.Op.String() + a.stableExprKey(typed.Y, st)
	case *ast.IndexExpr:
		return a.stableExprKey(typed.X, st) + "[" + a.stableExprKey(typed.Index, st) + "]"
	case *ast.SliceExpr:
		return a.stableExprKey(typed.X, st) + "[" + a.stableExprKey(typed.Low, st) + ":" + a.stableExprKey(typed.High, st) + "]"
	case *ast.CallExpr:
		var b strings.Builder
		b.WriteString(a.stableExprKey(typed.Fun, st))
		b.WriteByte('(')
		for i, arg := range typed.Args {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(a.stableExprKey(arg, st))
		}
		b.WriteByte(')')
		return b.String()
	case *ast.TypeAssertExpr:
		return a.stableExprKey(typed.X, st) + ".(" + a.stableTypeKey(typed.Type) + ")"
	case *ast.CompositeLit:
		return "composite:" + a.stableTypeKey(typed.Type)
	default:
		return fmt.Sprintf("expr:%T:%d", expr, expr.Pos())
	}
}

func (a *rangeFlow) stableTypeKey(expr ast.Expr) string {
	if expr == nil {
		return ""
	}
	if a.c.pass.TypesInfo != nil {
		if typ := a.c.pass.TypesInfo.TypeOf(expr); typ != nil {
			return types.TypeString(typ, func(p *types.Package) string { return p.Path() })
		}
	}
	return fmt.Sprintf("%T", expr)
}

func (a *rangeFlow) isBoolExpr(expr ast.Expr) bool {
	if expr == nil || a.c.pass.TypesInfo == nil {
		return false
	}
	return isBoolType(a.c.pass.TypesInfo.TypeOf(expr))
}

func (a *rangeFlow) aggregateUpdateValue(lhs ast.Expr, rhs ast.Expr, op token.Token, stmtNode ast.Node, st *flowState) (abstractValue, bool) {
	if lhs == nil || st == nil {
		return abstractValue{}, false
	}
	lhsType := a.exprType(lhs)
	unsigned := isUnsignedType(lhsType)
	if op == token.ADD_ASSIGN || op == token.SUB_ASSIGN {
		return abstractValue{kind: valAggregate, aggKind: aggSum, unsigned: unsigned}, true
	}
	if rhs != nil {
		rhs = unparen(rhs)
		if call, ok := rhs.(*ast.CallExpr); ok {
			if a.c.isBuiltin(call.Fun, "min") || a.c.isBuiltin(call.Fun, "max") {
				for _, arg := range call.Args {
					if a.exprRefersToLValue(arg, lhs, st) {
						kind := aggMin
						if a.c.isBuiltin(call.Fun, "max") {
							kind = aggMax
						}
						return abstractValue{kind: valAggregate, aggKind: kind, unsigned: unsigned}, true
					}
				}
			}
		}
		if binary, ok := rhs.(*ast.BinaryExpr); ok && (binary.Op == token.ADD || binary.Op == token.SUB) {
			if (a.exprRefersToLValue(binary.X, lhs, st) && a.evalExpr(binary.Y, st).entryLike()) ||
				(a.exprRefersToLValue(binary.Y, lhs, st) && a.evalExpr(binary.X, st).entryLike()) {
				return abstractValue{kind: valAggregate, aggKind: aggSum, unsigned: unsigned}, true
			}
		}
	}
	if stmtNode != nil {
		if kind := a.enclosingExtremumKind(lhs, stmtNode, st); kind != aggNone {
			return abstractValue{kind: valAggregate, aggKind: kind, unsigned: unsigned}, true
		}
	}
	return abstractValue{}, false
}

func (a *rangeFlow) enclosingExtremumKind(lhs ast.Expr, stmtNode ast.Node, st *flowState) aggregateKind {
	for node := stmtNode; node != nil && node != a.stmt.Body; node = a.c.parents[node] {
		ifStmt, ok := node.(*ast.IfStmt)
		if !ok || ifStmt.Cond == nil {
			continue
		}
		if kind := a.comparisonExtremumKind(ifStmt.Cond, lhs, st); kind != aggNone {
			return kind
		}
	}
	return aggNone
}

func (a *rangeFlow) comparisonExtremumKind(expr ast.Expr, lhs ast.Expr, st *flowState) aggregateKind {
	if expr == nil {
		return aggNone
	}
	expr = unparen(expr)
	binary, ok := expr.(*ast.BinaryExpr)
	if !ok {
		return aggNone
	}
	if binary.Op == token.LAND || binary.Op == token.LOR {
		if kind := a.comparisonExtremumKind(binary.X, lhs, st); kind != aggNone {
			return kind
		}
		return a.comparisonExtremumKind(binary.Y, lhs, st)
	}
	switch binary.Op {
	case token.LSS, token.LEQ, token.GTR, token.GEQ:
		if a.exprRefersToLValue(binary.X, lhs, st) && a.evalExpr(binary.Y, st).entryLike() {
			if binary.Op == token.LSS || binary.Op == token.LEQ {
				return aggMax
			}
			return aggMin
		}
		if a.exprRefersToLValue(binary.Y, lhs, st) && a.evalExpr(binary.X, st).entryLike() {
			if binary.Op == token.GTR || binary.Op == token.GEQ {
				return aggMax
			}
			return aggMin
		}
	}
	return aggNone
}

func (a *rangeFlow) exprRefersToLValue(expr ast.Expr, lhs ast.Expr, st *flowState) bool {
	if expr == nil || lhs == nil {
		return false
	}
	switch typed := unparen(lhs).(type) {
	case *ast.Ident:
		target := a.c.identObject(typed)
		if target == nil {
			return false
		}
		found := false
		ast.Inspect(expr, func(node ast.Node) bool {
			if found || node == nil {
				return false
			}
			if id, ok := node.(*ast.Ident); ok && a.c.identObject(id) == target {
				found = true
				return false
			}
			return true
		})
		return found
	case *ast.SelectorExpr:
		target, ok := a.fieldKeyFor(typed, st)
		if !ok {
			return false
		}
		found := false
		ast.Inspect(expr, func(node ast.Node) bool {
			if found || node == nil {
				return false
			}
			if sel, ok := node.(*ast.SelectorExpr); ok {
				if key, ok := a.fieldKeyFor(sel, st); ok && key == target {
					found = true
					return false
				}
			}
			return true
		})
		return found
	default:
		return false
	}
}

func (a *rangeFlow) exprType(expr ast.Expr) types.Type {
	if expr == nil || a.c.pass.TypesInfo == nil {
		return nil
	}
	return a.c.pass.TypesInfo.TypeOf(expr)
}

func (a *rangeFlow) isCallerOwnedPointer(obj types.Object) bool {
	if obj == nil || a.c.pass == nil || a.c.pass.Pkg == nil {
		return false
	}
	variable, ok := obj.(*types.Var)
	if !ok || variable == nil || !variable.IsField() {
		if ok && variable != nil && variable.Parent() != nil && variable.Parent() != a.c.pass.Pkg.Scope() {
			// Locals are not caller-owned. Parameters are identified below.
		}
	}
	fn := a.enclosingFuncNode()
	if fn == nil {
		return false
	}
	var signature *types.Signature
	switch typed := fn.(type) {
	case *ast.FuncDecl:
		if typed.Name != nil {
			if obj, ok := a.c.pass.TypesInfo.Defs[typed.Name].(*types.Func); ok && obj != nil {
				signature, _ = obj.Type().(*types.Signature)
			}
		}
	case *ast.FuncLit:
		signature, _ = a.c.pass.TypesInfo.TypeOf(typed).(*types.Signature)
	}
	if signature == nil || signature.Params() == nil {
		return false
	}
	for i := 0; i < signature.Params().Len(); i++ {
		if signature.Params().At(i) == obj {
			return true
		}
	}
	return false
}

func (a *rangeFlow) enclosingFuncNode() ast.Node {
	for node := ast.Node(a.stmt); node != nil; node = a.c.parents[node] {
		switch node.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return node
		}
	}
	return nil
}

func (a *rangeFlow) valueSignature(expr ast.Expr, value abstractValue, st *flowState) string {
	if value.hasConst {
		if value.constKey == "" {
			return "c:"
		}
		return "c:" + value.constKey
	}
	switch value.kind {
	case valEntry:
		if value.keyAlias && st != nil && st.keyExact != "" {
			return "key:" + st.keyExact
		}
		return "entry"
	case valAggregate:
		return fmt.Sprintf("agg:%d", value.aggKind)
	case valCollection:
		return "collection"
	default:
		if value.constKey != "" {
			return "i:" + value.constKey
		}
		if expr != nil {
			return "i:" + a.stableExprKey(expr, st)
		}
		return "i"
	}
}

func boolConstKey(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func boolConstValue(value bool) abstractValue {
	return constValue(boolConstKey(value))
}

func parseBoolConst(key string) (bool, bool) {
	switch key {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}
