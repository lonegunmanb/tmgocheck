package grpc_server_stream_send_concurrent_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/grpc_server_stream_send_concurrent"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		grpc_server_stream_send_concurrent.Analyzer,
		"positive",
		"negative",
		"generated",
		"testfile",
	)
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import (
	"context"
	"sync"
)

type stream interface {
	SetHeader(any) error
	SendHeader(any) error
	SetTrailer(any)
	Context() context.Context
	SendMsg(any) error
	RecvMsg(any) error
	Send(any) error
}

func send(stream stream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		_ = stream.Send(nil)
	}()
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", source, parser.ParseComments)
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
		if _, err := grpc_server_stream_send_concurrent.Analyzer.Run(pass); err != nil {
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
			source:   "//line hidden_test.go:1\npackage fixture\nimport \"context\"\ntype md map[string][]string\ntype stream interface { SetHeader(md) error; SendHeader(md) error; SetTrailer(md); Context() context.Context; SendMsg(any) error; RecvMsg(any) error; Send(any) error }\nfunc send(stream stream) { go func() { _ = stream.Send(nil) }() }\n",
			want:     1,
		},
		{
			filename: "production_test.go",
			source:   "//line production.go:1\npackage fixture\nimport \"context\"\ntype md map[string][]string\ntype stream interface { SetHeader(md) error; SendHeader(md) error; SetTrailer(md); Context() context.Context; SendMsg(any) error; RecvMsg(any) error; Send(any) error }\nfunc send(stream stream) { go func() { _ = stream.Send(nil) }() }\n",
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
		if _, err := grpc_server_stream_send_concurrent.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run %s: %v", tc.filename, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %d diagnostics, want %d", tc.filename, got, tc.want)
		}
	}
}
