package test_no_long_sleep_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
	"time"

	"github.com/lonegunmanb/tmgocheck/internal/rules/test_no_long_sleep"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		test_no_long_sleep.Analyzer,
		"positive",
		"negative",
		"generated",
		"lined",
		"nontest",
	)
}

func TestAnalyzerConfiguration(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		test_no_long_sleep.NewAnalyzer(test_no_long_sleep.Config{
			Threshold: 100 * time.Millisecond,
		}),
		"threshold",
	)
}

func TestAnalyzerFlagConfiguration(t *testing.T) {
	analyzer := test_no_long_sleep.NewAnalyzer(test_no_long_sleep.Config{})
	if err := analyzer.Flags.Set("threshold", "100ms"); err != nil {
		t.Fatalf("set threshold: %v", err)
	}
	analysistest.Run(t, analysistest.TestData(), analyzer, "threshold")
}

func TestConfigValidate(t *testing.T) {
	cases := []struct {
		name    string
		config  test_no_long_sleep.Config
		wantErr bool
	}{
		{name: "zero uses default"},
		{name: "positive", config: test_no_long_sleep.Config{Threshold: time.Second}},
		{name: "negative", config: test_no_long_sleep.Config{Threshold: -time.Millisecond}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.config.Validate()
			if tc.wantErr && err == nil {
				t.Fatal("Validate() accepted invalid config")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("Validate() rejected valid config: %v", err)
			}
		})
	}
}

func TestConfigUnmarshalJSON(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    time.Duration
		wantErr bool
	}{
		{name: "duration string", input: `{"threshold":"500ms"}`, want: 500 * time.Millisecond},
		{name: "nanoseconds", input: `{"threshold":250000000}`, want: 250 * time.Millisecond},
		{name: "empty", input: `{}`, want: 0},
		{name: "null", input: `{"threshold":null}`, want: 0},
		{name: "invalid string", input: `{"threshold":"soon"}`, wantErr: true},
		{name: "invalid type", input: `{"threshold":true}`, wantErr: true},
		{name: "unknown field", input: `{"other":1}`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var config test_no_long_sleep.Config
			err := json.Unmarshal([]byte(tc.input), &config)
			if tc.wantErr {
				if err == nil {
					t.Fatal("UnmarshalJSON() accepted invalid input")
				}
				return
			}
			if err != nil {
				t.Fatalf("UnmarshalJSON() error: %v", err)
			}
			if config.Threshold != tc.want {
				t.Fatalf("Threshold = %s, want %s", config.Threshold, tc.want)
			}
		})
	}
}

func TestNonPositiveThresholdFlagReturnsError(t *testing.T) {
	analyzer := test_no_long_sleep.NewAnalyzer(test_no_long_sleep.Config{})
	if err := analyzer.Flags.Set("threshold", "0s"); err != nil {
		t.Fatalf("set threshold: %v", err)
	}
	_, err := analyzer.Run(&analysis.Pass{})
	if err == nil {
		t.Fatal("Analyzer.Run() accepted non-positive threshold")
	}
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import "time"

func TestSample(t *testing.T) {
	time.Sleep(500 * time.Millisecond)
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
		if _, err := test_no_long_sleep.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run with incomplete type info: %v", err)
		}
	}
}
