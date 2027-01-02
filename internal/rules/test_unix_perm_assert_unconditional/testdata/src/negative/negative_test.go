package negative

import (
	"io/fs"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type customMode fs.FileMode

func (m customMode) Perm() customMode {
	return m
}

type customIntMode int

func (m customIntMode) Perm() int {
	return int(m)
}

func TestWindowsObservableModes(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o666 {
		t.Fatal("windows writable mode")
	}
	if info.Mode().Perm() != 0o444 {
		t.Fatal("windows read-only mode")
	}
	if info.Mode().Perm() != 0o777 {
		t.Fatal("windows directory mode")
	}
	if info.Mode().Perm() != 0o555 {
		t.Fatal("windows read-only directory mode")
	}
	if info.Mode().Perm() != 0 {
		t.Fatal("zero mode")
	}
	if info.Mode()&0o777 != fs.ModePerm {
		t.Fatal("mode perm")
	}
	if info.Mode()&os.ModePerm != 0o666 {
		t.Fatal("windows writable mode")
	}
	if info.Mode().Perm() != os.ModePerm {
		t.Fatal("mode perm")
	}

	assert.Equal(t, 0o666, info.Mode().Perm())
	require.Equal(t, 0o444, info.Mode().Perm())
	assert.NotEqual(t, 0o777, info.Mode().Perm())
	assert.NotEqual(t, 0o555, info.Mode().Perm())
	require.NotEqual(t, 0, info.Mode().Perm())
	assert.Equal(t, fs.ModePerm, info.Mode().Perm())
}

func TestNonPermissionValues(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.Stat("other.txt")
	if err != nil {
		t.Fatal(err)
	}

	var integer int = 0o600
	if integer != 0o600 {
	}
	assert.Equal(t, 0o600, integer)

	if info.Mode() != 0o600 {
	}
	assert.Equal(t, 0o600, info.Mode())

	custom := customMode(0o600)
	if custom.Perm() != 0o600 {
	}
	customInt := customIntMode(0o600)
	if customInt.Perm() != 0o600 {
	}

	if info.Mode() != fs.ModeDir|0o755 {
	}
	if info.Mode() != 0o100600 {
	}
	if info.Mode().Perm() != fs.ModeDir|0o755 {
	}
	if info.Mode().Perm() != 0o100600 {
	}

	if info.Mode().Perm() != other.Mode().Perm() {
	}
	dynamic := func() fs.FileMode { return 0o644 }
	if info.Mode().Perm() != dynamic() {
	}
	assert.Equal(t, other.Mode().Perm(), info.Mode().Perm())
	assert.Equal(t, 0o600, dynamic())

	if fs.FileMode(0o600).Perm() == 0o600 {
	}
	if fs.FileMode(0o600) == 0o600 {
	}
	if fs.FileMode(0o600).Perm() == fs.FileMode(0o600) {
	}
	assert.Equal(t, 0o600, fs.FileMode(0o600).Perm())
}
