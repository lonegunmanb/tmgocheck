package nontest

import (
	"path/filepath"
	"strings"
)

func helper() bool {
	return strings.HasSuffix(filepath.Join("root", "a", "b"), "a/b")
}
