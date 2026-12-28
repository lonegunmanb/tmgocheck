//go:build linux || windows

package positive

import "testing"

func TestTaggedLinuxOrWindows(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}
