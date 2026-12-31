package positive

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestListenerClosureReadsCurrentPath(t *testing.T) {
	dir := "/tmp"
	open := func() { _, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock")) } // want ".*TempDir.*"
	dir = t.TempDir()
	open()
}

func TestImmediateSetupClosure(t *testing.T) {
	dir := "/tmp"
	func() { dir = t.TempDir() }()
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock")) // want ".*TempDir.*"
	func() { dir, _ = os.MkdirTemp("", "sock-*") }()
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock"))
}
