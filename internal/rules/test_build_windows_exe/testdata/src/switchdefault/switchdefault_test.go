package switchdefault

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

func TestUnresolvedCaseDefaultReachable(t *testing.T) {
	platform := runtime.GOOS
	switch platform {
	case os.Getenv("SKIP_FIXTURE_GOOS"):
		t.Skip("configured skip")
	default:
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	}
}

func TestTaglessConditionalCaseDefaultReachable(t *testing.T) {
	switch {
	case runtime.GOOS == "windows" && testing.Short():
		t.Skip("skip slow windows build")
	default:
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	}
}

func TestGuaranteedWindowsCaseDefaultUnreachable(t *testing.T) {
	switch runtime.GOOS {
	case "windows":
		t.Skip("windows uses app.exe")
	default:
		_ = exec.Command("go", "build", "-o", "app")
	}
}

func TestTaglessGuaranteedWindowsCaseDefaultUnreachable(t *testing.T) {
	switch {
	case runtime.GOOS == "windows":
		t.Skip("windows uses app.exe")
	default:
		_ = exec.Command("go", "build", "-o", "app")
	}
}

func TestWindowsCaseFallthroughDefaultReachable(t *testing.T) {
	switch runtime.GOOS {
	case "windows":
		fallthrough
	default:
		_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
	}
}
