package positive

import (
	"io/fs"
	"os"
	"testing"

	a "github.com/stretchr/testify/assert"
	r "github.com/stretchr/testify/require"
)

func TestImportAliases(t *testing.T) {
	info, err := os.Stat("data.txt")
	if err != nil {
		t.Fatal(err)
	}

	fsMode := fs.FileMode(0o640)
	var osMode os.FileMode = 0o750
	if info.Mode().Perm() != fsMode { // want `fine-grained Unix permission 0o640`
		t.Fatal("mode")
	}
	if info.Mode()&fs.ModePerm != osMode { // want `fine-grained Unix permission 0o750`
		t.Fatal("mode")
	}

	const constMode = fs.FileMode(0o644)
	a.Equal(t, constMode, info.Mode().Perm()) // want `fine-grained Unix permission 0o644`
	r.NotEqual(t, info.Mode().Perm(), 0o600)  // want `fine-grained Unix permission 0o600`

	assertions := a.New(t)
	assertions.Equal(os.FileMode(0o700), info.Mode().Perm())        // want `fine-grained Unix permission 0o700`
	(*a.Assertions).NotEqual(assertions, 0o755, info.Mode().Perm()) // want `fine-grained Unix permission 0o755`
}
