//go:build unix

package negative

import (
	"os/exec"
	"testing"
)

func TestGoBuildUnixTag(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
