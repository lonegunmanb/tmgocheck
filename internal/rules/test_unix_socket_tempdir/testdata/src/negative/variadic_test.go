package negative

import (
	"fmt"
	"net"
	"path/filepath"
	"testing"
)

func TestVariadicShortPathParts(t *testing.T) {
	_, _ = net.Listen("unix", filepath.Join([]string{"/tmp", "proxy.sock"}...))
	parts := []string{"/tmp", "proxy.sock"}
	parts = append(parts, "local.sock")
	_, _ = net.Listen("unix", filepath.Join(parts...))
	_, _ = net.Listen("unix", fmt.Sprintf("%s/%s.sock", []any{"/tmp", "proxy"}...))
}
