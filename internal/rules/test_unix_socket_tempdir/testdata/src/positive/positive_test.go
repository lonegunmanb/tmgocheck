package positive

import (
	"fmt"
	"net"
	"path"
	"path/filepath"
	"testing"
)

func TestListenUnixWithFilepathJoin(t *testing.T) {
	_, _ = net.Listen("unix", filepath.Join(t.TempDir(), "service.sock")) // want ".*TempDir.*"
}

func TestListenUnixgramWithPathJoin(t *testing.T) {
	// Listen cannot bind unixgram; this fixture checks the specified static pattern.
	_, _ = net.Listen("unixgram", path.Join(t.TempDir(), "gram.sock")) // want ".*TempDir.*"
}

func TestListenUnixpacketWithConcatenation(t *testing.T) {
	_, _ = net.Listen("unixpacket", t.TempDir()+"/packet.sock") // want ".*TempDir.*"
}

func TestListenWithSprintf(t *testing.T) {
	_, _ = net.Listen("unix", fmt.Sprintf("%s/%s.sock", t.TempDir(), "formatted")) // want ".*TempDir.*"
}

func TestListenWithTempDirVariable(t *testing.T) {
	dir := t.TempDir()
	_, _ = net.Listen("unix", filepath.Join(dir, "variable.sock")) // want ".*TempDir.*"
}

func TestListenWithAssignedTempDir(t *testing.T) {
	var dir string
	dir = t.TempDir()
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock")) // want ".*TempDir.*"

	shortDir := "/tmp/socket-fixture"
	_, _ = net.Listen("unix", filepath.Join(shortDir, "proxy.sock"))
}

func BenchmarkListenWithTempDirVariable(b *testing.B) {
	dir := b.TempDir()
	_, _ = net.Listen("unix", filepath.Join(dir, "benchmark.sock")) // want ".*TempDir.*"
}

func listenWithTB(tb testing.TB) {
	dir := tb.TempDir()
	_, _ = net.Listen("unix", filepath.Join(dir, "tb.sock")) // want ".*TempDir.*"
}

func TestListenThroughTB(t *testing.T) {
	listenWithTB(t)
}

func TestListenUnixAddrWithFilepathJoin(t *testing.T) {
	_, _ = net.ListenUnix("unix", &net.UnixAddr{Net: "unix", Name: filepath.Join(t.TempDir(), "addr.sock")}) // want ".*TempDir.*"
}

func TestListenUnixAddrWithVariable(t *testing.T) {
	dir := t.TempDir()
	_, _ = net.ListenUnix("unixpacket", &net.UnixAddr{Name: path.Join(dir, "variable-addr.sock")}) // want ".*TempDir.*"
}

func TestListenUnixAddrWithDirectDerivations(t *testing.T) {
	_, _ = net.ListenUnix("unix", &net.UnixAddr{Net: "unix", Name: t.TempDir() + "/concat.sock"})            // want ".*TempDir.*"
	_, _ = net.ListenUnix("unix", &net.UnixAddr{Net: "unix", Name: path.Join(t.TempDir(), "join.sock")})     // want ".*TempDir.*"
	_, _ = net.ListenUnix("unix", &net.UnixAddr{Net: "unix", Name: fmt.Sprintf("%s/fmt.sock", t.TempDir())}) // want ".*TempDir.*"
}
