// +build !windows

package buildheader

import (
	"os/exec"
	"testing"
)

func TestSeparatedLegacyExcludesWindows(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
