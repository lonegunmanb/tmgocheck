package positive

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const testDataDir = "testdata"

const emptySubdir = ""

const dotVariant = "."

func TestMkdirTempRelative(t *testing.T) {
	_, _ = os.MkdirTemp("testdata", "pattern")                             // want `os.MkdirTemp with relative dir "testdata"`
	_, _ = os.MkdirTemp(".", "pattern")                                    // want `os.MkdirTemp with relative dir "\."`
	_, _ = os.MkdirTemp("./testdata", "pattern")                           // want `os.MkdirTemp with relative dir "\./testdata"`
	_, _ = os.MkdirTemp(testDataDir, "pattern")                            // want `os.MkdirTemp with relative dir "testdata"`
	_, _ = os.MkdirTemp(filepath.Join("testdata", "sub"), "p")             // want `os.MkdirTemp with relative dir "testdata/sub"`
	_, _ = os.MkdirTemp(filepath.Join("testdata", t.Name()), "p")          // want `os.MkdirTemp with relative dir "testdata"`
	_, _ = os.MkdirTemp(filepath.Join(".", t.Name()), "p")                 // want `os.MkdirTemp with relative dir "\."`
	_, _ = os.MkdirTemp("./testdata/"+t.Name(), "case-")                   // want `os.MkdirTemp with relative dir "\./testdata/"`
	_, _ = os.MkdirTemp("testdata/"+t.Name()+"/child", "case-")            // want `os.MkdirTemp with relative dir "testdata/"`
	_, _ = os.MkdirTemp(filepath.Join("./testdata/"+t.Name(), "sub"), "p") // want `os.MkdirTemp with relative dir "testdata"`
}

func TestGoBuildOutput(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "bin/app")                                // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-trimpath", "-o", "bin/app", "./...")          // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o=bin/app")                                   // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "--o", "bin/app")                               // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join("bin", "app"))              // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "bin", "app")) // want `go build -o "app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", "app"+".bin")                             // want `go build -o "app\.bin" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o="+filepath.Join(t.TempDir(), "demo"))       // want `go build -o "demo" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "--o="+filepath.Join(t.TempDir(), "demo"))      // want `go build -o "demo" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o="+t.TempDir()+"/demo")                      // want `go build -o path is missing the \.exe suffix`
}

func TestGoBuildJoinWithEmptyTail(t *testing.T) {
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo", emptySubdir)) // want `go build -o "demo" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo", ""))          // want `go build -o "demo" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), emptySubdir, "demo")) // want `go build -o "demo" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o="+filepath.Join(t.TempDir(), "demo", emptySubdir)) // want `go build -o "demo" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o="+filepath.Join(t.TempDir(), emptySubdir, "demo")) // want `go build -o "demo" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo", dotVariant))  // want `go build -o "demo" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo", "."))         // want `go build -o "demo" is missing the \.exe suffix`
}

func TestGoBuildExecutableBuildModes(t *testing.T) {
	_ = exec.Command("go", "build", "-buildmode=exe", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo")                       // want `go build -o "demo" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-buildmode", "pie", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo")                    // want `go build -o "demo" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-buildmode=archive", "-buildmode=exe", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo") // want `go build -o "demo" is missing the \.exe suffix`
}

func TestGoBuildShortCircuitWindowsReachable(t *testing.T) {
	if runtime.GOOS == "windows" && exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo").Run() != nil { // want `go build -o "demo" is missing the \.exe suffix`
		t.Fatal("fixture build failed")
	}
	if runtime.GOOS != "windows" || exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo").Run() != nil { // want `go build -o "demo" is missing the \.exe suffix`
		t.Fatal("fixture build failed")
	}
	if exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo").Run() != nil && runtime.GOOS != "windows" { // want `go build -o "demo" is missing the \.exe suffix`
		t.Fatal("fixture build failed")
	}
}

func TestGoBuildContextAndAlias(t *testing.T) {
	ctx := context.Background()
	_ = exec.CommandContext(ctx, "go", "build", "-o", "bin/app")                          // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.CommandContext(ctx, "go", "build", "-o="+filepath.Join(t.TempDir(), "demo")) // want `go build -o "demo" is missing the \.exe suffix`
}

func TestGoBuildWindowsBranchWithoutExe(t *testing.T) {
	if runtime.GOOS == "windows" {
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	} else {
		_ = exec.Command("go", "build", "-o", "app")
	}

	if runtime.GOOS != "windows" {
		_ = exec.Command("go", "build", "-o", "app")
	} else {
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	}
}

func TestGoBuildSwitchWindowsCase(t *testing.T) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	case "linux":
		_ = exec.Command("go", "build", "-o", "app")
	}

	switch {
	case runtime.GOOS == "windows":
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	case runtime.GOOS == "linux":
		_ = exec.Command("go", "build", "-o", "app")
	}
}

func TestGoBuildTaglessSwitchCaseExpression(t *testing.T) {
	switch {
	case testing.Short():
		return
	case exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo").Run() != nil && runtime.GOOS != "windows": // want `go build -o "demo" is missing the \.exe suffix`
		t.Fatal("fixture build failed")
	}
}

func TestGoBuildAfterWrongGuard(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("not windows")
	}
	_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
}

func TestGoBuildAfterWindowsReturn(t *testing.T) {
	if runtime.GOOS != "windows" {
		return
	}
	_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
}
