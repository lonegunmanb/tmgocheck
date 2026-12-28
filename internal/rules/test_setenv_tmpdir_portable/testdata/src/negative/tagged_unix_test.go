//go:build unix

package negative

import "testing"

func TestTaggedUnix(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
