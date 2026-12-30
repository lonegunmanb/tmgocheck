package negative

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestTCPNetworkIsIgnored(t *testing.T) {
	_, _ = net.Listen("tcp", filepath.Join(t.TempDir(), "tcp.sock"))
}

func TestTCP4NetworkIsIgnored(t *testing.T) {
	_, _ = net.Listen("tcp4", filepath.Join(t.TempDir(), "tcp4.sock"))
}

func TestUDPNetworkIsIgnored(t *testing.T) {
	_, _ = net.Listen("udp", filepath.Join(t.TempDir(), "udp.sock"))
}

func TestUDP4NetworkIsIgnored(t *testing.T) {
	_, _ = net.Listen("udp4", filepath.Join(t.TempDir(), "udp4.sock"))
}

func TestNonTempPathIsIgnored(t *testing.T) {
	_, _ = net.Listen("unix", "/tmp/project.sock")
	_, _ = net.Listen("unix", fmt.Sprintf("%s/project.sock", "/tmp"))
}

func TestMkdirTempIsIgnored(t *testing.T) {
	dir, _ := os.MkdirTemp("", "sock-*")
	_, _ = net.Listen("unix", filepath.Join(dir, "service.sock"))
}

func TestNonTempVariableIsIgnored(t *testing.T) {
	dir := "/var/run/my-app"
	_, _ = net.Listen("unix", filepath.Join(dir, "service.sock"))
}

func TestUnixAddrNonTempPathIsIgnored(t *testing.T) {
	_, _ = net.ListenUnix("unix", &net.UnixAddr{Name: "/tmp/addr.sock"})
}

type sandbox struct{ dir string }

func (s sandbox) TempDir() string { return s.dir }

func TestCustomTempDirIsIgnored(t *testing.T) {
	s := sandbox{dir: "/tmp/socket-fixture"}
	_, _ = net.Listen("unix", filepath.Join(s.TempDir(), "proxy.sock"))
}
