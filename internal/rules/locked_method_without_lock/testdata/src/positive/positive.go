package positive

import "sync"

type actor struct {
	mu    sync.Mutex
	rw    sync.RWMutex
	state int
}

func (a *actor) loadStateLocked() {}
func (a *actor) saveStateLocked() {}

func unlocked(a *actor) {
	a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func (a *actor) refresh() {
	a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func afterExplicitUnlock(a *actor) {
	a.mu.Lock()
	a.mu.Unlock()
	a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func afterDeferredLockIsReleasedExplicitly(a *actor) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.mu.Unlock()
	a.saveStateLocked() // want `call to locked helper saveStateLocked without holding the receiver's mutex`
}

func afterReadUnlock(a *actor) {
	a.rw.RLock()
	a.rw.RUnlock()
	a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func afterWriteUnlock(a *actor) {
	a.rw.Lock()
	a.rw.Unlock()
	a.saveStateLocked() // want `call to locked helper saveStateLocked without holding the receiver's mutex`
}

func deferWithoutLock(a *actor) {
	defer a.mu.Unlock()
	a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func differentReceiver(a, b *actor) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func conditionalLockMayNotBeHeld(a *actor, cond bool) {
	if cond {
		a.mu.Lock()
		defer a.mu.Unlock()
	}
	a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func tryLockReleasedBeforeCall(a *actor) {
	if a.mu.TryLock() {
		a.mu.Unlock()
	}
	a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func loopUnlockThenCall(a *actor, n int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := 0; i < n; i++ {
		a.mu.Unlock()
		a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
	}
}

type embedded struct {
	sync.Mutex
}

func (e *embedded) loadLocked() {}

func embeddedUnlocked(e *embedded) {
	e.loadLocked() // want `call to locked helper loadLocked without holding the receiver's mutex`
}

type outer struct {
	embedded
}

func (o *outer) loadOuterLocked() {}

func outerUnlocked(o *outer) {
	o.loadOuterLocked() // want `call to locked helper loadOuterLocked without holding the receiver's mutex`
}

type base struct {
	mu sync.Mutex
}

func (b *base) loadPromotedLocked() {}

type promoted struct {
	base
}

func promotedUnlocked(p *promoted) {
	p.loadPromotedLocked() // want `call to locked helper loadPromotedLocked without holding the receiver's mutex`
}

func (p *promoted) loadOwnLocked() {}

func promotedMethodUnlocked(p *promoted) {
	p.loadOwnLocked() // want `call to locked helper loadOwnLocked without holding the receiver's mutex`
}

type sharedHolder struct {
	mu sync.Mutex
}

func (h *sharedHolder) initLocked() {}

var published *sharedHolder

func register(h *sharedHolder) {
	published = h
}

func NewEscapedByCall() *sharedHolder {
	h := &sharedHolder{}
	register(h)
	h.initLocked() // want `call to locked helper initLocked without holding the receiver's mutex`
	return h
}

func NewEscapedByGlobal() *sharedHolder {
	h := &sharedHolder{}
	published = h
	h.initLocked() // want `call to locked helper initLocked without holding the receiver's mutex`
	return h
}

func NewEscapedParameter(h *sharedHolder) *sharedHolder {
	h.initLocked() // want `call to locked helper initLocked without holding the receiver's mutex`
	return h
}

func falseBranchDoesNotAcquire(a *actor) {
	if false {
		a.mu.Lock()
		defer a.mu.Unlock()
	}
	a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func tryLockElseBranchIsUnlocked(a *actor) {
	if a.mu.TryLock() {
		a.mu.Unlock()
	} else {
		a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
	}
}

func goroutineDoesNotInheritCallerLock(a *actor) {
	a.mu.Lock()
	defer a.mu.Unlock()
	go a.loadStateLocked() // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func methodExprWithoutLock(a *actor) {
	(*actor).loadStateLocked(a) // want `call to locked helper loadStateLocked without holding the receiver's mutex`
}

func promotedMethodExprWithoutLock(p *promoted) {
	(*promoted).loadPromotedLocked(p) // want `call to locked helper loadPromotedLocked without holding the receiver's mutex`
}
