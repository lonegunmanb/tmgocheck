//go:build windows || linux
// +build linux

package buildheader

import (
	"os/exec"
	"testing"
)

func TestModernControlsOverStaleLegacy(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
}
