package positive

import (
	myfmt "fmt"
	myos "os"
	myexec "os/exec"
)

func aliasedExec(m *myexec.Cmd) {
	m.Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func aliasedOSEnviron(m *myexec.Cmd) {
	m.Env = []string{"FOO=" + myos.Getenv("FOO")} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func aliasedFmtSprintf(m *myexec.Cmd) {
	m.Env = []string{myfmt.Sprintf("GOCACHE=%s", myos.Getenv("GOCACHE"))} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

type ExecCmdAlias = myexec.Cmd

func aliasedCmdType(cmd *ExecCmdAlias) {
	cmd.Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}
