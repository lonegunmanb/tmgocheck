package deferunlock_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/deferunlock"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		deferunlock.Analyzer,
		"positive",
		"negative",
		"generated",
	)
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	t.Run("nil type info", func(t *testing.T) {
		runWithPass(t, &analysis.Pass{
			Analyzer:  deferunlock.Analyzer,
			Fset:      token.NewFileSet(),
			Files:     []*ast.File{},
			ResultOf:  map[*analysis.Analyzer]any{inspect.Analyzer: inspector.New([]*ast.File{})},
			TypesInfo: nil,
		})
	})

	t.Run("empty type info with parsed file", func(t *testing.T) {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "missing.go", "package p\nimport \"sync\"\nfunc f() { var mu sync.Mutex; mu.Lock(); defer mu.Unlock(); mu.Unlock() }\n", 0)
		if err != nil {
			t.Fatalf("parse file: %v", err)
		}
		runWithPass(t, &analysis.Pass{
			Analyzer:  deferunlock.Analyzer,
			Fset:      fset,
			Files:     []*ast.File{file},
			ResultOf:  map[*analysis.Analyzer]any{inspect.Analyzer: inspector.New([]*ast.File{file})},
			TypesInfo: &types.Info{},
		})
	})
}

func runWithPass(t *testing.T, pass *analysis.Pass) {
	t.Helper()
	if _, err := deferunlock.Analyzer.Run(pass); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
}
