package positive

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSlashLiterals(t *testing.T) {
	dir := "root"

	strings.HasSuffix(filepath.Join(dir, "a", "b"), "a/b")                // want `filepath\.ToSlash`
	strings.HasPrefix(filepath.Join(dir, "a", "b"), "a/b")                // want `filepath\.ToSlash`
	strings.Contains(filepath.Join(dir, "a", "b"), "a/b")                 // want `filepath\.ToSlash`
	assert.Contains(t, filepath.Join(dir, "a", "b"), "a/b")               // want `filepath\.ToSlash`
	require.Contains(t, "a/b", filepath.Join(dir, "a", "b"))              // want `filepath\.ToSlash`
	assert.Equal(t, "dir/file.go", filepath.Join("dir", "file.go"))       // want `filepath\.ToSlash`
	require.Equal(t, filepath.Join("dir", "file.go"), "dir/file.go")      // want `filepath\.ToSlash`
	assert.EqualValues(t, "dir/file.go", filepath.Join("dir", "file.go")) // want `filepath\.ToSlash`
	assert.Exactly(t, filepath.Join("dir", "file.go"), "dir/file.go")     // want `filepath\.ToSlash`
}

func TestNormalizedHaystacks(t *testing.T) {
	dir := "root"
	out := "root/a/b"

	assert.Contains(t, filepath.ToSlash(out), filepath.Join(dir, "x"))                         // want `filepath\.ToSlash`
	require.Contains(t, path.Join("root", "a"), filepath.Join(dir, "x"))                       // want `filepath\.ToSlash`
	strings.HasPrefix(filepath.ToSlash(out), filepath.Join(dir, "x"))                          // want `filepath\.ToSlash`
	strings.HasSuffix(filepath.ToSlash(out), filepath.Join(dir, "x"))                          // want `filepath\.ToSlash`
	strings.Contains(filepath.ToSlash(out), filepath.Join(dir, "x"))                           // want `filepath\.ToSlash`
	assert.Contains(t, strings.ReplaceAll(out, "\\", "/"), filepath.Join(dir, "x"))            // want `filepath\.ToSlash`
	assert.Contains(t, fmt.Sprintf("path=%s", filepath.ToSlash(out)), filepath.Join(dir, "x")) // want `filepath\.ToSlash`
	assert.Contains(t, fmt.Sprintf("root/%s", "x"), filepath.Join(dir, "x"))                   // want `filepath\.ToSlash`
	u := url.URL{Scheme: "file", Path: "/root/a"}
	assert.Contains(t, u.String(), filepath.Join(dir, "x"))          // want `filepath\.ToSlash`
	assert.Contains(t, url.PathEscape(out), filepath.Join(dir, "x")) // want `filepath\.ToSlash`
	data, err := json.Marshal(map[string]string{"path": out})
	if err != nil {
		t.Fatal(err)
	}
	assert.Contains(t, string(data), filepath.Join(dir, "x"))        // want `filepath\.ToSlash`
	assert.Contains(t, normalizeValue(out), filepath.Join(dir, "x")) // want `filepath\.ToSlash`
}

func normalizeValue(value string) string {
	return filepath.ToSlash(value)
}

func TestRawHaystackWithNormalizedNeedle(t *testing.T) {
	rawPath := filepath.Join("root", "a", "b")
	otherPath := filepath.Join("a", "b")

	strings.Contains(filepath.Join("root", "a", "b"), filepath.ToSlash(filepath.Join("a", "b"))) // want `filepath\.ToSlash`
	strings.HasPrefix(rawPath, filepath.ToSlash(otherPath))                                      // want `filepath\.ToSlash`
	strings.HasSuffix(rawPath, filepath.ToSlash(otherPath))                                      // want `filepath\.ToSlash`
	assert.Contains(t, rawPath, filepath.ToSlash(otherPath))                                     // want `filepath\.ToSlash`
	require.Contains(t, rawPath, filepath.ToSlash(otherPath))                                    // want `filepath\.ToSlash`
}

func TestEqualityWithNormalizedPathOperand(t *testing.T) {
	assert.Equal(t, filepath.ToSlash(filepath.Join("root", "a")), filepath.Join("root", "a"))       // want `filepath\.ToSlash`
	assert.Equal(t, filepath.Join("root", "a"), filepath.ToSlash(filepath.Join("root", "a")))       // want `filepath\.ToSlash`
	require.Equal(t, filepath.ToSlash(filepath.Join("root", "a")), filepath.Join("root", "a"))      // want `filepath\.ToSlash`
	require.Equal(t, filepath.Join("root", "a"), filepath.ToSlash(filepath.Join("root", "a")))      // want `filepath\.ToSlash`
	assert.EqualValues(t, filepath.ToSlash(filepath.Join("root", "a")), filepath.Join("root", "a")) // want `filepath\.ToSlash`
	assert.Exactly(t, filepath.Join("root", "a"), filepath.ToSlash(filepath.Join("root", "a")))     // want `filepath\.ToSlash`
}

func TestLocalVariablesAndTempDir(t *testing.T) {
	dir := "root"
	out := "root/a"
	joined := filepath.Join(dir, "x")

	assert.Contains(t, filepath.ToSlash(out), joined) // want `filepath\.ToSlash`
	temp := t.TempDir()
	assert.Contains(t, filepath.ToSlash(out), temp)        // want `filepath\.ToSlash`
	assert.Contains(t, filepath.ToSlash(out), t.TempDir()) // want `filepath\.ToSlash`

	var assigned string
	assigned = filepath.Join(dir, "y")
	assert.Contains(t, filepath.ToSlash(out), assigned) // want `filepath\.ToSlash`

	alias := joined
	assert.Contains(t, filepath.ToSlash(out), alias) // want `filepath\.ToSlash`

	normalizedOut := filepath.ToSlash(out)
	assert.Contains(t, normalizedOut, filepath.Join(dir, "z")) // want `filepath\.ToSlash`
}

func TestAssertionsMethods(t *testing.T) {
	dir := "root"
	out := "root/a"
	assertions := assert.New(t)
	assertions.Contains(filepath.ToSlash(out), filepath.Join(dir, "x"))    // want `filepath\.ToSlash`
	assertions.Equal("dir/file.go", filepath.Join("dir", "file.go"))       // want `filepath\.ToSlash`
	assertions.EqualValues("dir/file.go", filepath.Join("dir", "file.go")) // want `filepath\.ToSlash`
	assertions.Exactly("dir/file.go", filepath.Join("dir", "file.go"))     // want `filepath\.ToSlash`
	required := require.New(t)
	required.Contains(filepath.ToSlash(out), filepath.Join(dir, "x"))                         // want `filepath\.ToSlash`
	required.Equal("dir/file.go", filepath.Join("dir", "file.go"))                            // want `filepath\.ToSlash`
	(*assert.Assertions).Contains(assertions, filepath.ToSlash(out), filepath.Join(dir, "x")) // want `filepath\.ToSlash`
}
