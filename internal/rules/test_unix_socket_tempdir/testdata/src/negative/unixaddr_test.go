package negative

import (
	"net"
	"path/filepath"
	"testing"
)

func TestUnixAddrAliasClearsState(t *testing.T) {
	addr := &net.UnixAddr{Net: "unix", Name: filepath.Join(t.TempDir(), "proxy.sock")}
	bindAddr := addr
	bindAddr.Name = "/tmp/proxy.sock"
	_, _ = net.ListenUnix("unix", addr)
}
