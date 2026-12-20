package negative

import (
	"context"
	"time"

	trace "go.opentelemetry.io/otel/trace"
	projectmetrics "metrics"
)

func qcAllBranchesDetached(ctx context.Context) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	if ctx == nil {
		cleanupCtx = context.WithoutCancel(ctx)
	} else {
		cleanupCtx = context.WithoutCancel(ctx)
	}
	defer c.Abort(cleanupCtx)
}

func qcSelectDetachedArms(ctx context.Context, drain <-chan struct{}) {
	c := client{}
	select {
	case <-drain:
		cleanupCtx := context.WithoutCancel(ctx)
		defer c.Release(cleanupCtx)
	case <-ctx.Done():
		cleanupCtx := context.WithoutCancel(ctx)
		defer c.Release(cleanupCtx)
	}
}

func qcLoopDetached(ctx context.Context, n int) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	for i := 0; i < n; i++ {
		cleanupCtx = context.WithoutCancel(cleanupCtx)
		defer c.Release(cleanupCtx)
	}
	defer c.Release(cleanupCtx)
}

func qcParallelSwapSafe(ctx context.Context) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	requestCtx := ctx
	cleanupCtx, requestCtx = cleanupCtx, requestCtx
	_ = requestCtx
	defer c.Release(cleanupCtx)
}

func qcDeferCaptureLaterDetach(ctx context.Context) {
	c := client{}
	defer func() {
		c.Abort(ctx)
	}()
	ctx = context.WithoutCancel(ctx)
}

func qcDeferLIFOLaterDetaches(ctx context.Context) {
	c := client{}
	defer func() {
		c.Abort(ctx)
	}()
	defer func() {
		ctx = context.WithoutCancel(ctx)
	}()
}

func qcIIFEKnownDetachedArg(ctx context.Context) {
	c := client{}
	func(cctx context.Context) {
		defer c.Cleanup(cctx)
	}(context.WithoutCancel(ctx))
}

func qcDeferredImmediateHelperDetaches(ctx context.Context) {
	c := client{}
	defer func() {
		cleanupCtx := ctx
		func() {
			cleanupCtx = context.WithoutCancel(ctx)
		}()
		c.Abort(cleanupCtx)
	}()
}

func qcLocalHelperAfterDetach(ctx context.Context) {
	c := client{}
	helper := func() {
		defer c.Abort(ctx)
	}
	ctx = context.WithoutCancel(ctx)
	helper()
}

func qcDeferredGoroutineOrdinary(ctx context.Context) {
	c := client{}
	defer func() {
		go func(workCtx context.Context) {
			c.Abort(workCtx)
		}(ctx)
	}()
}

func qcDeferredCallbackOrdinary(ctx context.Context) {
	c := client{}
	factory := qcTeardownFactory{}
	defer func() {
		factory.Schedule(func(cbCtx context.Context) {
			c.Abort(cbCtx)
		})
	}()
}

type qcTeardownFactory struct{}

func (qcTeardownFactory) Schedule(cb func(context.Context)) {}

func endorseProposal(context.Context) {}

func qcEndorseProposal(ctx context.Context) {
	defer endorseProposal(ctx)
}

func qcIndexedMapCallbacks(ctx context.Context) {
	endpoints := map[string]func(context.Context){
		"audit": func(ctx context.Context) {},
	}
	defer endpoints["audit"](ctx)
}

func qcIndexedSliceCallbacks(ctx context.Context) {
	releaseCallbacks := []func(context.Context){
		func(ctx context.Context) {},
	}
	defer releaseCallbacks[0](ctx)
}

func qcProjectOtelShutdown(ctx context.Context, provider trace.Provider) {
	defer provider.Shutdown(ctx)
}

func qcProjectMetricsNonCleanup(ctx context.Context, lease projectmetrics.Lease) {
	useLease(ctx, lease)
}

func useLease(context.Context, projectmetrics.Lease) {}

func qcDetachedTimeoutWrapped(ctx context.Context) {
	c := client{}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	defer c.Release(cleanupCtx)
}

func qcIfArmIsolation(ctx context.Context, cond bool) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	if cond {
		cleanupCtx = ctx
		_ = cleanupCtx
	} else {
		defer c.Release(cleanupCtx)
	}
}

func qcSwitchArmIsolation(ctx context.Context, mode int) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	switch mode {
	case 0:
		cleanupCtx = ctx
		_ = cleanupCtx
	default:
		defer c.Release(cleanupCtx)
	}
}

func qcSelectArmIsolation(ctx context.Context, drain <-chan struct{}) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	select {
	case <-drain:
		cleanupCtx = ctx
		_ = cleanupCtx
	case <-ctx.Done():
		defer c.Release(cleanupCtx)
	}
}

func qcDeferredIIFEDetachedArg(ctx context.Context) {
	c := client{}
	defer func() {
		func(cctx context.Context) {
			c.Cleanup(cctx)
		}(context.WithoutCancel(ctx))
	}()
}

func qcSwitchCaseExprDetachCarry(ctx context.Context, mode int) {
	c := client{}
	cleanupCtx := ctx
	switch mode {
	case func() int {
		cleanupCtx = context.WithoutCancel(ctx)
		return 1
	}():
		_ = cleanupCtx
	default:
		defer c.Release(cleanupCtx)
	}
}

func qcSelectEntryDetachCarry(ctx context.Context) {
	c := client{}
	cleanupCtx := ctx
	ch := make(chan int)
	select {
	case ch <- func() int {
		cleanupCtx = context.WithoutCancel(ctx)
		return 1
	}():
	default:
		defer c.Release(cleanupCtx)
	}
}

func qcSelectReceiveEntryDetachCarry(ctx context.Context) {
	c := client{}
	cleanupCtx := ctx
	ch := make(chan int)
	select {
	case <-func() chan int {
		cleanupCtx = context.WithoutCancel(ctx)
		return ch
	}():
	default:
		defer c.Release(cleanupCtx)
	}
}

func qcPanicUnwindDetached(ctx context.Context) {
	c := client{}
	cleanupCtx := context.WithoutCancel(ctx)
	defer func() {
		c.Release(cleanupCtx)
	}()
	panic("boom")
}

func qcTupleDetachedControl(ctx context.Context) {
	c := client{}
	setup := func() (context.Context, context.Context) {
		return context.WithoutCancel(ctx), ctx
	}
	func(detached, live context.Context) {
		_ = live
		defer c.Cleanup(detached)
	}(setup())
}

func qcRangeAssignmentLHSDetached(ctx context.Context, queued []int, counts map[string]int) {
	c := client{}
	for counts[func() string {
		defer c.Release(context.WithoutCancel(ctx))
		return "key"
	}()] = range queued {
	}
}

var qcTopLevelFinalizer = func(cctx context.Context) int {
	c := client{}
	defer c.Release(cctx)
	return 0
}(context.Background())

func sendCloseNotification(ctx context.Context) {}

func qcSendCloseNotification(ctx context.Context) {
	defer sendCloseNotification(ctx)
}

func send_close_notification(ctx context.Context) {}

func qcSendSnakeCloseNotification(ctx context.Context) {
	defer send_close_notification(ctx)
}
