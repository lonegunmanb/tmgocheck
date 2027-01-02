//go:build unix

package negative

import (
	"os"
	"testing"
)

func TestTaggedUnix(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o777 != 0o640 {
		t.Fatal("mode")
	}
}
