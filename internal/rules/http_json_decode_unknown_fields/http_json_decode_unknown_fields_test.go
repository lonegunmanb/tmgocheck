package http_json_decode_unknown_fields_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
	"time"

	"github.com/lonegunmanb/tmgocheck/internal/rules/http_json_decode_unknown_fields"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		http_json_decode_unknown_fields.Analyzer,
		"positive",
		"negative",
		"generated",
		"testfile",
	)
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import (
	"encoding/json"
	"net/http"
)

func handler(w http.ResponseWriter, r *http.Request) {
	var dst struct{ Name string }
	_ = json.NewDecoder(r.Body).Decode(&dst)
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
		if _, err := http_json_decode_unknown_fields.Analyzer.Run(pass); err != nil {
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
			source:   "//line hidden_test.go:1\npackage fixture\nimport (\n\"encoding/json\"\n\"net/http\"\n)\ntype payload struct { Name string }\nfunc handle(w http.ResponseWriter, r *http.Request) { var dst payload; _ = json.NewDecoder(r.Body).Decode(&dst) }\n",
			want:     1,
		},
		{
			filename: "production_test.go",
			source:   "//line production.go:1\npackage fixture\nimport (\n\"encoding/json\"\n\"net/http\"\n)\ntype payload struct { Name string }\nfunc handle(w http.ResponseWriter, r *http.Request) { var dst payload; _ = json.NewDecoder(r.Body).Decode(&dst) }\n",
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
			Instances:  map[*ast.Ident]types.Instance{},
		}
		cfg := types.Config{Importer: importer.Default()}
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
		if _, err := http_json_decode_unknown_fields.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run %s: %v", tc.filename, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %d diagnostics, want %d", tc.filename, got, tc.want)
		}
	}
}

func TestAnalyzerTerminatesOnRecursiveNamedPointerTypes(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   int
	}{
		{
			name: "non-http recursive pointer allocation",
			source: `package fixture

type slot *slot

func prepend(next slot) slot {
	link := new(slot)
	*link = next
	return link
}
`,
			want: 0,
		},
		{
			name: "recursive pointer decode target",
			source: `package fixture

import (
	"encoding/json"
	"net/http"
)

type slot *slot

func decode(r *http.Request) error {
	var link slot
	return json.NewDecoder(r.Body).Decode(&link)
}
`,
			want: 1,
		},
		{
			name: "ordinary typed and open controls",
			source: `package fixture

import (
	"encoding/json"
	"net/http"
)

type payload struct {
	Name string
}

func decode(r *http.Request) error {
	var typed payload
	if err := json.NewDecoder(r.Body).Decode(&typed); err != nil {
		return err
	}
	var open map[string]any
	return json.NewDecoder(r.Body).Decode(&open)
}
`,
			want: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "fixture.go", tc.source, parser.ParseComments)
			if err != nil {
				t.Fatalf("parse source: %v", err)
			}
			info := &types.Info{
				Types:      make(map[ast.Expr]types.TypeAndValue),
				Defs:       make(map[*ast.Ident]types.Object),
				Uses:       make(map[*ast.Ident]types.Object),
				Selections: make(map[*ast.SelectorExpr]*types.Selection),
				Instances:  make(map[*ast.Ident]types.Instance),
			}
			cfg := types.Config{Importer: importer.Default(), GoVersion: "go1.26"}
			pkg, err := cfg.Check("fixture", fset, []*ast.File{file}, info)
			if err != nil {
				t.Fatalf("type check source: %v", err)
			}

			done := make(chan int, 1)
			go func() {
				got := 0
				pass := &analysis.Pass{
					Analyzer:  http_json_decode_unknown_fields.Analyzer,
					Fset:      fset,
					Files:     []*ast.File{file},
					Pkg:       pkg,
					TypesInfo: info,
					ResultOf: map[*analysis.Analyzer]any{
						inspect.Analyzer: inspector.New([]*ast.File{file}),
					},
					Report: func(analysis.Diagnostic) { got++ },
				}
				if _, err := http_json_decode_unknown_fields.Analyzer.Run(pass); err != nil {
					done <- -1
					return
				}
				done <- got
			}()

			select {
			case got := <-done:
				if got < 0 {
					t.Fatal("Analyzer.Run returned an error")
				}
				if got != tc.want {
					t.Fatalf("got %d diagnostics, want %d", got, tc.want)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("analyzer did not terminate on recursive named pointer type")
			}
		})
	}
}
