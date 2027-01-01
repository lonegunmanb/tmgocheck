package negative

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxFilename(t *testing.T) {
	strings.HasSuffix(filepath.Join("root", "a", "b"), "a/b")
}
