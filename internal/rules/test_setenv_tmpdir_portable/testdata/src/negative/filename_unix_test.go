package negative

import "testing"

func TestFilenameUnix(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
