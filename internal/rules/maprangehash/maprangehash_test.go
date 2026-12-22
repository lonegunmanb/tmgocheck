package maprangehash_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/lonegunmanb/tmgocheck/internal/rules/maprangehash"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), maprangehash.Analyzer, "positive", "negative", "generated")
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	t.Run("nil type info", func(t *testing.T) {
		runWithPass(t, &analysis.Pass{
			Analyzer:  maprangehash.Analyzer,
			Fset:      token.NewFileSet(),
			Files:     []*ast.File{},
			ResultOf:  map[*analysis.Analyzer]any{inspect.Analyzer: inspector.New([]*ast.File{})},
			TypesInfo: nil,
		})
	})

	t.Run("empty type info with parsed file", func(t *testing.T) {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "missing.go", "package p\nimport \"crypto/sha256\"\nfunc f(m map[string]string) { h := sha256.New(); for _, v := range m { _, _ = h.Write([]byte(v)) } }\n", 0)
		if err != nil {
			t.Fatalf("parse file: %v", err)
		}
		runWithPass(t, &analysis.Pass{
			Analyzer:  maprangehash.Analyzer,
			Fset:      fset,
			Files:     []*ast.File{file},
			ResultOf:  map[*analysis.Analyzer]any{inspect.Analyzer: inspector.New([]*ast.File{file})},
			TypesInfo: &types.Info{},
		})
	})
}

func runWithPass(t *testing.T, pass *analysis.Pass) {
	t.Helper()
	if _, err := maprangehash.Analyzer.Run(pass); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
}
