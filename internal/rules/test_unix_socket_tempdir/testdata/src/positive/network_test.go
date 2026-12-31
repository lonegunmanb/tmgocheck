package positive

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestListenNetworkVariable(t *testing.T) {
	network := "unix"
	_, _ = net.Listen(network, filepath.Join(t.TempDir(), "proxy.sock")) // want ".*TempDir.*"
	network = "tcp"
	_, _ = net.Listen(network, filepath.Join(t.TempDir(), "proxy.sock"))
}

func TestListenUnixRangeNetworks(t *testing.T) {
	for _, network := range []string{"unix", "unixpacket"} {
		_, _ = net.ListenUnix(network, &net.UnixAddr{Name: filepath.Join(t.TempDir(), "proxy.sock")}) // want ".*TempDir.*"
	}
}

func listenUnixUnknownNetwork(t *testing.T, network string) {
	_, _ = net.ListenUnix(network, &net.UnixAddr{Name: filepath.Join(t.TempDir(), "unknown.sock")}) // want ".*TempDir.*"
}

func TestShortBranchWithoutReturnTaintsListener(t *testing.T) {
	dir := "/tmp"
	if testing.Short() {
		dir = t.TempDir()
		t.Log("fixture workspace", dir)
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock")) // want ".*TempDir.*"
}

func TestSwitchWithoutDefaultRetainsTempDir(t *testing.T) {
	dir := t.TempDir()
	switch runtime.GOOS {
	case "darwin":
		dir, _ = os.MkdirTemp("", "sock-*")
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock")) // want ".*TempDir.*"
}

func listenWithOptionalOverrides(t *testing.T, overrideDirs []string) {
	dir := t.TempDir()
	for _, dir = range overrideDirs {
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock")) // want ".*TempDir.*"
}

func TestEmptyOverridesPreserveDefault(t *testing.T) {
	listenWithOptionalOverrides(t, nil)
}

func TestLoopCarriesTempDirToNextIteration(t *testing.T) {
	dir := "/tmp"
	for i := range 2 {
		ln, err := net.Listen("unix", filepath.Join(dir, "retry.sock")) // want ".*TempDir.*"
		if err == nil {
			_ = ln.Close()
		}
		if i == 0 {
			dir = t.TempDir()
		}
	}
}

func TestRangeContinuePreservesTempDirExit(t *testing.T) {
	dir := "/tmp"
	for _, mode := range []string{"isolated"} {
		switch mode {
		case "isolated":
			dir = t.TempDir()
			continue
		default:
			t.Error("unsupported mode")
			return
		}
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "proxy.sock")) // want ".*TempDir.*"
}

func TestCountedLoopContinuePreservesTempDirExit(t *testing.T) {
	dir := "/tmp"
	for i := 0; i < 2; i++ {
		switch i {
		case 0:
			dir = t.TempDir()
			continue
		case 1:
			continue
		default:
			return
		}
	}
	_, _ = net.Listen("unix", filepath.Join(dir, "rpc.sock")) // want ".*TempDir.*"
}
