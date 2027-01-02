package negative

import (
	"io/fs"
	"runtime"
	"testing"
)

const negHostFoldedOnWindows = runtime.GOOS == "windows"

func checkHostFoldedWindowsSkipGuardsAssertion(t *testing.T, info fs.FileInfo) {
	if negHostFoldedOnWindows {
		t.Skip("POSIX permissions")
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatal("mode")
	}
}
