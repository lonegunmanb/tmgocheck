package whole_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/whole"
)

func TestOfflineLoadingIgnoresPrivateModuleBypass(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.String())
		mu.Unlock()
		http.Error(w, "offline", http.StatusBadGateway)
	}))
	defer proxy.Close()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/project\n\ngo 1.26.0\n\nrequire private.example/dep v1.0.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package project\nimport _ \"private.example/dep\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOENV", "off")
	t.Setenv("GOPRIVATE", "private.example")
	t.Setenv("GONOPROXY", "private.example")
	t.Setenv("GOPACKAGESDRIVER", "off")
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")

	findings, err := whole.Check(context.Background(), root, nil)
	if err == nil {
		t.Fatalf("Check succeeded with findings %#v; want offline module load error", findings)
	}
	mu.Lock()
	attempted := append([]string(nil), requests...)
	mu.Unlock()
	if len(attempted) != 0 {
		t.Fatalf("offline checker attempted proxy requests: %v", attempted)
	}
}
