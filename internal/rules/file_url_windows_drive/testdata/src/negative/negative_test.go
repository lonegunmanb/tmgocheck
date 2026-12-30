package negative

import (
	"fmt"
	"testing"
)

func testLiteralURL(t *testing.T) string {
	_ = t
	return "file://" + "/literal/test/path"
}

func testSlashPrefixedURL(t *testing.T) string {
	path := t.TempDir()
	return fmt.Sprintf("file:///%s", path)
}
