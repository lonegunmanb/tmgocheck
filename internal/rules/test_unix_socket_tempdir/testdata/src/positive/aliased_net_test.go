package positive

import (
	stdnet "net"
	"path/filepath"
	"testing"
)

func TestAliasedStdlibListeners(t *testing.T) {
	_, _ = stdnet.Listen("unix", filepath.Join(t.TempDir(), "a.sock"))                             // want ".*TempDir.*"
	_, _ = stdnet.ListenUnix("unix", &stdnet.UnixAddr{Name: filepath.Join(t.TempDir(), "b.sock")}) // want ".*TempDir.*"
}
