package positive

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
)

func TestCommandLiteralMissingBoth(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestCommandContextLiteralMissingBoth(t *testing.T) {
	cmd := exec.CommandContext(context.Background(), "go", "version")
	cmd.Env = []string{} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestLiteralMissingSystemRoot(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"TEMP=C:\\Temp"} // want `cmd.Env replaces the environment without Windows base variable SYSTEMROOT`
}

func TestLiteralMissingSystemRootWithTmp(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"TMP=C:\\Temp"} // want `cmd.Env replaces the environment without Windows base variable SYSTEMROOT`
}

func TestLiteralMissingTEMPOrTMP(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows"} // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestLiteralWrongSystemRootPrefix(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"SYSTEMROOTX=C:\\Windows", "TEMP=C:\\Temp"} // want `cmd.Env replaces the environment without Windows base variable SYSTEMROOT`
}

func TestLiteralWrongTempPrefix(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "TMPX=C:\\Temp"} // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestLiteralSystemRootWithoutEquals(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"SYSTEMROOT", "TEMP=C:\\Temp"} // want `cmd.Env replaces the environment without Windows base variable SYSTEMROOT`
}

func TestLiteralTempWithoutEquals(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "TEMP"} // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestLiteralConcatenatedSystemRootOnly(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"SYSTEMROOT=" + os.Getenv("SYSTEMROOT")} // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestLiteralConcatenatedTempOnly(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"TEMP=" + os.Getenv("TEMP")} // want `cmd.Env replaces the environment without Windows base variable SYSTEMROOT`
}

func TestLiteralConcatenatedNonBasePrefix(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=" + os.Getenv("FOO")} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestLiteralCaseInsensitiveSystemRootStillMissingTemp(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"systemroot=C:\\Windows"} // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestLiteralOtherKeysMissingBoth(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"PATH=C:\\bin", "HOME=C:\\Users\\test", "GOCACHE=C:\\cache"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestLiteralSystemRootAndOtherKeysMissingTemp(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "PATH=C:\\bin"} // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestLiteralFixedKeyDynamicValue(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{fmt.Sprintf("GOCACHE=%s", t.TempDir())} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
	cmd.Env = []string{"GOCACHE" + ("=" + t.TempDir())}        // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
	cmd.Env = []string{fmt.Sprintf("SystemRoot=%s", os.Getenv("SYSTEMROOT")), "TMP=" + t.TempDir()}
	cmd.Env = []string{"SystemRoot" + ("=" + os.Getenv("SYSTEMROOT")), "TMP=" + t.TempDir()}
	cmd.Env = []string{fmt.Sprintf("SystemRoot=%s", os.Getenv("SYSTEMROOT")), "TMP" + ("=" + t.TempDir())}
}

func TestLiteralFixedKeyMissingOneBaseVariable(t *testing.T) {
	const cacheFormat = "GOCACHE=%s"
	cmd := exec.Command("go", "version")
	cmd.Env = []string{fmt.Sprintf("SystemRoot=%s", os.Getenv("SYSTEMROOT"))} // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
	cmd.Env = []string{"SystemRoot" + ("=" + os.Getenv("SYSTEMROOT"))}        // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
	cmd.Env = []string{fmt.Sprintf("TMP=%s", t.TempDir())}                    // want `cmd.Env replaces the environment without Windows base variable SYSTEMROOT`
	cmd.Env = []string{"TMP" + ("=" + t.TempDir())}                           // want `cmd.Env replaces the environment without Windows base variable SYSTEMROOT`
	cmd.Env = []string{"GO" + "CACHE" + "=" + t.TempDir()}                    // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
	cmd.Env = []string{fmt.Sprintf("GOCACHE=%%s")}                            // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
	cmd.Env = []string{fmt.Sprintf(cacheFormat, t.TempDir())}                 // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestLocalVariableLiteral(t *testing.T) {
	cmd := exec.Command("go", "version")
	env := []string{"FOO=bar"}
	cmd.Env = env // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestVarSpecLiteral(t *testing.T) {
	cmd := exec.Command("go", "version")
	var env = []string{"SYSTEMROOT=C:\\Windows"}
	cmd.Env = env // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestLocalVariableStaticAppend(t *testing.T) {
	cmd := exec.Command("go", "version")
	env := []string{"FOO=bar"}
	env = append(env, "BAZ=qux")
	cmd.Env = env // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestLocalVariableAppendSystemRootOnly(t *testing.T) {
	cmd := exec.Command("go", "version")
	env := []string{"FOO=bar"}
	env = append(env, "SYSTEMROOT="+os.Getenv("SYSTEMROOT"))
	cmd.Env = env // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestLocalVariableReassignedLiteral(t *testing.T) {
	cmd := exec.Command("go", "version")
	env := []string{"FOO=bar"}
	env = []string{"BAZ=qux"}
	cmd.Env = env // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestLocalVariableAppendFromLiteralVariable(t *testing.T) {
	cmd := exec.Command("go", "version")
	base := []string{"FOO=bar"}
	env := append(base, "BAZ=qux")
	cmd.Env = env // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestLocalSliceSnapshots(t *testing.T) {
	cmd := exec.Command("go", "version")
	base := os.Environ()
	inherited := base
	base = []string{"GOCACHE=" + t.TempDir()}
	cmd.Env = inherited
	isolated := base
	base = os.Environ()
	cmd.Env = isolated // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestAppendLiteralMissingBoth(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = append([]string{"FOO=bar"}, "BAZ=qux") // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestAppendLiteralMissingTemp(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = append([]string{"SYSTEMROOT=C:\\Windows"}, "FOO=bar") // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestAppendLiteralMissingSystemRoot(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = append([]string{"TEMP=C:\\Temp"}, "FOO=bar") // want `cmd.Env replaces the environment without Windows base variable SYSTEMROOT`
}

func TestAppendLiteralSpreadMissingBoth(t *testing.T) {
	cmd := exec.Command("go", "version")
	env := []string{"FOO=bar"}
	cmd.Env = append([]string{"BAZ=qux"}, env...) // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestAppendLiteralSystemRootAndOtherMissingTemp(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = append([]string{"SYSTEMROOT=C:\\Windows"}, "PATH=C:\\bin") // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestExecCmdValue(t *testing.T) {
	var cmd exec.Cmd
	cmd.Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func runPointer(cmd *exec.Cmd) {
	cmd.Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func runValue(cmd exec.Cmd) {
	cmd.Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

type cmdHolder struct {
	cmd *exec.Cmd
}

func TestStructField(t *testing.T) {
	holder := cmdHolder{cmd: exec.Command("go", "version")}
	holder.cmd.Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestCallResultSelector(t *testing.T) {
	exec.Command("go", "version").Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestConstantKey(t *testing.T) {
	const rootKey = "SYSTEMROOT="
	cmd := exec.Command("go", "version")
	cmd.Env = []string{rootKey + os.Getenv("SYSTEMROOT")} // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestConstantEnv(t *testing.T) {
	const rootEnv = "SYSTEMROOT=C:\\Windows"
	cmd := exec.Command("go", "version")
	cmd.Env = []string{rootEnv} // want `cmd.Env replaces the environment without Windows base variable TEMP or TMP`
}

func TestSecondAssignmentStillStripped(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=bar"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
	cmd.Env = []string{"BAZ=qux"} // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestParenthesizedLiteral(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = ([]string{"FOO=bar"}) // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestVarWithoutInitializerThenLiteral(t *testing.T) {
	var env []string
	env = []string{"FOO=bar"}
	cmd := exec.Command("go", "version")
	cmd.Env = env // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}

func TestRedeclaredFromEnvironToLiteral(t *testing.T) {
	env := os.Environ()
	env, ok := []string{"FOO=bar"}, true
	_ = ok
	cmd := exec.Command("go", "version")
	cmd.Env = env // want `cmd.Env replaces the environment without Windows base variables SYSTEMROOT and TEMP/TMP`
}
