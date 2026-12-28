package negative

import (
	"os/exec"
	"testing"
)

func TestUnixFilenameStrippedEnv(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=bar"}
}
