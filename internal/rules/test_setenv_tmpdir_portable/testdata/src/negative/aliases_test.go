package negative

import (
	myos "os"
	mytesting "testing"
)

func aliasedOSAllThree(dir string) {
	_ = myos.Setenv("TMPDIR", dir)
	_ = myos.Setenv("TMP", dir)
	_ = myos.Setenv("TEMP", dir)
}

func aliasedTestingTBAllThree(tb mytesting.TB, dir string) {
	tb.Setenv("TMPDIR", dir)
	tb.Setenv("TMP", dir)
	tb.Setenv("TEMP", dir)
}
