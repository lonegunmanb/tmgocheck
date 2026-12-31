package negative

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestListenerClosureAfterSwitchToShortPath(t *testing.T) {
	dir := t.TempDir()
	open := func() { _, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock")) }
	dir, _ = os.MkdirTemp("", "sock-*")
	open()
}

func TestImmediateSetupClosureClearsTempDir(t *testing.T) {
	dir := t.TempDir()
	func() { dir, _ = os.MkdirTemp("", "sock-*") }()
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock"))
}
