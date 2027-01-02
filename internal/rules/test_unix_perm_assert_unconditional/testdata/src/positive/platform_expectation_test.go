package positive

import (
	"io/fs"
	"testing"
)

var expectedFilePerm fs.FileMode = 0o600

func checkPlatformModeExpectation(t *testing.T, info fs.FileInfo) {
	if info.Mode().Perm() != expectedFilePerm {
		t.Fatal("mode")
	}
	want := fs.FileMode(0o640)
	if info.Mode().Perm() != want { // want `fine-grained Unix permission 0o640`
		t.Fatal("mode")
	}
}
