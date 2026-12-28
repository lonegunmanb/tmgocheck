package positive

import "testing"

func TestSubtestTMPDIROnly(t *testing.T) {
	t.Run("child", func(t *testing.T) {
		t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
	})
}

func TestOuterTMPDIRInnerTMPAndTEMP(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
	t.Run("child", func(t *testing.T) {
		t.Setenv("TMP", t.TempDir())
		t.Setenv("TEMP", t.TempDir())
	})
}

func TestOuterTMPAndTEMPInnerTMPDIR(t *testing.T) {
	t.Setenv("TMP", t.TempDir())
	t.Setenv("TEMP", t.TempDir())
	t.Run("child", func(t *testing.T) {
		t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
	})
}

func TestNestedFuncLiteralTMPDIR(t *testing.T) {
	func() {
		t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
	}()
}

func TestMultipleTMPDIRCalls(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}
