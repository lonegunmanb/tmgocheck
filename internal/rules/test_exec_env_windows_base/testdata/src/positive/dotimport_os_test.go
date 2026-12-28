package positive

import (
	. "os"
	"os/exec"
)

func dotImportedOSEnviron(m *exec.Cmd) {
	m.Env = Environ()
	m.Env = append(Environ(), "FOO=bar")
	m.Env = []string{"SYSTEMROOT=" + Getenv("SYSTEMROOT")} // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}
