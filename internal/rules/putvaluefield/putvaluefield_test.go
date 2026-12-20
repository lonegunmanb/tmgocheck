package putvaluefield_test

import (
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/putvaluefield"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		putvaluefield.Analyzer,
		"positive",
		"negative",
		"generated",
		"generateddefined",
	)
}
