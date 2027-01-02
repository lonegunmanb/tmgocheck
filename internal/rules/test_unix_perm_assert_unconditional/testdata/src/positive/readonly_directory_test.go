package positive

import (
	"os"
	"testing"
)

func TestReadOnlyDirectoryModes(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o555 {
		t.Fatal("wanted a read-only directory")
	}
	if info.Mode().Perm() == 0o500 { // want `fine-grained Unix permission 0o500`
		t.Fatal("owner only")
	}
}
