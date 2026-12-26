package testfile

import (
	"encoding/json"
	"net/http"
	"testing"
)

type payload struct {
	Name string `json:"name"`
}

func TestUnsafeHandlerDecode(t *testing.T) {
	http.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		var req payload
		_ = json.NewDecoder(r.Body).Decode(&req)
	})
}
