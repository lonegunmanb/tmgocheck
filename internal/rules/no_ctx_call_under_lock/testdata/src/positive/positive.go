package positive

import (
	"context"
	"database/sql"
	"net/http"
	"os/exec"
	"sync"

	"example.com/external"
)

type Repository interface {
	Get(ctx context.Context, id string) (string, error)
	Save(ctx context.Context, id string) error
	NoContext(id string) (string, error)
	ContextSecond(id string, ctx context.Context) error
}

type RepoHolder struct {
	Repository
}

type CtxAlias = context.Context

type AliasRepository interface {
	Fetch(ctx CtxAlias, id string) error
}

type service struct {
	mu   sync.Mutex
	rw   sync.RWMutex
	repo Repository
}

type embeddedLock struct {
	sync.Mutex
	rw   sync.RWMutex
	repo Repository
}

func mutexCriticalSection(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	_, _ = repo.Get(ctx, "item") // want `call to repo\.Get while holding lock mu; release it before performing context-aware interface or external I/O calls`
	mu.Unlock()
}

func rwMutexCriticalSections(ctx context.Context, rw *sync.RWMutex, repo Repository) {
	rw.RLock()
	_, _ = repo.Get(ctx, "read-item") // want `call to repo\.Get while holding lock rw; release it before performing context-aware interface or external I/O calls`
	rw.RUnlock()

	rw.Lock()
	_ = repo.Save(ctx, "write-item") // want `call to repo\.Save while holding lock rw; release it before performing context-aware interface or external I/O calls`
	rw.Unlock()
}

func deferredUnlock(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	defer mu.Unlock()
	_, _ = repo.Get(ctx, "deferred") // want `call to repo\.Get while holding lock mu; release it before performing context-aware interface or external I/O calls`
}

func deferredRWUnlock(ctx context.Context, rw *sync.RWMutex, repo Repository) {
	rw.RLock()
	defer rw.RUnlock()
	_, _ = repo.Get(ctx, "deferred-rw") // want `call to repo\.Get while holding lock rw; release it before performing context-aware interface or external I/O calls`
}

func callBetweenLockAndDeferredUnlock(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	_, _ = repo.Get(ctx, "before-defer") // want `call to repo\.Get while holding lock mu; release it before performing context-aware interface or external I/O calls`
	defer mu.Unlock()
}

func callAfterExplicitUnlock(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	mu.Unlock()
	_, _ = repo.Get(ctx, "after-explicit-unlock")
}

func externalCalls(ctx context.Context, mu *sync.Mutex, rw *sync.RWMutex) {
	client := external.Client{}

	mu.Lock()
	_ = external.Query(ctx, "select 1")         // want `call to external\.Query while holding lock mu; release it before performing context-aware interface or external I/O calls`
	_ = client.Fetch(ctx, "http://example.com") // want `call to client\.Fetch while holding lock mu; release it before performing context-aware interface or external I/O calls`
	mu.Unlock()

	rw.RLock()
	_ = exec.CommandContext(ctx, "echo", "hi").Run()                                  // want `call to exec\.CommandContext while holding lock rw; release it before performing context-aware interface or external I/O calls`
	_, _ = http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com", nil) // want `call to http\.NewRequestWithContext while holding lock rw; release it before performing context-aware interface or external I/O calls`
	rw.RUnlock()
}

func databaseCall(ctx context.Context, mu *sync.Mutex, db *sql.DB) {
	mu.Lock()
	_, _ = db.QueryContext(ctx, "select 1") // want `call to db\.QueryContext while holding lock mu; release it before performing context-aware interface or external I/O calls`
	mu.Unlock()
}

func externalInterfaceCall(ctx context.Context, mu *sync.Mutex, store external.Store) {
	mu.Lock()
	_, _ = store.Get(ctx, "key") // want `call to store\.Get while holding lock mu; release it before performing context-aware interface or external I/O calls`
	mu.Unlock()
}

func promotedInterfaceCall(ctx context.Context, mu *sync.Mutex, holder RepoHolder) {
	mu.Lock()
	_, _ = holder.Get(ctx, "key") // want `call to holder\.Get while holding lock mu; release it before performing context-aware interface or external I/O calls`
	mu.Unlock()
}

func genericInterfaceCall[T Repository](ctx context.Context, mu *sync.Mutex, repo T) {
	mu.Lock()
	_, _ = repo.Get(ctx, "generic") // want `call to repo\.Get while holding lock mu; release it before performing context-aware interface or external I/O calls`
	mu.Unlock()
}

func aliasContextInterfaceCall(ctx context.Context, mu *sync.Mutex, repo AliasRepository) {
	mu.Lock()
	_ = repo.Fetch(ctx, "aliased") // want `call to repo\.Fetch while holding lock mu; release it before performing context-aware interface or external I/O calls`
	mu.Unlock()
}

func (s *service) fieldLocks(ctx context.Context) {
	s.mu.Lock()
	_, _ = s.repo.Get(ctx, "field-mutex") // want `call to s\.repo\.Get while holding lock s\.mu; release it before performing context-aware interface or external I/O calls`
	s.mu.Unlock()

	s.rw.RLock()
	_ = s.repo.Save(ctx, "field-rwmutex") // want `call to s\.repo\.Save while holding lock s\.rw; release it before performing context-aware interface or external I/O calls`
	s.rw.RUnlock()
}

func (e *embeddedLock) locks(ctx context.Context) {
	e.Lock()
	_, _ = e.repo.Get(ctx, "embedded-mutex") // want `call to e\.repo\.Get while holding lock e; release it before performing context-aware interface or external I/O calls`
	e.Unlock()

	e.rw.Lock()
	_, _ = e.repo.Get(ctx, "embedded-rwmutex") // want `call to e\.repo\.Get while holding lock e\.rw; release it before performing context-aware interface or external I/O calls`
	e.rw.Unlock()
}

func differentUnlockDoesNotRelease(ctx context.Context, first, second *sync.Mutex, repo Repository) {
	first.Lock()
	second.Unlock()
	_, _ = repo.Get(ctx, "still-locked") // want `call to repo\.Get while holding lock first; release it before performing context-aware interface or external I/O calls`
	first.Unlock()
}

func nestedLocks(ctx context.Context, outer, inner *sync.Mutex, repo Repository) {
	outer.Lock()
	inner.Lock()
	_, _ = repo.Get(ctx, "both-locked") // want `call to repo\.Get while holding locks inner, outer; release them before performing context-aware interface or external I/O calls`
	inner.Unlock()
	outer.Unlock()
}

func controlFlowInsideLock(ctx context.Context, mu *sync.Mutex, repo Repository, cond bool, mode int, ch <-chan struct{}) {
	mu.Lock()
	defer mu.Unlock()

	if cond {
		_, _ = repo.Get(ctx, "if") // want `call to repo\.Get while holding lock mu`
	}
	for i := 0; i < 2; i++ {
		_, _ = repo.Get(ctx, "for") // want `call to repo\.Get while holding lock mu`
	}
	switch mode {
	case 1:
		_, _ = repo.Get(ctx, "case") // want `call to repo\.Get while holding lock mu`
	default:
		_, _ = repo.Get(ctx, "default") // want `call to repo\.Get while holding lock mu`
	}
	select {
	case <-ch:
		_, _ = repo.Get(ctx, "select") // want `call to repo\.Get while holding lock mu`
	default:
		_, _ = repo.Get(ctx, "select-default") // want `call to repo\.Get while holding lock mu`
	}
}

func immediateClosure(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	func() {
		_, _ = repo.Get(ctx, "iife") // want `call to repo\.Get while holding lock mu`
	}()
	mu.Unlock()
}

func deferredCallRunsBeforeUnlock(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	defer mu.Unlock()
	defer repo.Get(ctx, "deferred-call") // want `call to repo\.Get while holding lock mu`
}

func deferredClosureRunsBeforeUnlock(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	defer mu.Unlock()
	defer func() {
		_, _ = repo.Get(ctx, "deferred-closure") // want `call to repo\.Get while holding lock mu`
	}()
}

func bothBranchesLock(ctx context.Context, mu *sync.Mutex, repo Repository, cond bool) {
	if cond {
		mu.Lock()
	} else {
		mu.Lock()
	}
	_, _ = repo.Get(ctx, "both-branches") // want `call to repo\.Get while holding lock mu`
	mu.Unlock()
}

func branchWithReturnKeepsLock(ctx context.Context, mu *sync.Mutex, repo Repository, cond bool) {
	mu.Lock()
	if cond {
		mu.Unlock()
		return
	}
	_, _ = repo.Get(ctx, "continuing-path") // want `call to repo\.Get while holding lock mu`
	mu.Unlock()
}

func loopBreakKeepsLock(ctx context.Context, mu *sync.Mutex, repo Repository, cond bool) {
	mu.Lock()
	for {
		if cond {
			break
		}
	}
	_, _ = repo.Get(ctx, "after-loop") // want `call to repo\.Get while holding lock mu`
	mu.Unlock()
}

func methodExpressionCall(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	_, _ = Repository.Get(repo, ctx, "method-expression") // want `call to Repository\.Get while holding lock mu`
	mu.Unlock()
}

func mutexValue(ctx context.Context, repo Repository) {
	var mu sync.Mutex
	mu.Lock()
	_, _ = repo.Get(ctx, "value-mutex") // want `call to repo\.Get while holding lock mu`
	mu.Unlock()
}

func inlineGenericInterfaceCall[T interface {
	Get(context.Context, string) (string, error)
}](ctx context.Context, mu *sync.Mutex, repo T) {
	mu.Lock()
	_, _ = repo.Get(ctx, "inline-generic") // want `call to repo\.Get while holding lock mu; release it before performing context-aware interface or external I/O calls`
	mu.Unlock()
}

func assignedCall(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	result, _ := repo.Get(ctx, "assigned") // want `call to repo\.Get while holding lock mu`
	mu.Unlock()
	_ = result
}

func callAsArgument(ctx context.Context, mu *sync.Mutex) {
	mu.Lock()
	consume(external.Query(ctx, "argument")) // want `call to external\.Query while holding lock mu`
	mu.Unlock()
}

func consume(error) {}

type Workflow interface {
	DebugContext(context.Context, int) error
}

type KeySpan interface {
	Lookup(context.Context, string) error
}

func branchDifferentMutex(ctx context.Context, shard, global *sync.Mutex, repo Repository, sharded bool) {
	if sharded {
		shard.Lock()
		defer shard.Unlock()
	} else {
		global.Lock()
		defer global.Unlock()
	}
	_, _ = repo.Get(ctx, "branch-different-mutex") // want `call to repo\.Get while holding locks global, shard`
}

func branchDifferentMode(ctx context.Context, rw *sync.RWMutex, repo Repository, write bool) {
	if write {
		rw.Lock()
		defer rw.Unlock()
	} else {
		rw.RLock()
		defer rw.RUnlock()
	}
	_, _ = repo.Get(ctx, "branch-different-mode") // want `call to repo\.Get while holding lock rw`
}

func correlatedGuardKeepsLock(ctx context.Context, mu *sync.Mutex, repo Repository, refresh bool) error {
	if refresh {
		mu.Lock()
		defer mu.Unlock()
	}
	if !refresh {
		return nil
	}
	_, err := repo.Get(ctx, "correlated-locked") // want `call to repo\.Get while holding lock mu`
	return err
}

func deferOnlyOnBranch(ctx context.Context, mu *sync.Mutex, repo Repository, dirty bool) {
	mu.Lock()
	defer mu.Unlock()
	if dirty {
		defer repo.Get(ctx, "deferred-branch") // want `call to repo\.Get while holding lock mu`
	}
}

func tryLockGuard(ctx context.Context, mu *sync.Mutex, repo Repository) error {
	if !mu.TryLock() {
		return nil
	}
	defer mu.Unlock()
	_, err := repo.Get(ctx, "try-lock") // want `call to repo\.Get while holding lock mu`
	return err
}

func tryRWMutexLockGuard(ctx context.Context, rw *sync.RWMutex, repo Repository) error {
	if !rw.TryLock() {
		return nil
	}
	defer rw.Unlock()
	_, err := repo.Get(ctx, "try-rwmutex-lock") // want `call to repo\.Get while holding lock rw`
	return err
}

func tryRLockArms(ctx context.Context, rw *sync.RWMutex, repo Repository) error {
	if rw.TryRLock() {
		defer rw.RUnlock()
		_, _ = repo.Get(ctx, "try-rlock-success") // want `call to repo\.Get while holding lock rw`
		return nil
	}
	_, _ = repo.Get(ctx, "try-rlock-failure")
	return nil
}

func rwMutexRLockerAlias(ctx context.Context, rw *sync.RWMutex, repo Repository) error {
	read := rw.RLocker()
	read.Lock()
	defer read.Unlock()
	_, err := repo.Get(ctx, "rlocker-alias") // want `call to repo\.Get while holding lock read`
	return err
}

func directRWMutexRLocker(ctx context.Context, rw *sync.RWMutex, repo Repository) error {
	rw.RLocker().Lock()
	defer rw.RLocker().Unlock()
	_, err := repo.Get(ctx, "rlocker-direct") // want `call to repo\.Get while holding lock`
	return err
}

func nonLoggingExemptions(ctx context.Context, mu *sync.Mutex, workflow Workflow, span KeySpan) error {
	mu.Lock()
	defer mu.Unlock()
	if err := workflow.DebugContext(ctx, 1); err != nil { // want `call to workflow\.DebugContext while holding lock mu`
		return err
	}
	return span.Lookup(ctx, "key") // want `call to span\.Lookup while holding lock mu`
}

func labeledBreakPreservesLock(ctx context.Context, mu *sync.Mutex, repo Repository, events <-chan bool) error {
	mu.Lock()
	defer mu.Unlock()
ready:
	for {
		select {
		case ok := <-events:
			if ok {
				break ready
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	_, err := repo.Get(ctx, "labeled-break") // want `call to repo\.Get while holding lock mu`
	return err
}

func gotoCleanupPreservesLock(ctx context.Context, mu *sync.Mutex, repo Repository, ready bool) error {
	mu.Lock()
	defer mu.Unlock()
	if !ready {
		return nil
	}
	goto flush
flush:
	_, err := repo.Get(ctx, "goto-cleanup") // want `call to repo\.Get while holding lock mu`
	return err
}

func fixedArrayRangePreservesLock(ctx context.Context, locks *[2]sync.Mutex, repo Repository) error {
	for i := range locks {
		locks[i].Lock()
		defer locks[i].Unlock()
	}
	_, err := repo.Get(ctx, "fixed-array-range") // want `call to repo\.Get while holding lock locks\[i\]`
	return err
}

func loopBackEdgePreservesLock(ctx context.Context, mu *sync.Mutex, repo Repository) error {
	locked := false
	for {
		if locked {
			_, err := repo.Get(ctx, "loop-back-edge") // want `call to repo\.Get while holding lock mu`
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		locked = true
	}
}

func rangeAssignmentInvalidatesBoolFact(ctx context.Context, mu *sync.Mutex, repo Repository, updates []bool) {
	dirty := false
	mu.Lock()
	defer mu.Unlock()
	for _, dirty = range updates {
		if dirty {
			_, _ = repo.Get(ctx, "range-assignment") // want `call to repo\.Get while holding lock mu`
		}
	}
}
