package negative

import "testing"

func TestFilenameDarwin(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
