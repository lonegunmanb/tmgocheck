package nontest

import "os/exec"

func NotATest() {
	_ = exec.Command("go", "build", "-o", "app")
}
