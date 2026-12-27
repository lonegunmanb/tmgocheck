package positive

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadOnlyModeViolations(t *testing.T) {
	_ = os.WriteFile(filepath.Join(t.TempDir(), "a.txt"), nil, 0o444) // want `read-only file mode 0o444 passed to os\.WriteFile`
	f, err := os.OpenFile(filepath.Join(t.TempDir(), "b.txt"), os.O_CREATE|os.O_WRONLY, 0o400) // want `read-only file mode 0o400 passed to os\.OpenFile`
	if err == nil {
		_ = f.Chmod(0o555) // want `read-only file mode 0o555 passed to \(\*os\.File\)\.Chmod`
	}
}
