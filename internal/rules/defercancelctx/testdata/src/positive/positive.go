package positive

import (
	"context"
	"net/http"
	"time"
)

type client struct{}

func (client) Abort(ctx context.Context)                 {}
func (client) AbortHoist(ctx context.Context, id string) {}
func (client) Cleanup(ctx context.Context)               {}
func (client) Release(ctx context.Context)               {}
func (client) Rollback(ctx context.Context)              {}
func (client) Shutdown(ctx context.Context)              {}

func closeResource(ctx context.Context) {}

func directDefer(ctx context.Context) {
	c := client{}
	defer c.Abort(ctx) // want "deferred cleanup call Abort reuses cancelable context; detach with context.WithoutCancel\\(\\.\\.\\.\\) \\(and a timeout\\) so cleanup runs after cancellation"
}

func requestContext(r *http.Request) {
	c := client{}
	defer c.Release(r.Context()) // want "deferred cleanup call Release reuses cancelable context"
}

func deferredClosure(ctx context.Context) {
	c := client{}
	defer func() {
		c.Rollback(ctx) // want "deferred cleanup call Rollback reuses cancelable context"
	}()
}

func derivedWithTimeout(ctx context.Context) {
	c := client{}
	reqCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	defer func() {
		c.Shutdown(reqCtx) // want "deferred cleanup call Shutdown reuses cancelable context"
	}()
}

func closureParam(ctx context.Context) {
	c := client{}
	defer func(cleanupCtx context.Context) {
		c.Cleanup(cleanupCtx) // want "deferred cleanup call Cleanup reuses cancelable context"
	}(ctx)
}

func closureParamRequest(r *http.Request) {
	c := client{}
	defer func(cleanupCtx context.Context) {
		c.Cleanup(cleanupCtx) // want "deferred cleanup call Cleanup reuses cancelable context"
	}(r.Context())
}

func packageLevelFunction(ctx context.Context) {
	defer closeResource(ctx) // want "deferred cleanup call closeResource reuses cancelable context"
}

func abortHoist(ctx context.Context) {
	c := client{}
	defer c.AbortHoist(ctx, "id") // want "deferred cleanup call AbortHoist reuses cancelable context"
}

func derivedWithValue(ctx context.Context) {
	c := client{}
	reqCtx := context.WithValue(ctx, struct{}{}, "value")
	defer c.Abort(reqCtx) // want "deferred cleanup call Abort reuses cancelable context"
}

func derivedInsideClosure(ctx context.Context) {
	c := client{}
	defer func() {
		reqCtx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		c.Abort(reqCtx) // want "deferred cleanup call Abort reuses cancelable context"
	}()
}

func localFromRequest(r *http.Request) {
	c := client{}
	reqCtx := r.Context()
	defer c.Abort(reqCtx) // want "deferred cleanup call Abort reuses cancelable context"
}

func varAssignment(ctx context.Context) {
	c := client{}
	var reqCtx context.Context
	reqCtx = context.WithValue(ctx, struct{}{}, "value")
	defer c.Abort(reqCtx) // want "deferred cleanup call Abort reuses cancelable context"
}

func immediateInsideClosure(ctx context.Context) {
	c := client{}
	defer func() {
		func() {
			c.Abort(ctx) // want "deferred cleanup call Abort reuses cancelable context"
		}()
	}()
}
