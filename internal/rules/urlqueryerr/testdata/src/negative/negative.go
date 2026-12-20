package negative

import (
	"net/http"
	"net/url"
)

func recommendedFix(r *http.Request) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return
	}
	_ = values
}

func locallyConstructedURL(raw string) {
	u, err := url.Parse(raw)
	if err != nil {
		return
	}
	_ = u.Query()
	_ = (&url.URL{RawQuery: "a=1"}).Query()
}

func overwrittenAlias(r *http.Request, raw string) {
	u := r.URL
	parsed, err := url.Parse(raw)
	if err != nil {
		return
	}
	u = parsed
	_ = u.Query()
}

type customURL struct{}

func (customURL) Query() url.Values { return nil }

type customHolder struct {
	URL customURL
}

func customTypeWithQuery(h customHolder) {
	_ = h.URL.Query()
}

func sharedURLHelper(u *url.URL) {
	_ = u.Query()
}

func unusedMethodValue(r *http.Request) {
	_ = r.URL.Query
}

func localAssignmentTarget(u *url.URL, subscriptions map[string]string) {
	subscriptions[u.Query().Get("space")] = "client"
}
