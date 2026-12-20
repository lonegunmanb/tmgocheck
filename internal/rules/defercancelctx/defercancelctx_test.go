package defercancelctx_test

import (
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/defercancelctx"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		defercancelctx.Analyzer,
		"positive",
		"negative",
		"generated",
	)
}
