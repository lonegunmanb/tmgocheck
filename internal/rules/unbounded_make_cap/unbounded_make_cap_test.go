package unbounded_make_cap_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/unbounded_make_cap"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		unbounded_make_cap.Analyzer,
		"positive",
		"negative",
		"generated",
		"testfile",
	)
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

func f(n int) {
	_ = make([]byte, n)
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", source, parser.ParseComments)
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
		if _, err := unbounded_make_cap.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run with incomplete type info: %v", err)
		}
	}
}

func TestPhysicalFilenameTestExemption(t *testing.T) {
	cases := []struct {
		filename string
		source   string
		want     int
	}{
		{
			filename: "production.go",
			source:   "//line allocation_test.go:1\npackage fixture\nfunc buffer(n int) []byte { return make([]byte, n) }\n",
			want:     1,
		},
		{
			filename: "production_test.go",
			source:   "//line allocation.go:1\npackage fixture\nfunc buffer(n int) []byte { return make([]byte, n) }\n",
			want:     0,
		},
	}
	for _, tc := range cases {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, tc.filename, tc.source, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", tc.filename, err)
		}
		info := &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Uses:       map[*ast.Ident]types.Object{},
			Defs:       map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
		}
		var cfg types.Config
		pkg, err := cfg.Check("fixture", fset, []*ast.File{file}, info)
		if err != nil {
			t.Fatalf("type check %s: %v", tc.filename, err)
		}
		got := 0
		pass := &analysis.Pass{
			Fset:      fset,
			Files:     []*ast.File{file},
			Pkg:       pkg,
			TypesInfo: info,
			ResultOf: map[*analysis.Analyzer]any{
				inspect.Analyzer: inspector.New([]*ast.File{file}),
			},
			Report: func(analysis.Diagnostic) { got++ },
		}
		if _, err := unbounded_make_cap.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run %s: %v", tc.filename, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %d diagnostics, want %d", tc.filename, got, tc.want)
		}
	}
}
