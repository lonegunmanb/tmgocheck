//go:build !windows
// +build !windows

package negative

import (
	"os/exec"
	"testing"
)

func TestGoBuildTaggedNotWindows(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
