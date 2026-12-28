//go:build linux
// +build windows

package negative

import "testing"

func TestTaggedModernLinuxStaleLegacy(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
