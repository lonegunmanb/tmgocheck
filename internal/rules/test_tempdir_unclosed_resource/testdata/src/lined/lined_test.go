package lined

import (
	"os"
	"path/filepath"
	"testing"
)

//line spoof.go:10
func TestLinedStillChecked(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "real.txt")) // want "resource of type \\*os\\.File opened under t\\.TempDir\\(\\) is not closed"
	if err != nil {
		t.Fatal(err)
	}
	_ = f
}
