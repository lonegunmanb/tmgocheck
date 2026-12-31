package test_bruteforce_goroutine_loop_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_bruteforce_goroutine_loop"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func TestAnalyzer(t *testing.T) {
	results := analysistest.Run(
		t,
		analysistest.TestData(),
		registeredAnalyzer(t),
		"positive",
		"negative",
		"benchmark",
		"nontest",
		"helper",
		"generated",
	)
	assertRemediationAdvice(t, results)
}

func registeredAnalyzer(t *testing.T) *analysis.Analyzer {
	t.Helper()

	analyzers, err := rules.Analyzers()
	if err != nil {
		t.Fatalf("load analyzer registry: %v", err)
	}
	index := slices.IndexFunc(analyzers, func(analyzer *analysis.Analyzer) bool {
		return analyzer != nil && analyzer.Name == "test_bruteforce_goroutine_loop"
	})
	if index < 0 {
		t.Fatal("registry does not contain test_bruteforce_goroutine_loop")
	}
	return analyzers[index]
}

func assertRemediationAdvice(t *testing.T, results []*analysistest.Result) {
	t.Helper()

	required := []string{
		"deterministic synchronization",
		"close(start)",
		"channel/hook rendezvous",
		"testing/synctest",
		"2-4 goroutines",
		"1-5 rounds",
		"Benchmark*",
	}
	checked := 0
	for _, result := range results {
		if result == nil || result.Pass == nil {
			continue
		}
		for _, diagnostic := range result.Diagnostics {
			if !strings.Contains(diagnostic.Message, "brute-force goroutine loop") {
				continue
			}
			checked++
			for _, phrase := range required {
				if !strings.Contains(diagnostic.Message, phrase) {
					t.Errorf("diagnostic %q does not contain remediation phrase %q", diagnostic.Message, phrase)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("expected at least one brute-force goroutine loop diagnostic")
	}
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import "testing"

func TestSample(t *testing.T) {
	for i := 0; i < 100; i++ {
		go func() {}()
	}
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
		if _, err := test_bruteforce_goroutine_loop.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run with incomplete type info: %v", err)
		}
	}
}

func TestRunDoesNotPanicWithNilPass(t *testing.T) {
	if _, err := test_bruteforce_goroutine_loop.Analyzer.Run(nil); err != nil {
		t.Fatalf("Analyzer.Run with nil pass: %v", err)
	}
}
