package positive

import (
	"context"
	"net/http"
	"net/url"
)

func standardHandler(r *http.Request) {
	_ = r.URL.Query().Get("cursor") // want "silently discards malformed query parse errors; use url.ParseQuery"
	q := r.URL.Query()              // want "silently discards malformed query parse errors; use url.ParseQuery"
	_ = q
}

func getReq(r *http.Request) *http.Request {
	return r
}

func helperReturnedRequest(r *http.Request) {
	_ = getReq(r).URL.Query() // want "silently discards malformed query parse errors; use url.ParseQuery"
}

func derivedRequests(r *http.Request, ctx context.Context) {
	_ = r.WithContext(ctx).URL.Query() // want "silently discards malformed query parse errors; use url.ParseQuery"
	_ = r.Clone(ctx).URL.Query()       // want "silently discards malformed query parse errors; use url.ParseQuery"
}

type ptrWrapper struct {
	*http.Request
}

type valWrapper struct {
	http.Request
}

func embeddedRequests(pw *ptrWrapper, vw valWrapper) {
	_ = pw.URL.Query() // want "silently discards malformed query parse errors; use url.ParseQuery"
	_ = vw.URL.Query() // want "silently discards malformed query parse errors; use url.ParseQuery"
}

func aliasRequestURL(r *http.Request) {
	u := r.URL
	_ = u.Query() // want "silently discards malformed query parse errors; use url.ParseQuery"

	var other *url.URL
	other = r.URL
	_ = other.Query() // want "silently discards malformed query parse errors; use url.ParseQuery"
}

func parenthesizedAndDereferenced(r *http.Request) {
	_ = (r.URL).Query()  // want "silently discards malformed query parse errors; use url.ParseQuery"
	_ = (*r).URL.Query() // want "silently discards malformed query parse errors; use url.ParseQuery"
}

func methodExpression(r *http.Request) {
	_ = (*url.URL).Query(r.URL) // want "silently discards malformed query parse errors; use url.ParseQuery"
}

func valueRequest(r http.Request) {
	_ = r.URL.Query() // want "silently discards malformed query parse errors; use url.ParseQuery"
}

func assignmentTargets(r *http.Request, subscriptions map[string]string, clientID string) {
	subscriptions[r.URL.Query().Get("space")] = clientID // want "silently discards malformed query parse errors; use url.ParseQuery"

	u := r.URL
	subscriptions[u.Query().Get("space")] = clientID // want "silently discards malformed query parse errors; use url.ParseQuery"
}

func selectReceiveAlias(r *http.Request, ready <-chan *url.URL, done <-chan struct{}) {
	u := r.URL
	select {
	case u = <-ready:
		_ = u.Query().Get("format")
	case <-done:
		_ = u.Query().Get("format") // want "silently discards malformed query parse errors; use url.ParseQuery"
	}
}

func methodValue(req *http.Request) {
	fn := req.URL.Query
	_ = fn() // want "^URL\\.Query\\(\\) silently discards malformed query parse errors; use url\\.ParseQuery\\(rawQuery\\)"
}
