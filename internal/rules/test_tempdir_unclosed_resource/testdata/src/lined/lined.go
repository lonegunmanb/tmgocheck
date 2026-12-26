package lined

import (
	"os"
	"path/filepath"
	"testing"
)

//line spoof_test.go:10
func notATestFile(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "spoof.txt"))
	if err != nil {
		return
	}
	_ = f
}
