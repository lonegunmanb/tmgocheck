package testportability_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/testportability"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		testportability.Analyzer,
		"positive",
		"negative",
		"generated",
		"nontest",
	)
}

func TestAnalyzerConfiguration(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		testportability.NewAnalyzer(testportability.Config{
			AllowedDirs:    []string{"testdata"},
			AllowedHelpers: []string{"allowedHelper"},
		}),
		"allowed",
	)
}

func TestAnalyzerFlagConfiguration(t *testing.T) {
	analyzer := testportability.NewAnalyzer(testportability.Config{})
	if err := analyzer.Flags.Set("allow-dirs", "testdata"); err != nil {
		t.Fatalf("set allow-dirs: %v", err)
	}
	if err := analyzer.Flags.Set("allow-helpers", "allowedHelper"); err != nil {
		t.Fatalf("set allow-helpers: %v", err)
	}
	analysistest.Run(t, analysistest.TestData(), analyzer, "allowed")
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import (
	"os"
	"os/exec"
)

func TestSample() {
	_, _ = os.MkdirTemp("testdata", "pattern")
	_ = exec.Command("go", "build", "-o", "app")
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
		if _, err := testportability.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run with incomplete type info: %v", err)
		}
	}
}
