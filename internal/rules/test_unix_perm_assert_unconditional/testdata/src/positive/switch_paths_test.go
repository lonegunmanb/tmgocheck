package positive

import (
	"io/fs"
	"runtime"
	"testing"
)

func checkWindowsFallthroughReachesPOSIXCase(t *testing.T, info fs.FileInfo) {
	switch runtime.GOOS {
	case "windows":
		t.Log("windows setup")
		fallthrough
	case "linux", "darwin":
		if info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
			t.Fatal("mode")
		}
	}
}

func checkWindowsSwitchBreakReachesAfterSwitch(t *testing.T, info fs.FileInfo) {
	switch runtime.GOOS {
	case "windows":
		if testing.Short() {
			break
		}
		t.Skip("POSIX permissions")
	}
	if info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}
}
