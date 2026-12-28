package negative

import . "os/exec"

func dotImportedCmdSafe() {
	cmd := Command("go", "version")
	cmd.Env = append(cmd.Environ(), "FOO=bar")
}
