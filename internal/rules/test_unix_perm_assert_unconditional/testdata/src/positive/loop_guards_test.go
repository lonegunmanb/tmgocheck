package positive

import (
	"io/fs"
	"runtime"
	"testing"
)

func checkAssertionAfterBreakGuardedLoop(t *testing.T, info fs.FileInfo) {
	for range 1 {
		if runtime.GOOS == "windows" {
			break
		}
		if info.Mode().Perm() != 0o640 {
			t.Fatal("mode")
		}
	}
	if info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}
}
