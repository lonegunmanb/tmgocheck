package nontest

import "testing"

func TestHelperInNonTestFile(t *testing.T) {
	t.Skip("non-test files are ignored")
}
