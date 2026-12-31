package negative

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestSprintfPositionalSkipsTempDir(t *testing.T) {
	dir := t.TempDir()
	id := "123"
	_, _ = net.Listen("unix", fmt.Sprintf("/tmp/%[2]s.sock", dir, id))
}

func TestSprintfShortDirectoryFormat(t *testing.T) {
	dir, err := os.MkdirTemp("", "sock-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	addr := fmt.Sprintf(filepath.Join(dir, "proxy-%d.sock"), os.Getpid())
	_, _ = net.Listen("unix", addr)
}
