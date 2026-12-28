package negative

import "testing"

type embeddedT struct {
	*testing.T
}

func (e *embeddedT) setAllThree(dir string) {
	e.Setenv("TMPDIR", dir)
	e.Setenv("TMP", dir)
	e.Setenv("TEMP", dir)
}

type embeddedTB interface {
	testing.TB
}

func embeddedTBAllThree(tb embeddedTB, dir string) {
	tb.Setenv("TMPDIR", dir)
	tb.Setenv("TMP", dir)
	tb.Setenv("TEMP", dir)
}

func genericAllThree[T testing.TB](t T, dir string) {
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
}
