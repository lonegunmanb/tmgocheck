package file_url_windows_drive_test

import (
	"slices"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	testdata := analysistest.TestData()
	// The analyzer is added to the registry by the implementation worker.
	t.Skip("pending implementation in next worker")

	analyzers, err := rules.Analyzers()
	if err != nil {
		t.Fatalf("load analyzer registry: %v", err)
	}
	index := slices.IndexFunc(analyzers, func(a *analysis.Analyzer) bool {
		return a.Name == "file_url_windows_drive"
	})
	if index < 0 {
		t.Fatal("registry does not contain file_url_windows_drive")
	}

	analysistest.Run(t, testdata, analyzers[index], "positive", "negative")
}
