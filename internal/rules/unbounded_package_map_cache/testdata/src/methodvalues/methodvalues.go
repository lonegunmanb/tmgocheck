package methodvalues

import "sync"

type store struct {
	mu    sync.Mutex
	items map[string]int
}

var global = &store{items: make(map[string]int)} // want `unbounded package-level map cache global`

func (s *store) put(k string, v int) {
	s.mu.Lock()
	s.items[k] = v
	s.mu.Unlock()
}

func (s *store) evict(k string) {
	s.mu.Lock()
	delete(s.items, k)
	s.mu.Unlock()
}

func writeThroughLocalMethodValue(k string, v int) {
	put := global.put
	put(k, v)
}

var valueGlobal store // want `unbounded package-level map cache valueGlobal`

func writeThroughValueMethodValue(k string, v int) {
	put := valueGlobal.put
	put(k, v)
}

var aliasedReceiver = &store{items: make(map[string]int)} // want `unbounded package-level map cache aliasedReceiver`

func writeThroughAliasedReceiver(k string, v int) {
	receiver := aliasedReceiver
	put := receiver.put
	put(k, v)
}

type cacheMap map[string]int

var named = cacheMap{} // want `unbounded package-level map cache named`

func (m cacheMap) put(k string, v int) {
	m[k] = v
}

func writeThroughNamedMapMethodValue(k string, v int) {
	put := named.put
	put(k, v)
}

var stored = &store{items: make(map[string]int)} // want `unbounded package-level map cache stored`

var storedPut = stored.put

func writeThroughPackageMethodValue(k string, v int) {
	storedPut(k, v)
}

var aliased = &store{items: make(map[string]int)} // want `unbounded package-level map cache aliased`

func writeThroughAliasedMethodValue(k string, v int) {
	put := aliased.put
	alias := put
	alias(k, v)
}

var callback = &store{items: make(map[string]int)} // want `unbounded package-level map cache callback`

func invokePut(put func(string, int), k string, v int) {
	put(k, v)
}

func writeThroughCallback() {
	invokePut(callback.put, "k", 1)
}

var cleaned = &store{items: make(map[string]int)}

func writeAndEvictThroughMethodValues(k string, v int) {
	put := cleaned.put
	evict := cleaned.evict
	put(k, v)
	evict(k)
}

var cleanedViaCallback = &store{items: make(map[string]int)}

func invokeEvict(evict func(string), k string) {
	evict(k)
}

func writeAndEvictViaCallback(k string, v int) {
	put := cleanedViaCallback.put
	put(k, v)
	invokeEvict(cleanedViaCallback.evict, k)
}

var uninvoked = &store{items: make(map[string]int)}

func bindOnlyMethodValue() func(string, int) {
	return uninvoked.put
}
