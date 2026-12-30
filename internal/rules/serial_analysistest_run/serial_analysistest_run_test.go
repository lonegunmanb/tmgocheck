package serial_analysistest_run_test

import (
	"slices"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	testdata := analysistest.TestData()
	// PENDING_IMPL: Remove this skip once the analyzer is registered.
	t.Skip("pending implementation in next worker")

	analyzers, err := rules.Analyzers()
	if err != nil {
		t.Fatalf("load analyzer registry: %v", err)
	}
	index := slices.IndexFunc(analyzers, func(a *analysis.Analyzer) bool {
		return a.Name == "serial_analysistest_run"
	})
	if index < 0 {
		t.Fatal("registry does not contain serial_analysistest_run")
	}

	analysistest.Run(t, testdata, analyzers[index], "positive", "negative", "nontest")
}
