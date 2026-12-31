package negative

import "sync"

type actor struct {
	mu    sync.Mutex
	rw    sync.RWMutex
	state int
}

func (a *actor) loadStateLocked() {}
func (a *actor) saveStateLocked() {}

func validLockAndExplicitUnlock(a *actor) {
	a.mu.Lock()
	a.loadStateLocked()
	a.mu.Unlock()
}

func validLockAndDeferredUnlock(a *actor) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loadStateLocked()
}

func validReadLock(a *actor) {
	a.rw.RLock()
	defer a.rw.RUnlock()
	a.loadStateLocked()
}

func validReadLockExplicitUnlock(a *actor) {
	a.rw.RLock()
	a.loadStateLocked()
	a.rw.RUnlock()
}

func validRWLockAndExplicitUnlock(a *actor) {
	a.rw.Lock()
	a.saveStateLocked()
	a.rw.Unlock()
}

func validReacquiredLock(a *actor) {
	a.mu.Lock()
	a.mu.Unlock()
	a.mu.Lock()
	a.loadStateLocked()
	a.mu.Unlock()
}

func (a *actor) outerLocked() {
	a.loadStateLocked()
}

func validLockedCallerWithLock(a *actor, cond bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if cond {
		a.saveStateLocked()
	}
	a.loadStateLocked()
}

func validTryLock(a *actor) {
	if a.mu.TryLock() {
		defer a.mu.Unlock()
		a.loadStateLocked()
	}
}

func validTryLockReturnGuard(a *actor) {
	if !a.mu.TryLock() {
		return
	}
	a.loadStateLocked()
	a.mu.Unlock()
}

func validTryLockInit(a *actor) {
	if ok := a.mu.TryLock(); ok {
		defer a.mu.Unlock()
		a.loadStateLocked()
	}
}

func validBothBranchesLock(a *actor, cond bool) {
	if cond {
		a.mu.Lock()
		defer a.mu.Unlock()
	} else {
		a.mu.Lock()
		defer a.mu.Unlock()
	}
	a.loadStateLocked()
}

func validReturnBeforeUnlockedPath(a *actor, cond bool) {
	if cond {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loadStateLocked()
}

type customField struct {
	guard sync.Mutex
}

func (c *customField) refreshLocked() {}

func validCustomMutexName(c *customField) {
	c.guard.Lock()
	defer c.guard.Unlock()
	c.refreshLocked()
}

type embedded struct {
	sync.Mutex
}

func (e *embedded) refreshLocked() {}

func validEmbeddedMutex(e *embedded) {
	e.Lock()
	defer e.Unlock()
	e.refreshLocked()
}

type base struct {
	mu sync.Mutex
}

func (b *base) refreshLocked() {}

type outer struct {
	base
}

func validPromotedFieldAndMethod(o *outer) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.refreshLocked()
}

func (o *outer) outerMethodLocked() {}

func validEmbeddedOuterMethod(o *outer) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.outerMethodLocked()
}

type noMutex struct {
	value int
}

func (n *noMutex) refreshLocked() {}

func noMutexIsIgnored(n *noMutex) {
	n.refreshLocked()
}

func (a *actor) plainHelper() {}

func nonLockedNameIsIgnored(a *actor) {
	a.plainHelper()
}

type constructorActor struct {
	mu sync.Mutex
}

func (a *constructorActor) initLocked() {}

func init() {
	a := &constructorActor{}
	a.initLocked()
}

func NewActor() *constructorActor {
	a := &constructorActor{}
	a.initLocked()
	return a
}

func NewActorLocalVar() *constructorActor {
	var a constructorActor
	a.initLocked()
	return &a
}

func NewActorImmediateClosure() *constructorActor {
	a := &constructorActor{}
	func() {
		a.initLocked()
	}()
	return a
}

func validConstantTrueBranch(a *actor) {
	if true {
		a.mu.Lock()
		defer a.mu.Unlock()
	}
	a.loadStateLocked()
}

func NewActorNamedResult() (a *constructorActor) {
	a = &constructorActor{}
	a.initLocked()
	return
}

type pointerEmbedded struct {
	*sync.Mutex
}

func (p *pointerEmbedded) refreshLocked() {}

func validPointerEmbeddedMutex(p *pointerEmbedded) {
	p.Lock()
	defer p.Unlock()
	p.refreshLocked()
}

type valueReceiver struct {
	mu sync.Mutex
}

func (v valueReceiver) snapshotLocked() {}

func valueReceiverMethodIsIgnored(v valueReceiver) {
	v.snapshotLocked()
}

func validRWTryRLock(a *actor) {
	if a.rw.TryRLock() {
		defer a.rw.RUnlock()
		a.loadStateLocked()
	}
}

func validSynchronousCallUnderLock(a *actor) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loadStateLocked()
}

func validMethodExprUnderLock(a *actor) {
	a.mu.Lock()
	defer a.mu.Unlock()
	(*actor).loadStateLocked(a)
}

func validPromotedMethodExprUnderLock(o *outer) {
	o.mu.Lock()
	defer o.mu.Unlock()
	(*outer).refreshLocked(o)
}
