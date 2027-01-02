package test_unix_perm_assert_unconditional_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_unix_perm_assert_unconditional"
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
		"generated",
		"nontest",
	)
}

func registeredAnalyzer(t *testing.T) *analysis.Analyzer {
	t.Helper()

	analyzers, err := rules.Analyzers()
	if err != nil {
		t.Fatalf("load analyzer registry: %v", err)
	}
	index := slices.IndexFunc(analyzers, func(analyzer *analysis.Analyzer) bool {
		return analyzer != nil && analyzer.Name == "test_unix_perm_assert_unconditional"
	})
	if index < 0 {
		t.Fatal("registry does not contain test_unix_perm_assert_unconditional")
	}
	return analyzers[index]
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import (
	"io/fs"
	"os"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSample(t *testing.T) {
	info, err := os.Stat("file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions")
	}
	if info.Mode().Perm() != 0o600 {
		_ = fs.FileMode(0o644)
	}
	assert.Equal(t, 0o700, info.Mode().Perm())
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
		if _, err := test_unix_perm_assert_unconditional.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run with incomplete type info: %v", err)
		}
	}
}

func TestRunDoesNotPanicWithNilPass(t *testing.T) {
	if _, err := test_unix_perm_assert_unconditional.Analyzer.Run(nil); err != nil {
		t.Fatalf("Analyzer.Run with nil pass: %v", err)
	}
}
