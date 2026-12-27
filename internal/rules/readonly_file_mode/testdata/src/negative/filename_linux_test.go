package negative

import (
	"os"
	"testing"
)

func TestFilenameLinux(t *testing.T) {
	_ = os.WriteFile("a.txt", nil, 0o444)
	_ = os.Chmod("a.txt", 0o400)
}
