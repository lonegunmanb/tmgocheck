package test_tautology_assert_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_tautology_assert"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		registeredAnalyzer(t),
		"positive",
		"negative",
		"nontest",
		"generated",
	)
}

func registeredAnalyzer(t *testing.T) *analysis.Analyzer {
	t.Helper()

	analyzers, err := rules.Analyzers()
	if err != nil {
		t.Fatalf("load analyzer registry: %v", err)
	}
	index := slices.IndexFunc(analyzers, func(analyzer *analysis.Analyzer) bool {
		return analyzer != nil && analyzer.Name == "test_tautology_assert"
	})
	if index < 0 {
		t.Fatal("registry does not contain test_tautology_assert")
	}
	return analyzers[index]
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSample(t *testing.T) {
	assert.Equal(t, "same", "same")
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample_test.go", source, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse source: %v", err)
	}
	insp := inspector.New([]*ast.File{file})

	cases := []*types.Info{
		nil,
		{},
	}
	for _, info := range cases {
		pass := &analysis.Pass{
			Fset:      fset,
			Files:     []*ast.File{file},
			TypesInfo: info,
			ResultOf: map[*analysis.Analyzer]any{
				inspect.Analyzer: insp,
			},
			Report: func(analysis.Diagnostic) {},
		}
		if _, err := test_tautology_assert.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run with incomplete type info: %v", err)
		}
	}
}

func TestRunDoesNotPanicWithNilPass(t *testing.T) {
	if _, err := test_tautology_assert.Analyzer.Run(nil); err != nil {
		t.Fatalf("Analyzer.Run with nil pass: %v", err)
	}
}
