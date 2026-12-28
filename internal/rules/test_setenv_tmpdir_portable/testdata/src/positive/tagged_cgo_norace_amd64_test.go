//go:build cgo && !race

package positive

import "testing"

func TestTaggedCgoNoRaceAMD64(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}
