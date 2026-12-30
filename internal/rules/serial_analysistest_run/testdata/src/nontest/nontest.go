package nontest

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestLoopInOrdinaryFile(t *testing.T) {
	for _, pattern := range []string{"one", "two"} {
		analysistest.Run(t, "testdata", nil, pattern)
	}
}

func TestSequentialCallsInOrdinaryFile(t *testing.T) {
	analysistest.Run(t, "testdata", nil, "one")
	analysistest.RunWithSuggestedFixes(t, "testdata", nil, "two")
	analysistest.Run(t, "testdata", nil, "three")
}
