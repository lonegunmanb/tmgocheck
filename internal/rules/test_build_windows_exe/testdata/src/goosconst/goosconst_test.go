package goosconst

import (
	"os/exec"
	"runtime"
	"testing"
)

const onWindows = runtime.GOOS == "windows"

func TestPackageConstWindowsBranch(t *testing.T) {
	if onWindows {
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	} else {
		_ = exec.Command("go", "build", "-o", "app.exe")
	}
}

func TestPackageConstLocalAlias(t *testing.T) {
	localOnWindows := onWindows
	if localOnWindows {
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	} else {
		_ = exec.Command("go", "build", "-o", "app.exe")
	}
}

func TestPackageConstWindowsSkip(t *testing.T) {
	if onWindows {
		t.Skip("windows uses app.exe")
	}
	_ = exec.Command("go", "build", "-o", "app")
}

const platform = runtime.GOOS

func TestPackageConstGoosComparison(t *testing.T) {
	if platform == "windows" {
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	} else {
		_ = exec.Command("go", "build", "-o", "app.exe")
	}
}

func TestPackageConstGoosSwitch(t *testing.T) {
	switch platform {
	case "windows":
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	default:
		_ = exec.Command("go", "build", "-o", "app.exe")
	}
}

func TestPackageConstGoosSwitchDefaultUnreachable(t *testing.T) {
	switch platform {
	case "windows":
		t.Skip("windows uses app.exe")
	default:
		_ = exec.Command("go", "build", "-o", "app")
	}
}
