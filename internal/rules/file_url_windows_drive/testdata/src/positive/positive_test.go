package positive

import (
	"fmt"
	"testing"
)

func tempDirURL(t *testing.T) string {
	dir := t.TempDir()
	return "file://" + dir // want "file URL"
}

func inlineTempDirURL(t *testing.T) string {
	return "file://" + t.TempDir() // want "file URL"
}

func formattedTempDirURL(t *testing.T) string {
	return fmt.Sprintf("file://%s", t.TempDir()) // want "file URL"
}
