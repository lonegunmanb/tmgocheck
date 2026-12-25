package negative

import (
	"os/exec"
	"testing"
)

func TestGoBuildLinuxFilename(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
