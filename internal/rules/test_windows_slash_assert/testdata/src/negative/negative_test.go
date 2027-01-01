package negative

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlainStringsWithoutNormalizationEvidence(t *testing.T) {
	dir := "root"
	out := "root/a/b"
	err := errors.New("root/a/b")

	assert.Contains(t, out, filepath.Join(dir, "a", "b"))
	require.Contains(t, err.Error(), filepath.Join(dir, "a", "b"))
	assert.Contains(t, out, t.TempDir())
	assert.Contains(t, err.Error(), t.TempDir())
}

func TestOSNativeComparisons(t *testing.T) {
	dir := "root"
	out := "root/a"

	assert.Equal(t, filepath.Join(dir, "a"), filepath.Join(dir, "a"))
	require.Equal(t, filepath.Join(dir, "a"), filepath.Join(dir, "a"))
	assert.Equal(t, filepath.ToSlash(filepath.Join(dir, "a")), filepath.ToSlash(filepath.Join(dir, "a")))
	assert.Contains(t, filepath.ToSlash(filepath.Join(dir, "a", "b")), filepath.Join(dir, "a", "b"))
	assert.Contains(t, filepath.ToSlash(filepath.Join(dir, "a", "b")), "a/b")
	strings.HasSuffix(filepath.ToSlash(filepath.Join(dir, "a", "b")), "a/b")
	assert.Contains(t, filepath.ToSlash(out), filepath.ToSlash(filepath.Join(dir, "a")))
	assert.Contains(t, filepath.ToSlash(out), filepath.Clean(filepath.Join(dir, "a")))
	assert.Equal(t, "a/b", filepath.ToSlash(filepath.Join(dir, "a", "b")))
	assert.Equal(t, filepath.Clean(filepath.Join(dir, "a", "b")), filepath.Join(dir, "a", "b"))
}

func TestSingleSegmentLiterals(t *testing.T) {
	dir := "root"

	assert.Contains(t, dir, filepath.Join(dir, "a"))
	strings.HasSuffix(filepath.Join(dir, "a"), "a")
	assert.Contains(t, filepath.Join(dir, "a"), "a")
	assert.Equal(t, "a", filepath.Join(dir, "a"))
	assert.Equal(t, `C:\root\a`, filepath.Join("C:", "root", "a"))
	assert.Equal(t, "C:\\root\\a", filepath.Join("C:", "root", "a"))
}

func TestMutableAndWrappedLocals(t *testing.T) {
	dir := "root"
	out := "root/a"

	pathValue := filepath.Join(dir, "x")
	pathValue = filepath.Join(dir, "y")
	assert.Contains(t, filepath.ToSlash(out), pathValue)

	normalized := filepath.ToSlash(filepath.Join(dir, "x"))
	assert.Contains(t, normalized, filepath.Join(dir, "x"))
}

func checkUnknownOutputsAndNonNormalizingHelpers(t *testing.T, output string, err error) {
	dir := "root"

	assert.Contains(t, output, filepath.Join(dir, "x"))
	assert.Contains(t, err.Error(), filepath.Join(dir, "x"))
	assert.Contains(t, trimOutput(output), filepath.Join(dir, "x"))
}

func trimOutput(value string) string {
	return strings.TrimSpace(value)
}
