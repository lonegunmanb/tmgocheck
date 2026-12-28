//go:build linux || darwin

package negative

import "testing"

func TestTaggedLinuxOrDarwin(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
