//go:build linux || windows

package positive

import (
	"os/exec"
	"testing"
)

func TestTaggedLinuxOrWindowsStrippedEnv(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}
