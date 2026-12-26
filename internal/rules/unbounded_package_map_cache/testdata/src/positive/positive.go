package positive

import (
	"maps"
	"sync"
	"weak"
)

type entry struct {
	ID int
}

type store struct {
	mu    sync.Mutex
	items map[string]int
}

type namedMap map[string]int

type inner struct {
	entries map[string]int
}

type outer struct {
	inner
}

type pointerFieldStore struct {
	items *map[string]int
}

var direct = map[string]int{} // want `unbounded package-level map cache direct`

func writeDirect(k string, v int) {
	direct[k] = v
}

var named namedMap // want `unbounded package-level map cache named`

func writeNamed(k string, v int) {
	named[k] = v
}

var initInitialized map[string]int // want `unbounded package-level map cache initInitialized`

func init() {
	initInitialized = make(map[string]int)
}

func writeInitInitialized(k string, v int) {
	initInitialized[k] = v
}

var compositeInitialized = map[string]int{"a": 1} // want `unbounded package-level map cache compositeInitialized`

func writeCompositeInitialized(k string, v int) {
	compositeInitialized[k] = v
}

var structValue = struct { // want `unbounded package-level map cache`
	mu    sync.Mutex
	items map[string]int
}{items: make(map[string]int)}

func writeStructValue(k string, v int) {
	structValue.mu.Lock()
	structValue.items[k] = v
	structValue.mu.Unlock()
}

var namedStore = &store{items: make(map[string]int)} // want `unbounded package-level map cache`

func writeNamedStore(k string, v int) {
	namedStore.mu.Lock()
	namedStore.items[k] = v
	namedStore.mu.Unlock()
}

var nested = outer{inner: inner{entries: make(map[string]int)}} // want `unbounded package-level map cache`

func writeNested(k string, v int) {
	nested.entries[k] = v
}

var aliasWritten = map[string]int{} // want `unbounded package-level map cache aliasWritten`

func writeAlias(k string, v int) {
	m := aliasWritten
	m[k] = v
}

var compound = map[string]int{} // want `unbounded package-level map cache compound`

func writeCompound(k string, v int) {
	compound[k] += v
	compound[k]++
}

var closureWritten = map[string]int{} // want `unbounded package-level map cache closureWritten`

func writeClosure(k string, v int) {
	func() {
		closureWritten[k] = v
	}()
}

var helperWritten = map[string]int{} // want `unbounded package-level map cache helperWritten`

func putMap(m map[string]int, k string, v int) {
	m[k] = v
}

func callHelperMap(k string, v int) {
	putMap(helperWritten, k, v)
}

var helperStore = &store{items: make(map[string]int)} // want `unbounded package-level map cache`

func putStore(s *store, k string, v int) {
	s.items[k] = v
}

func callHelperStore(k string, v int) {
	putStore(helperStore, k, v)
}

var methodStore = &store{items: make(map[string]int)} // want `unbounded package-level map cache`

func (s *store) put(k string, v int) {
	s.items[k] = v
}

func callMethod(k string, v int) {
	methodStore.put(k, v)
}

var pointerMap = &map[string]int{} // want `unbounded package-level map cache pointerMap`

func writePointerMap(k string, v int) {
	(*pointerMap)[k] = v
}

var pointerField = &pointerFieldStore{items: &map[string]int{}} // want `unbounded package-level map cache`

func writePointerField(k string, v int) {
	(*pointerField.items)[k] = v
}

var multi = struct { // want `unbounded package-level map cache`
	first  map[string]int
	second map[string]int
}{
	first:  make(map[string]int),
	second: make(map[string]int),
}

func writeMulti() {
	multi.first["a"] = 1
	multi.second["b"] = 2
}

var copied = map[string]int{} // want `unbounded package-level map cache copied`

func copyInto(src map[string]int) {
	maps.Copy(copied, src)
}

func insertInto(src map[string]int) {
	maps.Insert(copied, maps.All(src))
}

var weakValue = map[string]weak.Pointer[entry]{} // want `unbounded package-level map cache weakValue`

func writeWeakValue(k string, p *entry) {
	weakValue[k] = weak.Make(p)
}

var localCopyReset = map[string]int{} // want `unbounded package-level map cache localCopyReset`

func writeLocalCopyReset(k string, v int) {
	m := localCopyReset
	m = make(map[string]int)
	m[k] = v
}

var structCopyReset = &store{items: make(map[string]int)} // want `unbounded package-level map cache`

func writeStructCopyReset(k string, v int) {
	s := *structCopyReset
	s.items = make(map[string]int)
	s.items[k] = v
}
