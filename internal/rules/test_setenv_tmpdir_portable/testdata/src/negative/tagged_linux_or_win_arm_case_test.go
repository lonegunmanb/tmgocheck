//go:build linux || (windows && arm)

package negative

import "testing"

func TestTaggedLinuxOrWindowsArm(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
