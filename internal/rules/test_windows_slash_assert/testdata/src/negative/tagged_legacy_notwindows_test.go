//go:build !windows
// +build !windows

package negative

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyNotWindowsBuildTag(t *testing.T) {
	strings.HasSuffix(filepath.Join("root", "a", "b"), "a/b")
}
