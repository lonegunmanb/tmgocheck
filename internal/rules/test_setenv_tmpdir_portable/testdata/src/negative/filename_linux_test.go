package negative

import "testing"

func TestFilenameLinux(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
