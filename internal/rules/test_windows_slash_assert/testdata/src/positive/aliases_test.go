package positive

import (
	fpath "path/filepath"
	str "strings"
	"testing"

	. "github.com/stretchr/testify/assert"
)

func TestAliasesAndDotImports(t *testing.T) {
	dir := "root"
	out := "root/a"
	Contains(t, fpath.ToSlash(out), fpath.Join(dir, "x")) // want `filepath\.ToSlash`
	str.HasSuffix(fpath.Join(dir, "a"), "a/b")            // want `filepath\.ToSlash`
}
