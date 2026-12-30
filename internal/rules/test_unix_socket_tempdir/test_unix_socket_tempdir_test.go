package test_unix_socket_tempdir_test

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
		return a.Name == "test_unix_socket_tempdir"
	})
	if index < 0 {
		t.Fatal("registry does not contain test_unix_socket_tempdir")
	}

	// Keep all fixture packages in one analysistest invocation so package loading
	// and analyzer execution stay batched.
	analysistest.Run(t, testdata, analyzers[index], "positive", "negative", "nontest")
}
