package positive

import (
	"testing"

	. "golang.org/x/tools/go/analysis/analysistest"
)

func TestDotImportInLoop(t *testing.T) {
	for _, pattern := range []string{"one", "two"} {
		RunWithSuggestedFixes(t, "testdata", nil, pattern) // want `analysistest`
	}
}
