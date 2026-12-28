package negative

import (
	"os"
	"testing"
)

func TestAllThreeWithT(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
}

func TestAllThreeWithOS(t *testing.T) {
	dir := t.TempDir()
	_ = os.Setenv("TMPDIR", dir)
	_ = os.Setenv("TMP", dir)
	_ = os.Setenv("TEMP", dir)
}

func TestMixedSetenvAndOS(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	_ = os.Setenv("TMP", dir)
	_ = os.Setenv("TEMP", dir)
}

func TestOrderIndependent(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	t.Setenv("TMPDIR", dir)
}

func TestTMPAndTEMPOnly(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
}

func TestUnrelatedEnv(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GOCACHE", t.TempDir())
	_ = os.Setenv("XDG_CACHE_HOME", t.TempDir())
}

func dynamicKey(t *testing.T, key string) {
	t.Setenv(key, t.TempDir())
	_ = os.Setenv(key, t.TempDir())
}

func dynamicKeyWithTMPAndTEMP(t *testing.T, key string) {
	dir := t.TempDir()
	t.Setenv(key, dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
}

type fakeOS struct{}

func (fakeOS) Setenv(string, string) error {
	return nil
}

func shadowedOSPackage(dir string) {
	os := fakeOS{}
	_ = os.Setenv("TMPDIR", dir)
}

type fakeTesting struct{}

func (fakeTesting) Setenv(string, string) {}

func customTypeSetenv(dir string) {
	t := fakeTesting{}
	t.Setenv("TMPDIR", dir)
}

func TestConstantKeysAllThree(t *testing.T) {
	const (
		tmpdirKey = "TMPDIR"
		tmpKey    = "TMP"
		tempKey   = "TEMP"
	)
	dir := t.TempDir()
	t.Setenv(tmpdirKey, dir)
	t.Setenv(tmpKey, dir)
	t.Setenv(tempKey, dir)
}

func TestMultipleTMPDIRWithAllThree(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
}

func TestTMPDIRWithTMPAndTEMPInBranch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	if t.Name() != "" {
		t.Setenv("TMP", dir)
		t.Setenv("TEMP", dir)
	}
}

func TestEmptyValues(t *testing.T) {
	t.Setenv("TMPDIR", "")
	t.Setenv("TMP", "")
	t.Setenv("TEMP", "")
}

func BenchmarkAllThree(b *testing.B) {
	dir := b.TempDir()
	b.Setenv("TMPDIR", dir)
	b.Setenv("TMP", dir)
	b.Setenv("TEMP", dir)
}

func FuzzAllThree(f *testing.F) {
	dir := f.TempDir()
	f.Setenv("TMPDIR", dir)
	f.Setenv("TMP", dir)
	f.Setenv("TEMP", dir)
	f.Fuzz(func(t *testing.T, _ []byte) {})
}

func helperTMPDIRViaTB(tb testing.TB) {
	dir := tb.TempDir()
	tb.Setenv("TMPDIR", dir)
	tb.Setenv("TMP", dir)
	tb.Setenv("TEMP", dir)
}

func helperMethodExpressions(t *testing.T, b *testing.B, f *testing.F, tb testing.TB) {
	dir := t.TempDir()
	(*testing.T).Setenv(t, "TMPDIR", dir)
	(*testing.T).Setenv(t, "TMP", dir)
	(*testing.T).Setenv(t, "TEMP", dir)
	(*testing.B).Setenv(b, "TMPDIR", dir)
	(*testing.B).Setenv(b, "TMP", dir)
	(*testing.B).Setenv(b, "TEMP", dir)
	(*testing.F).Setenv(f, "TMPDIR", dir)
	(*testing.F).Setenv(f, "TMP", dir)
	(*testing.F).Setenv(f, "TEMP", dir)
	testing.TB.Setenv(tb, "TMPDIR", dir)
	testing.TB.Setenv(tb, "TMP", dir)
	testing.TB.Setenv(tb, "TEMP", dir)
}
