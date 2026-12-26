package chi

import "net/http"

// URLParam mimics github.com/go-chi/chi/v5.URLParam for offline analysistest fixtures.
func URLParam(r *http.Request, key string) string {
	return ""
}
