package negative

import (
	"testing"

	"example.com/golang.org/x/tools/go/analysis/analysistest"
	at "golang.org/x/tools/go/analysis/analysistest"
)

func TestLookalikeImportInLoop(t *testing.T) {
	for _, pattern := range []string{"one", "two"} {
		analysistest.Run(t, "testdata", nil, pattern)
		analysistest.RunWithSuggestedFixes(t, "testdata", nil, pattern)
	}
}

func TestLookalikeImportDoesNotCount(t *testing.T) {
	at.Run(t, "testdata", nil, "one")
	at.RunWithSuggestedFixes(t, "testdata", nil, "two")
	analysistest.Run(t, "testdata", nil, "three")
	analysistest.RunWithSuggestedFixes(t, "testdata", nil, "four")
}
