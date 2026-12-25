package outputlocals

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestImmutableJoinOutputLocal(t *testing.T) {
	out := filepath.Join(t.TempDir(), "tool")
	_ = exec.Command("go", "build", "-o", out, "./cmd")  // want `go build -o "tool" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o="+out, "./cmd")  // want `go build -o "tool" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "--o", out, "./cmd") // want `go build -o "tool" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "--o="+out, "./cmd") // want `go build -o "tool" is missing the \.exe suffix`
}

func TestImmutableExeOutputLocal(t *testing.T) {
	safe := filepath.Join(t.TempDir(), "tool.exe")
	_ = exec.Command("go", "build", "-o", safe, "./cmd")
	_ = exec.Command("go", "build", "-o="+safe, "./cmd")
	_ = exec.Command("go", "build", "--o", safe, "./cmd")
	_ = exec.Command("go", "build", "--o="+safe, "./cmd")
}

func TestStaticLocalOutput(t *testing.T) {
	out := "bin/app"
	_ = exec.Command("go", "build", "-o", out) // want `go build -o "bin/app" is missing the \.exe suffix`
	_ = exec.Command("go", "build", "-o="+out) // want `go build -o "bin/app" is missing the \.exe suffix`
	safe := "bin/app.exe"
	_ = exec.Command("go", "build", "-o", safe)
	_ = exec.Command("go", "build", "-o="+safe)
}

func TestJoinKnownLocalBasename(t *testing.T) {
	name := "app"
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), name)) // want `go build -o "app" is missing the \.exe suffix`
	exeName := "app.exe"
	_ = exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), exeName))
}
