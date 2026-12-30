package negative

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestOneBatchedCall(t *testing.T) {
	analysistest.Run(t, "testdata", nil, "one", "two", "three")
}

func TestTwoSequentialCalls(t *testing.T) {
	analysistest.Run(t, "testdata", nil, "one")
	analysistest.RunWithSuggestedFixes(t, "testdata", nil, "two")
}

func TestParallelSubtestInLoop(t *testing.T) {
	for _, pattern := range []string{"one", "two"} {
		t.Run(pattern, func(sub *testing.T) {
			sub.Parallel()
			analysistest.Run(sub, "testdata", nil, pattern)
			analysistest.RunWithSuggestedFixes(sub, "testdata", nil, pattern)
		})
	}
}

func TestParallelSubtestDoesNotCount(t *testing.T) {
	analysistest.Run(t, "testdata", nil, "one")
	t.Run("parallel", func(t *testing.T) {
		analysistest.RunWithSuggestedFixes(t, "testdata", nil, "two")
		t.Parallel()
	})
	t.Run("serial", func(t *testing.T) {
		analysistest.Run(t, "testdata", nil, "three")
	})
}

func TestLoopInsideParallelSubtest(t *testing.T) {
	t.Run("parallel", func(t *testing.T) {
		t.Parallel()
		for _, pattern := range []string{"one", "two"} {
			analysistest.RunWithSuggestedFixes(t, "testdata", nil, pattern)
		}
	})
}

func TestOtherAnalysistestFunctionInLoop(t *testing.T) {
	for range 3 {
		_ = analysistest.TestData()
	}
}

func runHelper(t *testing.T) {
	analysistest.Run(t, "testdata", nil, "one")
	analysistest.RunWithSuggestedFixes(t, "testdata", nil, "two")
	analysistest.Run(t, "testdata", nil, "three")
	for _, pattern := range []string{"one", "two"} {
		analysistest.Run(t, "testdata", nil, pattern)
	}
}
