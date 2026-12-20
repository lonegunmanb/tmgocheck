package positive

import (
	"context"

	projectmetrics "metrics"
)

func qcIfReturningBranch(ctx context.Context) {
	c := client{}
	cleanupCtx := ctx
	if ctx == nil {
		cleanupCtx = context.WithoutCancel(ctx)
		return
	}
	defer c.Abort(cleanupCtx) // want "deferred cleanup call Abort reuses cancelable context"
}

func qcSwitchReturningBranch(ctx context.Context, mode int) {
	c := client{}
	cleanupCtx := ctx
	switch mode {
	case 0:
		cleanupCtx = context.WithoutCancel(ctx)
		defer c.Release(cleanupCtx)
		return
	default:
		defer c.Release(cleanupCtx) // want "deferred cleanup call Release reuses cancelable context"
	}
}

func qcSelectPaths(ctx context.Context, drain <-chan struct{}) {
	c := client{}
	cleanupCtx := ctx
	select {
	case <-drain:
		cleanupCtx = context.WithoutCancel(ctx)
	case <-ctx.Done():
		cleanupCtx = ctx
	}
	defer c.Release(cleanupCtx) // want "deferred cleanup call Release reuses cancelable context"
}

func qcLoopZeroIteration(ctx context.Context, n int) {
	c := client{}
	cleanupCtx := ctx
	for i := 0; i < n; i++ {
		cleanupCtx = context.WithoutCancel(ctx)
	}
	defer c.Release(cleanupCtx) // want "deferred cleanup call Release reuses cancelable context"
}

func qcLoopPostAfterBody(ctx context.Context, n int) {
	c := client{}
	cleanupCtx := ctx
	for i := 0; i < n; i, cleanupCtx = i+1, context.WithoutCancel(ctx) {
		defer c.Release(cleanupCtx) // want "deferred cleanup call Release reuses cancelable context"
	}
}

func qcLoopBackedge(ctx context.Context, n int) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	for i := 0; i < n; i++ {
		if i > 0 {
			cleanupCtx = ctx
		}
		defer c.Release(cleanupCtx) // want "deferred cleanup call Release reuses cancelable context"
	}
}

func qcParallelSwap(ctx context.Context) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	requestCtx := ctx
	requestCtx, cleanupCtx = cleanupCtx, requestCtx
	_ = requestCtx
	defer c.Release(cleanupCtx) // want "deferred cleanup call Release reuses cancelable context"
}

func qcAssignmentIIFE(ctx context.Context) {
	c := client{}
	ctx = func() context.Context {
		defer c.Abort(ctx) // want "deferred cleanup call Abort reuses cancelable context"
		return context.WithoutCancel(ctx)
	}()
	defer c.Release(ctx)
}

func qcDeferCaptureLateAttach(ctx context.Context) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	defer func() {
		c.Rollback(cleanupCtx) // want "deferred cleanup call Rollback reuses cancelable context"
	}()
	cleanupCtx = ctx
}

func qcDeferCaptureNamedReturn(ctx context.Context) (cleanupCtx context.Context) {
	c := client{}
	defer func() {
		c.Rollback(cleanupCtx) // want "deferred cleanup call Rollback reuses cancelable context"
	}()
	return ctx
}

func qcDeferLIFOLaterAttaches(ctx context.Context) {
	c := client{}
	saved := ctx
	ctx = context.WithoutCancel(ctx)
	defer func() {
		c.Abort(ctx) // want "deferred cleanup call Abort reuses cancelable context"
	}()
	defer func() {
		ctx = saved
	}()
}

func qcIIFEKnownCancelableArg(ctx context.Context) {
	c := client{}
	func(cctx context.Context) {
		defer c.Cleanup(cctx) // want "deferred cleanup call Cleanup reuses cancelable context"
	}(ctx)
}

func qcDeferredImmediateHelperAttaches(ctx context.Context) {
	c := client{}
	defer func() {
		cleanupCtx := context.WithoutCancel(ctx)
		func() {
			cleanupCtx = ctx
		}()
		c.Abort(cleanupCtx) // want "deferred cleanup call Abort reuses cancelable context"
	}()
}

func qcLocalHelperAfterAttach(ctx context.Context) {
	c := client{}
	detached := ctx
	ctx = context.WithoutCancel(ctx)
	helper := func() {
		defer c.Abort(ctx) // want "deferred cleanup call Abort reuses cancelable context"
	}
	ctx = detached
	helper()
}

func qcDeferredGoroutineOwnDefer(ctx context.Context) {
	c := client{}
	defer func() {
		go func(workCtx context.Context) {
			defer c.Rollback(workCtx) // want "deferred cleanup call Rollback reuses cancelable context"
			c.Abort(workCtx)
		}(ctx)
	}()
}

type qcTeardownFactory struct{}

func (qcTeardownFactory) Schedule(cb func(context.Context)) {}

func qcDeferredCallbackOwnDefer(ctx context.Context) {
	c := client{}
	factory := qcTeardownFactory{}
	defer func() {
		factory.Schedule(func(cbCtx context.Context) {
			defer c.Release(cbCtx) // want "deferred cleanup call Release reuses cancelable context"
		})
	}()
}

func qcAssignmentLHSIIFE(ctx context.Context) {
	c := client{}
	m := make(map[string]int)
	m[func() string {
		defer c.Release(ctx) // want "deferred cleanup call Release reuses cancelable context"
		return "key"
	}()] = 1
	_ = m
}

func qcNoop(context.Context) {}

func qcDeferCalleeIIFE(ctx context.Context) {
	c := client{}
	defer func() func(context.Context) {
		defer c.Rollback(ctx) // want "deferred cleanup call Rollback reuses cancelable context"
		return qcNoop
	}()(ctx)
}

func EndSession(context.Context) {}

func qcEndSession(ctx context.Context) {
	defer EndSession(ctx) // want "deferred cleanup call EndSession reuses cancelable context"
}

func cleanupGeneric[T any](ctx context.Context, _ T) {}

func qcGenericCleanup(ctx context.Context) {
	defer cleanupGeneric[int](ctx, 1) // want "deferred cleanup call cleanupGeneric reuses cancelable context"
}

func qcProjectMetricsLease(ctx context.Context, lease projectmetrics.Lease) {
	defer lease.Release(ctx) // want "deferred cleanup call Release reuses cancelable context"
}

func qcRangeLoopBackedge(ctx context.Context, items []int) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	for range items {
		cleanupCtx = ctx
	}
	defer c.Release(cleanupCtx) // want "deferred cleanup call Release reuses cancelable context"
}

func qcShortCircuitApproved(ctx context.Context, approved bool) {
	c := client{}
	cleanupCtx := ctx
	if approved || func() bool {
		cleanupCtx = context.WithoutCancel(ctx)
		return false
	}() {
		defer c.Release(cleanupCtx) // want "deferred cleanup call Release reuses cancelable context"
		return
	}
}

func qcSwitchCaseExprAttachCarry(ctx context.Context, mode int) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	switch mode {
	case func() int {
		cleanupCtx = ctx
		return 1
	}():
		_ = cleanupCtx
	default:
		defer c.Release(cleanupCtx) // want "deferred cleanup call Release reuses cancelable context"
	}
}

func qcSelectEntryAttachCarry(ctx context.Context) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	ch := make(chan int)
	select {
	case ch <- func() int {
		cleanupCtx = ctx
		return 1
	}():
	default:
		defer c.Release(cleanupCtx) // want "deferred cleanup call Release reuses cancelable context"
	}
}

func qcGotoRollback(ctx context.Context) {
	c := client{}
	if ctx == nil {
		goto rollback
	}
	return
rollback:
	defer c.Rollback(ctx) // want "deferred cleanup call Rollback reuses cancelable context"
}

func qcPanicUnwindRollback(ctx context.Context, err error) {
	c := client{}
	defer func() {
		c.Rollback(ctx) // want "deferred cleanup call Rollback reuses cancelable context"
	}()
	if err != nil {
		panic(err)
	}
	ctx = context.WithoutCancel(ctx)
}

func qcTupleImmediateFinalizer(ctx context.Context) {
	c := client{}
	setup := func() (context.Context, context.Context) {
		return context.WithoutCancel(ctx), ctx
	}
	func(detached, live context.Context) {
		_ = detached
		defer c.Rollback(live) // want "deferred cleanup call Rollback reuses cancelable context"
	}(setup())
}

func qcTupleDeferredFinalizer(ctx context.Context) {
	c := client{}
	setup := func() (context.Context, context.Context) {
		return context.WithoutCancel(ctx), ctx
	}
	defer func(detached, live context.Context) {
		_ = detached
		c.Rollback(live) // want "deferred cleanup call Rollback reuses cancelable context"
	}(setup())
}

func qcBranchDependentFinalizer(ctx context.Context, recovery bool) {
	c := client{}
	var finalize func(context.Context)
	if recovery {
		finalize = func(cctx context.Context) {
			_ = cctx
		}
	} else {
		finalize = func(cctx context.Context) {
			c.Release(cctx) // want "deferred cleanup call Release reuses cancelable context"
		}
	}
	defer finalize(ctx)
}

func qcBranchCallbackEnv(ctx context.Context, recovery bool) {
	c := client{}
	var finalize func()
	if recovery {
		detached := context.WithoutCancel(ctx)
		finalize = func() {
			c.Cleanup(detached)
		}
	} else {
		finalize = func() {
			c.Release(ctx) // want "deferred cleanup call Release reuses cancelable context"
		}
	}
	defer finalize()
}

func qcRangeAssignmentLHS(ctx context.Context, queued []int, counts map[string]int) {
	c := client{}
	for counts[func() string {
		defer c.Release(ctx) // want "deferred cleanup call Release reuses cancelable context"
		return "key"
	}()] = range queued {
	}
}

func release_lease(ctx context.Context) {}

func qcSnakeCaseCleanup(ctx context.Context) {
	defer release_lease(ctx) // want "deferred cleanup call release_lease reuses cancelable context"
}

func performRelease(ctx context.Context) {}

func qcPerformRelease(ctx context.Context) {
	defer performRelease(ctx) // want "deferred cleanup call performRelease reuses cancelable context"
}
