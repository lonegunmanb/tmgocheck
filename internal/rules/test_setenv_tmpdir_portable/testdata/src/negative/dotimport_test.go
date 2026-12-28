package negative

import . "os"

func dotImportedAllThree(dir string) {
	_ = Setenv("TMPDIR", dir)
	_ = Setenv("TMP", dir)
	_ = Setenv("TEMP", dir)
}

func shadowedDotImport(dir string) {
	Setenv := func(string, string) error { return nil }
	_ = Setenv("TMPDIR", dir)
}
