package positive

import (
	"io/fs"
	"os"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPermBinaryComparisons(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}
	if 0o644 == info.Mode().Perm() { // want `fine-grained Unix permission 0o644`
		t.Fatal("mode")
	}
	if info.Mode().Perm() != fs.FileMode(0o700) { // want `fine-grained Unix permission 0o700`
		t.Fatal("mode")
	}
	if info.Mode().Perm() == os.FileMode(0o755) { // want `fine-grained Unix permission 0o755`
		t.Fatal("mode")
	}
	if info.Mode()&0o777 != 0o640 { // want `fine-grained Unix permission 0o640`
		t.Fatal("mode")
	}
	if info.Mode()&fs.ModePerm != fs.FileMode(0o750) { // want `fine-grained Unix permission 0o750`
		t.Fatal("mode")
	}
	if info.Mode()&os.ModePerm != 0o400 { // want `fine-grained Unix permission 0o400`
		t.Fatal("mode")
	}
	if 0o500 != info.Mode().Perm() { // want `fine-grained Unix permission 0o500`
		t.Fatal("mode")
	}
	if (info.Mode().Perm()) != (0o600) { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}
	if fs.FileMode.Perm(info.Mode()) != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}

	perm := info.Mode().Perm()
	if perm != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}
	masked := info.Mode() & 0o777
	if masked != 0o640 { // want `fine-grained Unix permission 0o640`
		t.Fatal("mode")
	}
	want := fs.FileMode(0o600)
	if perm != want { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}
}

func TestPermAssertions(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())          // want `fine-grained Unix permission 0o700`
	require.Equal(t, info.Mode().Perm(), fs.FileMode(0o600))         // want `fine-grained Unix permission 0o600`
	assert.EqualValues(t, 0o755, info.Mode().Perm())                 // want `fine-grained Unix permission 0o755`
	require.EqualValues(t, info.Mode()&0o777, 0o640)                 // want `fine-grained Unix permission 0o640`
	assert.NotEqual(t, 0o644, info.Mode().Perm())                    // want `fine-grained Unix permission 0o644`
	require.NotEqual(t, info.Mode()&fs.ModePerm, os.FileMode(0o750)) // want `fine-grained Unix permission 0o750`
	assert.Equal(t, 0o600, info.Mode().Perm(), "custom message")     // want `fine-grained Unix permission 0o600`

	assertions := assert.New(t)
	assertions.Equal(os.FileMode(0o600), info.Mode().Perm()) // want `fine-grained Unix permission 0o600`
	assertions.EqualValues(info.Mode().Perm(), 0o700)        // want `fine-grained Unix permission 0o700`
	assertions.NotEqual(0o750, info.Mode()&0o777)            // want `fine-grained Unix permission 0o750`

	required := require.New(t)
	required.Equal(info.Mode().Perm(), os.FileMode(0o644))    // want `fine-grained Unix permission 0o644`
	required.NotEqual(fs.FileMode(0o600), info.Mode().Perm()) // want `fine-grained Unix permission 0o600`

	(*assert.Assertions).Equal(assertions, 0o600, info.Mode().Perm())        // want `fine-grained Unix permission 0o600`
	(*require.Assertions).NotEqual(required, info.Mode()&os.ModePerm, 0o750) // want `fine-grained Unix permission 0o750`
}

func TestWindowsReachableAssertions(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS == "windows" {
		assert.Equal(t, 0o600, info.Mode().Perm()) // want `fine-grained Unix permission 0o600`
	}

	if runtime.GOOS != "windows" {
		t.Log("unix")
	} else {
		if info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
			t.Fatal("runs in the windows else branch")
		}
	}

	if runtime.GOOS == "windows" {
		t.Log("non-terminating windows branch")
	}
	if info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("runs on windows")
	}

	if runtime.GOOS == "windows" && testing.Short() {
		t.Skip("only skipped in short mode")
	}
	assert.Equal(t, 0o600, info.Mode().Perm()) // want `fine-grained Unix permission 0o600`

	if runtime.GOOS == "windows" {
		if testing.Short() {
			t.Skip("nested skip does not guard windows")
		}
	}
	assert.Equal(t, 0o600, info.Mode().Perm()) // want `fine-grained Unix permission 0o600`

	if runtime.GOOS == "windows" && info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("short-circuit is evaluated on windows")
	}
	if runtime.GOOS != "windows" || info.Mode()&0o777 != 0o640 { // want `fine-grained Unix permission 0o640`
		t.Fatal("short-circuit is evaluated on windows")
	}
	if runtime.GOOS == "linux" || info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("short-circuit is evaluated on windows")
	}
	if runtime.GOOS != "windows" || info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("short-circuit is evaluated on windows")
	}

	onWindows := runtime.GOOS == "windows"
	onWindows = false
	if onWindows {
		t.Skip("mutable alias cannot guard")
	}
	assert.Equal(t, 0o600, info.Mode().Perm()) // want `fine-grained Unix permission 0o600`
}

func TestWindowsReachableSwitch(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	switch runtime.GOOS {
	case "windows":
		assert.Equal(t, 0o600, info.Mode().Perm()) // want `fine-grained Unix permission 0o600`
	case "linux":
		t.Log("linux")
	}

	switch runtime.GOOS {
	case "linux":
		t.Skip("linux only")
	default:
		if info.Mode().Perm() != 0o600 { // want `fine-grained Unix permission 0o600`
			t.Fatal("default runs on windows")
		}
	}

	switch {
	case runtime.GOOS == "windows":
		assert.Equal(t, 0o700, info.Mode().Perm()) // want `fine-grained Unix permission 0o700`
	}
}
