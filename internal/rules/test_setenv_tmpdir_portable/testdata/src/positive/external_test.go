package positive_test

import "testing"

func TestExternalTMPDIROnly(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}
