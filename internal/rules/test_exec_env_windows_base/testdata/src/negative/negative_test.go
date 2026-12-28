package negative

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func helperEnv() []string {
	env := os.Environ()
	filtered := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(kv, "TMGOCHECK_") {
			filtered = append(filtered, kv)
		}
	}
	return filtered
}

func TestNilEnv(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = nil
	cmd.Env = (nil)
}

func TestOSEnviron(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = os.Environ()
}

func TestCmdEnviron(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = cmd.Environ()
}

func TestAppendOSEnviron(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = append(os.Environ(), "FOO=bar")
}

func TestAppendCmdEnviron(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = append(cmd.Environ(), "FOO=bar")
}

func TestAppendCmdEnv(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = append(cmd.Env, "FOO=bar")
}

func TestAppendCmdEnvAfterOSEnviron(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = os.Environ()
	cmd.Env = append(cmd.Env, "FOO=bar")
}

func TestAppendCmdEnvAfterCmdEnviron(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = cmd.Environ()
	cmd.Env = append(cmd.Env, "FOO=bar")
}

func TestAppendCmdEnvAfterSafeLiteral(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp"}
	cmd.Env = append(cmd.Env, "FOO=bar")
}

func TestExplicitSafeLiterals(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp"}
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "TMP=C:\\Temp"}
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp", "TMP=C:\\Temp"}
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp", "FOO=bar"}
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp", "FOO=" + os.Getenv("FOO")}
}

func TestExplicitSafeCaseInsensitiveKeys(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"systemroot=C:\\Windows", "temp=C:\\Temp"}
	cmd.Env = []string{"SystemRoot=C:\\Windows", "Tmp=C:\\Temp"}
	cmd.Env = []string{"SYSTEMROOT=", "TEMP="}
	cmd.Env = []string{"SYSTEMROOT=", "TMP="}
}

func TestExplicitSafeConcatenatedKeys(t *testing.T) {
	root := os.Getenv("SYSTEMROOT")
	temp := os.Getenv("TEMP")
	tmp := os.Getenv("TMP")
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"SYSTEMROOT=" + root, "TEMP=" + temp}
	cmd.Env = []string{"SYSTEMROOT=" + root, "TMP=" + tmp}
	cmd.Env = []string{"SYSTEMROOT=" + root, "TEMP=" + temp, "TMP=" + tmp}
	cmd.Env = []string{"SYSTEMROOT=" + root, "TEMP=" + temp, "FOO=bar"}
}

func TestExplicitSafeFormattedAndConcatenatedKeys(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{fmt.Sprintf("SystemRoot=%s", os.Getenv("SYSTEMROOT")), "TMP=" + os.Getenv("TMP")}
	cmd.Env = []string{"SystemRoot" + ("=" + os.Getenv("SYSTEMROOT")), "TMP" + ("=" + os.Getenv("TMP"))}
	cmd.Env = []string{fmt.Sprintf("systemroot=%s", os.Getenv("SYSTEMROOT")), "temp=" + os.Getenv("TEMP")}
}

func TestDynamicKeyIsNotReported(t *testing.T) {
	key := os.Getenv("KEY")
	format := os.Getenv("FORMAT")
	cmd := exec.Command("go", "version")
	cmd.Env = []string{fmt.Sprintf("%s=%s", key, os.Getenv("VALUE"))}
	cmd.Env = []string{fmt.Sprintf("GOCACHE%s=%s", key, os.Getenv("VALUE"))}
	cmd.Env = []string{fmt.Sprintf(format, os.Getenv("VALUE"))}
	cmd.Env = []string{key + "=" + os.Getenv("VALUE")}
	cmd.Env = []string{"GOCACHE" + key + "=" + os.Getenv("VALUE")}
	cmd.Env = []string{fmt.Sprintf("SYSTEMROOT", "ignored") + "=" + os.Getenv("VALUE")}
}

func localSprintf(format string, args ...any) string {
	return format
}

func TestNonFmtSprintfIsNotReported(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string{localSprintf("GOCACHE=%s", os.Getenv("GOCACHE"))}
}

func TestUnknownElementIsNotReported(t *testing.T) {
	dynamicEnv := os.Getenv("DYNAMIC")
	root := os.Getenv("SYSTEMROOT")
	temp := os.Getenv("TEMP")
	cmd := exec.Command("go", "version")
	cmd.Env = []string{"FOO=bar", dynamicEnv}
	cmd.Env = []string{"SYSTEMROOT=" + root, "TEMP=" + temp, dynamicEnv}
	cmd.Env = append([]string{"FOO=bar"}, dynamicEnv)
	cmd.Env = []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp", dynamicEnv}
}

func TestAppendLiteralSafe(t *testing.T) {
	root := os.Getenv("SYSTEMROOT")
	temp := os.Getenv("TEMP")
	cmd := exec.Command("go", "version")
	cmd.Env = append([]string{"FOO=bar"}, "SYSTEMROOT="+root, "TEMP="+temp)
	cmd.Env = append([]string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp"}, "FOO=bar")
	cmd.Env = append([]string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp"}, os.Environ()...)
}

func TestLocalVariablesFromPreservingSources(t *testing.T) {
	cmd := exec.Command("go", "version")
	env1 := os.Environ()
	cmd.Env = env1
	env2 := cmd.Environ()
	cmd.Env = env2
	env3 := append(os.Environ(), "FOO=bar")
	cmd.Env = env3
	env4 := append(cmd.Environ(), "FOO=bar")
	cmd.Env = env4
	env5 := helperEnv()
	cmd.Env = env5
}

func TestLocalVariableLoopsOverEnviron(t *testing.T) {
	cmd := exec.Command("go", "version")
	env1 := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		env1 = append(env1, kv)
	}
	cmd.Env = env1

	env2 := []string{}
	for _, kv := range os.Environ() {
		env2 = append(env2, kv)
	}
	cmd.Env = env2

	env3 := []string{}
	for _, kv := range cmd.Environ() {
		env3 = append(env3, kv)
	}
	cmd.Env = env3

	env4 := []string{"FOO=bar"}
	for _, kv := range os.Environ() {
		env4 = append(env4, kv)
	}
	cmd.Env = env4

	env5 := []string{"FOO=bar"}
	for _, kv := range helperEnv() {
		env5 = append(env5, kv)
	}
	cmd.Env = env5
}

func TestLocalVariableDynamicOrReassigned(t *testing.T) {
	cmd := exec.Command("go", "version")

	env1 := []string{"FOO=bar"}
	env1 = append(env1, os.Getenv("SYSTEMROOT"))
	cmd.Env = env1

	env2 := []string{"FOO=bar"}
	env2 = helperEnv()
	cmd.Env = env2

	env3 := []string{"FOO=bar"}
	env3 = os.Environ()
	cmd.Env = env3

	env4 := []string{"FOO=bar"}
	env4 = nil
	cmd.Env = env4
}

func TestLocalVariableMutations(t *testing.T) {
	cmd := exec.Command("go", "version")

	env1 := []string{"FOO=bar"}
	env1[0] = "SYSTEMROOT=C:\\Windows"
	cmd.Env = env1

	env2 := []string{"FOO=bar"}
	env2 = env2[:0]
	cmd.Env = env2

	env3 := []string{"FOO=bar"}
	env3 = append(env3[:0], "BAZ=qux")
	cmd.Env = env3
}

func TestLocalVariableSafeReassignment(t *testing.T) {
	cmd := exec.Command("go", "version")

	env1 := []string{"FOO=bar"}
	env1 = []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp"}
	cmd.Env = env1

	env2 := []string{"FOO=bar"}
	if os.Getenv("COND") != "" {
		env2 = []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp"}
	}
	cmd.Env = env2

	env3 := []string{"FOO=bar"}
	env3 = append(env3, "SYSTEMROOT="+os.Getenv("SYSTEMROOT"), "TEMP="+os.Getenv("TEMP"))
	cmd.Env = env3
}

func TestLocalSliceSnapshotInheritedEnviron(t *testing.T) {
	cmd := exec.Command("go", "version")
	base := os.Environ()
	inherited := base
	base = []string{"GOCACHE=" + os.Getenv("GOCACHE")}
	cmd.Env = inherited
}

func TestAppendSpreadFromLocalVariables(t *testing.T) {
	cmd := exec.Command("go", "version")

	safe := []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp"}
	cmd.Env = append([]string{"FOO=bar"}, safe...)

	base := os.Environ()
	cmd.Env = append([]string{"FOO=bar"}, base...)

	fromHelper := helperEnv()
	cmd.Env = append([]string{"FOO=bar"}, fromHelper...)

	withUnknown := []string{"FOO=bar", os.Getenv("DYNAMIC")}
	cmd.Env = append([]string{"FOO=bar"}, withUnknown...)
}

func TestNonLiteralEnvironments(t *testing.T) {
	cmd := exec.Command("go", "version")
	cmd.Env = []string(nil)
	cmd.Env = make([]string, 0)
	cmd.Env = append([]string(nil), "FOO=bar")
}

type fakeCmd struct {
	Env []string
}

func TestNonExecCmdTypes(t *testing.T) {
	fake := fakeCmd{}
	fake.Env = []string{"FOO=bar"}

	wrapped := struct{ exec.Cmd }{}
	wrapped.Env = []string{"FOO=bar"}
}

var packageEnv = []string{"FOO=bar"}

func checkPackageVariableAndParameter(cmd *exec.Cmd, env []string) {
	cmd.Env = packageEnv
	cmd.Env = env
}

func helperEnvAndBool() ([]string, bool) {
	return os.Environ(), true
}

func TestLocalVariableRedeclarationFromHelper(t *testing.T) {
	env := []string{"FOO=bar"}
	env, ok := helperEnvAndBool()
	_ = ok
	cmd := exec.Command("go", "version")
	cmd.Env = env
}

func TestLocalVariableRedeclarationSafeLiteral(t *testing.T) {
	env := []string{"FOO=bar"}
	env, ok := []string{"SYSTEMROOT=C:\\Windows", "TEMP=C:\\Temp"}, true
	_ = ok
	cmd := exec.Command("go", "version")
	cmd.Env = env
}

func TestVarWithoutInitializerThenEnviron(t *testing.T) {
	var env []string
	env = os.Environ()
	cmd := exec.Command("go", "version")
	cmd.Env = env
}
