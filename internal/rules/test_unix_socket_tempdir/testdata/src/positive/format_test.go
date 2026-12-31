package positive

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestSprintfPositionalTempDir(t *testing.T) {
	dir := t.TempDir()
	id := "123"
	_, _ = net.Listen("unix", fmt.Sprintf("%[1]s/%[2]s.sock", dir, id)) // want ".*TempDir.*"
}

func TestSprintfTempDirFormat(t *testing.T) {
	template := filepath.Join(t.TempDir(), "proxy-%d.sock")
	addr := fmt.Sprintf(template, os.Getpid())
	_, _ = net.Listen("unix", addr) // want ".*TempDir.*"
}
