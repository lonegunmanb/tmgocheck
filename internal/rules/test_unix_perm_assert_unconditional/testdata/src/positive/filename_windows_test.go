package positive

import (
	"os"
	"testing"
)

func TestFilenameWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}
}
