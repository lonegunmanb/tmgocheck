// +build !windows
package buildheader

import (
	"os/exec"
	"testing"
)

func TestAttachedLegacyIgnored(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
}
