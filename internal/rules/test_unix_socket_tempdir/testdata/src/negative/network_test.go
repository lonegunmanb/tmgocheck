package negative

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestVariableTCPNetworkIsIgnored(t *testing.T) {
	network := "tcp"
	_, _ = net.Listen(network, filepath.Join(t.TempDir(), "proxy.sock"))
	network = "udp"
	_, _ = net.Listen(network, filepath.Join(t.TempDir(), "proxy.sock"))
}

func TestListenUnixProvenTCPNetworkIsIgnored(t *testing.T) {
	_, _ = net.ListenUnix("tcp", &net.UnixAddr{Name: filepath.Join(t.TempDir(), "proxy.sock")})
}

func TestShortBranchReturnDoesNotTaintListener(t *testing.T) {
	dir := "/tmp"
	if testing.Short() {
		dir = t.TempDir()
		t.Log("fixture workspace", dir)
		return
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock"))
}

func TestExhaustiveSwitchOverwritesTempDir(t *testing.T) {
	dir := t.TempDir()
	t.Log("fixture workspace", dir)
	switch runtime.GOOS {
	case "darwin":
		dir, _ = os.MkdirTemp("", "sock-a-*")
	default:
		dir, _ = os.MkdirTemp("", "sock-b-*")
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock"))
}

func TestExhaustiveTypeSwitchOverwritesTempDir(t *testing.T) {
	dir := t.TempDir()
	t.Log("fixture workspace", dir)
	var config any = "unix"
	switch config.(type) {
	case nil:
		dir = "/tmp"
	default:
		dir, _ = os.MkdirTemp("", "sock-*")
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock"))
}

func TestExhaustiveSelectOverwritesTempDir(t *testing.T) {
	dir := t.TempDir()
	t.Log("fixture workspace", dir)
	shortPaths := make(chan string, 1)
	shortPaths <- "/tmp/short"
	select {
	case dir = <-shortPaths:
	default:
		dir, _ = os.MkdirTemp("", "sock-*")
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock"))
}

func TestRangeOverStaticShortSlice(t *testing.T) {
	dir := t.TempDir()
	for _, dir = range []string{"/tmp"} {
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock"))
}

func TestCountedLoopForcedContinueStaysShort(t *testing.T) {
	short, err := os.MkdirTemp("", "sock-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(short) })
	dir := short
	for mode := os.Getenv("TEST_FIXTURE_MODE"); mode != ""; mode = "short" {
		if mode != "short" {
			dir = t.TempDir()
			t.Setenv("HELPER_WORKSPACE", dir)
			continue
		}
		dir = short
		break
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock"))
}
