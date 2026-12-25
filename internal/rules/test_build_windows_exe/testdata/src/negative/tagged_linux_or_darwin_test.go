//go:build linux || darwin

package negative

import (
	"os/exec"
	"testing"
)

func TestGoBuildLinuxOrDarwinTag(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
