//go:build windows || linux
// +build windows linux

package positive

import (
	"os"
	"testing"
)

func TestTaggedLegacyWindowsOrLinux(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 { // want `fine-grained Unix permission 0o640`
		t.Fatal("mode")
	}
}
