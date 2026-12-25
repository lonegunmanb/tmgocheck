//go:build linux

package negative

import (
	"os/exec"
	"testing"
)

func TestGoBuildLinuxTag(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
