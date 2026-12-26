package test_tempdir_unclosed_resource

import (
	"go/ast"
	"go/token"
	"go/types"
)

type fieldRef struct {
	parent types.Object
	field  types.Object
}

type indexRef struct {
	container types.Object
	key       string
}

type resourceNode struct {
	id         int
	call       *ast.CallExpr
	typeName   string
	inlineSafe bool
}

type closureEffect struct {
	closeObjs       []types.Object
	closeFields     []fieldRef
	closeIndices    []indexRef
	closeContainers []types.Object
	closeVals       []int
}

type funcScope struct {
	c              *checker
	nextValID      int
	tempVars       map[types.Object]bool
	tempFields     map[fieldRef]bool
	opened         []*resourceNode
	openedCalls    map[*ast.CallExpr]bool
	varBindings    map[types.Object]int
	fieldBindings  map[fieldRef]int
	indexBindings  map[indexRef]int
	containerVals  map[types.Object]int
	edges          map[int][]int
	closedVals     map[int]bool
	escapedVals    map[int]bool
	namedResults   map[types.Object]bool
	callerStorage  map[types.Object]bool
	rangeSources   map[types.Object]types.Object
	closureEffects map[types.Object]closureEffect
	exitEffects    []closureEffect
}

func (c *checker) analyzeFunc(
	fnType *ast.FuncType,
	recv *ast.FieldList,
	body *ast.BlockStmt,
	outerTempVars map[types.Object]bool,
	outerTempFields map[fieldRef]bool,
) {
	if body == nil {
		return
	}
	s := newFuncScope(c, outerTempVars, outerTempFields)
	s.initSignature(fnType, recv)
	s.walkBlock(body)
	s.applyExitEffects()
	s.reportUnclosed()
}

func newFuncScope(c *checker, outerTempVars map[types.Object]bool, outerTempFields map[fieldRef]bool) *funcScope {
	tempVars := make(map[types.Object]bool, len(outerTempVars))
	for obj, ok := range outerTempVars {
		if ok {
			tempVars[obj] = true
		}
	}
	tempFields := make(map[fieldRef]bool, len(outerTempFields))
	for ref, ok := range outerTempFields {
		if ok {
			tempFields[ref] = true
		}
	}
	return &funcScope{
		c:              c,
		tempVars:       tempVars,
		tempFields:     tempFields,
		openedCalls:    make(map[*ast.CallExpr]bool),
		varBindings:    make(map[types.Object]int),
		fieldBindings:  make(map[fieldRef]int),
		indexBindings:  make(map[indexRef]int),
		containerVals:  make(map[types.Object]int),
		edges:          make(map[int][]int),
		closedVals:     make(map[int]bool),
		escapedVals:    make(map[int]bool),
		namedResults:   make(map[types.Object]bool),
		callerStorage:  make(map[types.Object]bool),
		rangeSources:   make(map[types.Object]types.Object),
		closureEffects: make(map[types.Object]closureEffect),
	}
}

func (s *funcScope) newValID() int {
	s.nextValID++
	return s.nextValID
}

func (s *funcScope) containerVal(obj types.Object) int {
	if obj == nil {
		return 0
	}
	if id := s.containerVals[obj]; id != 0 {
		return id
	}
	id := s.newValID()
	s.containerVals[obj] = id
	return id
}

func (s *funcScope) initSignature(fnType *ast.FuncType, recv *ast.FieldList) {
	s.markCallerStorage(recv)
	if fnType == nil {
		return
	}
	s.markCallerStorage(fnType.Params)
	for _, obj := range collectNamedResults(s.c, fnType) {
		s.namedResults[obj] = true
	}
}

func (s *funcScope) markCallerStorage(fields *ast.FieldList) {
	if fields == nil {
		return
	}
	for _, field := range fields.List {
		if field == nil {
			continue
		}
		for _, name := range field.Names {
			if name == nil || name.Name == "_" {
				continue
			}
			obj := s.c.objectForIdent(name)
			if obj != nil && isCallerVisibleStorageType(obj.Type()) {
				s.callerStorage[obj] = true
			}
		}
	}
}

func (s *funcScope) walkBlock(block *ast.BlockStmt) {
	if block == nil {
		return
	}
	for _, stmt := range block.List {
		s.walkStmt(stmt)
	}
}

func (s *funcScope) walkStmt(stmt ast.Stmt) {
	if stmt == nil {
		return
	}
	switch typed := stmt.(type) {
	case *ast.AssignStmt:
		s.handleAssign(typed)
	case *ast.DeclStmt:
		s.handleDeclStmt(typed)
	case *ast.ExprStmt:
		s.handleExprStmt(typed)
	case *ast.DeferStmt:
		s.handleDeferStmt(typed)
	case *ast.GoStmt:
		if typed.Call != nil {
			s.inspectExpr(typed.Call, 0, false)
		}
	case *ast.ReturnStmt:
		s.handleReturnStmt(typed)
	case *ast.BlockStmt:
		s.walkBlock(typed)
	case *ast.IfStmt:
		s.handleIfStmt(typed)
	case *ast.ForStmt:
		s.handleForStmt(typed)
	case *ast.RangeStmt:
		s.handleRangeStmt(typed)
	case *ast.SwitchStmt:
		s.handleSwitchStmt(typed)
	case *ast.TypeSwitchStmt:
		s.handleTypeSwitchStmt(typed)
	case *ast.SelectStmt:
		s.handleSelectStmt(typed)
	case *ast.LabeledStmt:
		s.walkStmt(typed.Stmt)
	case *ast.SendStmt:
		s.inspectExpr(typed.Chan, 0, false)
		s.inspectExpr(typed.Value, 0, false)
	}
}

func (s *funcScope) handleIfStmt(stmt *ast.IfStmt) {
	if stmt.Init != nil {
		s.walkStmt(stmt.Init)
	}
	s.inspectExpr(stmt.Cond, 0, false)
	s.walkBlock(stmt.Body)
	if stmt.Else != nil {
		s.walkStmt(stmt.Else)
	}
}

func (s *funcScope) handleForStmt(stmt *ast.ForStmt) {
	if stmt.Init != nil {
		s.walkStmt(stmt.Init)
	}
	s.inspectExpr(stmt.Cond, 0, false)
	s.walkBlock(stmt.Body)
	if stmt.Post != nil {
		s.walkStmt(stmt.Post)
	}
}

func (s *funcScope) handleRangeStmt(stmt *ast.RangeStmt) {
	s.inspectExpr(stmt.X, 0, false)
	if containerObj := s.c.identObj(stmt.X); containerObj != nil {
		if valObj := s.c.identObj(stmt.Value); valObj != nil {
			s.rangeSources[valObj] = containerObj
		}
	}
	s.walkBlock(stmt.Body)
}

func (s *funcScope) handleSwitchStmt(stmt *ast.SwitchStmt) {
	if stmt.Init != nil {
		s.walkStmt(stmt.Init)
	}
	s.inspectExpr(stmt.Tag, 0, false)
	if stmt.Body == nil {
		return
	}
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		for _, expr := range clause.List {
			s.inspectExpr(expr, 0, false)
		}
		for _, bodyStmt := range clause.Body {
			s.walkStmt(bodyStmt)
		}
	}
}

func (s *funcScope) handleTypeSwitchStmt(stmt *ast.TypeSwitchStmt) {
	if stmt.Init != nil {
		s.walkStmt(stmt.Init)
	}
	if stmt.Assign != nil {
		s.walkStmt(stmt.Assign)
	}
	if stmt.Body == nil {
		return
	}
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		for _, bodyStmt := range clause.Body {
			s.walkStmt(bodyStmt)
		}
	}
}

func (s *funcScope) handleSelectStmt(stmt *ast.SelectStmt) {
	if stmt.Body == nil {
		return
	}
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		if clause.Comm != nil {
			s.walkStmt(clause.Comm)
		}
		for _, bodyStmt := range clause.Body {
			s.walkStmt(bodyStmt)
		}
	}
}

func (s *funcScope) handleExprStmt(stmt *ast.ExprStmt) {
	if stmt == nil || stmt.X == nil {
		return
	}
	call, ok := unwrapParens(stmt.X).(*ast.CallExpr)
	if ok && s.c.isTestingCleanupCall(call) {
		s.handleCleanupCall(call)
		return
	}
	s.inspectExpr(stmt.X, 0, false)
}

func (s *funcScope) handleDeferStmt(stmt *ast.DeferStmt) {
	if stmt == nil || stmt.Call == nil {
		return
	}
	s.handleDeferredCall(stmt.Call)
}

func (s *funcScope) handleDeferredCall(call *ast.CallExpr) {
	if call == nil {
		return
	}
	if lit, ok := unwrapParens(call.Fun).(*ast.FuncLit); ok && lit != nil {
		s.exitEffects = append(s.exitEffects, s.summarizeClosure(lit.Body))
		s.c.analyzeFunc(lit.Type, nil, lit.Body, s.tempVars, s.tempFields)
		for _, arg := range call.Args {
			s.inspectExpr(arg, 0, false)
		}
		return
	}
	if obj := s.c.identObj(call.Fun); obj != nil {
		if eff, ok := s.closureEffects[obj]; ok {
			s.exitEffects = append(s.exitEffects, eff)
		}
	}
	if sel, ok := unwrapParens(call.Fun).(*ast.SelectorExpr); ok && s.c.isCloseMethodSelector(sel) {
		s.markClosedNow(sel.X)
		if innerCall, ok := unwrapParens(sel.X).(*ast.CallExpr); ok {
			s.openedCalls[innerCall] = true
		}
		s.inspectExpr(sel.X, 0, true)
		return
	}
	s.handleHelperCallArgs(call)
}

func (s *funcScope) handleHelperCallArgs(call *ast.CallExpr) {
	fn := s.c.calleeFunc(call.Fun)
	for i, arg := range call.Args {
		closes := fn != nil && s.c.funcClosesParam(fn, i)
		if closes {
			s.markClosedNow(arg)
		}
		s.inspectExpr(arg, 0, closes)
	}
	s.inspectExpr(call.Fun, 0, false)
}

func (s *funcScope) handleCleanupCall(call *ast.CallExpr) {
	if call == nil || len(call.Args) != 1 {
		return
	}
	arg := unwrapParens(call.Args[0])
	switch typed := arg.(type) {
	case *ast.SelectorExpr:
		if s.c.isCloseMethodSelector(typed) {
			s.markClosedNow(typed.X)
			if innerCall, ok := unwrapParens(typed.X).(*ast.CallExpr); ok {
				s.openedCalls[innerCall] = true
			}
			s.inspectExpr(typed.X, 0, true)
			return
		}
	case *ast.FuncLit:
		s.exitEffects = append(s.exitEffects, s.summarizeClosure(typed.Body))
		s.c.analyzeFunc(typed.Type, nil, typed.Body, s.tempVars, s.tempFields)
		return
	case *ast.Ident:
		if obj := s.c.objectForIdent(typed); obj != nil {
			if eff, ok := s.closureEffects[obj]; ok {
				s.exitEffects = append(s.exitEffects, eff)
			}
		}
		return
	}
	s.inspectExpr(arg, 0, false)
}

func (s *funcScope) handleReturnStmt(stmt *ast.ReturnStmt) {
	if len(stmt.Results) == 0 {
		for obj := range s.namedResults {
			if id := s.varBindings[obj]; id != 0 {
				s.escapedVals[id] = true
			}
		}
		return
	}
	for _, result := range stmt.Results {
		s.markReturnedExpr(result)
		s.inspectExpr(result, 0, true)
	}
}

func (s *funcScope) handleDeclStmt(stmt *ast.DeclStmt) {
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return
	}
	for _, spec := range gen.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || vs == nil || len(vs.Values) == 0 {
			continue
		}
		lhs := make([]ast.Expr, len(vs.Names))
		for i, name := range vs.Names {
			lhs[i] = name
		}
		s.handleBinding(lhs, vs.Values, token.DEFINE)
	}
}

func (s *funcScope) handleAssign(stmt *ast.AssignStmt) {
	if stmt == nil {
		return
	}
	for _, lhs := range stmt.Lhs {
		if _, ok := unwrapParens(lhs).(*ast.Ident); !ok {
			s.inspectExpr(lhs, 0, false)
		}
	}
	s.handleBinding(stmt.Lhs, stmt.Rhs, stmt.Tok)
}

type rhsTempSnapshot struct {
	isTemp      bool
	fieldTemps  map[types.Object]bool
	hasStructEl bool
}

func (s *funcScope) handleBinding(lhs, rhs []ast.Expr, tok token.Token) {
	if len(lhs) > 1 && len(rhs) == 1 {
		s.handleMultiReturnBinding(lhs, rhs[0])
		return
	}
	snaps := make([]rhsTempSnapshot, len(rhs))
	for i, expr := range rhs {
		snaps[i] = s.snapshotTempExpr(expr)
	}
	for i, expr := range rhs {
		var target ast.Expr
		if i < len(lhs) {
			target = lhs[i]
		}
		s.applyTempSnapshot(target, snaps[i], tok)
		s.handleSingleResourceBinding(target, expr)
	}
}

func (s *funcScope) snapshotTempExpr(expr ast.Expr) rhsTempSnapshot {
	snap := rhsTempSnapshot{
		isTemp: s.c.isTempDirExpr(expr, s.tempVars, s.tempFields),
	}
	lit := unwrapCompositeLit(expr)
	if lit == nil {
		return snap
	}
	st := s.c.structTypeOf(lit)
	if st == nil {
		return snap
	}
	snap.hasStructEl = true
	snap.fieldTemps = make(map[types.Object]bool)
	for i, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if keyIdent, ok := unwrapParens(kv.Key).(*ast.Ident); ok {
				if fieldObj := s.c.objectForIdent(keyIdent); fieldObj != nil {
					if s.c.isTempDirExpr(kv.Value, s.tempVars, s.tempFields) {
						snap.fieldTemps[fieldObj] = true
					}
				}
			}
			continue
		}
		if i < st.NumFields() {
			if s.c.isTempDirExpr(elt, s.tempVars, s.tempFields) {
				snap.fieldTemps[st.Field(i)] = true
			}
		}
	}
	return snap
}

func unwrapCompositeLit(expr ast.Expr) *ast.CompositeLit {
	e := unwrapParens(expr)
	if unary, ok := e.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		e = unwrapParens(unary.X)
	}
	lit, _ := e.(*ast.CompositeLit)
	return lit
}

func (s *funcScope) applyTempSnapshot(lhs ast.Expr, snap rhsTempSnapshot, tok token.Token) {
	if lhs == nil {
		return
	}
	if ident, ok := unwrapParens(lhs).(*ast.Ident); ok && ident != nil && ident.Name != "_" {
		obj := s.c.objectForIdent(ident)
		if obj == nil {
			return
		}
		clearTempFieldsForParent(obj, s.tempFields)
		if snap.hasStructEl {
			delete(s.tempVars, obj)
			for fObj, ok := range snap.fieldTemps {
				if ok {
					s.tempFields[fieldRef{parent: obj, field: fObj}] = true
				}
			}
			return
		}
		if snap.isTemp {
			s.tempVars[obj] = true
		} else if tok != token.ADD_ASSIGN {
			delete(s.tempVars, obj)
		}
		return
	}
	if sel, ok := unwrapParens(lhs).(*ast.SelectorExpr); ok && sel != nil {
		if ref, ok := s.c.fieldRefForSelector(sel); ok {
			if snap.isTemp {
				s.tempFields[ref] = true
			} else if tok != token.ADD_ASSIGN {
				delete(s.tempFields, ref)
			}
		}
	}
}

func clearTempFieldsForParent(parent types.Object, tempFields map[fieldRef]bool) {
	for ref := range tempFields {
		if ref.parent == parent {
			delete(tempFields, ref)
		}
	}
}

func (s *funcScope) handleMultiReturnBinding(lhs []ast.Expr, rhs ast.Expr) {
	call, ok := unwrapParens(rhs).(*ast.CallExpr)
	if !ok || call == nil {
		s.inspectExpr(rhs, 0, false)
		return
	}

	if s.c.isTempDirCallExpr(call, s.tempVars, s.tempFields) {
		if obj := s.c.identObj(lhs[0]); obj != nil {
			s.tempVars[obj] = true
		}
	}

	if s.recordDirectOpenerCall(call, lhs) {
		s.inspectCallArgsAndFun(call, 0, false)
		return
	}

	parentID := s.bindParentFromExpr(lhs[0], rhs)
	s.inspectExpr(rhs, parentID, false)
}

func (s *funcScope) handleSingleResourceBinding(lhs, rhs ast.Expr) {
	if rhs == nil {
		return
	}
	if obj := s.c.identObj(lhs); obj != nil {
		s.recordClosureBinding(obj, rhs)
	}
	if call, ok := unwrapParens(rhs).(*ast.CallExpr); ok && call != nil {
		if s.recordDirectOpenerCall(call, []ast.Expr{lhs}) {
			s.inspectCallArgsAndFun(call, 0, false)
			return
		}
	}
	parentID := s.bindParentFromExpr(lhs, rhs)
	s.inspectExpr(rhs, parentID, false)
}

func (s *funcScope) recordClosureBinding(obj types.Object, rhs ast.Expr) {
	switch typed := unwrapParens(rhs).(type) {
	case *ast.FuncLit:
		s.closureEffects[obj] = s.summarizeClosure(typed.Body)
	case *ast.SelectorExpr:
		if s.c.isCloseMethodSelector(typed) {
			if id := s.exprValID(typed.X); id != 0 {
				s.closureEffects[obj] = closureEffect{closeVals: []int{id}}
			}
		}
	default:
		delete(s.closureEffects, obj)
	}
}

func (s *funcScope) recordDirectOpenerCall(call *ast.CallExpr, lhs []ast.Expr) bool {
	if !s.isTrackedOpenerCall(call) {
		return false
	}
	indices := s.c.closerResultIndices(call)
	if len(indices) == 0 {
		return false
	}
	s.openedCalls[call] = true
	for _, idx := range indices {
		typ := s.c.callResultType(call, idx)
		node := &resourceNode{
			id:       s.newValID(),
			call:     call,
			typeName: s.c.formatType(typ),
		}
		if idx < len(lhs) && lhs[idx] != nil {
			s.bindValToTarget(node.id, lhs[idx])
		}
		s.opened = append(s.opened, node)
	}
	return true
}

func (s *funcScope) bindValToTarget(valID int, target ast.Expr) {
	if valID == 0 || target == nil {
		return
	}
	switch typed := unwrapParens(target).(type) {
	case *ast.Ident:
		if typed.Name != "_" {
			if obj := s.c.objectForIdent(typed); obj != nil {
				s.varBindings[obj] = valID
			}
		}
	case *ast.SelectorExpr:
		if ref, ok := s.c.fieldRefForSelector(typed); ok {
			s.fieldBindings[ref] = valID
			if s.callerStorage[ref.parent] {
				s.escapedVals[valID] = true
			}
			if pID := s.varBindings[ref.parent]; pID != 0 {
				s.edges[valID] = append(s.edges[valID], pID)
			}
		}
	case *ast.IndexExpr:
		if ref, ok := s.indexRefForExpr(typed); ok {
			s.indexBindings[ref] = valID
			if s.callerStorage[ref.container] {
				s.escapedVals[valID] = true
			}
			s.edges[valID] = append(s.edges[valID], s.containerVal(ref.container))
		} else if cObj := s.c.identObj(typed.X); cObj != nil {
			if s.callerStorage[cObj] {
				s.escapedVals[valID] = true
			}
			s.edges[valID] = append(s.edges[valID], s.containerVal(cObj))
		}
	case *ast.StarExpr:
		if pObj := s.c.identObj(typed.X); pObj != nil && s.callerStorage[pObj] {
			s.escapedVals[valID] = true
		}
	}
}

func (s *funcScope) bindParentFromExpr(lhs, rhs ast.Expr) int {
	if lhs == nil || rhs == nil {
		return 0
	}
	switch typed := unwrapParens(lhs).(type) {
	case *ast.Ident:
		if typed.Name == "_" {
			return 0
		}
		obj := s.c.objectForIdent(typed)
		if obj == nil || !s.c.canOwnCloser(obj.Type()) {
			return 0
		}
		if directID := s.exprValID(rhs); directID != 0 {
			s.varBindings[obj] = directID
			return directID
		}
		parentID := s.newValID()
		s.varBindings[obj] = parentID
		if cID := s.containerVals[obj]; cID != 0 {
			s.edges[parentID] = append(s.edges[parentID], cID)
		}
		s.linkHandoffFromExpr(rhs, obj, parentID)
		return parentID
	case *ast.SelectorExpr:
		if _, ok := s.c.fieldRefForSelector(typed); ok {
			if directID := s.exprValID(rhs); directID != 0 {
				s.bindValToTarget(directID, typed)
				return directID
			}
		}
	case *ast.IndexExpr:
		if directID := s.exprValID(rhs); directID != 0 {
			s.bindValToTarget(directID, typed)
			return directID
		}
	}
	return 0
}

func (s *funcScope) linkHandoffFromExpr(expr ast.Expr, parentObj types.Object, parentID int) {
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		if id := s.exprValID(typed); id != 0 && id != parentID {
			s.edges[id] = append(s.edges[id], parentID)
		}
	case *ast.UnaryExpr:
		s.linkHandoffFromExpr(typed.X, parentObj, parentID)
	case *ast.CompositeLit:
		s.linkCompositeLitHandoff(typed, parentObj, parentID)
	case *ast.CallExpr:
		if isAppendBuiltin(s.c, typed) && len(typed.Args) >= 2 {
			cID := s.containerVal(parentObj)
			s.edges[parentID] = append(s.edges[parentID], cID)
			for _, arg := range typed.Args[1:] {
				if id := s.exprValID(arg); id != 0 {
					s.edges[id] = append(s.edges[id], cID)
				}
			}
			return
		}
		for _, arg := range typed.Args {
			s.linkHandoffFromExpr(arg, parentObj, parentID)
		}
	}
}

func (s *funcScope) linkCompositeLitHandoff(lit *ast.CompositeLit, parentObj types.Object, parentID int) {
	st := s.c.structTypeOf(lit)
	for i, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if id := s.exprValID(kv.Value); id != 0 {
				s.edges[id] = append(s.edges[id], parentID)
				if keyIdent, ok := unwrapParens(kv.Key).(*ast.Ident); ok {
					if fObj := s.c.objectForIdent(keyIdent); fObj != nil {
						s.fieldBindings[fieldRef{parent: parentObj, field: fObj}] = id
					}
				}
			} else {
				s.linkHandoffFromExpr(kv.Value, parentObj, parentID)
			}
			continue
		}
		if id := s.exprValID(elt); id != 0 {
			s.edges[id] = append(s.edges[id], parentID)
			if st != nil && i < st.NumFields() {
				s.fieldBindings[fieldRef{parent: parentObj, field: st.Field(i)}] = id
			}
		} else {
			s.linkHandoffFromExpr(elt, parentObj, parentID)
		}
	}
}

func isAppendBuiltin(c *checker, call *ast.CallExpr) bool {
	ident, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || ident == nil || ident.Name != "append" {
		return false
	}
	b, ok := c.objectForIdent(ident).(*types.Builtin)
	return ok && b != nil && b.Name() == "append"
}

func (s *funcScope) isTrackedOpenerCall(call *ast.CallExpr) bool {
	if call == nil || s.openedCalls[call] {
		return false
	}
	if !s.c.callHasTempDirArg(call, s.tempVars, s.tempFields) {
		return false
	}
	if len(s.c.closerResultIndices(call)) == 0 {
		return false
	}
	if s.c.isSelfCleaningTestHelper(call) {
		return false
	}
	if s.c.isProvenFluentMethod(call) {
		return false
	}
	return true
}

func (s *funcScope) inspectExpr(expr ast.Expr, parentID int, inlineSafe bool) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		switch typed := node.(type) {
		case *ast.FuncLit:
			s.c.analyzeFunc(typed.Type, nil, typed.Body, s.tempVars, s.tempFields)
			return false
		case *ast.CallExpr:
			return s.inspectCallExpr(typed, parentID, inlineSafe)
		}
		return true
	})
}

func (s *funcScope) inspectCallExpr(call *ast.CallExpr, parentID int, inlineSafe bool) bool {
	if lit, ok := unwrapParens(call.Fun).(*ast.FuncLit); ok && lit != nil {
		s.walkBlock(lit.Body)
		for _, arg := range call.Args {
			s.inspectExpr(arg, 0, false)
		}
		return false
	}
	if obj := s.c.identObj(call.Fun); obj != nil {
		if eff, ok := s.closureEffects[obj]; ok {
			s.applyClosureEffectNow(eff)
		}
	}
	if s.c.isTestingCleanupCall(call) {
		s.handleCleanupCall(call)
		return false
	}
	if sel, ok := unwrapParens(call.Fun).(*ast.SelectorExpr); ok && s.c.isCloseMethodSelector(sel) {
		s.markClosedNow(sel.X)
		if innerCall, ok := unwrapParens(sel.X).(*ast.CallExpr); ok {
			s.openedCalls[innerCall] = true
		}
		s.inspectExpr(sel.X, 0, true)
		return false
	}
	if s.isTrackedOpenerCall(call) {
		s.recordInlineOpenerCall(call, parentID, inlineSafe)
	}
	if fn := s.c.calleeFunc(call.Fun); fn != nil {
		for i, arg := range call.Args {
			if s.c.funcClosesParam(fn, i) {
				s.markClosedNow(arg)
				if innerCall, ok := unwrapParens(arg).(*ast.CallExpr); ok {
					s.openedCalls[innerCall] = true
				}
			}
		}
	}
	return true
}

func (s *funcScope) inspectCallArgsAndFun(call *ast.CallExpr, parentID int, inlineSafe bool) {
	if call == nil {
		return
	}
	s.inspectExpr(call.Fun, parentID, inlineSafe)
	for _, arg := range call.Args {
		s.inspectExpr(arg, parentID, inlineSafe)
	}
}

func (s *funcScope) recordInlineOpenerCall(call *ast.CallExpr, parentID int, inlineSafe bool) {
	indices := s.c.closerResultIndices(call)
	if len(indices) == 0 {
		return
	}
	s.openedCalls[call] = true
	for _, idx := range indices {
		typ := s.c.callResultType(call, idx)
		node := &resourceNode{
			id:         s.newValID(),
			call:       call,
			typeName:   s.c.formatType(typ),
			inlineSafe: inlineSafe,
		}
		if parentID != 0 {
			s.edges[node.id] = append(s.edges[node.id], parentID)
		}
		s.opened = append(s.opened, node)
	}
}

func (s *funcScope) summarizeClosure(body *ast.BlockStmt) closureEffect {
	var eff closureEffect
	if body == nil {
		return eff
	}
	localRanges := make(map[types.Object]types.Object)
	ast.Inspect(body, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.RangeStmt:
			if cObj := s.c.identObj(typed.X); cObj != nil {
				if vObj := s.c.identObj(typed.Value); vObj != nil {
					localRanges[vObj] = cObj
				}
			}
		case *ast.CallExpr:
			if sel, ok := unwrapParens(typed.Fun).(*ast.SelectorExpr); ok && s.c.isCloseMethodSelector(sel) {
				s.addClosedExprToEffect(sel.X, localRanges, &eff)
			}
			if fn := s.c.calleeFunc(typed.Fun); fn != nil {
				for i, arg := range typed.Args {
					if s.c.funcClosesParam(fn, i) {
						s.addClosedExprToEffect(arg, localRanges, &eff)
					}
				}
			}
		}
		return true
	})
	return eff
}

func (s *funcScope) addClosedExprToEffect(expr ast.Expr, localRanges map[types.Object]types.Object, eff *closureEffect) {
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		if obj := s.c.objectForIdent(typed); obj != nil {
			if src := localRanges[obj]; src != nil {
				eff.closeContainers = append(eff.closeContainers, src)
				return
			}
			eff.closeObjs = append(eff.closeObjs, obj)
		}
	case *ast.SelectorExpr:
		if ref, ok := s.c.fieldRefForSelector(typed); ok {
			eff.closeFields = append(eff.closeFields, ref)
		}
	case *ast.IndexExpr:
		if ref, ok := s.indexRefForExpr(typed); ok {
			eff.closeIndices = append(eff.closeIndices, ref)
		} else if cObj := s.c.identObj(typed.X); cObj != nil {
			eff.closeContainers = append(eff.closeContainers, cObj)
		}
	}
}

func (s *funcScope) applyClosureEffectNow(eff closureEffect) {
	for _, id := range eff.closeVals {
		if id != 0 {
			s.closedVals[id] = true
		}
	}
	for _, obj := range eff.closeObjs {
		if id := s.varBindings[obj]; id != 0 {
			s.closedVals[id] = true
		}
	}
	for _, ref := range eff.closeFields {
		if id := s.fieldBindings[ref]; id != 0 {
			s.closedVals[id] = true
		}
	}
	for _, ref := range eff.closeIndices {
		if id := s.indexBindings[ref]; id != 0 {
			s.closedVals[id] = true
		}
	}
	for _, cObj := range eff.closeContainers {
		if id := s.containerVals[cObj]; id != 0 {
			s.closedVals[id] = true
		}
	}
}

func (s *funcScope) applyExitEffects() {
	for _, eff := range s.exitEffects {
		s.applyClosureEffectNow(eff)
	}
}

func (s *funcScope) markClosedNow(expr ast.Expr) {
	if expr == nil {
		return
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		if obj := s.c.objectForIdent(typed); obj != nil {
			if src := s.rangeSources[obj]; src != nil {
				if cID := s.containerVals[src]; cID != 0 {
					s.closedVals[cID] = true
				}
			}
			if id := s.varBindings[obj]; id != 0 {
				s.closedVals[id] = true
			}
		}
	case *ast.SelectorExpr:
		if ref, ok := s.c.fieldRefForSelector(typed); ok {
			if id := s.fieldBindings[ref]; id != 0 {
				s.closedVals[id] = true
			}
		}
	case *ast.IndexExpr:
		if ref, ok := s.indexRefForExpr(typed); ok {
			if id := s.indexBindings[ref]; id != 0 {
				s.closedVals[id] = true
			}
		} else if cObj := s.c.identObj(typed.X); cObj != nil {
			if cID := s.containerVals[cObj]; cID != 0 {
				s.closedVals[cID] = true
			}
		}
	case *ast.UnaryExpr:
		s.markClosedNow(typed.X)
	}
}

func (s *funcScope) markReturnedExpr(expr ast.Expr) {
	if expr == nil {
		return
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		s.markReturnedIdent(typed)
	case *ast.SelectorExpr:
		s.markReturnedSelector(typed)
	case *ast.IndexExpr:
		if ref, ok := s.indexRefForExpr(typed); ok {
			if id := s.indexBindings[ref]; id != 0 {
				s.escapedVals[id] = true
			}
		}
	case *ast.FuncLit:
		s.exitEffects = append(s.exitEffects, s.summarizeClosure(typed.Body))
	case *ast.UnaryExpr:
		s.markReturnedExpr(typed.X)
	case *ast.CompositeLit:
		s.markReturnedCompositeLit(typed)
	case *ast.CallExpr:
		if s.c.callReturnsOwnable(typed) {
			for _, arg := range typed.Args {
				s.markReturnedExpr(arg)
			}
		}
	}
}

func (s *funcScope) markReturnedIdent(ident *ast.Ident) {
	obj := s.c.objectForIdent(ident)
	if obj == nil {
		return
	}
	if id := s.varBindings[obj]; id != 0 {
		s.escapedVals[id] = true
	}
	if cID := s.containerVals[obj]; cID != 0 {
		s.escapedVals[cID] = true
	}
	if eff, ok := s.closureEffects[obj]; ok {
		s.exitEffects = append(s.exitEffects, eff)
	}
}

func (s *funcScope) markReturnedSelector(sel *ast.SelectorExpr) {
	if s.c.isCloseMethodSelector(sel) {
		s.markClosedNow(sel.X)
		return
	}
	if ref, ok := s.c.fieldRefForSelector(sel); ok {
		if id := s.fieldBindings[ref]; id != 0 {
			s.escapedVals[id] = true
		}
	}
}

func (s *funcScope) markReturnedCompositeLit(lit *ast.CompositeLit) {
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			s.markReturnedExpr(kv.Value)
		} else {
			s.markReturnedExpr(elt)
		}
	}
}

func (s *funcScope) exprValID(expr ast.Expr) int {
	if expr == nil {
		return 0
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		if obj := s.c.objectForIdent(typed); obj != nil {
			return s.varBindings[obj]
		}
	case *ast.SelectorExpr:
		if ref, ok := s.c.fieldRefForSelector(typed); ok {
			return s.fieldBindings[ref]
		}
	case *ast.IndexExpr:
		if ref, ok := s.indexRefForExpr(typed); ok {
			return s.indexBindings[ref]
		}
	}
	return 0
}

func (s *funcScope) indexRefForExpr(idx *ast.IndexExpr) (indexRef, bool) {
	if idx == nil || s.c == nil || s.c.pass == nil || s.c.pass.TypesInfo == nil {
		return indexRef{}, false
	}
	container := s.c.identObj(idx.X)
	if container == nil {
		return indexRef{}, false
	}
	tv, ok := s.c.pass.TypesInfo.Types[idx.Index]
	if !ok || tv.Value == nil {
		return indexRef{}, false
	}
	return indexRef{container: container, key: tv.Value.ExactString()}, true
}

func (s *funcScope) reportUnclosed() {
	for _, res := range s.opened {
		if res.inlineSafe || s.isSafeVal(res.id) {
			continue
		}
		s.c.report(res.call, res.typeName)
	}
}

func (s *funcScope) isSafeVal(start int) bool {
	visited := make(map[int]bool)
	queue := []int{start}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if curr == 0 || visited[curr] {
			continue
		}
		visited[curr] = true
		if s.closedVals[curr] || s.escapedVals[curr] {
			return true
		}
		for _, next := range s.edges[curr] {
			if !visited[next] {
				queue = append(queue, next)
			}
		}
	}
	return false
}
