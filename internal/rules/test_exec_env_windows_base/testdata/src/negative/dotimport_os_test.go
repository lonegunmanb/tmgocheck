package negative

import (
	. "os"
	"os/exec"
)

func dotImportedOSEnviron(m *exec.Cmd) {
	m.Env = Environ()
	m.Env = append(Environ(), "FOO=bar")
}
