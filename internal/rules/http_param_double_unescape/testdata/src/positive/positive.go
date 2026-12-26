package positive

import (
	"net/http"
	"net/url"
	neturl "net/url"
	"strings"

	customchi "customchi"
	"github.com/go-chi/chi/v5"
	chiv5 "github.com/go-chi/chi/v5"
)

type wrappedRequest struct {
	*http.Request
}

func directSources(r *http.Request, u *url.URL, uVal url.URL, vals url.Values) {
	_, _ = url.PathUnescape(chi.URLParam(r, "id"))        // want "url.PathUnescape called on already percent-decoded value from chi.URLParam"
	_, _ = url.QueryUnescape(chiv5.URLParam(r, "id"))     // want "url.QueryUnescape called on already percent-decoded value from chi.URLParam"
	_, _ = neturl.PathUnescape(customchi.URLParam(r, "k")) // want "url.PathUnescape called on already percent-decoded value from chi.URLParam"

	_, _ = url.PathUnescape(r.PathValue("id"))                    // want "url.PathUnescape called on already percent-decoded value from \\(\\*http\\.Request\\)\\.PathValue"
	_, _ = url.QueryUnescape((*http.Request).PathValue(r, "id"))  // want "url.QueryUnescape called on already percent-decoded value from \\(\\*http\\.Request\\)\\.PathValue"
	w := wrappedRequest{Request: r}
	_, _ = url.PathUnescape(w.PathValue("id"))                    // want "url.PathUnescape called on already percent-decoded value from \\(\\*http\\.Request\\)\\.PathValue"

	_, _ = url.PathUnescape(r.URL.Path)  // want "url.PathUnescape called on already percent-decoded value from \\(\\*url\\.URL\\)\\.Path"
	_, _ = url.QueryUnescape(u.Path)     // want "url.QueryUnescape called on already percent-decoded value from \\(\\*url\\.URL\\)\\.Path"
	_, _ = url.PathUnescape(uVal.Path)   // want "url.PathUnescape called on already percent-decoded value from \\(\\*url\\.URL\\)\\.Path"

	_, _ = url.QueryUnescape(r.URL.Query().Get("q"))     // want "url.QueryUnescape called on already percent-decoded value from url\\.Values\\.Get"
	_, _ = url.PathUnescape(vals.Get("file"))            // want "url.PathUnescape called on already percent-decoded value from url\\.Values\\.Get"
	_, _ = url.QueryUnescape(r.Form.Get("name"))         // want "url.QueryUnescape called on already percent-decoded value from url\\.Values\\.Get"
	_, _ = url.QueryUnescape(url.Values.Get(vals, "k"))  // want "url.QueryUnescape called on already percent-decoded value from url\\.Values\\.Get"
}

func localVarAndTrimSpace(r *http.Request) {
	id := chi.URLParam(r, "id")
	_, _ = url.PathUnescape(id) // want "url.PathUnescape called on already percent-decoded value from chi.URLParam"

	var p string
	p = r.PathValue("name")
	copied := p
	_, _ = url.QueryUnescape(copied) // want "url.QueryUnescape called on already percent-decoded value from \\(\\*http\\.Request\\)\\.PathValue"

	var path = r.URL.Path
	_, _ = url.PathUnescape(path) // want "url.PathUnescape called on already percent-decoded value from \\(\\*url\\.URL\\)\\.Path"

	q := r.URL.Query()
	val := q.Get("filter")
	_, _ = url.QueryUnescape(val) // want "url.QueryUnescape called on already percent-decoded value from url\\.Values\\.Get"

	_, _ = url.PathUnescape(strings.TrimSpace(chi.URLParam(r, "id"))) // want "url.PathUnescape called on already percent-decoded value from chi.URLParam"

	trimmed := strings.TrimSpace(r.PathValue("id"))
	_, _ = url.PathUnescape(trimmed) // want "url.PathUnescape called on already percent-decoded value from \\(\\*http\\.Request\\)\\.PathValue"

	s := r.URL.Path
	s = strings.TrimSpace(s)
	_, _ = url.PathUnescape(s) // want "url.PathUnescape called on already percent-decoded value from \\(\\*url\\.URL\\)\\.Path"

	nested := strings.TrimSpace(strings.TrimSpace(r.URL.Query().Get("q")))
	_, _ = url.QueryUnescape(nested) // want "url.QueryUnescape called on already percent-decoded value from url\\.Values\\.Get"
}

func controlFlowPositives(r *http.Request, cond bool) {
	p := r.URL.RawPath
	if p == "" {
		p = r.URL.Path
	}
	_, _ = url.PathUnescape(p) // want "url.PathUnescape called on already percent-decoded value from \\(\\*url\\.URL\\)\\.Path"

	if s := r.PathValue("id"); s != "" {
		_, _ = url.PathUnescape(s) // want "url.PathUnescape called on already percent-decoded value from \\(\\*http\\.Request\\)\\.PathValue"
	}

	a, b := chi.URLParam(r, "a"), r.URL.RawPath
	a, b = b, a
	_, _ = url.PathUnescape(b) // want "url.PathUnescape called on already percent-decoded value from chi.URLParam"

	captured := chi.URLParam(r, "id")
	fn := func() {
		_, _ = url.PathUnescape(captured) // want "url.PathUnescape called on already percent-decoded value from chi.URLParam"
	}
	fn()

	var sw string
	switch cond {
	case true:
		sw = r.URL.Path
		fallthrough
	default:
		_, _ = url.PathUnescape(sw) // want "url.PathUnescape called on already percent-decoded value from \\(\\*url\\.URL\\)\\.Path"
	}
}
