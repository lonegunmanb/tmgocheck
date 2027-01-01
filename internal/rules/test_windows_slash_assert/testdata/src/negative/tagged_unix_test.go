//go:build unix

package negative

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestUnixBuildTag(t *testing.T) {
	strings.HasSuffix(filepath.Join("root", "a", "b"), "a/b")
}
