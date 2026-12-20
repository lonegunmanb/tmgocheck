package dtoomitempty_test

import (
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/dtoomitempty"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		dtoomitempty.Analyzer,
		"positive",
		"negative",
		"generated",
		"reused",
	)
}
