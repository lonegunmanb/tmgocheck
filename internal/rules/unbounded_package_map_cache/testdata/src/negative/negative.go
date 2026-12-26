package negative

import (
	"maps"
	"sync"
	"weak"
)

type item struct {
	ID int
}

type store struct {
	mu    sync.Mutex
	items map[string]int
}

var lookup = map[string]int{"a": 1}

func lookupValue(k string) int {
	return lookup[k]
}

var initTable map[string]int

var initStruct = &store{}

func init() {
	initTable = make(map[string]int)
	initTable["a"] = 1
	initStruct.items = make(map[string]int)
	initStruct.items["a"] = 1
}

func lookupInit(k string) int {
	return initTable[k]
}

func readInitStruct(k string) int {
	return initStruct.items[k]
}

var deleted = map[string]int{}

func putDeleted(k string, v int) {
	deleted[k] = v
}

func evictDeleted(k string) {
	delete(deleted, k)
}

var cleared = map[string]int{}

func putCleared(k string, v int) {
	cleared[k] = v
}

func clearAll() {
	clear(cleared)
}

var replaced = map[string]int{}

func putReplaced(k string, v int) {
	replaced[k] = v
}

func resetReplaced() {
	replaced = make(map[string]int)
}

var nilReplaced = map[string]int{}

func putNilReplaced(k string, v int) {
	nilReplaced[k] = v
}

func resetNilReplaced() {
	nilReplaced = nil
}

var reassigned = map[string]int{}

func putReassigned(k string, v int) {
	reassigned[k] = v
}

func resetReassigned(other map[string]int) {
	reassigned = other
}

var structDeleted = &store{items: make(map[string]int)}

func putStructDeleted(k string, v int) {
	structDeleted.mu.Lock()
	structDeleted.items[k] = v
	structDeleted.mu.Unlock()
}

func evictStructDeleted(k string) {
	delete(structDeleted.items, k)
}

var structCleared = &store{items: make(map[string]int)}

func putStructCleared(k string, v int) {
	structCleared.items[k] = v
}

func clearStruct() {
	clear(structCleared.items)
}

var structReplaced = &store{items: make(map[string]int)}

func putStructReplaced(k string, v int) {
	structReplaced.items[k] = v
}

func resetStruct() {
	structReplaced.items = make(map[string]int)
}

var structNil = &store{items: make(map[string]int)}

func putStructNil(k string, v int) {
	structNil.items[k] = v
}

func resetStructNil() {
	structNil.items = nil
}

var structWhole = &store{items: make(map[string]int)}

func putStructWhole(k string, v int) {
	structWhole.items[k] = v
}

func resetStructWhole() {
	structWhole = &store{}
}

var aliasDeleted = map[string]int{}

func putAliasDeleted(k string, v int) {
	aliasDeleted[k] = v
}

func evictAliasDeleted(k string) {
	m := aliasDeleted
	delete(m, k)
}

var aliasCleared = map[string]int{}

func putAliasCleared(k string, v int) {
	aliasCleared[k] = v
}

func clearAlias() {
	m := aliasCleared
	clear(m)
}

var helperDeleted = map[string]int{}

func putHelperDeleted(k string, v int) {
	helperDeleted[k] = v
}

func deleteMap(m map[string]int, k string) {
	delete(m, k)
}

func callDeleteMap(k string) {
	deleteMap(helperDeleted, k)
}

var helperPtrReset = map[string]int{}

func putHelperPtrReset(k string, v int) {
	helperPtrReset[k] = v
}

func resetMapPtr(p *map[string]int) {
	*p = make(map[string]int)
}

func callResetMapPtr() {
	resetMapPtr(&helperPtrReset)
}

var helperStructReset = &store{items: make(map[string]int)}

func putHelperStructReset(k string, v int) {
	helperStructReset.items[k] = v
}

func resetStorePtr(s *store) {
	s.items = nil
}

func callResetStorePtr() {
	resetStorePtr(helperStructReset)
}

var mapsDeleted = map[string]int{}

func putMapsDeleted(k string, v int) {
	mapsDeleted[k] = v
}

func deleteFuncMaps() {
	maps.DeleteFunc(mapsDeleted, func(string, int) bool { return true })
}

var readOnlyStruct = &store{items: map[string]int{"a": 1}}

func readStruct(k string) int {
	return readOnlyStruct.items[k]
}

var weakCache = map[weak.Pointer[item]]int{}

func weakPut(p *item) {
	weakCache[weak.Make(p)] = 1
}

type weakKey = weak.Pointer[item]

var weakAlias = map[weakKey]int{}

func weakAliasPut(p *item) {
	weakAlias[weak.Make(p)] = 1
}

type genericCache[K comparable] map[K]int

var weakGeneric genericCache[weak.Pointer[item]]

func weakGenericPut(p *item) {
	weakGeneric[weak.Make(p)] = 1
}

type weakStore struct {
	mu    sync.Mutex
	items map[weak.Pointer[item]]int
}

var weakStruct = &weakStore{items: make(map[weak.Pointer[item]]int)}

func weakStructPut(p *item) {
	weakStruct.mu.Lock()
	weakStruct.items[weak.Make(p)] = 1
	weakStruct.mu.Unlock()
}
