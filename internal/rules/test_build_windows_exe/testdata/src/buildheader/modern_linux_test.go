//go:build linux

package buildheader

import (
	"os/exec"
	"testing"
)

func TestEffectiveModernLinux(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
