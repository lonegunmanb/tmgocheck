package positive

import (
	myos "os"
	myexec "os/exec"
	"testing"
)

func TestPackageAliases(t *testing.T) {
	_, _ = myos.MkdirTemp("testdata", "pattern")       // want `os.MkdirTemp with relative dir "testdata"`
	_ = myexec.Command("go", "build", "-o", "bin/app") // want `go build -o "bin/app" is missing the \.exe suffix`
}
