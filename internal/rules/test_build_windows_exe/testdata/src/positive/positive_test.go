package positive

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const (
	outputBinary = "bin/app"
	emptySubdir  = ""
)

func TestGoBuildLiteralOutput(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "bin/app")                                // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-trimpath", "-o", "bin/app", "./cmd/app")      // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", outputBinary)                             // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o=bin/app")                                   // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "--o", "bin/app")                               // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "--o=bin/app")                                  // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", "app"+".bin")                             // want `go build -o "app\.bin" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-buildmode=exe", "-o", "bin/app", "./cmd/app") // want `go build -o "bin/app" is missing the \.exe suffix`
}

func TestGoBuildCommandContext(t *testing.T) {
	ctx := context.Background()
	_ = exec.CommandContext(ctx, "go", "build", "-o", "bin/app") // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.CommandContext(ctx, "go", "build", "-o=bin/app")    // want `go build -o "bin/app" is missing the \.exe suffix`
}

func TestGoBuildJoinOutput(t *testing.T) {
	_ = exec.Command("go", "build", "-o", filepath.Join("bin", "app"))                    // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "bin", "app"))       // want `go build -o "app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "app", emptySubdir)) // want `go build -o "app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "app", ""))          // want `go build -o "app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o="+filepath.Join(t.TempDir(), "app"))              // want `go build -o "app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o="+t.TempDir()+"/app")                             // want `go build -o path is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "app"+".bin"))       // want `go build -o "app\.bin" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "app", "."))         // want `go build -o "app" is missing the \.exe suffix`
}

func TestGoBuildInsideClosure(t *testing.T) {
	fn := func() {
		_ = exec.Command("go", "build", "-o", "bin/app") // want `go build -o "bin/app" is missing the \.exe suffix`
	}
	fn()
}

func TestGoBuildNoGOOSBranch(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "bin/app") // want `go build -o "bin/app" is missing the \.exe suffix`
}

func TestGoBuildWithUnrelatedGOOSHelper(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "bin/app") // want `go build -o "bin/app" is missing the \.exe suffix`
}

func helperBranchesOnGOOS() bool {
	if runtime.GOOS == "windows" {
		return true
	}
	return false
}
