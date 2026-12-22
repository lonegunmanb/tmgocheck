//go:build unix

package negative

import (
	"os/exec"
	"testing"
)

func TestGoBuildTaggedUnix(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
