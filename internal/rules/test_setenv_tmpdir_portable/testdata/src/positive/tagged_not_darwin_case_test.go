//go:build !darwin

package positive

import "testing"

func TestTaggedNotDarwin(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}
