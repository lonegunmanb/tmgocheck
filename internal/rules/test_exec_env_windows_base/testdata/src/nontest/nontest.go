package nontest

import "os/exec"

func strippedEnv() {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=bar"}
}
