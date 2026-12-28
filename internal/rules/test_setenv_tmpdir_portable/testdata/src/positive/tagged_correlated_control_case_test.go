//go:build linux || integration

package positive

import "testing"

func TestTaggedCorrelatedControl(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}
