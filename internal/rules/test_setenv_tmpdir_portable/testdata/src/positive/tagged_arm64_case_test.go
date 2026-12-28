//go:build linux || (windows && arm64)

package positive

import "testing"

func TestTaggedLinuxOrWindowsArm64(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}
