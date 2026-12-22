package negative

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const (
	exeExtension = "exe"
	emptySubdir  = ""
	archiveMode  = "archive"
)

func TestMkdirTempSafeDirs(t *testing.T) {
	_, _ = os.MkdirTemp("", "pattern")
	_, _ = os.MkdirTemp(t.TempDir(), "pattern")
	_, _ = os.MkdirTemp(os.TempDir(), "pattern")
	_, _ = os.MkdirTemp("/tmp", "pattern")
	_, _ = os.MkdirTemp(filepath.Join(t.TempDir(), "child"), "pattern")
	_, _ = os.MkdirTemp(filepath.Join(os.TempDir(), "child"), "pattern")
	_, _ = os.MkdirTemp(filepath.Join("/tmp", "child"), "pattern")

	base := t.TempDir()
	_, _ = os.MkdirTemp(base, "pattern")
	_, _ = os.MkdirTemp(filepath.Join(base, "child"), "pattern")
}

func TestMkdirTempUnknownOrAbsoluteConcatPrefixes(t *testing.T) {
	prefix := "./testdata/"
	_, _ = os.MkdirTemp(prefix+t.Name(), "pattern")
	_, _ = os.MkdirTemp(t.Name()+"/testdata", "pattern")
	_, _ = os.MkdirTemp(""+t.Name(), "pattern")
	_, _ = os.MkdirTemp("/tmp/"+t.Name(), "pattern")
	_, _ = os.MkdirTemp(filepath.Join("/tmp/"+t.Name(), "child"), "pattern")
}

func TestGoBuildDirectoryOutputs(t *testing.T) {
	_ = exec.Command("go", "build", "-o", ".")
	_ = exec.Command("go", "build", "-o", "..")
	_ = exec.Command("go", "build", "-o", "./")
	_ = exec.Command("go", "build", "-o", "bin/")
	_ = exec.Command("go", "build", "-o", `bin\`)
	_ = exec.Command("go", "build", "-o", t.TempDir()+"/")
	_ = exec.Command("go", "build", "-o", t.TempDir()+`\`)
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "."))
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), ""))
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), emptySubdir))
	_ = exec.Command("go", "build", "-o=.")
	_ = exec.Command("go", "build", "-o="+t.TempDir()+"/")
	_ = exec.Command("go", "build", "-o="+filepath.Join(t.TempDir(), "."))
}

func TestGoBuildSplitExeSuffix(t *testing.T) {
	_ = exec.Command("go", "build", "-o", t.TempDir()+"/demo"+"."+exeExtension)
	_ = exec.Command("go", "build", "-o="+t.TempDir()+"/demo"+"."+exeExtension)
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), t.Name()+"."+exeExtension))
	_ = exec.Command("go", "build", "-o="+filepath.Join(t.TempDir(), t.Name()+"."+exeExtension))
}

func TestGoBuildEmptyOutputOverride(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "demo", "-o=", "./cmd/demo")
	_ = exec.Command("go", "build", "-o", "demo", "--o=", "./cmd/demo")
	_ = exec.Command("go", "build", "-o", "demo", "-o", "", "./cmd/demo")
	_ = exec.Command("go", "build", "-o", "demo", "-o", emptySubdir, "./cmd/demo")
}

func TestGoBuildNonExecutableBuildModes(t *testing.T) {
	ctx := context.Background()
	_ = exec.Command("go", "build", "-buildmode=archive", "-o", filepath.Join(t.TempDir(), "fixture.a"), "./lib")
	_ = exec.Command("go", "build", "-buildmode", "archive", "-o", "fixture.a", "./lib")
	_ = exec.CommandContext(ctx, "go", "build", "--buildmode=archive", "-o=fixture.a", "./lib")
	_ = exec.Command("go", "build", "-buildmode="+archiveMode, "-o", filepath.Join(t.TempDir(), "fixture.a"), "./lib")
	_ = exec.Command("go", "build", "-buildmode=c-archive", "-o", filepath.Join(t.TempDir(), "fixture.a"), "./lib")
	_ = exec.Command("go", "build", "-buildmode=c-shared", "-o", filepath.Join(t.TempDir(), "fixture.dll"), "./lib")
	_ = exec.Command("go", "build", "-buildmode=plugin", "-o", filepath.Join(t.TempDir(), "plugin.so"), "./lib")
	_ = exec.Command("go", "build", "-buildmode=shared", "-o", filepath.Join(t.TempDir(), "libfoo.so"), "./lib")
}

func TestGoBuildShortCircuitGuards(t *testing.T) {
	if runtime.GOOS != "windows" && exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo").Run() != nil {
		t.Fatal("fixture build failed")
	}
	if runtime.GOOS == "linux" && exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo").Run() != nil {
		t.Fatal("fixture build failed")
	}
	if runtime.GOOS == "windows" || exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo").Run() != nil {
		t.Fatal("fixture build failed")
	}
	if !(runtime.GOOS == "windows") && exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo").Run() != nil {
		t.Fatal("fixture build failed")
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo").Run() != nil {
		t.Fatal("fixture build failed")
	}
}

func TestGoBuildOutputWithExe(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "bin/app.exe")
	_ = exec.Command("go", "build", "-o", "bin/app.EXE")
	_ = exec.Command("go", "build", "-o=bin/app.exe")
	_ = exec.Command("go", "build", "-o", filepath.Join("bin", "app.exe"))
	_ = exec.Command("go", "build", "-o", "bin/app"+".exe")

	name := "app"
	_ = exec.Command("go", "build", "-o", filepath.Join("bin", name+".exe"))

	ctx := context.Background()
	_ = exec.CommandContext(ctx, "go", "build", "-o", "bin/app.exe")
}

func TestGoBuildDynamicOrUnrelated(t *testing.T) {
	out := filepath.Join(t.TempDir(), "app")
	_ = exec.Command("go", "build", "-o", out)
	_ = exec.Command("go", "build", "-o", filepath.Join("bin", t.Name()))
	_ = exec.Command("go", "build", "-o", "bin/"+t.Name())
	_ = exec.Command("go", "build", "-o="+out)
	_ = exec.Command("go", "build", "-o="+t.TempDir())
	_ = exec.Command("go", "build", "-o=bin/"+t.Name())
	_ = exec.Command("go", "build", "-o="+filepath.Join(t.TempDir(), "app.exe"))
	_ = exec.Command("go", "build", "-o="+t.TempDir()+"/app"+".exe")
	_ = exec.Command("go", "build")
	_ = exec.Command("go", "test", "./...")
	_ = exec.Command("gofmt", "-o", "bin/app")
}

func TestGoBuildWindowsSafeBranches(t *testing.T) {
	if runtime.GOOS == "windows" {
		_ = exec.Command("go", "build", "-o", "app.exe")
	} else {
		_ = exec.Command("go", "build", "-o", "app")
	}

	if runtime.GOOS != "windows" {
		_ = exec.Command("go", "build", "-o", "app")
	} else {
		_ = exec.Command("go", "build", "-o", "app.exe")
	}

	if runtime.GOOS == "linux" {
		_ = exec.Command("go", "build", "-o", "app")
	}
}

func TestGoBuildWindowsGuards(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows builds use the .exe suffix path")
	}
	_ = exec.Command("go", "build", "-o", "app")
}

func TestGoBuildWindowsReturnGuard(t *testing.T) {
	if runtime.GOOS == "windows" {
		return
	}
	_ = exec.Command("go", "build", "-o", "app")
}

func TestGoBuildGoosSwitch(t *testing.T) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("go", "build", "-o", "app.exe")
	default:
		_ = exec.Command("go", "build", "-o", "app")
	}

	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("go", "build", "-o", "app.exe")
	case "linux":
		_ = exec.Command("go", "build", "-o", "app")
	}

	switch {
	case runtime.GOOS == "windows":
		_ = exec.Command("go", "build", "-o", "app.exe")
	default:
		_ = exec.Command("go", "build", "-o", "app")
	}
}

func TestGoBuildTaglessSwitchOSFirst(t *testing.T) {
	switch {
	case testing.Short():
		return
	case runtime.GOOS != "windows" && exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "demo"), "./cmd/demo").Run() != nil:
		t.Fatal("fixture build failed")
	}
}
