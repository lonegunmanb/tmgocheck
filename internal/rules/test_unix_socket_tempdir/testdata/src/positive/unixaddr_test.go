package positive

import (
	"net"
	"path/filepath"
	"testing"
)

func TestUnixAddrAliasWrites(t *testing.T) {
	addr := &net.UnixAddr{Net: "unix"}
	bindAddr := addr
	bindAddr.Name = filepath.Join(t.TempDir(), "proxy.sock")
	_, _ = net.ListenUnix("unix", addr) // want ".*TempDir.*"
	bindAddr.Name = "/tmp/proxy.sock"
	_, _ = net.ListenUnix("unix", addr)
}

func TestUnixAddrNameRead(t *testing.T) {
	addr := net.UnixAddr{Net: "unix", Name: filepath.Join(t.TempDir(), "proxy.sock")}
	name := addr.Name
	_, _ = net.Listen("unix", name) // want ".*TempDir.*"
}
