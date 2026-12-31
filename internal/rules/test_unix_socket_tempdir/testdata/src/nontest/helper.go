package nontest

import (
	"net"
	"path/filepath"
	"testing"
)

func openSocketInRegularFile(tb testing.TB) {
	_, _ = net.Listen("unix", filepath.Join(tb.TempDir(), "proxy.sock"))
}
