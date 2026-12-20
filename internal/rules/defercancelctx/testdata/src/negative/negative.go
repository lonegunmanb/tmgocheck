package negative

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

type client struct{}

func (client) Abort(ctx context.Context)   {}
func (client) Cleanup(ctx context.Context) {}
func (client) Release(ctx context.Context) {}
func (client) Close()                      {}
func (client) DeleteKey(key string)        {}

func record(ctx context.Context) {}

func detachedInsideClosure(ctx context.Context) {
	c := client{}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		c.Abort(cleanupCtx)
	}()
}

func backgroundInsideClosure(ctx context.Context) {
	c := client{}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		c.Cleanup(cleanupCtx)
	}()
}

func backgroundRelease(ctx context.Context) {
	c := client{}
	defer c.Release(context.Background())
}

func withoutCancelRequest(r *http.Request) {
	c := client{}
	defer c.Abort(context.WithoutCancel(r.Context()))
}

func detachedClosureParam(ctx context.Context) {
	c := client{}
	defer func(cleanupCtx context.Context) {
		c.Cleanup(cleanupCtx)
	}(context.WithoutCancel(ctx))
}

func backgroundClosureParam(ctx context.Context) {
	c := client{}
	defer func(cleanupCtx context.Context) {
		c.Cleanup(cleanupCtx)
	}(context.Background())
}

func todoClosureParam() {
	c := client{}
	defer func(cleanupCtx context.Context) {
		c.Cleanup(cleanupCtx)
	}(context.TODO())
}

func cancelFuncOnly(ctx context.Context) {
	runCtx, cancel := context.WithCancel(ctx)
	_ = runCtx
	defer cancel()
}

func loggingOnly(ctx context.Context) {
	defer slog.InfoContext(ctx, "done")
}

func nonDeferred(ctx context.Context) {
	c := client{}
	c.Abort(ctx)
}

func detachedOuter(ctx context.Context) {
	c := client{}
	bgCtx := context.WithoutCancel(ctx)
	defer c.Abort(bgCtx)
}

func detachedWrappedOuter() {
	c := client{}
	bgCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	defer c.Abort(bgCtx)
}

func nonCleanupName(ctx context.Context) {
	defer record(ctx)
}

func noContextArg() {
	c := client{}
	defer c.Close()
	defer c.DeleteKey("key")
}

func nestedInsideDefer(ctx context.Context) {
	c := client{}
	defer func() {
		go func() {
			c.Abort(ctx)
		}()
		callback := func() {
			c.Release(ctx)
		}
		_ = callback
	}()
}

func nilContextArg() {
	c := client{}
	defer c.Release(nil)
}
