package negative

import "testing"

func TestFilenameAMD64Linux(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
