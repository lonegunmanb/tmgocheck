package nontest

import (
	"os"
	"os/exec"
)

func NotATest() {
	_, _ = os.MkdirTemp("testdata", "pattern")
	_ = exec.Command("go", "build", "-o", "app")
}
