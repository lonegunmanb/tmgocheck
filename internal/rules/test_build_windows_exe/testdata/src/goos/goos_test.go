package goos

import (
	"os/exec"
	"runtime"
	"testing"
)

func TestWindowsComparisonArms(t *testing.T) {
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

func TestWindowsLoggingThenBuild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Log("windows configuration")
	}
	_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
}

func TestConditionalSkipSubtest(t *testing.T) {
	if runtime.GOOS == "windows" && testing.Short() {
		t.Skip("skip slow windows build")
	}
	t.Run("build", func(t *testing.T) {
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	})
}

func TestDirectWindowsSkip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows uses app.exe")
	}
	_ = exec.Command("go", "build", "-o", "app")
}

func TestAliasedWindowsSkip(t *testing.T) {
	onWindows := runtime.GOOS == "windows"
	if onWindows {
		t.Skip("windows uses app.exe")
	}
	_ = exec.Command("go", "build", "-o", "app")
}

func TestAliasedWindowsBranch(t *testing.T) {
	onWindows := runtime.GOOS == "windows"
	if onWindows {
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	} else {
		_ = exec.Command("go", "build", "-o", "app")
	}
}

func TestMutableAliasDoesNotSuppress(t *testing.T) {
	onWindows := runtime.GOOS == "windows"
	onWindows = false
	if onWindows {
		t.Skip("not actually skipped on windows")
	}
	_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
}

func TestGoosAliasComparison(t *testing.T) {
	goos := runtime.GOOS
	if goos == "windows" {
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	} else {
		_ = exec.Command("go", "build", "-o", "app")
	}
}

func TestNestedConditionalSkipDoesNotSuppress(t *testing.T) {
	if runtime.GOOS == "windows" {
		if testing.Short() {
			t.Skip("only skipped in short mode")
		}
	}
	_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
}

func TestFatalOnWindowsThenBuild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Fatal("windows uses app.exe")
	}
	_ = exec.Command("go", "build", "-o", "app")
}

func TestEarlyReturnOnWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		return
	}
	_ = exec.Command("go", "build", "-o", "app")
}

func TestSwitchSkipOnWindows(t *testing.T) {
	switch runtime.GOOS {
	case "windows":
		t.Skip("windows uses app.exe")
	}
	_ = exec.Command("go", "build", "-o", "app")
}
