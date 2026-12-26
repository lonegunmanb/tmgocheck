package test_tempdir_unclosed_resource_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/test_tempdir_unclosed_resource"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		test_tempdir_unclosed_resource.Analyzer,
		"positive",
		"negative",
		"nontest",
		"generated",
		"lined",
	)
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSample(t *testing.T) {
	f, _ := os.Create(filepath.Join(t.TempDir(), "a.txt"))
	_ = f
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample_test.go", source, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse source: %v", err)
	}
	insp := inspector.New([]*ast.File{file})

	for _, info := range []*types.Info{nil, {}} {
		pass := &analysis.Pass{
			Fset:      fset,
			Files:     []*ast.File{file},
			TypesInfo: info,
			ResultOf: map[*analysis.Analyzer]any{
				inspect.Analyzer: insp,
			},
			Report: func(analysis.Diagnostic) {},
		}
		if _, err := test_tempdir_unclosed_resource.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run with incomplete type info: %v", err)
		}
	}
}
