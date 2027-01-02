package negative

import (
	"io/fs"
	"runtime"
	"testing"
)

func checkWindowsContinueSkipsPermissionAssertion(t *testing.T, infos []fs.FileInfo) {
	for _, info := range infos {
		if runtime.GOOS == "windows" {
			continue
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatal("mode")
		}
	}
}

func checkWindowsBreakSkipsPermissionAssertion(t *testing.T, infos []fs.FileInfo) {
	for _, info := range infos {
		if runtime.GOOS == "windows" {
			break
		}
		if info.Mode().Perm() != 0o640 {
			t.Fatal("mode")
		}
	}
}

func checkNonWindowsLoopCondition(t *testing.T, infos []fs.FileInfo) {
	for i := 0; runtime.GOOS != "windows" && i < len(infos); i++ {
		if infos[i].Mode().Perm() != 0o700 {
			t.Fatal("mode")
		}
	}
}
