package negative

import (
	"context"
	"log"
	"log/slog"
	"sync"
	"time"

	"example.com/external"
	projectlog "example.com/project/log"
	"go.opentelemetry.io/otel/trace"
)

type Repository interface {
	Get(ctx context.Context, id string) (string, error)
	NoContext(id string) (string, error)
	ContextSecond(id string, ctx context.Context) (string, error)
}

type Logger interface {
	InfoContext(ctx context.Context, msg string, args ...any)
}

type Span interface {
	End()
}

type Tracer interface {
	Start(ctx context.Context, name string) (Span, context.Context)
}

type CtxDefined context.Context

type DefinedContextRepository interface {
	Fetch(ctx CtxDefined, id string) error
}

type concreteRepo struct{}

func (concreteRepo) Get(ctx context.Context, id string) (string, error) { return "", nil }

func localQuery(ctx context.Context) error { return nil }

type customMutex struct{}

func (customMutex) Lock() {}

func (customMutex) Unlock() {}

func outsideLock(ctx context.Context, repo Repository) {
	_, _ = repo.Get(ctx, "outside")
	_ = external.Query(ctx, "outside")
}

func beforeAndAfterLock(ctx context.Context, mu *sync.Mutex, repo Repository) {
	_, _ = repo.Get(ctx, "before")
	mu.Lock()
	mu.Unlock()
	_, _ = repo.Get(ctx, "after")
}

func contextHelpersUnderLock(ctx context.Context, mu *sync.Mutex) {
	mu.Lock()
	defer mu.Unlock()

	_ = ctx.Err()
	_ = ctx.Done()
	_, _ = ctx.Deadline()
	_ = ctx.Value("key")

	child, cancel := context.WithCancel(ctx)
	cancel()
	_ = child

	timeoutCtx, cancelTimeout := context.WithTimeout(ctx, time.Second)
	cancelTimeout()
	_ = timeoutCtx

	_ = context.WithValue(ctx, "key", "value")
	_ = context.WithoutCancel(ctx)

	_, cancelCause := context.WithCancelCause(ctx)
	cancelCause(nil)

	_ = context.Cause(ctx)
	stop := context.AfterFunc(ctx, func() {})
	stop()
}

func loggingAndTelemetryUnderLock(ctx context.Context, mu *sync.Mutex, logger Logger, tracer Tracer, span Span) {
	mu.Lock()
	defer mu.Unlock()

	slog.InfoContext(ctx, "hello", "key", "value")
	slog.WarnContext(ctx, "warn")
	log.Printf("plain log")
	projectlog.WithContext(ctx, "project log")
	projectlog.InfoContext(ctx, "project info")
	logger.InfoContext(ctx, "interface logger")
	_ = trace.SpanFromContext(ctx)
	_, childCtx := tracer.Start(ctx, "span")
	_ = childCtx
	span.End()
}

func customMutexNotSync(ctx context.Context, mu customMutex, repo Repository) {
	mu.Lock()
	_, _ = repo.Get(ctx, "custom-lock")
	mu.Unlock()
}

func syncLockerInterface(ctx context.Context, locker sync.Locker, repo Repository) {
	locker.Lock()
	_, _ = repo.Get(ctx, "locker-interface")
	locker.Unlock()
}

func nonContextFirstParameters(ctx context.Context, mu *sync.Mutex, repo Repository, store external.Store) {
	mu.Lock()
	defer mu.Unlock()

	_, _ = repo.NoContext("id")
	_, _ = repo.ContextSecond("id", ctx)
	_ = external.QueryNoContext("query")
	_ = external.QueryContextSecond("query", ctx)
	_, _ = store.NoContext("key")
	_, _ = store.ContextSecond("key", ctx)
}

func localConcreteCalls(ctx context.Context, mu *sync.Mutex) {
	mu.Lock()
	defer mu.Unlock()

	repo := concreteRepo{}
	_, _ = repo.Get(ctx, "local-concrete")
	_ = localQuery(ctx)
}

func definedContextType(ctx context.Context, mu *sync.Mutex, repo DefinedContextRepository) {
	mu.Lock()
	defer mu.Unlock()

	_ = repo.Fetch(ctx, "defined-context")
}

func goroutineCall(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	go repo.Get(ctx, "goroutine")
	mu.Unlock()
}

func deferredCallAfterUnlock(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	defer repo.Get(ctx, "runs-after-unlock")
	defer mu.Unlock()
}

func branchNotDefinitelyLocked(ctx context.Context, mu *sync.Mutex, repo Repository, cond bool) {
	if cond {
		mu.Lock()
		defer mu.Unlock()
	}
	_, _ = repo.Get(ctx, "maybe-locked")
}

func balancedBranchMayUnlock(ctx context.Context, mu *sync.Mutex, repo Repository, cond bool) {
	mu.Lock()
	if cond {
		mu.Unlock()
	}
	_, _ = repo.Get(ctx, "maybe-unlocked")
}

func selectNotDefinitelyLocked(ctx context.Context, mu *sync.Mutex, repo Repository, ch <-chan struct{}) {
	select {
	case <-ch:
		mu.Lock()
		defer mu.Unlock()
	default:
	}
	_, _ = repo.Get(ctx, "after-select")
}

func closureNotInvokedUnderLock(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	fn := func() {
		_, _ = repo.Get(ctx, "closure-body")
	}
	_ = fn
	mu.Unlock()
}

func goroutineClosureNotUnderLock(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	go func() {
		_, _ = repo.Get(ctx, "goroutine-closure")
	}()
	mu.Unlock()
}

func iifeReleasesOuterLock(ctx context.Context, mu *sync.Mutex, repo Repository) {
	mu.Lock()
	func() {
		defer mu.Unlock()
	}()
	_, _ = repo.Get(ctx, "after-iife-unlock")
}

func correlatedGuardMaybeLocked(ctx context.Context, mu *sync.Mutex, repo Repository, refresh bool) {
	if refresh {
		mu.Lock()
		defer mu.Unlock()
	}
	if !refresh {
		_ = refresh
	}
	_, _ = repo.Get(ctx, "correlated-maybe-locked")
}

func alternateUnlockDefers(ctx context.Context, mu *sync.Mutex, repo Repository, record func(), measured bool) {
	mu.Lock()
	defer repo.Get(ctx, "deferred-before-unlock")
	if measured {
		defer func() {
			mu.Unlock()
			record()
		}()
	} else {
		defer mu.Unlock()
	}
}

func tryLockFailureStaysUnlocked(ctx context.Context, mu *sync.Mutex, repo Repository) {
	if mu.TryLock() {
		mu.Unlock()
	}
	_, _ = repo.Get(ctx, "after-try-lock")
}

func rwMutexRLockerExplicitUnlock(ctx context.Context, rw *sync.RWMutex, repo Repository) {
	read := rw.RLocker()
	read.Lock()
	read.Unlock()
	_, _ = repo.Get(ctx, "after-rlocker-unlock")
}

func rwMutexRLockerReassigned(ctx context.Context, rw *sync.RWMutex, other sync.Locker, repo Repository) {
	read := rw.RLocker()
	read = other
	read.Lock()
	_, _ = repo.Get(ctx, "reassigned-rlocker")
	read.Unlock()
}

func labeledBreakAfterUnlock(ctx context.Context, mu *sync.Mutex, repo Repository, events <-chan bool) error {
	mu.Lock()
ready:
	for {
		select {
		case <-events:
			break ready
		}
	}
	mu.Unlock()
	_, err := repo.Get(ctx, "labeled-break-after-unlock")
	return err
}

func emptyArrayRangeStaysUnlocked(ctx context.Context, locks *[0]sync.Mutex, repo Repository) error {
	for i := range locks {
		locks[i].Lock()
		defer locks[i].Unlock()
	}
	_, err := repo.Get(ctx, "empty-array-range")
	return err
}

func shortCircuitFallbackAfterUnlock(ctx context.Context, mu *sync.Mutex, repo Repository, enabled bool) error {
	if enabled && func() bool {
		mu.Lock()
		return true
	}() {
		mu.Unlock()
		return nil
	}
	_, err := repo.Get(ctx, "short-circuit-fallback")
	return err
}

func rangeWithoutAssignmentKeepsBoolFact(ctx context.Context, mu *sync.Mutex, repo Repository, updates []bool) {
	dirty := false
	mu.Lock()
	defer mu.Unlock()
	for range updates {
		if dirty {
			_, _ = repo.Get(ctx, "range-without-assignment")
		}
	}
}
