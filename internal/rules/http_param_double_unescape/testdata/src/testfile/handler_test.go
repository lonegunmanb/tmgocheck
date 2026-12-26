package testfile

import (
	"net/http"
	"net/url"
	"testing"
)

func TestHandler(t *testing.T) {
	r := &http.Request{URL: &url.URL{Path: "/a%20b"}}
	_, _ = url.PathUnescape(r.URL.Path)
}
