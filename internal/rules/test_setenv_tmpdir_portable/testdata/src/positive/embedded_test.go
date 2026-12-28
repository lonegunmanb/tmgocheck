package positive

import "testing"

type embeddedT struct {
	*testing.T
}

func (e *embeddedT) setTMPDIR(dir string) {
	e.Setenv("TMPDIR", dir) // want `TMPDIR is set without TMP and TEMP in this function`
}

type embeddedTB interface {
	testing.TB
}

func embeddedTBSetTMPDIR(tb embeddedTB, dir string) {
	tb.Setenv("TMPDIR", dir) // want `TMPDIR is set without TMP and TEMP in this function`
}

func genericTMPDIR[T testing.TB](t T, dir string) {
	t.Setenv("TMPDIR", dir) // want `TMPDIR is set without TMP and TEMP in this function`
}
