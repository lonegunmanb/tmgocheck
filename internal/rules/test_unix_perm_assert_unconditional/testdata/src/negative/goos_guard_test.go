package negative

import (
	"os"
	"runtime"
	rt "runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSkipOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("windows cannot represent fine-grained permissions")
	}
	if info.Mode().Perm() != 0o600 {
	}
	assert.Equal(t, 0o600, info.Mode().Perm())
}

func TestSkipfOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Skipf("skip %s", runtime.GOOS)
	}
	if info.Mode().Perm() != 0o600 {
	}
}

func TestSkipNowOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.SkipNow()
	}
	assert.Equal(t, 0o700, info.Mode().Perm())
}

func TestFatalOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Fatal("windows cannot represent fine-grained permissions")
	}
	if info.Mode().Perm() != 0o600 {
	}
}

func TestFailNowOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.FailNow()
	}
	if info.Mode().Perm() != 0o600 {
	}
}

func TestFatalfOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Fatalf("windows: %s", runtime.GOOS)
	}
	assert.Equal(t, 0o640, info.Mode()&0o777)
}

func TestReturnOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if info.Mode().Perm() != 0o600 {
	}
	assert.Equal(t, 0o600, info.Mode().Perm())
}

func TestPanicOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		panic("windows cannot represent fine-grained permissions")
	}
	if info.Mode().Perm() != 0o600 {
	}
}

func TestGoexitAndExitOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		runtime.Goexit()
	}
	if info.Mode().Perm() != 0o600 {
	}

	if runtime.GOOS == "windows" {
		os.Exit(1)
	}
	assert.Equal(t, 0o600, info.Mode().Perm())
}

func TestAliasedRuntime(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if rt.GOOS == "windows" {
		t.Skip("windows")
	}
	if info.Mode().Perm() != 0o600 {
	}
	assert.Equal(t, 0o600, info.Mode().Perm())
}

func TestLocalGoOSAlias(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	goos := runtime.GOOS
	if goos == "windows" {
		t.Skip("windows")
	}
	if info.Mode().Perm() != 0o600 {
	}
}

func TestLocalOnWindowsAlias(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	onWindows := runtime.GOOS == "windows"
	if onWindows {
		t.Skip("windows")
	}
	assert.Equal(t, 0o600, info.Mode().Perm())
}

func TestLocalStringAlias(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	win := "windows"
	if runtime.GOOS == win {
		t.Skip("windows")
	}
	require.NotEqual(t, 0o600, info.Mode().Perm())
}

func TestNonWindowsBranches(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" {
		if info.Mode().Perm() != 0o600 {
		}
		assert.Equal(t, 0o600, info.Mode().Perm())
	}
	if !(runtime.GOOS == "windows") {
		if info.Mode().Perm() != 0o600 {
		}
	}
	if runtime.GOOS == "linux" {
		assert.Equal(t, 0o640, info.Mode()&0o777)
	}
	if runtime.GOOS == "darwin" {
		if info.Mode().Perm() != 0o700 {
		}
	}
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		assert.NotEqual(t, 0o644, info.Mode().Perm())
	}
	if runtime.GOOS == "windows" {
		t.Skip("windows")
	} else {
		if info.Mode().Perm() != 0o600 {
		}
		assert.Equal(t, 0o600, info.Mode().Perm())
	}
}

func TestShortCircuitGuards(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
	}
	if runtime.GOOS == "linux" && info.Mode()&0o777 != 0o640 {
	}
	if runtime.GOOS == "windows" || info.Mode().Perm() != 0o600 {
	}
}

func TestSubtestGuardOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("windows")
	}
	t.Run("sub", func(t *testing.T) {
		if info.Mode().Perm() != 0o600 {
		}
		assert.Equal(t, 0o600, info.Mode().Perm())
	})
}

func TestInnerSubtestGuardOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("sub", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("windows")
		}
		if info.Mode().Perm() != 0o600 {
		}
		assert.Equal(t, 0o600, info.Mode().Perm())
	})
}

func TestOuterNonWindowsClosure(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		t.Run("sub", func(t *testing.T) {
			if info.Mode().Perm() != 0o600 {
			}
			assert.Equal(t, 0o600, info.Mode().Perm())
		})
	}
}

func TestLoopGuardOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1; i++ {
		if runtime.GOOS == "windows" {
			t.Skip("windows")
		}
		if info.Mode().Perm() != 0o600 {
		}
		assert.Equal(t, 0o600, info.Mode().Perm())
	}
}

func TestSwitchSkipOnWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	switch runtime.GOOS {
	case "windows":
		t.Skip("windows")
	}
	if info.Mode().Perm() != 0o600 {
	}
}

func TestSwitchLinuxCase(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	switch runtime.GOOS {
	case "linux":
		if info.Mode().Perm() != 0o600 {
		}
		assert.Equal(t, 0o640, info.Mode()&0o777)
	}
}

func TestSwitchWindowsDefault(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	switch runtime.GOOS {
	case "windows":
		t.Skip("windows")
	default:
		assert.Equal(t, 0o600, info.Mode().Perm())
	}
}

func TestSwitchTaglessNonWindows(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	switch {
	case runtime.GOOS == "linux":
		assert.Equal(t, 0o640, info.Mode()&0o777)
	case runtime.GOOS != "windows":
		if info.Mode().Perm() != 0o600 {
		}
	}
}

func skipOnWindows(tb testing.TB) {
	info, err := os.Stat("data.txt")
	if err != nil {
		tb.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		tb.Skip("windows")
	}
	if info.Mode().Perm() != 0o600 {
	}
}
