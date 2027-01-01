//go:build !windows

package negative

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestNotWindowsBuildTag(t *testing.T) {
	strings.HasSuffix(filepath.Join("root", "a", "b"), "a/b")
}
