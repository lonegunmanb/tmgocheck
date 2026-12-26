package nontest

import (
	"os"
	"path/filepath"
)

type fakeT struct{}

func (fakeT) TempDir() string { return "/tmp" }

func openInProd(t fakeT) {
	f, err := os.Create(filepath.Join(t.TempDir(), "a.txt"))
	if err != nil {
		return
	}
	_ = f
}

var prodSetup = func(t fakeT) {
	_, _ = os.Create(filepath.Join(t.TempDir(), "out.txt"))
}
