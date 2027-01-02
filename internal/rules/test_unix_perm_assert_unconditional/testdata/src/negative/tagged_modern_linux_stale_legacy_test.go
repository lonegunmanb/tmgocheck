//go:build linux
// +build windows

package negative

import (
	"os"
	"testing"
)

func TestTaggedModernLinuxStaleLegacy(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatal("mode")
	}
}
