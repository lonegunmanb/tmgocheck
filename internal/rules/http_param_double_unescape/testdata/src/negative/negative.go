package negative

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"fakepkg"
	"github.com/go-chi/chi/v5"
)

func fetchRaw() (string, error) {
	return "raw%20value", nil
}

func safeRawSources(r *http.Request, u *url.URL, rawParam string) {
	_, _ = url.PathUnescape(u.RawPath)
	_, _ = url.QueryUnescape(u.RawPath)
	_, _ = url.PathUnescape(r.URL.RawPath)

	_, _ = url.PathUnescape(u.EscapedPath())
	_, _ = url.QueryUnescape(r.URL.EscapedPath())

	_, _ = url.PathUnescape(r.RequestURI)
	_, _ = url.QueryUnescape(r.RequestURI)

	_, _ = url.QueryUnescape(r.URL.RawQuery)

	_, _ = url.PathUnescape(r.Header.Get("X-Raw-Path"))
	_, _ = url.QueryUnescape(r.Header.Get("X-Raw-Query"))

	_, _ = url.PathUnescape("foo%20bar")
	_, _ = url.QueryUnescape("foo+bar")
	_, _ = url.PathUnescape(rawParam)
	_, _ = url.QueryUnescape(strings.TrimSpace(rawParam))

	body, _ := io.ReadAll(r.Body)
	_, _ = url.PathUnescape(string(body))
}

func safeReassignments(r *http.Request, cond bool) {
	id := chi.URLParam(r, "id")
	id = r.URL.RawPath
	_, _ = url.PathUnescape(id)

	p := r.URL.Path
	p = r.URL.EscapedPath()
	_, _ = url.PathUnescape(p)

	v := r.URL.Query().Get("k")
	v = "literal%20ok"
	_, _ = url.QueryUnescape(v)

	b := r.PathValue("id")
	if cond {
		b = r.URL.RawPath
	} else {
		b = r.URL.EscapedPath()
	}
	_, _ = url.PathUnescape(b)

	c := r.URL.Path
	if r.URL.RawPath != "" {
		c = r.URL.RawPath
	} else {
		return
	}
	_, _ = url.PathUnescape(c)

	x, y := chi.URLParam(r, "x"), r.URL.RawPath
	x, y = y, x
	_, _ = url.PathUnescape(x)
	_ = y

	outer := chi.URLParam(r, "id")
	{
		outer := r.URL.RawPath
		_, _ = url.PathUnescape(outer)
	}
	_ = outer

	m := chi.URLParam(r, "id")
	m, _ = fetchRaw()
	_, _ = url.PathUnescape(m)
}

func safeLookalikesAndDirectUse(r *http.Request, fu fakepkg.URL, fv fakepkg.Values) {
	_, _ = url.PathUnescape(fakepkg.URLParam(r, "id"))
	_, _ = url.PathUnescape(fu.Path)
	_, _ = url.QueryUnescape(fv.Get("k"))

	id := chi.URLParam(r, "id")
	_ = strings.TrimSpace(id)
	_ = r.PathValue("id")
	_ = r.URL.Path
	_ = r.URL.Query().Get("k")
}
