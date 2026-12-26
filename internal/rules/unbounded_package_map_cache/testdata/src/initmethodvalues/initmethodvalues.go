package initmethodvalues

import "sync"

type portTable map[string]int

func (p portTable) add(name string, number int) {
	p[name] = number
}

func (p portTable) evict(name string) {
	delete(p, name)
}

var ports = portTable{}

var runtimePorts = portTable{} // want `unbounded package-level map cache runtimePorts`

var directInitPorts = portTable{}

var callbackPorts = portTable{}

var mixedPorts = portTable{} // want `unbounded package-level map cache mixedPorts`

var cleanedRuntime = portTable{}

type portStore struct {
	mu    sync.Mutex
	ports portTable
}

func (s *portStore) add(name string, number int) {
	s.mu.Lock()
	s.ports[name] = number
	s.mu.Unlock()
}

var initStore = &portStore{ports: portTable{}}

var runtimeStore = &portStore{ports: portTable{}} // want `unbounded package-level map cache runtimeStore`

func init() {
	register := ports.add
	register("https", 443)

	directInitPorts.add("https", 443)
	invokePortAdd(callbackPorts.add)
	storeRegister := initStore.add
	storeRegister("https", 443)

	mixedPorts.add("https", 443)
}

func invokePortAdd(add func(string, int)) {
	add("https", 443)
}

func registerRuntime() {
	register := runtimePorts.add
	register("http", 80)
}

func writeMixedRuntime() {
	mixedPorts.add("http", 80)
}

func registerRuntimeStore() {
	register := runtimeStore.add
	register("http", 80)
}

func useCleanedRuntime() {
	put := cleanedRuntime.add
	evict := cleanedRuntime.evict
	put("http", 80)
	evict("http")
}
