//go:build unix

package negative

import (
	"os/exec"
	"testing"
)

func TestTaggedUnixStrippedEnv(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=bar"}
}
