package positive

import (
	myos "os"
	mytesting "testing"
)

func aliasedOSSetenv(dir string) {
	_ = myos.Setenv("TMPDIR", dir) // want `TMPDIR is set without TMP and TEMP in this function`
}

func aliasedTestingTB(tb mytesting.TB, dir string) {
	tb.Setenv("TMPDIR", dir) // want `TMPDIR is set without TMP and TEMP in this function`
}

func aliasedTestingMethodExpression(t *mytesting.T, dir string) {
	(*mytesting.T).Setenv(t, "TMPDIR", dir) // want `TMPDIR is set without TMP and TEMP in this function`
}
