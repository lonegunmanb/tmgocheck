// +build windows linux

package positive

import "testing"

func TestTaggedLegacyWindowsLinux(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}
