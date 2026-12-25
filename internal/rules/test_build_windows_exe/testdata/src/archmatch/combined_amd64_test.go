//go:build unix || (windows && 386)

package archmatch

import (
	"os/exec"
	"testing"
)

func TestCombinedArchMismatch(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
