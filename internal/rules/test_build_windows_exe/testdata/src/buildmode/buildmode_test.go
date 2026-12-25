package buildmode

import (
	"os/exec"
	"testing"
)

func TestBuildModeLocalOverride(t *testing.T) {
	mode := "exe"
	_ = exec.Command("go", "build", "-buildmode=archive", "-buildmode", mode, "-o", "app", "./cmd") // want `go build -o "app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-buildmode=archive", "-buildmode="+mode, "-o", "app", "./cmd") // want `go build -o "app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-buildmode=archive", "-buildmode=exe", "-o", "app", "./cmd")   // want `go build -o "app" is missing the \.exe suffix`
}

func TestFinalArchiveOnLibrary(t *testing.T) {
	mode := "archive"
	_ = exec.Command("go", "build", "-buildmode", "exe", "-buildmode", mode, "-o", "fixture.a", "./lib")
	_ = exec.Command("go", "build", "-buildmode", "exe", "-buildmode="+mode, "-o", "fixture.a", "./lib")
}

func TestUnknownOverrideClearsArchive(t *testing.T) {
	mode := "archive"
	mode = t.Name()
	_ = exec.Command("go", "build", "-buildmode=archive", "-buildmode", mode, "-o", "app", "./cmd") // want `go build -o "app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-buildmode=archive", "-buildmode="+mode, "-o", "app", "./cmd") // want `go build -o "app" is missing the \.exe suffix`
}
