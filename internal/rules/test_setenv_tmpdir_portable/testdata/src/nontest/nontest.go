package nontest

import "os"

func setTMPDIR(dir string) {
	_ = os.Setenv("TMPDIR", dir)
}
