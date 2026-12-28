package positive

import . "os/exec"

func dotImportedCmd() {
	cmd := Command("go", "version")
	cmd.Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}
