package allowed

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func allowedHelper(t *testing.T) {
	_, _ = os.MkdirTemp("other", "pattern")
	_ = exec.Command("go", "build", "-o", "app")
}

func TestAllowedConfiguration(t *testing.T) {
	_, _ = os.MkdirTemp("testdata", "pattern")
	_, _ = os.MkdirTemp(filepath.Join("testdata", t.Name()), "pattern")
	_, _ = os.MkdirTemp("./testdata/"+t.Name(), "pattern")
	allowedHelper(t)
}
