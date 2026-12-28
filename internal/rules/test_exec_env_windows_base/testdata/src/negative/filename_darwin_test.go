package negative

import (
	"os/exec"
	"testing"
)

func TestDarwinFilenameStrippedEnv(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=bar"}
}
