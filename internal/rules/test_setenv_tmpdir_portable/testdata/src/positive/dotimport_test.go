package positive

import . "os"

func dotImportedOSSetenv(dir string) {
	_ = Setenv("TMPDIR", dir) // want `TMPDIR is set without TMP and TEMP in this function`
}
