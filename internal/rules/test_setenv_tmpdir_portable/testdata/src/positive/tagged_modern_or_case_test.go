//go:build windows || linux
// +build linux

package positive

import "testing"

func TestTaggedModernWindowsOrLinuxStaleLegacy(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}
