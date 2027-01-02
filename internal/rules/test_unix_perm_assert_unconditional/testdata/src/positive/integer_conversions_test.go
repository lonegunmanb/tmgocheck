package positive

import (
	"io/fs"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func checkLosslessPermissionConversions(t *testing.T, info fs.FileInfo) {
	if int(info.Mode().Perm()) != 0o600 { // want `fine-grained Unix permission 0o600`
		t.Fatal("mode")
	}
	assert.Equal(t, 0o640, int(info.Mode().Perm()))                 // want `fine-grained Unix permission 0o640`
	assert.Equal(t, uint32(0o700), uint32(info.Mode()&os.ModePerm)) // want `fine-grained Unix permission 0o700`
	if int64(info.Mode().Perm()) != 0o644 {                         // want `fine-grained Unix permission 0o644`
		t.Fatal("mode")
	}
}
