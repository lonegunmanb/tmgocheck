//go:build linux

package negative

import "testing"

func TestTaggedLinux(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
