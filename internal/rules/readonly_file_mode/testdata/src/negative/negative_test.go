package negative

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafeModes(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), nil, 0o600)
	_ = os.WriteFile(filepath.Join(dir, "b.txt"), nil, 0o644)
	_ = os.Chmod(filepath.Join(dir, "a.txt"), 0o644)
	f, err := os.OpenFile(filepath.Join(dir, "c.txt"), os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		_ = f.Chmod(0o600)
	}
	_, _ = os.OpenFile(filepath.Join(dir, "d.txt"), os.O_RDONLY, 0)
}
