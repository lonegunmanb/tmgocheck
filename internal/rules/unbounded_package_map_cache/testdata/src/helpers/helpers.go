package helpers

type store struct {
	items map[string]int
}

var directParamWrite = map[string]int{} // want `unbounded package-level map cache directParamWrite`

func writeParam(m map[string]int, k string, v int) {
	m[k] = v
}

func callParamWrite(k string, v int) {
	writeParam(directParamWrite, k, v)
}

var pointerParamWrite = map[string]int{} // want `unbounded package-level map cache pointerParamWrite`

func writeMapPointer(p *map[string]int, k string, v int) {
	(*p)[k] = v
}

func callMapPointerWrite(k string, v int) {
	writeMapPointer(&pointerParamWrite, k, v)
}

var localParamReassign = map[string]int{} // want `unbounded package-level map cache localParamReassign`

func reassignParam(m map[string]int) {
	m = make(map[string]int)
}

func callLocalParamReassign(k string, v int) {
	reassignParam(localParamReassign)
	localParamReassign[k] = v
}

var structParamWrite = &store{items: make(map[string]int)} // want `unbounded package-level map cache`

func writeStructParam(s *store, k string, v int) {
	s.items[k] = v
}

func callStructParamWrite(k string, v int) {
	writeStructParam(structParamWrite, k, v)
}

var structCopyReassign = &store{items: make(map[string]int)} // want `unbounded package-level map cache`

func reassignStructCopy(s store) {
	s.items = make(map[string]int)
}

func callStructCopyReassign(k string, v int) {
	reassignStructCopy(*structCopyReassign)
	structCopyReassign.items[k] = v
}

var structPointerReassign = &store{items: make(map[string]int)}

func reassignStructPointer(s *store) {
	s.items = nil
}

func callStructPointerReassign() {
	reassignStructPointer(structPointerReassign)
}

var methodWrite = &store{items: make(map[string]int)} // want `unbounded package-level map cache`

func (s *store) put(k string, v int) {
	s.items[k] = v
}

func callMethodWrite(k string, v int) {
	methodWrite.put(k, v)
}

var methodCleanup = &store{items: make(map[string]int)}

func (s *store) evict(k string) {
	delete(s.items, k)
}

func callMethodCleanup(k string) {
	methodCleanup.evict(k)
}

var chainedWrite = map[string]int{} // want `unbounded package-level map cache chainedWrite`

func writeChained(m map[string]int, k string, v int) {
	writeParam(m, k, v)
}

func callChained(k string, v int) {
	writeChained(chainedWrite, k, v)
}
