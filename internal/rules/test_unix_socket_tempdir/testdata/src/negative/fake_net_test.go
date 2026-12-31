package negative

import (
	"path/filepath"
	"testing"

	net "fake_net"
)

func TestFakeNetPackageIsIgnored(t *testing.T) {
	_, _ = net.Listen("unix", filepath.Join(t.TempDir(), "a.sock"))
	_, _ = net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(t.TempDir(), "b.sock")})
}
