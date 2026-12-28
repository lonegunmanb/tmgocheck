package negative_test

import (
	"os"
	"os/exec"
	"testing"
)

func TestExternalSafeEnv(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = os.Environ()
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp"}
}
