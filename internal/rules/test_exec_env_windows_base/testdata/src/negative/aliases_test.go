package negative

import (
	myfmt "fmt"
	myos "os"
	myexec "os/exec"
)

func aliasedExecSafe(m *myexec.Cmd) {
	m.Env = myos.Environ()
	m.Env = append(m.Environ(), "FOO=bar")
}

func aliasedFmtSprintfSafe(m *myexec.Cmd) {
	m.Env = []string{myfmt.Sprintf("SystemRoot=%s", myos.Getenv("SYSTEMROOT")), "TMP=" + myos.Getenv("TMP")}
}

type DefinedExecCmd myexec.Cmd

func definedExecCmdType(cmd *DefinedExecCmd) {
	cmd.Env = []string{"FOO=bar"}
}
