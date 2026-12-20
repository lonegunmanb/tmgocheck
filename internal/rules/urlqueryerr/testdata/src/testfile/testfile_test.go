package testfile

import (
	"net/http"
	"testing"
)

func TestHandler(t *testing.T) {
	r, err := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.URL.Query()
}
