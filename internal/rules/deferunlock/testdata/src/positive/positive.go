package positive

import "sync"

type holder struct {
	mu sync.Mutex
}

type embeddedMutex struct {
	sync.Mutex
}

type embeddedRWMutex struct {
	sync.RWMutex
}

type embeddedPointer struct {
	*sync.Mutex
}

type inner struct {
	mu sync.Mutex
}

type outer struct {
	state inner
}

type aliasMutex = sync.Mutex

func basic() {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	mu.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func explicitBeforeDefer() {
	var mu sync.Mutex
	mu.Lock()
	mu.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
	defer mu.Unlock()
}

func readWriteMutexUnlock() {
	var mu sync.RWMutex
	mu.Lock()
	defer mu.Unlock()
	mu.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func readWriteMutexRUnlock() {
	var mu sync.RWMutex
	mu.RLock()
	defer mu.RUnlock()
	mu.RUnlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func embeddedMutexMethod(e *embeddedMutex) {
	e.Lock()
	defer e.Unlock()
	e.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func embeddedRWMutexMethod(e *embeddedRWMutex) {
	e.RLock()
	defer e.RUnlock()
	e.RUnlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func embeddedPointerMethod(e *embeddedPointer) {
	e.Lock()
	defer e.Unlock()
	e.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func selectorField(h *holder) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.mu.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func nestedSelectorField(o *outer) {
	o.state.mu.Lock()
	defer o.state.mu.Unlock()
	o.state.mu.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func parenthesized() {
	var mu sync.Mutex
	mu.Lock()
	defer (mu).Unlock()
	(mu).Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func pointerDereference(p *sync.Mutex) {
	p.Lock()
	defer p.Unlock()
	(*p).Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func typeAlias() {
	var mu aliasMutex
	mu.Lock()
	defer mu.Unlock()
	mu.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func nestedClosure() {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	inner := func() {
		mu.Lock()
		defer mu.Unlock()
		mu.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
	}
	inner()
}

func anonymousFunctionValue() {
	var mu sync.Mutex
	fn := func() {
		mu.Lock()
		defer mu.Unlock()
		mu.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
	}
	fn()
}

type promotedMutex struct {
	sync.Mutex
}

type promotedInner struct {
	sync.Mutex
}

type promotedOuter struct {
	promotedInner
}

type promotedPointer struct {
	*sync.Mutex
}

type promotedRWMutex struct {
	sync.RWMutex
}

func promotedDeferQualifiedExplicit(h *promotedMutex) {
	h.Lock()
	defer h.Unlock()
	h.Mutex.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func qualifiedDeferPromotedExplicit(h *promotedMutex) {
	h.Lock()
	defer h.Mutex.Unlock()
	h.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func multiLevelPromoted(o *promotedOuter) {
	o.Lock()
	defer o.Unlock()
	o.promotedInner.Mutex.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func pointerEmbeddedPromoted(p *promotedPointer) {
	p.Lock()
	defer p.Unlock()
	p.Mutex.Unlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}

func promotedRWMutexRUnlock(r *promotedRWMutex) {
	r.RLock()
	defer r.RUnlock()
	r.RWMutex.RUnlock() // want `double-unlock; split the locked section into a helper, use explicit paired Lock\(\)/Unlock\(\) calls \(or RLock\(\)/RUnlock\(\) for read locks\), or guard the defer with a boolean flag`
}
