package positive

import (
	"fmt"
	"net"
	"path/filepath"
	"testing"
)

func TestVariadicTempDirPathParts(t *testing.T) {
	_, _ = net.Listen("unix", filepath.Join([]string{t.TempDir(), "proxy.sock"}...)) // want ".*TempDir.*"
	parts := []string{t.TempDir(), "listeners"}
	parts = append(parts, "local.sock")
	_, _ = net.Listen("unix", filepath.Join(parts...))                                   // want ".*TempDir.*"
	_, _ = net.Listen("unix", fmt.Sprintf("%s/%s.sock", []any{t.TempDir(), "proxy"}...)) // want ".*TempDir.*"
}
