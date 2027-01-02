package negative

import (
	"io/fs"
	"runtime"
	"testing"
)

func checkTaglessCaseExpressionAfterWindowsCase(t *testing.T, info fs.FileInfo) {
	switch {
	case runtime.GOOS == "windows":
		if info.Mode().Perm() != 0o666 {
			t.Fatal("mode")
		}
	case info.Mode().Perm() != 0o600:
		t.Fatal("mode")
	}
}
