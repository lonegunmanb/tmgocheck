package positive

import (
	"os"
	"os/exec"
	"testing"
)

func TestImplicitLinuxFilenameConstraint(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "demo", "./cmd/demo")
	_, _ = os.MkdirTemp("testdata", "case-") // want `os.MkdirTemp with relative dir "testdata"`
}
