package weakkeys

import (
	"sync"
	w "weak"
)

type item struct {
	ID int
}

var direct = map[w.Pointer[item]]int{}

func putDirect(p *item) {
	direct[w.Make(p)] = 1
}

type key = w.Pointer[item]

var alias = map[key]int{}

func putAlias(p *item) {
	alias[w.Make(p)] = 1
}

type generic[K comparable] map[K]int

var genericWeak generic[w.Pointer[item]]

func putGeneric(p *item) {
	genericWeak[w.Make(p)] = 1
}

type store struct {
	mu    sync.Mutex
	items map[w.Pointer[item]]int
}

var structWeak = &store{items: make(map[w.Pointer[item]]int)}

func putStruct(p *item) {
	structWeak.mu.Lock()
	structWeak.items[w.Make(p)] = 1
	structWeak.mu.Unlock()
}

type nestedStore struct {
	inner struct {
		items map[w.Pointer[item]]int
	}
}

var nestedWeak = &nestedStore{inner: struct {
	items map[w.Pointer[item]]int
}{items: make(map[w.Pointer[item]]int)}}

func putNested(p *item) {
	nestedWeak.inner.items[w.Make(p)] = 1
}
