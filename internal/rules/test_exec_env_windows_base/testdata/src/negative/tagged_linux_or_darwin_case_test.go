//go:build linux || darwin

package negative

import (
	"os/exec"
	"testing"
)

func TestTaggedLinuxOrDarwinStrippedEnv(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=bar"}
}
