//go:build !windows

package negative

import "testing"

func TestTaggedNotWindows(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
