package locked_method_without_lock_test

import (
	"go/ast"
	"go/token"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/locked_method_without_lock"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		locked_method_without_lock.Analyzer,
		"positive",
		"negative",
		"generated",
	)
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	pass := &analysis.Pass{
		Analyzer:  locked_method_without_lock.Analyzer,
		Fset:      token.NewFileSet(),
		Files:     []*ast.File{},
		TypesInfo: nil,
	}
	if _, err := locked_method_without_lock.Analyzer.Run(pass); err != nil {
		t.Fatalf("Analyzer.Run returned error: %v", err)
	}
}
