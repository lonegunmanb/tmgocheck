//go:build !windows

package negative

import (
	"os/exec"
	"testing"
)

func TestTaggedNotWindowsStrippedEnv(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=bar"}
}
