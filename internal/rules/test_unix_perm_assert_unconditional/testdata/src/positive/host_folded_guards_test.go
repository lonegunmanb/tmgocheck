package positive

import (
	"io/fs"
	"runtime"
	"testing"
)

const hostFoldedOnWindows = runtime.GOOS == "windows"
const hostFoldedOnUnix = !hostFoldedOnWindows

func checkHostFoldedUnixGuardReachesAssertion(t *testing.T, info fs.FileInfo) {
	if hostFoldedOnUnix {
		return
	}
	if info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}
}

func checkPartialWindowsArchSkipReachesAssertion(t *testing.T, info fs.FileInfo) {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		t.Skip("Windows amd64 exception")
	}
	if info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}
}
