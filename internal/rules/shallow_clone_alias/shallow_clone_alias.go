// Package shallow_clone_alias defines a go/analysis rule that reports shallow
// Clone methods whose reference fields still alias the receiver.
package shallow_clone_alias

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

// Analyzer reports Clone methods that leave slice, map, pointer, or nested
// reference fields aliased to the receiver's data.
var Analyzer = &analysis.Analyzer{
	Name:     "shallow_clone_alias",
	Doc:      "shallow_clone_alias reports Clone methods whose slice, map, pointer, or nested reference fields still share data with the receiver",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass *analysis.Pass
}

type flowState struct {
	vars        map[types.Object]*avalue
	loopDepth   int
	terminated  bool
	continues   []*flowState
	loopIndices map[types.Object]bool
}

type nilOrigin struct{}

type avalue struct {
	typ           types.Type
	fresh         bool
	aliasPos      token.Pos
	elem          *avalue
	pointee       *avalue
	key           *avalue
	fields        map[string]*avalue
	indices       map[int]*avalue
	callable      *types.Func
	origin        *nilOrigin
	nilKnown      bool
	receiverOwned bool
}

func run(pass *analysis.Pass) (any, error) {
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}

	c := &checker{pass: pass}
	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil || ast.IsGenerated(file) {
			return
		}
		c.checkFile(file)
	})

	return nil, nil
}

func (c *checker) checkFile(file *ast.File) {
	if file == nil {
		return
	}
	for _, decl := range file.Decls {
		funcDecl, ok := decl.(*ast.FuncDecl)
		if !ok || funcDecl == nil {
			continue
		}
		method := c.newMethodContext(funcDecl)
		if method == nil {
			continue
		}
		method.analyze()
	}
}

type methodContext struct {
	c          *checker
	decl       *ast.FuncDecl
	named      *types.Named
	structType *types.Struct
	recvObj    types.Object
	recvIsPtr  bool
	retIsPtr   bool
	resultObj  types.Object
	reported   map[string]bool
}

func (c *checker) newMethodContext(decl *ast.FuncDecl) *methodContext {
	if decl == nil || decl.Name == nil || decl.Name.Name != "Clone" ||
		decl.Type == nil || decl.Body == nil || decl.Recv == nil || len(decl.Recv.List) == 0 {
		return nil
	}
	if c.pass.TypesInfo == nil {
		return nil
	}
	fn, ok := c.pass.TypesInfo.Defs[decl.Name].(*types.Func)
	if !ok || fn == nil {
		return nil
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil {
		return nil
	}
	if sig.Results() == nil || sig.Results().Len() != 1 {
		return nil
	}

	named, recvIsPtr := baseNamedType(sig.Recv().Type())
	if named == nil {
		return nil
	}
	structType, ok := named.Underlying().(*types.Struct)
	if !ok || structType == nil {
		return nil
	}
	retNamed, retIsPtr := baseNamedType(sig.Results().At(0).Type())
	if retNamed == nil || retNamed.Obj() != named.Obj() {
		return nil
	}

	m := &methodContext{
		c:          c,
		decl:       decl,
		named:      named,
		structType: structType,
		recvIsPtr:  recvIsPtr,
		retIsPtr:   retIsPtr,
		reported:   make(map[string]bool),
	}
	if len(decl.Recv.List[0].Names) > 0 {
		m.recvObj = c.pass.TypesInfo.Defs[decl.Recv.List[0].Names[0]]
	}
	if decl.Type.Results != nil && len(decl.Type.Results.List) > 0 &&
		len(decl.Type.Results.List[0].Names) > 0 {
		m.resultObj = c.pass.TypesInfo.Defs[decl.Type.Results.List[0].Names[0]]
	}

	return m
}

func baseNamedType(t types.Type) (*types.Named, bool) {
	if t == nil {
		return nil, false
	}
	t = types.Unalias(t)
	if t == nil {
		return nil, false
	}
	ptr := false
	if pointer, ok := t.(*types.Pointer); ok {
		ptr = true
		t = types.Unalias(pointer.Elem())
		if t == nil {
			return nil, false
		}
		if _, nested := t.(*types.Pointer); nested {
			return nil, false
		}
	}
	named, ok := t.(*types.Named)
	if !ok || named == nil {
		return nil, false
	}
	return named, ptr
}

func (m *methodContext) analyze() {
	st := m.initialState()
	st = m.walkStmtList(m.decl.Body.List, st)
	_ = st
}

func (m *methodContext) initialState() *flowState {
	st := &flowState{vars: make(map[types.Object]*avalue)}
	if m.resultObj != nil {
		st.vars[m.resultObj] = zeroAvalue(m.resultObj.Type())
	}
	if m.recvObj != nil {
		recvType := m.recvObj.Type()
		pos := m.decl.Name.Pos()
		if m.recvIsPtr {
			pointee := sourceValue(m.named, pos)
			pointee.receiverOwned = true
			st.vars[m.recvObj] = &avalue{
				typ:           recvType,
				fresh:         false,
				aliasPos:      pos,
				pointee:       pointee,
				receiverOwned: true,
			}
		} else {
			st.vars[m.recvObj] = sourceValue(recvType, pos)
		}
	}

	return st
}

func (s *flowState) clone() *flowState {
	if s == nil {
		return nil
	}
	out := &flowState{
		vars:        make(map[types.Object]*avalue, len(s.vars)),
		loopDepth:   s.loopDepth,
		terminated:  s.terminated,
		continues:   append([]*flowState(nil), s.continues...),
		loopIndices: cloneObjectSet(s.loopIndices),
	}
	memo := make(map[*avalue]*avalue, len(s.vars))
	for obj, val := range s.vars {
		out.vars[obj] = val.cloneDeep(memo)
	}
	return out
}

func cloneObjectSet(in map[types.Object]bool) map[types.Object]bool {
	if len(in) == 0 {
		return nil
	}
	out := make(map[types.Object]bool, len(in))
	for obj, ok := range in {
		if ok {
			out[obj] = true
		}
	}
	return out
}

func unionObjectSets(a, b map[types.Object]bool) map[types.Object]bool {
	out := cloneObjectSet(a)
	if out == nil {
		out = make(map[types.Object]bool)
	}
	for obj, ok := range b {
		if ok {
			out[obj] = true
		}
	}
	return out
}

func mergeStates(a, b *flowState) *flowState {
	if a == nil {
		return b.clone()
	}
	if b == nil {
		return a.clone()
	}
	continues := append([]*flowState(nil), a.continues...)
	continues = append(continues, b.continues...)
	if a.terminated && b.terminated {
		return &flowState{
			vars:        make(map[types.Object]*avalue),
			loopDepth:   min(a.loopDepth, b.loopDepth),
			terminated:  true,
			continues:   continues,
			loopIndices: cloneObjectSet(unionObjectSets(a.loopIndices, b.loopIndices)),
		}
	}
	if a.terminated {
		out := b.clone()
		out.continues = append(append([]*flowState(nil), continues...), out.continues...)
		return out
	}
	if b.terminated {
		out := a.clone()
		out.continues = append(append([]*flowState(nil), continues...), out.continues...)
		return out
	}
	out := &flowState{
		vars:        make(map[types.Object]*avalue, len(a.vars)+len(b.vars)),
		loopDepth:   min(a.loopDepth, b.loopDepth),
		continues:   continues,
		loopIndices: cloneObjectSet(unionObjectSets(a.loopIndices, b.loopIndices)),
	}
	seen := make(map[types.Object]bool, len(a.vars)+len(b.vars))
	for obj := range a.vars {
		seen[obj] = true
	}
	for obj := range b.vars {
		seen[obj] = true
	}
	mergeMemo := make(map[mergePair]*avalue)
	for obj := range seen {
		va, oka := a.vars[obj]
		vb, okb := b.vars[obj]
		if !oka {
			va = zeroAvalue(obj.Type())
		}
		if !okb {
			vb = zeroAvalue(obj.Type())
		}
		out.vars[obj] = mergeAvalueMemo(va, vb, mergeMemo)
	}
	for obj, cell := range out.vars {
		if cell == nil || cell.pointee == nil {
			continue
		}
		va := a.vars[obj]
		vb := b.vars[obj]
		if va == nil || vb == nil || va.pointee == nil || vb.pointee == nil {
			continue
		}
		ta := directAliasTarget(a, va)
		tb := directAliasTarget(b, vb)
		if ta != nil && ta == tb {
			if target := out.vars[ta]; target != nil {
				cell.pointee = target
			}
		}
	}
	return out
}

func directAliasTarget(s *flowState, v *avalue) types.Object {
	if s == nil || v == nil || v.pointee == nil {
		return nil
	}
	for obj, cell := range s.vars {
		if cell == v.pointee {
			return obj
		}
	}
	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (v *avalue) cloneDeep(memo map[*avalue]*avalue) *avalue {
	if v == nil {
		return nil
	}
	if memo != nil {
		if cloned, ok := memo[v]; ok {
			return cloned
		}
	}
	out := &avalue{
		typ:           v.typ,
		fresh:         v.fresh,
		aliasPos:      v.aliasPos,
		callable:      v.callable,
		origin:        v.origin,
		nilKnown:      v.nilKnown,
		receiverOwned: v.receiverOwned,
	}
	if memo != nil {
		memo[v] = out
	}
	if v.elem != nil {
		out.elem = v.elem.cloneDeep(memo)
	}
	if v.pointee != nil {
		out.pointee = v.pointee.cloneDeep(memo)
	}
	if v.key != nil {
		out.key = v.key.cloneDeep(memo)
	}
	if v.fields != nil {
		out.fields = make(map[string]*avalue, len(v.fields))
		for name, field := range v.fields {
			out.fields[name] = field.cloneDeep(memo)
		}
	}
	if v.indices != nil {
		out.indices = make(map[int]*avalue, len(v.indices))
		for index, value := range v.indices {
			out.indices[index] = value.cloneDeep(memo)
		}
	}
	return out
}

func (v *avalue) copyValue() *avalue {
	if v == nil {
		return nil
	}
	t := v.typ
	if t == nil || !needsDeepType(t) {
		return &avalue{
			typ:      t,
			fresh:    v.fresh,
			aliasPos: v.aliasPos,
			callable: v.callable,
		}
	}
	out := &avalue{
		typ:           t,
		fresh:         v.fresh,
		aliasPos:      v.aliasPos,
		origin:        v.origin,
		nilKnown:      v.nilKnown,
		receiverOwned: v.receiverOwned,
		callable:      v.callable,
	}
	switch underlyingType(t).(type) {
	case *types.Slice:
		out.elem = v.elem
	case *types.Map:
		out.elem = v.elem
		out.key = v.key
	case *types.Array:
		out.fresh = true
		out.aliasPos = token.NoPos
		out.elem = v.elem.copyValue()
		if v.indices != nil {
			out.indices = make(map[int]*avalue, len(v.indices))
			for index, value := range v.indices {
				out.indices[index] = value.copyValue()
			}
		}
	case *types.Pointer:
		out.pointee = v.pointee
	case *types.Struct:
		if v.fields != nil {
			out.fields = make(map[string]*avalue, len(v.fields))
			for name, field := range v.fields {
				out.fields[name] = field.copyValue()
			}
		}
	}
	return out
}

func zeroAvalue(t types.Type) *avalue {
	return &avalue{typ: t, fresh: true}
}

func deepAvalue(t types.Type) *avalue {
	return &avalue{typ: t, fresh: true}
}

func sourceValue(t types.Type, pos token.Pos) *avalue {
	return sourceValueSeen(t, pos, make(map[types.Type]bool))
}

func sourceValueSeen(t types.Type, pos token.Pos, seen map[types.Type]bool) *avalue {
	if t == nil || !needsDeepType(t) {
		return &avalue{typ: t}
	}
	keyType := types.Unalias(t)
	if keyType == nil {
		return &avalue{typ: t}
	}
	if seen[keyType] {
		return &avalue{typ: t, fresh: false, aliasPos: pos}
	}
	seen[keyType] = true
	defer delete(seen, keyType)

	v := &avalue{typ: t, fresh: false, aliasPos: pos}
	switch underlying := underlyingType(t).(type) {
	case *types.Slice:
		v.elem = sourceValueSeen(underlying.Elem(), pos, seen)
	case *types.Array:
		v.elem = sourceValueSeen(underlying.Elem(), pos, seen)
	case *types.Map:
		v.elem = sourceValueSeen(underlying.Elem(), pos, seen)
		v.key = sourceValueSeen(underlying.Key(), pos, seen)
	case *types.Pointer:
		v.origin = &nilOrigin{}
		v.pointee = sourceValueSeen(underlying.Elem(), pos, seen)
	case *types.Struct:
		v.fields = make(map[string]*avalue, underlying.NumFields())
		for i := 0; i < underlying.NumFields(); i++ {
			field := underlying.Field(i)
			v.fields[field.Name()] = sourceValueSeen(field.Type(), pos, seen)
		}
	}
	return v
}

func needsDeepType(t types.Type) bool {
	return needsDeep(t, make(map[types.Type]bool))
}

func needsDeep(t types.Type, seen map[types.Type]bool) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if t == nil {
		return false
	}
	if typeParam, ok := t.(*types.TypeParam); ok {
		return typeParamNeedsDeep(typeParam, seen)
	}
	if named, ok := t.(*types.Named); ok && isTimeType(named) {
		return false
	}
	if seen[t] {
		return false
	}
	seen[t] = true
	defer delete(seen, t)

	switch underlying := t.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return true
	case *types.Array:
		return needsDeep(underlying.Elem(), seen)
	case *types.Struct:
		for i := 0; i < underlying.NumFields(); i++ {
			if needsDeep(underlying.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

func typeParamNeedsDeep(tp *types.TypeParam, seen map[types.Type]bool) bool {
	if tp == nil {
		return false
	}
	constraint := tp.Constraint()
	if constraint == nil {
		return false
	}
	iface, ok := constraint.Underlying().(*types.Interface)
	if !ok || iface == nil {
		return false
	}
	iface.Complete()
	return interfaceNeedsDeep(iface, seen)
}

func interfaceNeedsDeep(iface *types.Interface, seen map[types.Type]bool) bool {
	if iface == nil {
		return false
	}
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		embedded := types.Unalias(iface.EmbeddedType(i))
		if embedded == nil {
			continue
		}
		switch typed := embedded.(type) {
		case *types.Union:
			for j := 0; j < typed.Len(); j++ {
				term := typed.Term(j)
				if term == nil {
					continue
				}
				if needsDeep(term.Type(), seen) {
					return true
				}
			}
		default:
			if sub, ok := embedded.Underlying().(*types.Interface); ok {
				if interfaceNeedsDeep(sub, seen) {
					return true
				}
				continue
			}
			if needsDeep(embedded, seen) {
				return true
			}
		}
	}
	return false
}

func shapeType(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if t == nil {
		return nil
	}
	if tp, ok := t.(*types.TypeParam); ok {
		if core := typeParamShape(tp); core != nil {
			return core
		}
	}
	return t
}

func typeParamShape(tp *types.TypeParam) types.Type {
	if tp == nil || tp.Constraint() == nil {
		return nil
	}
	iface, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok || iface == nil {
		return nil
	}
	iface.Complete()
	return interfaceShape(iface, make(map[types.Type]bool))
}

func interfaceShape(iface *types.Interface, seen map[types.Type]bool) types.Type {
	if iface == nil {
		return nil
	}
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		embedded := types.Unalias(iface.EmbeddedType(i))
		if embedded == nil {
			continue
		}
		switch typed := embedded.(type) {
		case *types.Union:
			for j := 0; j < typed.Len(); j++ {
				term := typed.Term(j)
				if term == nil {
					continue
				}
				if shape := deepShapeTerm(term.Type(), seen); shape != nil {
					return shape
				}
			}
		default:
			if sub, ok := embedded.Underlying().(*types.Interface); ok {
				if shape := interfaceShape(sub, seen); shape != nil {
					return shape
				}
				continue
			}
			if shape := deepShapeTerm(embedded, seen); shape != nil {
				return shape
			}
		}
	}
	return nil
}

func deepShapeTerm(t types.Type, seen map[types.Type]bool) types.Type {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if t == nil || seen[t] {
		return nil
	}
	if _, ok := t.(*types.TypeParam); ok {
		return nil
	}
	seen[t] = true
	defer delete(seen, t)
	switch underlying := t.Underlying().(type) {
	case *types.Slice, *types.Map, *types.Pointer:
		return t
	case *types.Array:
		if needsDeep(underlying.Elem(), seen) {
			return t
		}
	case *types.Struct:
		for i := 0; i < underlying.NumFields(); i++ {
			if needsDeep(underlying.Field(i).Type(), seen) {
				return t
			}
		}
	}
	return nil
}

func isTimeType(named *types.Named) bool {
	if named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == "time" && named.Obj().Name() == "Time"
}

func isSafeValue(v *avalue) bool {
	if v == nil || v.typ == nil || !needsDeepType(v.typ) {
		return true
	}
	shaped := shapeType(v.typ)
	if shaped == nil {
		return true
	}
	switch underlying := shaped.Underlying().(type) {
	case *types.Slice:
		if !v.fresh {
			return false
		}
		if needsDeepType(underlying.Elem()) && !isSafeValue(v.elem) {
			return false
		}
		return true
	case *types.Map:
		if !v.fresh {
			return false
		}
		if needsDeepType(underlying.Elem()) && !isSafeValue(v.elem) {
			return false
		}
		if needsDeepType(underlying.Key()) && !isSafeValue(v.key) {
			return false
		}
		return true
	case *types.Array:
		if !needsDeepType(underlying.Elem()) {
			return true
		}
		if v.indices != nil {
			for i := 0; i < int(underlying.Len()); i++ {
				slot := v.indices[i]
				if slot == nil {
					slot = v.elem
				}
				if !isSafeValue(slot) {
					return false
				}
			}
			return true
		}
		return isSafeValue(v.elem)
	case *types.Pointer:
		if v.nilKnown {
			return true
		}
		if !v.fresh {
			return false
		}
		if !needsDeepType(underlying.Elem()) {
			return true
		}
		return isSafeValue(v.pointee)
	case *types.Struct:
		for i := 0; i < underlying.NumFields(); i++ {
			field := underlying.Field(i)
			if field == nil || field.Name() == "_" || !needsDeepType(field.Type()) {
				continue
			}
			var fieldValue *avalue
			if v.fields != nil {
				fieldValue = v.fields[field.Name()]
			}
			if fieldValue == nil {
				if v.fresh {
					continue
				}
				fieldValue = sourceValue(field.Type(), token.NoPos)
			}
			if !isSafeValue(fieldValue) {
				return false
			}
		}
		return true
	}
	return true
}

func firstUnsafePos(v *avalue) token.Pos {
	if v == nil || v.typ == nil || !needsDeepType(v.typ) || isSafeValue(v) {
		return token.NoPos
	}
	shaped := shapeType(v.typ)
	if shaped == nil {
		return token.NoPos
	}
	switch underlying := shaped.Underlying().(type) {
	case *types.Slice, *types.Map:
		if !v.fresh {
			if v.aliasPos.IsValid() {
				return v.aliasPos
			}
			return token.NoPos
		}
		if needsDeepType(containerElem(underlying)) {
			if pos := firstUnsafePos(v.elem); pos.IsValid() {
				return pos
			}
		}
		if mapType, ok := underlying.(*types.Map); ok && needsDeepType(mapType.Key()) {
			if pos := firstUnsafePos(v.key); pos.IsValid() {
				return pos
			}
		}
	case *types.Array:
		if underlying.Len() > 0 {
			if v.indices != nil {
				for i := 0; i < int(underlying.Len()); i++ {
					slot := v.indices[i]
					if slot == nil {
						slot = v.elem
					}
					if pos := firstUnsafePos(slot); pos.IsValid() {
						return pos
					}
				}
			} else if pos := firstUnsafePos(v.elem); pos.IsValid() {
				return pos
			}
		}
	case *types.Pointer:
		if v.nilKnown {
			return token.NoPos
		}
		if !v.fresh {
			if v.aliasPos.IsValid() {
				return v.aliasPos
			}
			return token.NoPos
		}
		if pos := firstUnsafePos(v.pointee); pos.IsValid() {
			return pos
		}
	case *types.Struct:
		for i := 0; i < underlying.NumFields(); i++ {
			field := underlying.Field(i)
			if field == nil || field.Name() == "_" || !needsDeepType(field.Type()) {
				continue
			}
			var fieldValue *avalue
			if v.fields != nil {
				fieldValue = v.fields[field.Name()]
			}
			if fieldValue == nil {
				if v.fresh {
					continue
				}
				fieldValue = sourceValue(field.Type(), token.NoPos)
			}
			if pos := firstUnsafePos(fieldValue); pos.IsValid() {
				return pos
			}
		}
	}
	if v.aliasPos.IsValid() {
		return v.aliasPos
	}
	return token.NoPos
}

func retag(v *avalue, pos token.Pos) {
	if v == nil || !pos.IsValid() {
		return
	}
	if v.aliasPos.IsValid() {
		v.aliasPos = pos
	}
	if v.elem != nil {
		retag(v.elem, pos)
	}
	if v.key != nil {
		retag(v.key, pos)
	}
	if v.pointee != nil {
		retag(v.pointee, pos)
	}
	for _, field := range v.fields {
		retag(field, pos)
	}
	for _, index := range v.indices {
		retag(index, pos)
	}
}

type mergePair struct {
	a *avalue
	b *avalue
}

func mergeAvalue(a, b *avalue) *avalue {
	return mergeAvalueMemo(a, b, nil)
}

func mergeAvalueMemo(a, b *avalue, memo map[mergePair]*avalue) *avalue {
	var key mergePair
	if memo != nil && a != nil && b != nil {
		key = mergePair{a: a, b: b}
		if cached, ok := memo[key]; ok {
			return cached
		}
	}
	if a == nil {
		return b.cloneDeep(nil)
	}
	if b == nil {
		return a.cloneDeep(nil)
	}
	t := a.typ
	if t == nil {
		t = b.typ
	}
	if t == nil {
		return &avalue{}
	}
	callable := (*types.Func)(nil)
	if a.callable == b.callable {
		callable = a.callable
	}
	if !needsDeepType(t) {
		out := &avalue{typ: t, fresh: a.fresh && b.fresh, callable: callable}
		out.receiverOwned = a.receiverOwned || b.receiverOwned
		out.nilKnown = a.nilKnown && b.nilKnown
		if a.origin != nil && a.origin == b.origin {
			out.origin = a.origin
		}
		if !out.fresh {
			out.aliasPos = firstValidPos(a.aliasPos, b.aliasPos)
		}
		return out
	}
	out := &avalue{typ: t, callable: callable}
	out.receiverOwned = a.receiverOwned || b.receiverOwned
	shaped := shapeType(t)
	if shaped == nil {
		return out
	}
	switch underlying := shaped.Underlying().(type) {
	case *types.Slice:
		if needsDeepType(underlying.Elem()) {
			out.elem = mergeAvalueMemo(a.elem, b.elem, memo)
		}
		if a.fresh && b.fresh {
			out.fresh = true
			return out
		}
		out.fresh = false
		out.aliasPos = firstValidPos(a.aliasPos, b.aliasPos)
	case *types.Map:
		if needsDeepType(underlying.Elem()) {
			out.elem = mergeAvalueMemo(a.elem, b.elem, memo)
		}
		if needsDeepType(underlying.Key()) {
			out.key = mergeAvalueMemo(a.key, b.key, memo)
		}
		if a.fresh && b.fresh {
			out.fresh = true
			return out
		}
		out.fresh = false
		out.aliasPos = firstValidPos(a.aliasPos, b.aliasPos)
	case *types.Array:
		out.fresh = true
		if needsDeepType(underlying.Elem()) {
			if a.indices != nil || b.indices != nil {
				out.indices = make(map[int]*avalue, int(underlying.Len()))
				for i := 0; i < int(underlying.Len()); i++ {
					av := arraySlotValue(a, i)
					bv := arraySlotValue(b, i)
					out.indices[i] = mergeAvalueTypedMemo(av, bv, underlying.Elem(), memo)
				}
			} else {
				out.elem = mergeAvalueMemo(a.elem, b.elem, memo)
			}
		}
	case *types.Pointer:
		if a.nilKnown && b.nilKnown {
			out.nilKnown = true
			out.fresh = true
			if a.origin != nil && a.origin == b.origin {
				out.origin = a.origin
			}
			return out
		}
		if a.nilKnown {
			out = b.cloneDeep(nil)
			out.typ = t
			out.callable = callable
			out.receiverOwned = out.receiverOwned || a.receiverOwned
			return out
		}
		if b.nilKnown {
			out = a.cloneDeep(nil)
			out.typ = t
			out.callable = callable
			out.receiverOwned = out.receiverOwned || b.receiverOwned
			return out
		}
		if needsDeepType(underlying.Elem()) {
			out.pointee = mergeAvalueMemo(a.pointee, b.pointee, memo)
		}
		if a.origin != nil && b.origin != nil && a.origin == b.origin {
			out.origin = a.origin
		} else if a.origin != nil {
			out.origin = a.origin
		} else if b.origin != nil {
			out.origin = b.origin
		}
		if a.fresh && b.fresh {
			out.fresh = true
			return out
		}
		out.fresh = false
		out.aliasPos = firstValidPos(a.aliasPos, b.aliasPos)
	case *types.Struct:
		out.fresh = true
		out.fields = make(map[string]*avalue)
		for i := 0; i < underlying.NumFields(); i++ {
			field := underlying.Field(i)
			if field == nil || field.Name() == "_" || !needsDeepType(field.Type()) {
				continue
			}
			var fa, fb *avalue
			if a.fields != nil {
				fa = a.fields[field.Name()]
			}
			if b.fields != nil {
				fb = b.fields[field.Name()]
			}
			out.fields[field.Name()] = mergeAvalueTypedMemo(fa, fb, field.Type(), memo)
		}
	}
	if memo != nil {
		memo[key] = out
	}
	return out
}

func arraySlotValue(v *avalue, index int) *avalue {
	if v == nil {
		return nil
	}
	if v.indices != nil {
		if slot, ok := v.indices[index]; ok && slot != nil {
			return slot
		}
	}
	return v.elem
}

func firstValidPos(a, b token.Pos) token.Pos {
	if a.IsValid() {
		return a
	}
	if b.IsValid() {
		return b
	}
	return 0
}

func mergeAvalueTyped(a, b *avalue, t types.Type) *avalue {
	return mergeAvalueTypedMemo(a, b, t, nil)
}

func mergeAvalueTypedMemo(a, b *avalue, t types.Type, memo map[mergePair]*avalue) *avalue {
	if t != nil {
		if a == nil {
			a = zeroAvalue(t)
		}
		if b == nil {
			b = zeroAvalue(t)
		}
		if a.typ == nil {
			a.typ = t
		}
		if b.typ == nil {
			b.typ = t
		}
	}
	return mergeAvalueMemo(a, b, memo)
}

func (m *methodContext) walkStmtList(stmts []ast.Stmt, st *flowState) *flowState {
	if st == nil {
		return nil
	}
	for _, stmt := range stmts {
		if st.terminated {
			return st
		}
		st = m.walkStmt(stmt, st)
		if st == nil {
			return nil
		}
	}
	return st
}

func (m *methodContext) walkStmt(stmt ast.Stmt, st *flowState) *flowState {
	if stmt == nil || st == nil || st.terminated {
		return st
	}
	switch typed := stmt.(type) {
	case *ast.AssignStmt:
		return m.walkAssign(typed, st)
	case *ast.DeclStmt:
		return m.walkDecl(typed, st)
	case *ast.ExprStmt:
		m.evalExpr(typed.X, st)
		if isBuiltinPanic(m.c.pass, typed.X) {
			st.terminated = true
		}
		return st
	case *ast.ReturnStmt:
		return m.walkReturn(typed, st)
	case *ast.BlockStmt:
		return m.walkStmtList(typed.List, st)
	case *ast.IfStmt:
		return m.walkIf(typed, st)
	case *ast.ForStmt:
		return m.walkFor(typed, st)
	case *ast.RangeStmt:
		return m.walkRange(typed, st)
	case *ast.SwitchStmt:
		return m.walkSwitch(typed, st)
	case *ast.TypeSwitchStmt:
		return m.walkTypeSwitch(typed, st)
	case *ast.SelectStmt:
		return m.walkSelect(typed, st)
	case *ast.LabeledStmt:
		return m.walkStmt(typed.Stmt, st)
	case *ast.DeferStmt:
		if typed.Call != nil {
			m.evalExpr(typed.Call, st)
		}
		return st
	case *ast.GoStmt:
		if typed.Call != nil {
			m.evalExpr(typed.Call, st)
		}
		return st
	case *ast.SendStmt:
		m.evalExpr(typed.Chan, st)
		m.evalExpr(typed.Value, st)
		return st
	case *ast.IncDecStmt:
		m.evalExpr(typed.X, st)
		return st
	case *ast.BranchStmt:
		if typed.Tok == token.CONTINUE {
			snap := st.clone()
			snap.continues = nil
			snap.terminated = false
			st.continues = append(st.continues, snap)
			st.terminated = true
		}
		return st
	default:
		return st
	}
}

func (m *methodContext) walkAssign(stmt *ast.AssignStmt, st *flowState) *flowState {
	if stmt == nil || st == nil {
		return st
	}
	if stmt.Tok != token.ASSIGN && stmt.Tok != token.DEFINE {
		for _, rhs := range stmt.Rhs {
			m.evalExpr(rhs, st)
		}
		return st
	}
	if len(stmt.Lhs) != len(stmt.Rhs) {
		return m.walkMultiAssign(stmt, st)
	}
	values := make([]*avalue, len(stmt.Rhs))
	for i, rhs := range stmt.Rhs {
		values[i] = m.evalExpr(rhs, st)
	}
	for i, lhs := range stmt.Lhs {
		m.assignExpr(lhs, values[i], st, stmt.Pos())
	}
	return st
}

func (m *methodContext) walkMultiAssign(stmt *ast.AssignStmt, st *flowState) *flowState {
	values := make([]*avalue, len(stmt.Lhs))
	if len(stmt.Rhs) == 1 {
		rhs := stmt.Rhs[0]
		switch typed := unwrapParens(rhs).(type) {
		case *ast.IndexExpr:
			base := m.evalExpr(typed.X, st)
			m.evalExpr(typed.Index, st)
			elemType := indexElemType(m.typeOf(typed.X))
			if elemType == nil {
				elemType = m.typeOf(typed)
			}
			values[0] = m.indexValue(base, elemType, typed.Pos())
			if len(values) > 1 {
				values[1] = zeroAvalue(m.typeOf(stmt.Lhs[1]))
			}
		case *ast.TypeAssertExpr:
			values[0] = m.evalExpr(typed, st)
		default:
			values[0] = m.evalExpr(rhs, st)
		}
	} else {
		for i, rhs := range stmt.Rhs {
			if i < len(values) {
				values[i] = m.evalExpr(rhs, st)
			} else {
				m.evalExpr(rhs, st)
			}
		}
	}
	for i, lhs := range stmt.Lhs {
		var val *avalue
		if i < len(values) {
			val = values[i]
		}
		if val == nil {
			val = zeroAvalue(m.typeOf(lhs))
		}
		m.assignExpr(lhs, val, st, stmt.Pos())
	}
	return st
}

func (m *methodContext) walkDecl(stmt *ast.DeclStmt, st *flowState) *flowState {
	if stmt == nil || st == nil {
		return st
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return st
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		if len(valueSpec.Values) == 0 {
			for _, name := range valueSpec.Names {
				if obj := m.c.pass.TypesInfo.Defs[name]; obj != nil {
					st.vars[obj] = zeroAvalue(obj.Type())
				}
			}
			continue
		}
		if len(valueSpec.Names) != len(valueSpec.Values) {
			fake := &ast.AssignStmt{Lhs: identExprs(valueSpec.Names), Rhs: valueSpec.Values, TokPos: valueSpec.Pos(), Tok: token.ASSIGN}
			return m.walkMultiAssign(fake, st)
		}
		values := make([]*avalue, len(valueSpec.Values))
		for i, value := range valueSpec.Values {
			values[i] = m.evalExpr(value, st)
		}
		for i, name := range valueSpec.Names {
			obj := m.c.pass.TypesInfo.Defs[name]
			if obj == nil {
				continue
			}
			m.assignObject(obj, values[i], st, stmt.Pos())
		}
	}
	return st
}

func identExprs(names []*ast.Ident) []ast.Expr {
	out := make([]ast.Expr, len(names))
	for i, name := range names {
		out[i] = name
	}
	return out
}

func (m *methodContext) walkIf(stmt *ast.IfStmt, st *flowState) *flowState {
	if stmt == nil || st == nil {
		return st
	}
	if stmt.Init != nil {
		st = m.walkStmt(stmt.Init, st)
	}
	if stmt.Cond != nil {
		m.evalExpr(stmt.Cond, st)
	}
	thenState := st.clone()
	m.applyNilFacts(stmt.Cond, true, thenState)
	thenState = m.walkStmtList(stmt.Body.List, thenState)
	elseState := st.clone()
	m.applyNilFacts(stmt.Cond, false, elseState)
	if stmt.Else != nil {
		elseState = m.walkStmt(stmt.Else, elseState)
	}
	return mergeStates(thenState, elseState)
}

type nilFact struct {
	expr  ast.Expr
	isNil bool
}

func (m *methodContext) nilFacts(expr ast.Expr, truth bool) []nilFact {
	if expr == nil {
		return nil
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.UnaryExpr:
		if typed != nil && typed.Op == token.NOT {
			return m.nilFacts(typed.X, !truth)
		}
	case *ast.BinaryExpr:
		if typed == nil {
			return nil
		}
		switch typed.Op {
		case token.LAND:
			if truth {
				out := m.nilFacts(typed.X, true)
				return append(out, m.nilFacts(typed.Y, true)...)
			}
			return nil
		case token.LOR:
			if !truth {
				out := m.nilFacts(typed.X, false)
				return append(out, m.nilFacts(typed.Y, false)...)
			}
			return nil
		case token.EQL, token.NEQ:
			if isNilExpr(typed.X) && !isNilExpr(typed.Y) {
				return []nilFact{{expr: typed.Y, isNil: truth == (typed.Op == token.EQL)}}
			}
			if isNilExpr(typed.Y) && !isNilExpr(typed.X) {
				return []nilFact{{expr: typed.X, isNil: truth == (typed.Op == token.EQL)}}
			}
		}
	}
	return nil
}

func (m *methodContext) applyNilFacts(cond ast.Expr, truth bool, st *flowState) {
	if st == nil {
		return
	}
	for _, fact := range m.nilFacts(cond, truth) {
		val := m.evalExpr(fact.expr, st)
		if val == nil || val.origin == nil {
			continue
		}
		m.markOriginNilKnown(st, val.origin, fact.isNil)
	}
}

func (m *methodContext) markOriginNilKnown(st *flowState, origin *nilOrigin, isNil bool) {
	if st == nil || origin == nil {
		return
	}
	visited := make(map[*avalue]bool)
	var walk func(v *avalue)
	walk = func(v *avalue) {
		if v == nil || visited[v] {
			return
		}
		visited[v] = true
		if v.origin == origin {
			v.nilKnown = isNil
		}
		walk(v.elem)
		walk(v.key)
		walk(v.pointee)
		for _, field := range v.fields {
			walk(field)
		}
		for _, slot := range v.indices {
			walk(slot)
		}
	}
	for _, cell := range st.vars {
		walk(cell)
	}
}

func (m *methodContext) walkFor(stmt *ast.ForStmt, st *flowState) *flowState {
	if stmt == nil || st == nil {
		return st
	}
	if stmt.Init != nil {
		st = m.walkStmt(stmt.Init, st)
	}
	indexObjs := m.forLoopIndexObjects(stmt)
	outerIndices := cloneObjectSet(st.loopIndices)
	loopIndices := unionObjectSets(st.loopIndices, indexObjs)
	repairBases := m.fullForRepairBases(stmt, indexObjs)
	entry := st.clone()
	entry.continues = nil
	entry.loopIndices = cloneObjectSet(loopIndices)
	prev := st.clone()
	prev.continues = nil
	prev.loopIndices = cloneObjectSet(loopIndices)
	var lastBody *flowState
	for iter := 0; iter < 2; iter++ {
		pre := mergeStates(entry, prev)
		if pre == nil {
			pre = entry.clone()
		}
		pre.continues = nil
		pre.terminated = false
		pre.loopIndices = cloneObjectSet(loopIndices)
		pre.loopDepth++
		body := m.walkStmtList(stmt.Body.List, pre)
		if body == nil {
			body = pre
		}
		conts := body.continues
		body.continues = nil
		if stmt.Post != nil && !body.terminated {
			body = m.walkStmt(stmt.Post, body)
		}
		live := make([]*flowState, 0, 1+len(conts))
		if !body.terminated {
			live = append(live, body)
		}
		for _, cont := range conts {
			if cont == nil {
				continue
			}
			cont = cont.clone()
			cont.continues = nil
			cont.terminated = false
			live = append(live, cont)
		}
		if len(live) == 0 {
			lastBody = nil
			prev = entry.clone()
			continue
		}
		iterEnd := mergeBranches(live)
		iterEnd.continues = nil
		iterEnd.terminated = false
		lastBody = iterEnd
		prev = mergeStates(entry, iterEnd)
	}
	if prev == nil {
		prev = entry.clone()
	}
	prev = m.applyLoopRepairs(prev, lastBody, repairBases)
	prev.terminated = false
	prev.continues = nil
	prev.loopDepth = st.loopDepth
	prev.loopIndices = outerIndices
	return prev
}

func (m *methodContext) walkRange(stmt *ast.RangeStmt, st *flowState) *flowState {
	if stmt == nil || st == nil {
		return st
	}
	container := m.evalExpr(stmt.X, st)
	indexObjs := make(map[types.Object]bool)
	if stmt.Key != nil {
		if obj := m.rangeObject(stmt.Key); obj != nil {
			indexObjs[obj] = true
		}
	}
	outerIndices := cloneObjectSet(st.loopIndices)
	loopIndices := unionObjectSets(st.loopIndices, indexObjs)
	repairBases := m.fullRangeRepairBases(stmt, indexObjs)
	entry := st.clone()
	entry.continues = nil
	entry.loopIndices = cloneObjectSet(loopIndices)
	prev := st.clone()
	prev.continues = nil
	prev.loopIndices = cloneObjectSet(loopIndices)
	var lastBody *flowState
	for iter := 0; iter < 2; iter++ {
		pre := mergeStates(entry, prev)
		if pre == nil {
			pre = entry.clone()
		}
		pre.continues = nil
		pre.terminated = false
		pre.loopIndices = cloneObjectSet(loopIndices)
		pre.loopDepth++
		m.bindRangeVars(stmt, container, pre)
		body := m.walkStmtList(stmt.Body.List, pre)
		if body == nil {
			body = pre
		}
		conts := body.continues
		body.continues = nil
		live := make([]*flowState, 0, 1+len(conts))
		if !body.terminated {
			live = append(live, body)
		}
		for _, cont := range conts {
			if cont == nil {
				continue
			}
			cont = cont.clone()
			cont.continues = nil
			cont.terminated = false
			live = append(live, cont)
		}
		if len(live) == 0 {
			lastBody = nil
			prev = entry.clone()
			continue
		}
		iterEnd := mergeBranches(live)
		iterEnd.continues = nil
		iterEnd.terminated = false
		lastBody = iterEnd
		prev = mergeStates(entry, iterEnd)
	}
	if prev == nil {
		prev = entry.clone()
	}
	prev = m.applyLoopRepairs(prev, lastBody, repairBases)
	prev.terminated = false
	prev.continues = nil
	prev.loopDepth = st.loopDepth
	prev.loopIndices = outerIndices
	return prev
}

type repairCandidate struct {
	base  ast.Expr
	key   string
	valid bool
}

func (m *methodContext) fullForRepairBases(stmt *ast.ForStmt, indexObjs map[types.Object]bool) []ast.Expr {
	if stmt == nil || stmt.Body == nil || len(indexObjs) == 0 || loopBodyHasTransfer(stmt.Body) {
		return nil
	}
	candidates := m.scanRepairCandidates(stmt.Body, indexObjs)
	var bases []ast.Expr
	for _, cand := range candidates {
		if !cand.valid || cand.base == nil {
			continue
		}
		if m.fullClassicForDomain(stmt, cand.base, indexObjs) {
			bases = append(bases, cand.base)
		}
	}
	return bases
}

func (m *methodContext) fullRangeRepairBases(stmt *ast.RangeStmt, indexObjs map[types.Object]bool) []ast.Expr {
	if stmt == nil || stmt.Body == nil || stmt.X == nil || len(indexObjs) == 0 || loopBodyHasTransfer(stmt.Body) {
		return nil
	}
	rangeKey, ok := exprDomainKey(stmt.X)
	if !ok {
		return nil
	}
	candidates := m.scanRepairCandidates(stmt.Body, indexObjs)
	var bases []ast.Expr
	for _, cand := range candidates {
		if !cand.valid || cand.base == nil {
			continue
		}
		baseKey, ok := exprDomainKey(cand.base)
		if !ok || baseKey != rangeKey {
			continue
		}
		bases = append(bases, cand.base)
	}
	return bases
}

func loopBodyHasTransfer(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	unsupported := false
	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil || unsupported {
			return false
		}
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}
		if branch, ok := node.(*ast.BranchStmt); ok && branch != nil {
			if branch.Tok == token.BREAK || branch.Tok == token.GOTO || branch.Tok == token.FALLTHROUGH {
				unsupported = true
				return false
			}
		}
		return true
	})
	return unsupported
}

func (m *methodContext) scanRepairCandidates(body *ast.BlockStmt, indexObjs map[types.Object]bool) map[string]*repairCandidate {
	candidates := make(map[string]*repairCandidate)
	if body == nil || len(indexObjs) == 0 {
		return candidates
	}
	var walkLHS func(expr ast.Expr)
	walkLHS = func(expr ast.Expr) {
		expr = unwrapParens(expr)
		switch typed := expr.(type) {
		case *ast.IndexExpr:
			if typed == nil || typed.X == nil {
				return
			}
			key, ok := exprDomainKey(typed.X)
			if !ok {
				return
			}
			cand := candidates[key]
			if cand == nil {
				cand = &repairCandidate{base: unwrapParens(typed.X), key: key, valid: true}
				candidates[key] = cand
			}
			if !m.exprUsesLoopIndex(typed.Index, indexObjs) {
				cand.valid = false
			}
		case *ast.SelectorExpr:
			if typed != nil {
				walkLHS(typed.X)
			}
		case *ast.StarExpr:
			if typed != nil {
				walkLHS(typed.X)
			}
		}
	}
	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}
		if assign, ok := node.(*ast.AssignStmt); ok && assign != nil &&
			(assign.Tok == token.ASSIGN || assign.Tok == token.DEFINE) {
			for _, lhs := range assign.Lhs {
				walkLHS(lhs)
			}
		}
		return true
	})
	return candidates
}

func (m *methodContext) exprUsesLoopIndex(expr ast.Expr, indexObjs map[types.Object]bool) bool {
	if expr == nil || len(indexObjs) == 0 {
		return false
	}
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" {
		return false
	}
	obj := m.objectForIdent(ident)
	return obj != nil && indexObjs[obj]
}

func exprDomainKey(expr ast.Expr) (string, bool) {
	if expr == nil {
		return "", false
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed == nil || typed.Name == "_" {
			return "", false
		}
		return "$" + typed.Name, true
	case *ast.SelectorExpr:
		if typed == nil || typed.X == nil || typed.Sel == nil {
			return "", false
		}
		base, ok := exprDomainKey(typed.X)
		if !ok {
			return "", false
		}
		if strings.HasPrefix(base, "$") {
			return typed.Sel.Name, true
		}
		return base + "." + typed.Sel.Name, true
	}
	return "", false
}

func (m *methodContext) fullClassicForDomain(stmt *ast.ForStmt, base ast.Expr, indexObjs map[types.Object]bool) bool {
	baseKey, ok := exprDomainKey(base)
	if !ok {
		return false
	}
	if !m.forInitStartsAtZero(stmt.Init, indexObjs) {
		return false
	}
	if !m.forPostAdvances(stmt.Post, indexObjs) {
		return false
	}
	cond, ok := unwrapParens(stmt.Cond).(*ast.BinaryExpr)
	if !ok || cond == nil || cond.Op != token.LSS {
		return false
	}
	if m.exprUsesLoopIndex(cond.X, indexObjs) && m.isLenOfDomain(cond.Y, baseKey) {
		return true
	}
	if m.exprUsesLoopIndex(cond.Y, indexObjs) && m.isLenOfDomain(cond.X, baseKey) {
		return true
	}
	return false
}

func (m *methodContext) forInitStartsAtZero(init ast.Stmt, indexObjs map[types.Object]bool) bool {
	assign, ok := init.(*ast.AssignStmt)
	if !ok || assign == nil || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return false
	}
	if !m.exprUsesLoopIndex(assign.Lhs[0], indexObjs) {
		return false
	}
	return m.isZeroConstExpr(assign.Rhs[0])
}

func (m *methodContext) forPostAdvances(post ast.Stmt, indexObjs map[types.Object]bool) bool {
	switch typed := post.(type) {
	case *ast.IncDecStmt:
		return typed != nil && typed.Tok == token.INC && m.exprUsesLoopIndex(typed.X, indexObjs)
	case *ast.AssignStmt:
		if typed == nil || len(typed.Lhs) != 1 || len(typed.Rhs) != 1 || typed.Tok != token.ADD_ASSIGN {
			return false
		}
		if !m.exprUsesLoopIndex(typed.Lhs[0], indexObjs) {
			return false
		}
		tv, ok := m.c.pass.TypesInfo.Types[unwrapParens(typed.Rhs[0])]
		if !ok || tv.Value == nil {
			return false
		}
		v, ok := constant.Int64Val(tv.Value)
		return ok && v == 1
	}
	return false
}

func (m *methodContext) isLenOfDomain(expr ast.Expr, baseKey string) bool {
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil || len(call.Args) != 1 {
		return false
	}
	fun, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || fun == nil || fun.Name != "len" {
		return false
	}
	argKey, ok := exprDomainKey(call.Args[0])
	return ok && argKey == baseKey
}

func (m *methodContext) forLoopIndexObjects(stmt *ast.ForStmt) map[types.Object]bool {
	objs := make(map[types.Object]bool)
	if stmt == nil {
		return objs
	}
	addIdent := func(expr ast.Expr) {
		id, ok := unwrapParens(expr).(*ast.Ident)
		if !ok || id == nil || id.Name == "_" {
			return
		}
		if obj := m.objectForIdent(id); obj != nil {
			objs[obj] = true
		}
	}
	if assign, ok := stmt.Init.(*ast.AssignStmt); ok && assign != nil {
		for _, lhs := range assign.Lhs {
			addIdent(lhs)
		}
	}
	switch post := stmt.Post.(type) {
	case *ast.IncDecStmt:
		if post != nil {
			addIdent(post.X)
		}
	case *ast.AssignStmt:
		if post != nil {
			for _, lhs := range post.Lhs {
				addIdent(lhs)
			}
		}
	}
	return objs
}

func (m *methodContext) applyLoopRepairs(result, body *flowState, bases []ast.Expr) *flowState {
	if result == nil || body == nil || len(bases) == 0 {
		return result
	}
	for _, base := range bases {
		if base == nil {
			continue
		}
		resultCell, ok := m.lvalue(base, result, base.Pos())
		if !ok || resultCell == nil {
			continue
		}
		bodyCell, ok := m.lvalue(base, body, base.Pos())
		if !ok || bodyCell == nil {
			continue
		}
		if bodyCell.elem != nil && isSafeValue(bodyCell.elem) {
			resultCell.elem = bodyCell.elem.cloneDeep(nil)
			resultCell.fresh = true
		}
		if bodyCell.key != nil && isSafeValue(bodyCell.key) {
			resultCell.key = bodyCell.key.cloneDeep(nil)
		}
	}
	return result
}

func mergeLive(entry, body *flowState) *flowState {
	if body == nil {
		return entry.clone()
	}
	if body.terminated {
		if len(body.vars) == 0 {
			return entry.clone()
		}
		live := body.clone()
		live.terminated = false
		return mergeStates(entry, live)
	}
	return mergeStates(entry, body)
}

func (m *methodContext) bindRangeVars(stmt *ast.RangeStmt, container *avalue, st *flowState) {
	rangeType := m.typeOf(stmt.X)
	underlying := underlyingType(rangeType)
	var keyType, valueType, elemType types.Type
	switch typed := underlying.(type) {
	case *types.Slice:
		keyType = types.Typ[types.Int]
		valueType = typed.Elem()
		elemType = typed.Elem()
	case *types.Array:
		keyType = types.Typ[types.Int]
		valueType = typed.Elem()
		elemType = typed.Elem()
	case *types.Map:
		keyType = typed.Key()
		valueType = typed.Elem()
		elemType = typed.Elem()
	case *types.Pointer:
		if arr, ok := underlyingType(typed.Elem()).(*types.Array); ok {
			keyType = types.Typ[types.Int]
			valueType = arr.Elem()
			elemType = arr.Elem()
		}
	case *types.Basic:
		if typed.Kind() == types.String {
			keyType = types.Typ[types.Int]
			valueType = types.Typ[types.Rune]
		}
	}

	if stmt.Key != nil {
		if obj := m.rangeObject(stmt.Key); obj != nil {
			if keyType == nil {
				keyType = obj.Type()
			}
			var keyValue *avalue
			if container != nil && container.key != nil && needsDeepType(keyType) {
				keyValue = container.key.copyValue()
			} else {
				keyValue = zeroAvalue(keyType)
			}
			keyValue.typ = keyType
			st.vars[obj] = keyValue
		}
	}
	if stmt.Value != nil {
		if obj := m.rangeObject(stmt.Value); obj != nil {
			if valueType == nil {
				valueType = obj.Type()
			}
			var value *avalue
			if elemType != nil && container != nil {
				value = m.containerElement(container, elemType, stmt.Pos())
			} else {
				value = zeroAvalue(valueType)
			}
			value.typ = valueType
			st.vars[obj] = value
		}
	}
}

func (m *methodContext) rangeObject(expr ast.Expr) types.Object {
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" || m.c.pass.TypesInfo == nil {
		return nil
	}
	if obj := m.c.pass.TypesInfo.Defs[ident]; obj != nil {
		return obj
	}
	return m.c.pass.TypesInfo.Uses[ident]
}

func (m *methodContext) walkSwitch(stmt *ast.SwitchStmt, st *flowState) *flowState {
	if stmt == nil || st == nil {
		return st
	}
	if stmt.Init != nil {
		st = m.walkStmt(stmt.Init, st)
	}
	if stmt.Tag != nil {
		m.evalExpr(stmt.Tag, st)
	}
	if stmt.Body == nil {
		return st
	}
	base := st.clone()
	var branches []*flowState
	hasDefault := false
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if clause.List == nil {
			hasDefault = true
		}
		for _, expr := range clause.List {
			m.evalExpr(expr, base)
		}
		cf := base.clone()
		branches = append(branches, m.walkStmtList(clause.Body, cf))
	}
	if !hasDefault {
		branches = append(branches, base.clone())
	}
	return mergeBranches(branches)
}

func (m *methodContext) walkTypeSwitch(stmt *ast.TypeSwitchStmt, st *flowState) *flowState {
	if stmt == nil || st == nil {
		return st
	}
	if stmt.Init != nil {
		st = m.walkStmt(stmt.Init, st)
	}
	asserted := (*avalue)(nil)
	if stmt.Assign != nil {
		switch typed := stmt.Assign.(type) {
		case *ast.AssignStmt:
			if len(typed.Rhs) == 1 {
				if ta, ok := unwrapParens(typed.Rhs[0]).(*ast.TypeAssertExpr); ok && ta != nil {
					asserted = m.evalExpr(ta.X, st)
				}
			}
		case *ast.ExprStmt:
			if ta, ok := unwrapParens(typed.X).(*ast.TypeAssertExpr); ok && ta != nil {
				asserted = m.evalExpr(ta.X, st)
			}
		}
	}
	if stmt.Body == nil {
		return st
	}
	base := st.clone()
	hasDefault := false
	var branches []*flowState
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if clause.List == nil {
			hasDefault = true
		}
		cf := base.clone()
		if implicit, ok := m.c.pass.TypesInfo.Implicits[clause].(*types.Var); ok && implicit != nil {
			if asserted == nil {
				cf.vars[implicit] = zeroAvalue(implicit.Type())
			} else if isSafeValue(asserted) {
				cf.vars[implicit] = zeroAvalue(implicit.Type())
			} else {
				cf.vars[implicit] = sourceValue(implicit.Type(), clause.Pos())
			}
		}
		branches = append(branches, m.walkStmtList(clause.Body, cf))
	}
	if !hasDefault {
		branches = append(branches, base.clone())
	}
	return mergeBranches(branches)
}

func (m *methodContext) walkSelect(stmt *ast.SelectStmt, st *flowState) *flowState {
	if stmt == nil || st == nil || stmt.Body == nil {
		return st
	}
	base := st.clone()
	var branches []*flowState
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		cf := base.clone()
		if clause.Comm != nil {
			cf = m.walkStmt(clause.Comm, cf)
		}
		branches = append(branches, m.walkStmtList(clause.Body, cf))
	}
	if len(branches) == 0 {
		return st
	}
	return mergeBranches(branches)
}

func mergeBranches(branches []*flowState) *flowState {
	var out *flowState
	for _, branch := range branches {
		if out == nil {
			out = branch
			continue
		}
		out = mergeStates(out, branch)
	}
	return out
}

func (m *methodContext) walkReturn(stmt *ast.ReturnStmt, st *flowState) *flowState {
	if stmt == nil || st == nil {
		return st
	}
	var val *avalue
	switch {
	case len(stmt.Results) > 0:
		val = m.evalExpr(stmt.Results[0], st)
	case m.resultObj != nil:
		if stored := st.vars[m.resultObj]; stored != nil {
			val = stored.copyValue()
		} else {
			val = zeroAvalue(m.resultObj.Type())
		}
	}
	m.checkReturnedValue(val, stmt.Pos())
	st.terminated = true
	return st
}

func (m *methodContext) checkReturnedValue(val *avalue, pos token.Pos) {
	if val == nil {
		return
	}
	structVal := val
	if m.retIsPtr {
		structVal = m.derefForResult(val, pos)
	}
	if structVal == nil {
		return
	}
	for i := 0; i < m.structType.NumFields(); i++ {
		field := m.structType.Field(i)
		if !needsDeepType(field.Type()) {
			continue
		}
		if m.reported[field.Name()] {
			continue
		}
		var fieldValue *avalue
		if structVal.fields != nil {
			fieldValue = structVal.fields[field.Name()]
		}
		forceReceiverAlias := m.retIsPtr && val != nil && val.receiverOwned
		if !forceReceiverAlias && isSafeValue(fieldValue) {
			continue
		}
		m.reported[field.Name()] = true
		reportPos := firstUnsafePos(fieldValue)
		if !reportPos.IsValid() {
			reportPos = pos
		}
		if !reportPos.IsValid() {
			reportPos = m.decl.Name.Pos()
		}
		m.c.pass.Reportf(
			reportPos,
			"Clone method shallow-copies field %s.%s; deep-copy it instead of sharing the receiver's slice, map, or pointer data",
			m.named.Obj().Name(),
			field.Name(),
		)
	}
}

func (m *methodContext) derefForResult(val *avalue, pos token.Pos) *avalue {
	if val == nil {
		return nil
	}
	if val.pointee != nil {
		return val.pointee
	}
	ptr, ok := underlyingPointer(val.typ)
	if !ok {
		return nil
	}
	if val.fresh {
		return zeroAvalue(ptr.Elem())
	}
	return sourceValue(m.named, pos)
}

func (m *methodContext) evalExpr(expr ast.Expr, st *flowState) *avalue {
	if expr == nil || st == nil || m.c.pass.TypesInfo == nil {
		return &avalue{}
	}
	expr = unwrapParens(expr)
	t := m.typeOf(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		return m.evalIdent(typed, st, t)
	case *ast.BasicLit:
		return &avalue{typ: t}
	case *ast.SelectorExpr:
		return m.evalSelector(typed, st, t)
	case *ast.StarExpr:
		return m.derefValue(m.evalExpr(typed.X, st), t, typed.Pos())
	case *ast.UnaryExpr:
		if typed.Op == token.AND {
			independent := m.addressIndependent(typed.X, st)
			out := &avalue{typ: t, fresh: independent}
			if !independent {
				out.aliasPos = typed.X.Pos()
			}
			if cell, ok := m.lvalue(typed.X, st, typed.Pos()); ok && cell != nil {
				out.pointee = cell
			} else {
				inner := m.evalExpr(typed.X, st)
				if inner == nil {
					inner = &avalue{}
				}
				if out.pointee == nil {
					out.pointee = inner.copyValue()
				}
			}
			return out
		}
		m.evalExpr(typed.X, st)
		return &avalue{typ: t}
	case *ast.IndexExpr:
		if fn := m.calledFunc(expr); fn != nil {
			return &avalue{typ: t, callable: fn}
		}
		base := m.evalExpr(typed.X, st)
		m.evalExpr(typed.Index, st)
		return m.indexValue(base, t, typed.Pos())
	case *ast.IndexListExpr:
		if fn := m.calledFunc(expr); fn != nil {
			return &avalue{typ: t, callable: fn}
		}
		return &avalue{typ: t}
	case *ast.SliceExpr:
		return m.evalSliceExpr(typed, st, t)
	case *ast.CompositeLit:
		return m.evalCompositeLit(typed, st, t)
	case *ast.CallExpr:
		return m.evalCall(typed, st, t)
	case *ast.BinaryExpr:
		m.evalExpr(typed.X, st)
		m.evalExpr(typed.Y, st)
		return &avalue{typ: t}
	case *ast.TypeAssertExpr:
		base := m.evalExpr(typed.X, st)
		if t != nil && needsDeepType(t) {
			if base != nil && isSafeValue(base) {
				return deepAvalue(t)
			}
			return sourceValue(t, typed.Pos())
		}
		return &avalue{typ: t}
	case *ast.FuncLit:
		return &avalue{typ: t}
	case *ast.KeyValueExpr:
		return m.evalExpr(typed.Value, st)
	default:
		return &avalue{typ: t}
	}
}

func (m *methodContext) addressIndependent(expr ast.Expr, st *flowState) bool {
	if expr == nil || st == nil {
		return false
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		obj := m.objectForIdent(typed)
		if obj == nil {
			return false
		}
		if obj == m.recvObj && m.recvIsPtr {
			return false
		}
		return true
	case *ast.SelectorExpr:
		if typed == nil || typed.X == nil || m.isPkgName(typed.X) {
			return false
		}
		if _, isPtr := underlyingPointer(m.typeOf(typed.X)); isPtr {
			baseVal := m.evalExpr(typed.X, st)
			return baseVal != nil && baseVal.fresh && !baseVal.receiverOwned
		}
		return m.addressIndependent(typed.X, st)
	case *ast.IndexExpr:
		if typed == nil {
			return false
		}
		baseVal := m.evalExpr(typed.X, st)
		return baseVal != nil && baseVal.fresh && !baseVal.receiverOwned
	case *ast.StarExpr:
		if typed == nil {
			return false
		}
		ptrVal := m.evalExpr(typed.X, st)
		return ptrVal != nil && ptrVal.fresh && !ptrVal.receiverOwned
	}
	return false
}

func (m *methodContext) evalIdent(id *ast.Ident, st *flowState, t types.Type) *avalue {
	if id == nil || st == nil {
		return &avalue{}
	}
	switch id.Name {
	case "nil", "true", "false":
		return zeroAvalue(t)
	}
	obj := m.objectForIdent(id)
	if obj == nil {
		return zeroAvalue(t)
	}
	if fn, ok := obj.(*types.Func); ok && fn != nil {
		return &avalue{typ: t, callable: fn}
	}
	if _, ok := obj.(*types.Var); !ok {
		return &avalue{typ: t}
	}
	stored := st.vars[obj]
	if stored == nil {
		if fn := m.packageVarCallable(obj, make(map[types.Object]bool)); fn != nil {
			return &avalue{typ: t, callable: fn}
		}
		return zeroAvalue(obj.Type())
	}
	out := stored.copyValue()
	if obj == m.recvObj {
		retag(out, id.Pos())
	}
	return out
}

func (m *methodContext) evalSelector(sel *ast.SelectorExpr, st *flowState, t types.Type) *avalue {
	if sel == nil || sel.X == nil || sel.Sel == nil || st == nil {
		return &avalue{typ: t}
	}
	if m.isPkgName(sel.X) {
		if fn, ok := m.c.pass.TypesInfo.Uses[sel.Sel].(*types.Func); ok && fn != nil {
			return &avalue{typ: t, callable: fn}
		}
		if obj, ok := m.c.pass.TypesInfo.Uses[sel.Sel].(*types.Var); ok && obj != nil {
			if stored := st.vars[obj]; stored != nil {
				return stored.copyValue()
			}
			if fn := m.packageVarCallable(obj, make(map[types.Object]bool)); fn != nil {
				return &avalue{typ: t, callable: fn}
			}
		}
		return zeroAvalue(t)
	}
	path := m.fieldPathForSelector(sel)
	if path == nil {
		return &avalue{typ: t}
	}
	base := m.evalExpr(sel.X, st)
	cur := base
	for _, field := range path {
		cur = m.derefForField(cur, sel.Pos())
		if cur == nil {
			return zeroAvalue(t)
		}
		var next *avalue
		if cur.fields != nil {
			next = cur.fields[field.Name()]
		}
		if next == nil {
			next = zeroAvalue(field.Type())
		}
		cur = next
	}
	out := cur.copyValue()
	out.typ = t
	retag(out, sel.Pos())
	return out
}

func (m *methodContext) derefForField(cur *avalue, pos token.Pos) *avalue {
	if cur == nil {
		return nil
	}
	ptr, ok := underlyingPointer(cur.typ)
	if !ok {
		return cur
	}
	if cur.pointee != nil {
		return cur.pointee
	}
	if cur.fresh {
		return zeroAvalue(ptr.Elem())
	}
	return sourceValue(ptr.Elem(), pos)
}

func (m *methodContext) derefValue(v *avalue, t types.Type, pos token.Pos) *avalue {
	if v == nil {
		return zeroAvalue(t)
	}
	ptr, ok := underlyingPointer(v.typ)
	if !ok {
		if ptr2, ok2 := underlyingPointer(t); ok2 {
			ptr = ptr2
		} else {
			return &avalue{typ: t}
		}
	}
	var out *avalue
	if v.pointee != nil {
		out = v.pointee.copyValue()
	} else if v.fresh {
		out = zeroAvalue(ptr.Elem())
	} else {
		out = sourceValue(ptr.Elem(), pos)
	}
	if t != nil {
		out.typ = t
	}
	retag(out, pos)
	return out
}

func (m *methodContext) indexValue(base *avalue, t types.Type, pos token.Pos) *avalue {
	if base == nil {
		return zeroAvalue(t)
	}
	var elemType types.Type
	switch underlying := underlyingType(base.typ).(type) {
	case *types.Slice:
		elemType = underlying.Elem()
	case *types.Array:
		elemType = underlying.Elem()
	case *types.Map:
		elemType = underlying.Elem()
	case *types.Pointer:
		if arr, ok := underlyingType(underlying.Elem()).(*types.Array); ok {
			elemType = arr.Elem()
		}
	}
	if elemType == nil {
		elemType = t
	}
	out := m.containerElement(base, elemType, pos)
	if t != nil {
		out.typ = t
	}
	return out
}

func (m *methodContext) containerElement(container *avalue, elemType types.Type, pos token.Pos) *avalue {
	if container == nil {
		return zeroAvalue(elemType)
	}
	if container.fresh {
		if container.elem != nil {
			out := container.elem.copyValue()
			if elemType != nil {
				out.typ = elemType
			}
			retag(out, pos)
			return out
		}
		return zeroAvalue(elemType)
	}
	if elemType != nil && needsDeepType(elemType) {
		return sourceValue(elemType, pos)
	}
	return &avalue{typ: elemType, fresh: false, aliasPos: pos}
}

func (m *methodContext) evalSliceExpr(expr *ast.SliceExpr, st *flowState, t types.Type) *avalue {
	base := m.evalExpr(expr.X, st)
	if expr.Low != nil {
		m.evalExpr(expr.Low, st)
	}
	if expr.High != nil {
		m.evalExpr(expr.High, st)
	}
	if expr.Max != nil {
		m.evalExpr(expr.Max, st)
	}
	if t == nil || !needsDeepType(t) {
		return &avalue{typ: t}
	}
	if base == nil || !base.fresh {
		if expr.Slice3 && m.isZeroConstExpr(expr.Max) {
			return &avalue{typ: t, fresh: true}
		}
		return sourceValue(t, expr.Pos())
	}
	out := &avalue{typ: t, fresh: true}
	switch underlying := underlyingType(t).(type) {
	case *types.Slice, *types.Array:
		if needsDeepType(underlyingElem(underlying)) {
			out.elem = m.containerElement(base, underlyingElem(underlying), expr.Pos())
		}
	}
	return out
}

func (m *methodContext) isZeroConstExpr(expr ast.Expr) bool {
	if expr == nil || m.c.pass.TypesInfo == nil {
		return false
	}
	tv, ok := m.c.pass.TypesInfo.Types[expr]
	if !ok || tv.Value == nil {
		return false
	}
	switch tv.Value.Kind() {
	case constant.Int, constant.Float:
		return constant.Sign(tv.Value) == 0
	default:
		return false
	}
}

func containerElem(t types.Type) types.Type {
	switch x := t.(type) {
	case *types.Slice:
		return x.Elem()
	case *types.Map:
		return x.Elem()
	case *types.Array:
		return x.Elem()
	}
	return nil
}

func underlyingElem(t types.Type) types.Type {
	switch underlying := t.(type) {
	case *types.Slice:
		return underlying.Elem()
	case *types.Array:
		return underlying.Elem()
	}
	return nil
}

func (m *methodContext) evalCompositeLit(lit *ast.CompositeLit, st *flowState, t types.Type) *avalue {
	if lit == nil {
		return &avalue{typ: t}
	}
	if t == nil {
		t = m.typeOf(lit)
	}
	if t == nil {
		return &avalue{}
	}
	switch underlying := underlyingType(t).(type) {
	case *types.Struct:
		out := &avalue{typ: t, fresh: true, fields: make(map[string]*avalue)}
		for index, elt := range lit.Elts {
			var field *types.Var
			var valueExpr ast.Expr
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				valueExpr = kv.Value
				if keyIdent, ok := unwrapParens(kv.Key).(*ast.Ident); ok {
					field = structFieldByName(underlying, keyIdent.Name)
				}
			} else {
				valueExpr = elt
				if index < underlying.NumFields() {
					field = underlying.Field(index)
				}
			}
			value := m.evalExpr(valueExpr, st)
			if field != nil && needsDeepType(field.Type()) {
				if value == nil || value.typ == nil {
					value = zeroAvalue(field.Type())
				} else {
					value = value.copyValue()
					value.typ = field.Type()
				}
				retag(value, elt.Pos())
				out.fields[field.Name()] = value
			}
		}
		return out
	case *types.Slice:
		return m.evalSliceLit(lit, st, t, underlying.Elem())
	case *types.Map:
		return m.evalMapLit(lit, st, t, underlying.Elem())
	case *types.Array:
		return m.evalArrayLit(lit, st, t, underlying.Elem())
	default:
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				m.evalExpr(kv.Value, st)
			} else {
				m.evalExpr(elt, st)
			}
		}
		return &avalue{typ: t}
	}
}

func (m *methodContext) evalSliceLit(lit *ast.CompositeLit, st *flowState, t types.Type, elemType types.Type) *avalue {
	out := &avalue{typ: t, fresh: true}
	var valueExprs []ast.Expr
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			m.evalExpr(kv.Key, st)
			valueExprs = append(valueExprs, kv.Value)
		} else {
			valueExprs = append(valueExprs, elt)
		}
	}
	if elemType == nil || !needsDeepType(elemType) {
		for _, valueExpr := range valueExprs {
			m.evalExpr(valueExpr, st)
		}
		return out
	}
	var acc *avalue
	for _, valueExpr := range valueExprs {
		v := m.evalExpr(valueExpr, st)
		if v == nil || v.typ == nil {
			v = zeroAvalue(elemType)
		} else {
			v = v.copyValue()
			v.typ = elemType
		}
		retag(v, valueExpr.Pos())
		if acc == nil {
			acc = v
		} else {
			acc = mergeAvalueTyped(acc, v, elemType)
		}
	}
	out.elem = acc
	return out
}

func (m *methodContext) evalMapLit(lit *ast.CompositeLit, st *flowState, t types.Type, elemType types.Type) *avalue {
	out := &avalue{typ: t, fresh: true}
	mapType, _ := underlyingType(t).(*types.Map)
	var keyType types.Type
	if mapType != nil {
		keyType = mapType.Key()
	}
	var keyAcc, valueAcc *avalue
	for _, elt := range lit.Elts {
		var keyExpr, valueExpr ast.Expr
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			keyExpr = kv.Key
			valueExpr = kv.Value
		} else {
			valueExpr = elt
		}
		if keyType != nil && needsDeepType(keyType) && keyExpr != nil {
			k := m.evalExpr(keyExpr, st)
			if k == nil || k.typ == nil {
				k = zeroAvalue(keyType)
			} else {
				k = k.copyValue()
				k.typ = keyType
			}
			retag(k, elt.Pos())
			keyAcc = mergeAvalueTyped(keyAcc, k, keyType)
		} else if keyExpr != nil {
			m.evalExpr(keyExpr, st)
		}
		if elemType != nil && needsDeepType(elemType) {
			v := m.evalExpr(valueExpr, st)
			if v == nil || v.typ == nil {
				v = zeroAvalue(elemType)
			} else {
				v = v.copyValue()
				v.typ = elemType
			}
			retag(v, elt.Pos())
			valueAcc = mergeAvalueTyped(valueAcc, v, elemType)
		} else {
			m.evalExpr(valueExpr, st)
		}
	}
	if keyType != nil && needsDeepType(keyType) {
		out.key = keyAcc
	}
	if elemType != nil && needsDeepType(elemType) {
		out.elem = valueAcc
	}
	return out
}

func (m *methodContext) evalArrayLit(lit *ast.CompositeLit, st *flowState, t types.Type, elemType types.Type) *avalue {
	out := &avalue{typ: t, fresh: true}
	if elemType == nil || !needsDeepType(elemType) {
		return out
	}
	var acc *avalue
	for _, elt := range lit.Elts {
		valueExpr := elt
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			valueExpr = kv.Value
		}
		v := m.evalExpr(valueExpr, st)
		if v == nil || v.typ == nil {
			v = zeroAvalue(elemType)
		} else {
			v = v.copyValue()
			v.typ = elemType
		}
		retag(v, elt.Pos())
		if acc == nil {
			acc = v
		} else {
			acc = mergeAvalueTyped(acc, v, elemType)
		}
	}
	out.elem = acc
	return out
}

func structFieldByName(st *types.Struct, name string) *types.Var {
	if st == nil {
		return nil
	}
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() == name {
			return st.Field(i)
		}
	}
	return nil
}

func (m *methodContext) evalCall(call *ast.CallExpr, st *flowState, t types.Type) *avalue {
	if call == nil || call.Fun == nil || st == nil {
		return &avalue{typ: t}
	}
	fun := unwrapParens(call.Fun)

	if isTypeConversion(m.c.pass, fun) {
		return m.evalConversion(call, st, t)
	}
	if ident, ok := fun.(*ast.Ident); ok {
		if builtin, ok := m.c.pass.TypesInfo.Uses[ident].(*types.Builtin); ok && builtin != nil {
			return m.evalBuiltin(call, builtin.Name(), st, t)
		}
	}

	fn := m.resolveCallable(fun, st)
	if fn != nil && isMapsCopy(fn) {
		m.handleMapsCopy(call, st)
		return &avalue{typ: t}
	}
	if fn != nil && isStdContainerClone(fn) {
		if len(call.Args) == 0 {
			return zeroAvalue(t)
		}
		arg := m.evalExpr(call.Args[0], st)
		for _, extra := range call.Args[1:] {
			m.evalExpr(extra, st)
		}
		return m.containerCloneValue(arg, t, call.Pos())
	}
	if fn != nil && isDeepCopyName(fn.Name()) {
		for _, arg := range call.Args {
			m.evalExpr(arg, st)
		}
		return deepAvalue(t)
	}

	if sel, ok := fun.(*ast.SelectorExpr); ok && sel != nil {
		if selection := m.c.pass.TypesInfo.Selections[sel]; selection != nil && selection.Kind() == types.MethodVal {
			if obj, ok := selection.Obj().(*types.Func); ok && obj != nil && isDeepCopyName(obj.Name()) {
				for _, arg := range call.Args {
					m.evalExpr(arg, st)
				}
				return deepAvalue(t)
			}
			return m.evalUnknownCall(call, st, t, sel.X)
		}
	}

	return m.evalUnknownCall(call, st, t, nil)
}

func (m *methodContext) evalBuiltin(call *ast.CallExpr, name string, st *flowState, t types.Type) *avalue {
	switch name {
	case "append":
		return m.evalAppend(call, st, t)
	case "copy":
		m.handleCopy(call, st)
		return &avalue{typ: t}
	case "new":
		if t != nil {
			if ptr, ok := underlyingPointer(t); ok {
				return &avalue{typ: t, fresh: true, pointee: zeroAvalue(ptr.Elem())}
			}
		}
		return &avalue{typ: t, fresh: true}
	case "make":
		for _, arg := range call.Args[1:] {
			m.evalExpr(arg, st)
		}
		if t != nil {
			out := &avalue{typ: t, fresh: true}
			if shaped := shapeType(t); shaped != nil {
				switch underlying := shaped.Underlying().(type) {
				case *types.Slice:
					if needsDeepType(underlying.Elem()) {
						out.elem = deepAvalue(underlying.Elem())
					}
				case *types.Map:
					if needsDeepType(underlying.Elem()) {
						out.elem = deepAvalue(underlying.Elem())
					}
					if needsDeepType(underlying.Key()) {
						out.key = deepAvalue(underlying.Key())
					}
				}
			}
			return out
		}
		return &avalue{typ: t, fresh: true}
	case "panic", "recover", "len", "cap", "min", "max", "complex", "real", "imag", "clear", "close", "delete", "print", "println":
		for _, arg := range call.Args {
			m.evalExpr(arg, st)
		}
		return &avalue{typ: t}
	default:
		for _, arg := range call.Args {
			m.evalExpr(arg, st)
		}
		return &avalue{typ: t}
	}
}

func (m *methodContext) evalConversion(call *ast.CallExpr, st *flowState, t types.Type) *avalue {
	if len(call.Args) != 1 {
		for _, arg := range call.Args {
			m.evalExpr(arg, st)
		}
		return zeroAvalue(t)
	}
	argVal := m.evalExpr(call.Args[0], st)
	if t == nil {
		return &avalue{}
	}
	if !needsDeepType(t) {
		return &avalue{typ: t}
	}
	argType := m.typeOf(call.Args[0])
	if argVal == nil || argType == nil || isNilExpr(call.Args[0]) {
		return zeroAvalue(t)
	}
	switch target := underlyingType(t).(type) {
	case *types.Slice:
		if isStringLike(argType) {
			return &avalue{typ: t, fresh: true}
		}
		if argVal.fresh {
			out := &avalue{typ: t, fresh: true}
			if needsDeepType(target.Elem()) {
				out.elem = m.containerElement(argVal, target.Elem(), call.Pos())
			}
			return out
		}
		return &avalue{typ: t, fresh: false, aliasPos: firstValidPos(argVal.aliasPos, call.Pos())}
	case *types.Map:
		if argVal.fresh {
			out := &avalue{typ: t, fresh: true}
			if needsDeepType(target.Elem()) {
				out.elem = m.containerElement(argVal, target.Elem(), call.Pos())
			}
			return out
		}
		return &avalue{typ: t, fresh: false, aliasPos: firstValidPos(argVal.aliasPos, call.Pos())}
	case *types.Pointer:
		if argVal.fresh {
			out := &avalue{typ: t, fresh: true}
			if argVal.pointee != nil {
				out.pointee = argVal.pointee.copyValue()
			}
			return out
		}
		return &avalue{typ: t, fresh: false, aliasPos: firstValidPos(argVal.aliasPos, call.Pos())}
	case *types.Struct:
		out := argVal.copyValue()
		if out == nil {
			return zeroAvalue(t)
		}
		out.typ = t
		retag(out, call.Pos())
		return out
	case *types.Array:
		out := argVal.copyValue()
		if out == nil {
			return zeroAvalue(t)
		}
		out.typ = t
		retag(out, call.Pos())
		return out
	default:
		return &avalue{typ: t}
	}
}

func (m *methodContext) evalAppend(call *ast.CallExpr, st *flowState, t types.Type) *avalue {
	if len(call.Args) == 0 {
		return zeroAvalue(t)
	}
	dst := m.evalExpr(call.Args[0], st)
	sliceType, _ := underlyingType(t).(*types.Slice)
	if sliceType == nil {
		for _, arg := range call.Args[1:] {
			m.evalExpr(arg, st)
		}
		return &avalue{typ: t, fresh: true}
	}
	elemType := sliceType.Elem()
	out := &avalue{typ: t, fresh: true}
	if dst != nil && !dst.fresh {
		out.fresh = false
		out.aliasPos = firstValidPos(dst.aliasPos, call.Pos())
	}
	if out.fresh && dst != nil && dst.fresh && dst.elem != nil && needsDeepType(elemType) {
		out.elem = dst.elem.cloneDeep(nil)
	}
	if !needsDeepType(elemType) || !out.fresh {
		for _, arg := range call.Args[1:] {
			m.evalExpr(arg, st)
		}
		return out
	}
	for _, argExpr := range call.Args[1:] {
		var elem *avalue
		if call.Ellipsis.IsValid() {
			sliceVal := m.evalExpr(argExpr, st)
			elem = m.containerElement(sliceVal, elemType, argExpr.Pos())
		} else {
			elem = m.evalExpr(argExpr, st)
			if elem == nil || elem.typ == nil {
				elem = zeroAvalue(elemType)
			} else {
				elem = elem.copyValue()
				elem.typ = elemType
			}
		}
		if elem == nil {
			elem = zeroAvalue(elemType)
		}
		retag(elem, argExpr.Pos())
		out.elem = mergeAvalueTyped(out.elem, elem, elemType)
	}
	return out
}

func (m *methodContext) handleCopy(call *ast.CallExpr, st *flowState) {
	if len(call.Args) != 2 {
		return
	}
	srcVal := m.evalExpr(call.Args[1], st)
	dstCell, ok := m.lvalue(call.Args[0], st, call.Pos())
	if !ok || dstCell == nil {
		return
	}
	dstType, ok := underlyingType(m.typeOf(call.Args[0])).(*types.Slice)
	if !ok || dstType == nil || !needsDeepType(dstType.Elem()) {
		return
	}
	if !dstCell.fresh {
		return
	}
	srcElem := m.containerElement(srcVal, dstType.Elem(), call.Args[1].Pos())
	if srcElem == nil {
		return
	}
	retag(srcElem, call.Args[1].Pos())
	if dstCell.elem == nil {
		dstCell.elem = zeroAvalue(dstType.Elem())
	}
	merged := mergeAvalueTyped(dstCell.elem, srcElem, dstType.Elem())
	*dstCell.elem = *merged
}

func (m *methodContext) containerCloneValue(arg *avalue, t types.Type, pos token.Pos) *avalue {
	if t == nil || !needsDeepType(t) {
		return &avalue{typ: t}
	}
	out := &avalue{typ: t, fresh: true}
	var elemType, keyType types.Type
	switch underlying := underlyingType(t).(type) {
	case *types.Slice:
		elemType = underlying.Elem()
	case *types.Map:
		elemType = underlying.Elem()
		keyType = underlying.Key()
	case *types.Array:
		elemType = underlying.Elem()
	default:
		return deepAvalue(t)
	}
	if needsDeepType(elemType) {
		if arg != nil && arg.fresh {
			if arg.elem != nil {
				out.elem = arg.elem.copyValue()
			}
		} else {
			out.elem = sourceValue(elemType, pos)
		}
	}
	if keyType != nil && needsDeepType(keyType) {
		if arg != nil && arg.fresh {
			if arg.key != nil {
				out.key = arg.key.copyValue()
			}
		} else {
			out.key = sourceValue(keyType, pos)
		}
	}
	return out
}

func isMapsCopy(fn *types.Func) bool {
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "maps" && fn.Name() == "Copy"
}

func (m *methodContext) handleMapsCopy(call *ast.CallExpr, st *flowState) {
	if len(call.Args) != 2 {
		return
	}
	srcVal := m.evalExpr(call.Args[1], st)
	dstCell, ok := m.lvalue(call.Args[0], st, call.Pos())
	if !ok || dstCell == nil || !dstCell.fresh {
		m.evalExpr(call.Args[0], st)
		return
	}
	mapType, ok := underlyingType(m.typeOf(call.Args[0])).(*types.Map)
	if !ok || mapType == nil {
		return
	}
	if needsDeepType(mapType.Key()) {
		var srcKey *avalue
		if srcVal != nil && srcVal.fresh && srcVal.key != nil {
			srcKey = srcVal.key.copyValue()
		} else {
			srcKey = sourceValue(mapType.Key(), call.Args[1].Pos())
		}
		if dstCell.key == nil {
			dstCell.key = zeroAvalue(mapType.Key())
		}
		merged := mergeAvalueTyped(dstCell.key, srcKey, mapType.Key())
		*dstCell.key = *merged
	}
	if needsDeepType(mapType.Elem()) {
		srcElem := m.containerElement(srcVal, mapType.Elem(), call.Args[1].Pos())
		if srcElem == nil {
			return
		}
		retag(srcElem, call.Args[1].Pos())
		if dstCell.elem == nil {
			dstCell.elem = zeroAvalue(mapType.Elem())
		}
		merged := mergeAvalueTyped(dstCell.elem, srcElem, mapType.Elem())
		*dstCell.elem = *merged
	}
}

func (m *methodContext) evalUnknownCall(call *ast.CallExpr, st *flowState, t types.Type, receiver ast.Expr) *avalue {
	unsafeArg := false
	if receiver != nil {
		if recvVal := m.evalExpr(receiver, st); recvVal != nil && !isSafeValue(recvVal) {
			unsafeArg = true
		}
	}
	for _, arg := range call.Args {
		if argVal := m.evalExpr(arg, st); argVal != nil && !isSafeValue(argVal) {
			unsafeArg = true
		}
	}
	if t == nil || !needsDeepType(t) {
		return &avalue{typ: t}
	}
	if unsafeArg {
		return sourceValue(t, call.Pos())
	}
	return deepAvalue(t)
}

func (m *methodContext) calledFunc(fun ast.Expr) *types.Func {
	fun = stripInstantiations(unwrapParens(fun))
	if fun == nil || m.c.pass.TypesInfo == nil {
		return nil
	}
	switch typed := fun.(type) {
	case *ast.Ident:
		fn, _ := m.c.pass.TypesInfo.Uses[typed].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil {
			return nil
		}
		if fn, ok := m.c.pass.TypesInfo.Uses[typed.Sel].(*types.Func); ok {
			return fn
		}
		if selection := m.c.pass.TypesInfo.Selections[typed]; selection != nil {
			if fn, ok := selection.Obj().(*types.Func); ok {
				return fn
			}
		}
	}
	return nil
}

func (m *methodContext) resolveCallable(fun ast.Expr, st *flowState) *types.Func {
	if fn := m.calledFunc(fun); fn != nil {
		return fn
	}
	expr := stripInstantiations(unwrapParens(fun))
	if ident, ok := expr.(*ast.Ident); ok && ident != nil && st != nil {
		obj := m.objectForIdent(ident)
		if obj != nil {
			if cell := st.vars[obj]; cell != nil && cell.callable != nil {
				return cell.callable
			}
			if fn := m.packageVarCallable(obj, make(map[types.Object]bool)); fn != nil {
				return fn
			}
		}
	}
	return nil
}

func (m *methodContext) packageVarCallable(obj types.Object, seen map[types.Object]bool) *types.Func {
	if obj == nil || m.c.pass == nil || m.c.pass.TypesInfo == nil || seen[obj] {
		return nil
	}
	seen[obj] = true
	for _, file := range m.c.pass.Files {
		if file == nil {
			continue
		}
		var found *types.Func
		ast.Inspect(file, func(node ast.Node) bool {
			if node == nil || found != nil {
				return false
			}
			spec, ok := node.(*ast.ValueSpec)
			if !ok || spec == nil {
				return true
			}
			for index, name := range spec.Names {
				if name == nil || m.c.pass.TypesInfo.Defs[name] != obj {
					continue
				}
				var init ast.Expr
				if index < len(spec.Values) {
					init = spec.Values[index]
				}
				if init == nil && len(spec.Values) == 1 {
					init = spec.Values[0]
				}
				if init == nil {
					return false
				}
				if fn := m.calledFunc(init); fn != nil {
					found = fn
					return false
				}
				if ident, ok := stripInstantiations(unwrapParens(init)).(*ast.Ident); ok {
					if target := m.objectForIdent(ident); target != nil {
						found = m.packageVarCallable(target, seen)
					}
				}
				return false
			}
			return true
		})
		if found != nil {
			return found
		}
	}
	return nil
}

func stripInstantiations(expr ast.Expr) ast.Expr {
	for {
		switch typed := expr.(type) {
		case *ast.IndexExpr:
			if typed == nil {
				return expr
			}
			expr = typed.X
		case *ast.IndexListExpr:
			if typed == nil {
				return expr
			}
			expr = typed.X
		default:
			return expr
		}
	}
}

func isStdContainerClone(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	path := fn.Pkg().Path()
	return fn.Name() == "Clone" && (path == "slices" || path == "maps")
}

func isDeepCopyName(name string) bool {
	lower := strings.ToLower(name)
	if strings.Contains(lower, "shallow") || strings.Contains(lower, "alias") {
		return false
	}
	return strings.Contains(lower, "clone") || strings.Contains(lower, "deep") || strings.Contains(lower, "copy")
}

func (m *methodContext) assignExpr(lhs ast.Expr, rhs *avalue, st *flowState, pos token.Pos) {
	if lhs == nil || st == nil {
		return
	}
	lhs = unwrapParens(lhs)
	targetType := m.typeOf(lhs)
	var val *avalue
	if rhs == nil || rhs.typ == nil {
		val = zeroAvalue(targetType)
	} else {
		val = rhs.copyValue()
		if targetType != nil && (val.typ == nil || needsDeepType(targetType)) {
			val.typ = targetType
		}
	}
	if val == nil {
		val = zeroAvalue(targetType)
	}
	retag(val, pos)

	switch typed := lhs.(type) {
	case *ast.Ident:
		if typed.Name == "_" {
			return
		}
		obj := m.objectForIdent(typed)
		if obj == nil {
			return
		}
		if _, ok := obj.(*types.Var); !ok {
			return
		}
		m.assignObject(obj, val, st, pos)
	case *ast.SelectorExpr:
		cell, ok := m.lvalueSelector(typed, st, pos)
		if !ok || cell == nil {
			return
		}
		m.replaceValue(cell, val, targetType)
	case *ast.IndexExpr:
		m.assignIndex(typed, val, targetType, st, pos)
	case *ast.StarExpr:
		cell, ok := m.lvalue(typed, st, pos)
		if !ok || cell == nil {
			return
		}
		m.replaceValue(cell, val, targetType)
	}
}

func isNilExpr(expr ast.Expr) bool {
	ident, ok := unwrapParens(expr).(*ast.Ident)
	return ok && ident != nil && ident.Name == "nil"
}

func (m *methodContext) assignObject(obj types.Object, val *avalue, st *flowState, pos token.Pos) {
	if obj == nil || st == nil {
		return
	}
	cell := st.vars[obj]
	if cell == nil {
		cell = zeroAvalue(obj.Type())
		st.vars[obj] = cell
	}
	m.replaceValue(cell, val, obj.Type())
}

func (m *methodContext) replaceValue(cell *avalue, val *avalue, targetType types.Type) {
	if cell == nil {
		return
	}
	if val == nil {
		val = zeroAvalue(targetType)
	}
	replacement := val.copyValue()
	if replacement == nil {
		replacement = zeroAvalue(targetType)
	}
	if targetType != nil {
		replacement.typ = targetType
	}
	*cell = *replacement
}

func (m *methodContext) assignIndex(expr *ast.IndexExpr, val *avalue, targetType types.Type, st *flowState, pos token.Pos) {
	if expr == nil || expr.X == nil {
		return
	}
	container, ok := m.lvalue(expr.X, st, pos)
	if !ok || container == nil {
		return
	}
	elemType := targetType
	if elemType == nil {
		elemType = indexElemType(m.typeOf(expr.X))
	}
	if elemType == nil {
		return
	}
	loopIndex := st != nil && m.exprUsesLoopIndex(expr.Index, st.loopIndices)
	if !container.fresh && !loopIndex {
		return
	}
	m.evalExpr(expr.Index, st)
	if arrayType, ok := underlyingType(container.typ).(*types.Array); ok {
		if index, ok := m.constArrayIndex(expr.Index); ok && index >= 0 && index < int(arrayType.Len()) {
			slot := m.arrayIndexCell(container, index, elemType)
			m.replaceValue(slot, val, elemType)
			return
		}
		indexVal := m.evalExpr(expr.Index, st)
		_ = indexVal
	} else {
		m.evalExpr(expr.Index, st)
	}
	idxVal := m.evalExpr(expr.Index, st)
	if mapType, ok := underlyingType(container.typ).(*types.Map); ok && needsDeepType(mapType.Key()) && idxVal != nil {
		if container.key == nil {
			container.key = zeroAvalue(mapType.Key())
		}
		keyCopy := idxVal.copyValue()
		keyCopy.typ = mapType.Key()
		if loopIndex {
			*container.key = *keyCopy
		} else {
			merged := mergeAvalueTyped(container.key, keyCopy, mapType.Key())
			*container.key = *merged
		}
	}
	if container.elem == nil {
		container.elem = zeroAvalue(elemType)
	}
	if elemType != nil {
		container.elem.typ = elemType
	}
	if loopIndex {
		replacement := val.copyValue()
		if replacement == nil {
			replacement = zeroAvalue(elemType)
		}
		if elemType != nil {
			replacement.typ = elemType
		}
		*container.elem = *replacement
		return
	}
	merged := mergeAvalueTyped(container.elem, val, elemType)
	*container.elem = *merged
}

func (m *methodContext) constArrayIndex(expr ast.Expr) (int, bool) {
	if expr == nil || m.c.pass.TypesInfo == nil {
		return 0, false
	}
	tv, ok := m.c.pass.TypesInfo.Types[unwrapParens(expr)]
	if !ok || tv.Value == nil {
		return 0, false
	}
	v, ok := constant.Int64Val(tv.Value)
	if !ok {
		return 0, false
	}
	return int(v), true
}

func (m *methodContext) arrayIndexCell(container *avalue, index int, elemType types.Type) *avalue {
	if container == nil {
		return zeroAvalue(elemType)
	}
	if container.indices == nil {
		container.indices = make(map[int]*avalue)
	}
	slot := container.indices[index]
	if slot == nil {
		if container.elem != nil {
			slot = container.elem.copyValue()
		} else {
			slot = zeroAvalue(elemType)
		}
		if elemType != nil {
			slot.typ = elemType
		}
		container.indices[index] = slot
	}
	return slot
}

func indexElemType(t types.Type) types.Type {
	switch underlying := underlyingType(t).(type) {
	case *types.Slice:
		return underlying.Elem()
	case *types.Array:
		return underlying.Elem()
	case *types.Map:
		return underlying.Elem()
	case *types.Pointer:
		if arr, ok := underlyingType(underlying.Elem()).(*types.Array); ok {
			return arr.Elem()
		}
	}
	return nil
}

func (m *methodContext) lvalue(expr ast.Expr, st *flowState, pos token.Pos) (*avalue, bool) {
	if expr == nil || st == nil {
		return nil, false
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed == nil || typed.Name == "_" {
			return nil, false
		}
		obj := m.objectForIdent(typed)
		if obj == nil {
			return nil, false
		}
		if _, ok := obj.(*types.Var); !ok {
			return nil, false
		}
		cell := st.vars[obj]
		if cell == nil {
			cell = zeroAvalue(obj.Type())
			st.vars[obj] = cell
		}
		return cell, true
	case *ast.SelectorExpr:
		return m.lvalueSelector(typed, st, pos)
	case *ast.IndexExpr:
		container, ok := m.lvalue(typed.X, st, pos)
		if !ok || container == nil {
			return nil, false
		}
		m.evalExpr(typed.Index, st)
		elemType := indexElemType(m.typeOf(typed.X))
		if elemType == nil {
			elemType = m.typeOf(typed)
		}
		if arrayType, ok := underlyingType(container.typ).(*types.Array); ok {
			if index, ok := m.constArrayIndex(typed.Index); ok && index >= 0 && index < int(arrayType.Len()) {
				return m.arrayIndexCell(container, index, elemType), true
			}
		}
		if container.elem == nil {
			container.elem = zeroAvalue(elemType)
		}
		if elemType != nil {
			container.elem.typ = elemType
		}
		return container.elem, true
	case *ast.SliceExpr:
		return m.lvalue(typed.X, st, pos)
	case *ast.StarExpr:
		ptrCell, ok := m.lvalue(typed.X, st, pos)
		if !ok || ptrCell == nil {
			return nil, false
		}
		ptr, ok := underlyingPointer(ptrCell.typ)
		if !ok {
			return nil, false
		}
		if ptrCell.pointee == nil {
			ptrCell.pointee = zeroAvalue(ptr.Elem())
		}
		return ptrCell.pointee, true
	default:
		return nil, false
	}
}

func (m *methodContext) lvalueSelector(sel *ast.SelectorExpr, st *flowState, pos token.Pos) (*avalue, bool) {
	if sel == nil || sel.X == nil || sel.Sel == nil {
		return nil, false
	}
	if m.isPkgName(sel.X) {
		return nil, false
	}
	baseCell, ok := m.lvalue(sel.X, st, pos)
	if !ok || baseCell == nil {
		return nil, false
	}
	path := m.fieldPathForSelector(sel)
	if len(path) == 0 {
		return nil, false
	}
	cur := baseCell
	for _, field := range path {
		cur = m.ensureDerefCell(cur, sel.Pos())
		if cur == nil {
			return nil, false
		}
		if cur.fields == nil {
			cur.fields = make(map[string]*avalue)
		}
		cell := cur.fields[field.Name()]
		if cell == nil {
			cell = zeroAvalue(field.Type())
			cur.fields[field.Name()] = cell
		}
		cur = cell
	}
	return cur, true
}

func (m *methodContext) ensureDerefCell(cur *avalue, pos token.Pos) *avalue {
	if cur == nil {
		return nil
	}
	ptr, ok := underlyingPointer(cur.typ)
	if !ok {
		return cur
	}
	if cur.pointee == nil {
		if cur.fresh {
			cur.pointee = zeroAvalue(ptr.Elem())
		} else {
			cur.pointee = sourceValue(ptr.Elem(), pos)
		}
	}
	return cur.pointee
}

func (m *methodContext) fieldPathForSelector(sel *ast.SelectorExpr) []*types.Var {
	if sel == nil || sel.Sel == nil || m.c.pass.TypesInfo == nil {
		return nil
	}
	if selection := m.c.pass.TypesInfo.Selections[sel]; selection != nil {
		if selection.Kind() != types.FieldVal {
			return nil
		}
		indices := selection.Index()
		if len(indices) == 0 {
			return nil
		}
		cur := selection.Recv()
		out := make([]*types.Var, 0, len(indices))
		for _, idx := range indices {
			cur = derefType(cur)
			st, ok := underlyingType(cur).(*types.Struct)
			if !ok || st == nil || idx < 0 || idx >= st.NumFields() {
				return out
			}
			field := st.Field(idx)
			out = append(out, field)
			cur = field.Type()
		}
		return out
	}
	if variable, ok := m.c.pass.TypesInfo.Uses[sel.Sel].(*types.Var); ok && variable != nil {
		return []*types.Var{variable}
	}
	return nil
}

func derefType(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if pointer, ok := t.(*types.Pointer); ok {
		return types.Unalias(pointer.Elem())
	}
	if pointer, ok := t.Underlying().(*types.Pointer); ok {
		return types.Unalias(pointer.Elem())
	}
	return t
}

func underlyingType(t types.Type) types.Type {
	t = shapeType(t)
	if t == nil {
		return nil
	}
	return t.Underlying()
}

func underlyingPointer(t types.Type) (*types.Pointer, bool) {
	t = shapeType(t)
	if t == nil {
		return nil, false
	}
	if pointer, ok := t.(*types.Pointer); ok {
		return pointer, true
	}
	pointer, ok := t.Underlying().(*types.Pointer)
	return pointer, ok
}

func isStringLike(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	basic, ok := t.Underlying().(*types.Basic)
	if !ok || basic == nil {
		return false
	}
	return basic.Kind() == types.String || basic.Kind() == types.UntypedString
}

func isTypeConversion(pass *analysis.Pass, fun ast.Expr) bool {
	if fun == nil || pass == nil || pass.TypesInfo == nil {
		return false
	}
	fun = stripInstantiations(fun)
	if tv, ok := pass.TypesInfo.Types[fun]; ok && tv.IsType() {
		return true
	}
	if ident, ok := unwrapParens(fun).(*ast.Ident); ok && ident != nil {
		if _, ok := pass.TypesInfo.Uses[ident].(*types.TypeName); ok {
			return true
		}
	}
	return false
}

func isBuiltinPanic(pass *analysis.Pass, expr ast.Expr) bool {
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil || pass == nil || pass.TypesInfo == nil {
		return false
	}
	ident, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || ident == nil || ident.Name != "panic" {
		return false
	}
	builtin, ok := pass.TypesInfo.Uses[ident].(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == "panic"
}

func (m *methodContext) objectForIdent(id *ast.Ident) types.Object {
	if id == nil || m.c.pass.TypesInfo == nil {
		return nil
	}
	if obj := m.c.pass.TypesInfo.Uses[id]; obj != nil {
		return obj
	}
	return m.c.pass.TypesInfo.Defs[id]
}

func (m *methodContext) typeOf(expr ast.Expr) types.Type {
	if expr == nil || m.c.pass.TypesInfo == nil {
		return nil
	}
	return m.c.pass.TypesInfo.TypeOf(expr)
}

func (m *methodContext) isPkgName(expr ast.Expr) bool {
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil || m.c.pass.TypesInfo == nil {
		return false
	}
	_, ok = m.c.pass.TypesInfo.Uses[ident].(*types.PkgName)
	return ok
}

func unwrapParens(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok || paren == nil {
			return expr
		}
		expr = paren.X
	}
}
