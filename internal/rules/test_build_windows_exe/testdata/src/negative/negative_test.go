package negative

import (
	"context"
	"os/exec"
	"path/filepath"
	rt "runtime"
	"testing"
)

const (
	exeExtension = "exe"
	emptySubdir  = ""
	archiveMode  = "archive"
)

func TestGoBuildExeOutput(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "bin/app.exe")
	_ = exec.Command("go", "build", "-o", "bin/app.EXE")
	_ = exec.Command("go", "build", "-o=bin/app.exe")
	_ = exec.Command("go", "build", "-o", filepath.Join("bin", "app.exe"))
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "app.exe"))
	_ = exec.Command("go", "build", "-o", "bin/app"+".exe")
	_ = exec.Command("go", "build", "-o", "bin/app"+"."+exeExtension)
	name := "app"
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), name+".exe"))
	ctx := context.Background()
	_ = exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(t.TempDir(), "app.exe"))
	_ = exec.CommandContext(ctx, "go", "build", "-o="+filepath.Join(t.TempDir(), "app.exe"))
}

func TestGoBuildDynamicOutput(t *testing.T) {
	out := filepath.Join(t.TempDir(), t.Name())
	_ = exec.Command("go", "build", "-o", out)
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), t.Name()))
	_ = exec.Command("go", "build", "-o", "bin/"+t.Name())
	_ = exec.Command("go", "build", "-o="+out)
	_ = exec.Command("go", "build", "-o="+filepath.Join(t.TempDir(), t.Name()))
	_ = exec.Command("go", "build", "-o="+t.TempDir())
	name := t.Name()
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), name))
}

func TestGoBuildMutableOutputLocal(t *testing.T) {
	out := filepath.Join(t.TempDir(), "app")
	out = filepath.Join(t.TempDir(), t.Name())
	_ = exec.Command("go", "build", "-o", out)
	_ = exec.Command("go", "build", "-o="+out)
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
}

func TestGoBuildEmptyOutputOverride(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app", "-o=", "./cmd/app")
	_ = exec.Command("go", "build", "-o", "app", "--o=", "./cmd/app")
	_ = exec.Command("go", "build", "-o", "app", "-o", "", "./cmd/app")
	_ = exec.Command("go", "build", "-o", "app", "-o", emptySubdir, "./cmd/app")
	_ = exec.Command("go", "build", "-o", "app", "-o", "app.exe", "./cmd/app")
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

func TestGoBuildUnrelatedCommands(t *testing.T) {
	_ = exec.Command("go", "build")
	_ = exec.Command("go", "test", "-o", "bin/app")
	_ = exec.Command("go", "vet", "-o", "bin/app")
	_ = exec.Command("gofmt", "-o", "bin/app")
	_ = exec.Command("go", "build", "./cmd/app")
}

func TestGoBuildWindowsBranchSafe(t *testing.T) {
	if rt.GOOS == "windows" {
		_ = exec.Command("go", "build", "-o", "app.exe")
	} else {
		_ = exec.Command("go", "build", "-o", "app")
	}

	if rt.GOOS != "windows" {
		_ = exec.Command("go", "build", "-o", "app")
	} else {
		_ = exec.Command("go", "build", "-o", "app.exe")
	}
}

func TestGoBuildWindowsSwitchSafe(t *testing.T) {
	switch rt.GOOS {
	case "windows":
		_ = exec.Command("go", "build", "-o", "app.exe")
	default:
		_ = exec.Command("go", "build", "-o", "app")
	}

	switch {
	case rt.GOOS == "windows":
		_ = exec.Command("go", "build", "-o", "app.exe")
	default:
		_ = exec.Command("go", "build", "-o", "app")
	}
}

func TestGoBuildClosureInWindowsBranch(t *testing.T) {
	if rt.GOOS == "windows" {
		t.Run("windows", func(t *testing.T) {
			_ = exec.Command("go", "build", "-o", "app.exe")
		})
	} else {
		t.Run("other", func(t *testing.T) {
			_ = exec.Command("go", "build", "-o", "app")
		})
	}
}

func TestGoBuildWindowsInitGuard(t *testing.T) {
	if goos := rt.GOOS; goos == "windows" {
		_ = exec.Command("go", "build", "-o", "app.exe")
	} else {
		_ = exec.Command("go", "build", "-o", "app")
	}
}

func TestGoBuildWindowsSkipGuard(t *testing.T) {
	if rt.GOOS == "windows" {
		t.Skip("windows uses app.exe")
	}
	_ = exec.Command("go", "build", "-o", "app")
}

func TestGoBuildNonWindowsBuildTaggedHelper(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "bin/app.exe")
}
