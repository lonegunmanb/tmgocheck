// +build !windows

package negative

import "testing"

func TestTaggedLegacyNotWindows(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
