package chi

import "net/http"

// URLParam mimics a custom/vendored chi package exposing URLParam(*http.Request, string) string.
func URLParam(r *http.Request, key string) string {
	return ""
}
