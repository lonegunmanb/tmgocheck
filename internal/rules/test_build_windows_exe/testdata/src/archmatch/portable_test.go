//go:build linux || (windows && arm64)

package archmatch

import (
	"os/exec"
	"testing"
)

func TestPortableWindowsArm64(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app") // want `go build -o "app" is missing the \.exe suffix`
}
