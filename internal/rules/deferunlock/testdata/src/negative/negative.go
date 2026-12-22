package negative

import "sync"

type holder struct {
	mu sync.Mutex
}

type deepPair struct {
	left  holder
	right holder
}

type customLock struct{}

func (*customLock) Lock() {}

func (*customLock) Unlock() {}

type customRWLock struct{}

func (*customRWLock) RLock() {}

func (*customRWLock) RUnlock() {}

type overriddenMutex struct {
	sync.Mutex
}

func (*overriddenMutex) Unlock() {}

func deferOnly() {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
}

func explicitPairOnly() {
	var mu sync.Mutex
	mu.Lock()
	mu.Unlock()
}

func readWriteExplicitOnly() {
	var mu sync.RWMutex
	mu.RLock()
	mu.RUnlock()
	mu.Lock()
	mu.Unlock()
}

func guardedClosureDefer() {
	var mu sync.Mutex
	mu.Lock()
	locked := true
	defer func() {
		if locked {
			mu.Unlock()
		}
	}()
	locked = false
}

func guardedClosureDeferWithExplicitUnlock(cond bool) {
	var mu sync.Mutex
	mu.Lock()
	locked := true
	defer func() {
		if locked {
			mu.Unlock()
		}
	}()
	if cond {
		mu.Unlock()
		locked = false
	}
}

func differentFields() {
	var locks struct {
		mu1 sync.Mutex
		mu2 sync.Mutex
	}
	locks.mu1.Lock()
	defer locks.mu1.Unlock()
	locks.mu2.Lock()
	locks.mu2.Unlock()
}

func differentInstances(a, b *holder) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b.mu.Lock()
	b.mu.Unlock()
}

func differentNestedPaths(pair *deepPair) {
	pair.left.mu.Lock()
	defer pair.left.mu.Unlock()
	pair.right.mu.Lock()
	pair.right.mu.Unlock()
}

func customType() {
	var lock customLock
	lock.Lock()
	defer lock.Unlock()
	lock.Unlock()
}

func customRWType() {
	var lock customRWLock
	lock.RLock()
	defer lock.RUnlock()
	lock.RUnlock()
}

func overriddenMethod() {
	var lock overriddenMutex
	lock.Lock()
	defer lock.Unlock()
	lock.Unlock()
}

func interfaceLocker(locker sync.Locker) {
	locker.Lock()
	defer locker.Unlock()
	locker.Unlock()
}

func unlockKindMismatch() {
	var mu sync.RWMutex
	mu.Lock()
	defer mu.Unlock()
	mu.RUnlock()
}

func unlockKindMismatchReverse() {
	var mu sync.RWMutex
	mu.RLock()
	defer mu.RUnlock()
	mu.Unlock()
}

func nestedClosureExplicitOnly() {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	func() {
		mu.Lock()
		mu.Unlock()
	}()
}

func nestedClosureDeferOnly() {
	var mu sync.Mutex
	mu.Lock()
	mu.Unlock()
	func() {
		mu.Lock()
		defer mu.Unlock()
	}()
}

func shadowedVariable() {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	{
		mu := &sync.Mutex{}
		mu.Lock()
		mu.Unlock()
	}
}
