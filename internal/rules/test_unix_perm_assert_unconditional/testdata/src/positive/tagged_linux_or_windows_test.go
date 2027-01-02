//go:build linux || windows

package positive

import (
	"os"
	"testing"
)

func TestTaggedLinuxOrWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o777 != 0o640 { // want `fine-grained Unix permission 0o640`
		t.Fatal("mode")
	}
}
