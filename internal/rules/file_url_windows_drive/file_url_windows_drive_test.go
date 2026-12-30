package file_url_windows_drive_test

import (
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	testdata := analysistest.TestData()

	analyzers, err := rules.Analyzers()
	if err != nil {
		t.Fatalf("load analyzer registry: %v", err)
	}
	index := slices.IndexFunc(analyzers, func(a *analysis.Analyzer) bool {
		return a.Name == "file_url_windows_drive"
	})
	if index < 0 {
		t.Fatal("registry does not contain file_url_windows_drive")
	}

	analysistest.Run(
		t,
		testdata,
		analyzers[index],
		"positive",
		"negative",
		"generated",
		"dedup",
		"pkgfact/provider",
		"pkgfact/consumer",
		"pkginit",
	)
}

func TestDedupDistinctColumns(t *testing.T) {
	testdata := analysistest.TestData()
	analyzers, err := rules.Analyzers()
	if err != nil {
		t.Fatalf("load analyzer registry: %v", err)
	}
	index := slices.IndexFunc(analyzers, func(a *analysis.Analyzer) bool {
		return a.Name == "file_url_windows_drive"
	})
	if index < 0 {
		t.Fatal("registry does not contain file_url_windows_drive")
	}

	results := analysistest.Run(t, testdata, analyzers[index], "dedup")
	if len(results) != 1 || results[0].Pass == nil {
		t.Fatalf("unexpected analysistest results: %d", len(results))
	}
	byLine := make(map[int][]int)
	for _, diagnostic := range results[0].Diagnostics {
		position := results[0].Pass.Fset.Position(diagnostic.Pos)
		if !strings.HasSuffix(position.Filename, "dedup.go") {
			continue
		}
		byLine[position.Line] = append(byLine[position.Line], position.Column)
	}
	if len(byLine) != 2 {
		t.Fatalf("expected diagnostics on two source lines, got %v", byLine)
	}
	var sawPair, sawSingle bool
	for _, columns := range byLine {
		switch len(columns) {
		case 1:
			sawSingle = true
		case 2:
			if columns[0] == columns[1] {
				t.Fatalf("expected distinct columns for same-line constructions, got %v", columns)
			}
			sawPair = true
		}
	}
	if !sawPair || !sawSingle {
		t.Fatalf("expected two same-line diagnostics and one nested diagnostic, got %v", byLine)
	}
}

func TestRemedyDocumentation(t *testing.T) {
	testdata := analysistest.TestData()
	analyzers, err := rules.Analyzers()
	if err != nil {
		t.Fatalf("load analyzer registry: %v", err)
	}
	index := slices.IndexFunc(analyzers, func(a *analysis.Analyzer) bool {
		return a.Name == "file_url_windows_drive"
	})
	if index < 0 {
		t.Fatal("registry does not contain file_url_windows_drive")
	}
	analyzer := analyzers[index]
	for _, required := range []string{"url.URL", "Path", "leading slash", "drive letter"} {
		if !strings.Contains(analyzer.Doc, required) {
			t.Fatalf("analyzer Doc does not mention %q: %s", required, analyzer.Doc)
		}
	}

	results := analysistest.Run(t, testdata, analyzer, "positive")
	if len(results) == 0 {
		t.Fatalf("unexpected analysistest results: %d", len(results))
	}
	for _, result := range results {
		if result.Pass == nil {
			t.Fatal("analysistest result has no analysis pass")
		}
		for _, diagnostic := range result.Diagnostics {
			if !strings.Contains(diagnostic.Message, "url.URL") {
				continue
			}
			for _, required := range []string{"Path", "leading slash", "drive letter"} {
				if !strings.Contains(diagnostic.Message, required) {
					t.Fatalf("diagnostic mentioning url.URL does not mention %q: %s", required, diagnostic.Message)
				}
			}
		}
	}

	normalize := func(path string) string {
		return "/" + strings.TrimLeft(filepath.ToSlash(path), "/")
	}
	for _, testCase := range []struct {
		path string
		want string
	}{
		{path: "C:/cache", want: "file:///C:/cache"},
		{path: "/tmp/cache", want: "file:///tmp/cache"},
	} {
		value := url.URL{Scheme: "file", Path: normalize(testCase.path)}
		if got := value.String(); got != testCase.want {
			t.Fatalf("normalized url.URL for %q = %q, want %q", testCase.path, got, testCase.want)
		}
	}
}
