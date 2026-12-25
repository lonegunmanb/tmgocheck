package positive

import (
	"context"
	myexec "os/exec"
	myfilepath "path/filepath"
	"testing"
)

func TestAliasedPackages(t *testing.T) {
	_ = myexec.Command("go", "build", "-o", "bin/app")                                                  // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = myexec.CommandContext(context.Background(), "go", "build", "-o", myfilepath.Join("bin", "app")) // want `go build -o "bin/app" is missing the \.exe suffix`
}
