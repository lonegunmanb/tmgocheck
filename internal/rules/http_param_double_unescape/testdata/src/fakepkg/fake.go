package fakepkg

import "net/http"

func URLParam(r *http.Request, key string) string {
	return ""
}

type URL struct {
	Path string
}

type Values map[string][]string

func (v Values) Get(key string) string {
	return ""
}
