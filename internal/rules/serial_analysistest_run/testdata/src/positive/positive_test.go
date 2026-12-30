package positive

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestForLoop(t *testing.T) {
	patterns := []string{"one", "two"}
	for i := 0; i < len(patterns); i++ {
		analysistest.Run(t, "testdata", nil, patterns[i]) // want `analysistest`
	}
}

func TestRangeLoopWithSuggestedFixes(t *testing.T) {
	for _, pattern := range []string{"one", "two"} {
		analysistest.RunWithSuggestedFixes(t, "testdata", nil, pattern) // want `analysistest`
	}
}

func TestSerialSubtestInLoop(t *testing.T) {
	t.Parallel()
	for _, pattern := range []string{"one", "two"} {
		t.Run(pattern, func(sub *testing.T) {
			analysistest.Run(sub, "testdata", nil, pattern) // want `analysistest`
		})
		t.Run(pattern+"/parallel", func(sub *testing.T) {
			sub.Parallel()
			analysistest.Run(sub, "testdata", nil, pattern)
		})
	}
}

func TestLoopInsideSerialSubtest(t *testing.T) {
	t.Run("serial", func(t *testing.T) {
		for _, pattern := range []string{"one", "two"} {
			analysistest.RunWithSuggestedFixes(t, "testdata", nil, pattern) // want `analysistest`
		}
	})
}

func TestThreeSequentialCalls(t *testing.T) {
	analysistest.Run(t, "testdata", nil, "one")
	analysistest.RunWithSuggestedFixes(t, "testdata", nil, "two")
	analysistest.Run(t, "testdata", nil, "three") // want `analysistest`
}

func TestMoreThanThreeSequentialCalls(t *testing.T) {
	analysistest.RunWithSuggestedFixes(t, "testdata", nil, "one")
	analysistest.Run(t, "testdata", nil, "two")
	analysistest.RunWithSuggestedFixes(t, "testdata", nil, "three") // want `analysistest`
	analysistest.Run(t, "testdata", nil, "four")
}

func TestSequentialCallsAcrossSerialSubtests(t *testing.T) {
	t.Run("one", func(t *testing.T) {
		analysistest.Run(t, "testdata", nil, "one")
	})
	t.Run("two", func(t *testing.T) {
		analysistest.RunWithSuggestedFixes(t, "testdata", nil, "two")
	})
	t.Run("three", func(t *testing.T) {
		analysistest.Run(t, "testdata", nil, "three") // want `analysistest`
	})
}

func TestSequentialCallsAcrossParentAndNestedSerialSubtests(t *testing.T) {
	analysistest.Run(t, "testdata", nil, "one")
	t.Run("serial", func(t *testing.T) {
		analysistest.Run(t, "testdata", nil, "two")
		t.Run("nested", func(t *testing.T) {
			analysistest.RunWithSuggestedFixes(t, "testdata", nil, "three") // want `analysistest`
		})
	})
}

func TestNestedParallelSubtestDoesNotExemptOuterLoop(t *testing.T) {
	t.Run("outer", func(t *testing.T) {
		for _, pattern := range []string{"one", "two"} {
			analysistest.Run(t, "testdata", nil, pattern) // want `analysistest`
		}
		t.Run("inner", func(t *testing.T) {
			t.Parallel()
			for _, pattern := range []string{"one", "two"} {
				analysistest.RunWithSuggestedFixes(t, "testdata", nil, pattern)
			}
		})
	})
}

func TestNestedParallelSubtestDoesNotExemptOuterSequentialCalls(t *testing.T) {
	t.Run("outer", func(t *testing.T) {
		analysistest.Run(t, "testdata", nil, "one")
		analysistest.RunWithSuggestedFixes(t, "testdata", nil, "two")
		analysistest.Run(t, "testdata", nil, "three") // want `analysistest`
		t.Run("inner", func(t *testing.T) {
			t.Parallel()
			for _, pattern := range []string{"one", "two"} {
				analysistest.RunWithSuggestedFixes(t, "testdata", nil, pattern)
			}
		})
	})
}

func TestNestedFuncLitParallelDoesNotExemptOuterCallback(t *testing.T) {
	t.Run("outer", func(t *testing.T) {
		for _, pattern := range []string{"one", "two"} {
			analysistest.Run(t, "testdata", nil, pattern) // want `analysistest`
		}
		_ = func(t *testing.T) {
			t.Parallel()
		}
	})
}
