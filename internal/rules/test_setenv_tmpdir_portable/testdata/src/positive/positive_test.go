package positive

import (
	"os"
	"testing"
)

func TestTMPDIROnly(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}

func TestTMPDIRWithTMPOnly(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TEMP in this function`
	t.Setenv("TMP", t.TempDir())
}

func TestTMPDIRWithTEMPOnly(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP in this function`
	t.Setenv("TEMP", t.TempDir())
}

func TestOSSetenvTMPDIROnly(t *testing.T) {
	_ = os.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}

func TestOSSetenvTMPDIRWithTMPOnly(t *testing.T) {
	_ = os.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TEMP in this function`
	_ = os.Setenv("TMP", t.TempDir())
}

func TestOSSetenvTMPDIRWithTEMPOnly(t *testing.T) {
	_ = os.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP in this function`
	_ = os.Setenv("TEMP", t.TempDir())
}

func TestMixedSetenvTMPOnly(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TEMP in this function`
	_ = os.Setenv("TMP", t.TempDir())
}

func TestMixedOSSetenvTEMPOnly(t *testing.T) {
	_ = os.Setenv("TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP in this function`
	t.Setenv("TEMP", t.TempDir())
}

func BenchmarkTMPDIROnly(b *testing.B) {
	b.Setenv("TMPDIR", b.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}

func FuzzTMPDIROnly(f *testing.F) {
	f.Setenv("TMPDIR", f.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
	f.Fuzz(func(t *testing.T, _ []byte) {})
}

func tmpdirViaTB(tb testing.TB) {
	tb.Setenv("TMPDIR", tb.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}

func tmpdirMethodExpressions(t *testing.T, b *testing.B, f *testing.F, tb testing.TB) {
	(*testing.T).Setenv(t, "TMPDIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
	(*testing.B).Setenv(b, "TMPDIR", b.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
	(*testing.F).Setenv(f, "TMPDIR", f.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
	testing.TB.Setenv(tb, "TMPDIR", tb.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
}

func tmpdirConstantKeys(t *testing.T) {
	const tmpdirKey = "TMPDIR"
	t.Setenv(tmpdirKey, t.TempDir())   // want `TMPDIR is set without TMP and TEMP in this function`
	t.Setenv("TMP"+"DIR", t.TempDir()) // want `TMPDIR is set without TMP and TEMP in this function`
	t.Setenv(("TMPDIR"), t.TempDir())  // want `TMPDIR is set without TMP and TEMP in this function`
}
