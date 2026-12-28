package positive

import "os"

func init() {
	_ = os.Setenv("TMPDIR", "tmpdir") // want `TMPDIR is set without TMP and TEMP in this function`
}

var _ = func() string {
	_ = os.Setenv("TMPDIR", "tmpdir") // want `TMPDIR is set without TMP and TEMP in this function`
	return ""
}()
