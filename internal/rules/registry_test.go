package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/packages"
)

func TestRegistry(t *testing.T) {
	analyzers, err := Analyzers()
	if err != nil {
		t.Fatalf("load analyzers: %v", err)
	}

	names := make([]string, 0, len(analyzers))
	for _, analyzer := range analyzers {
		if analyzer == nil {
			t.Fatal("registry contains a nil analyzer")
		}
		if analyzer.Name == "" {
			t.Fatal("registry contains an analyzer without a name")
		}
		if !validRuleName(analyzer.Name) {
			t.Errorf("rule name %q must be a lowercase ASCII identifier", analyzer.Name)
		}
		names = append(names, analyzer.Name)
	}

	sorted := slices.Clone(names)
	slices.Sort(sorted)
	if !slices.Equal(names, sorted) {
		t.Errorf("registry is not sorted: got %v, want %v", names, sorted)
	}

	assertRulesDocumented(t, []string{"README.md", "README.zh-CN.md"}, names)
}

func validRuleName(name string) bool {
	for index, r := range name {
		if index == 0 {
			if r < 'a' || r > 'z' {
				return false
			}
			continue
		}
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}

	return name != ""
}

func repositoryRoot(t *testing.T) string {
	t.Helper()

	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot determine registry test path")
	}

	return filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
}

func extractRuleSection(contents []byte, filename string) ([]byte, error) {
	const startMarker = "<!-- rules:start -->"
	const endMarker = "<!-- rules:end -->"

	section := string(contents)
	start := strings.Index(section, startMarker)
	end := strings.Index(section, endMarker)
	if start < 0 || end < 0 || end < start {
		return nil, fmt.Errorf("%s is missing rule inventory markers", filename)
	}

	return []byte(section[start:end]), nil
}

func assertRulesDocumented(t *testing.T, filenames, names []string) {
	t.Helper()

	for _, filename := range filenames {
		contents, err := os.ReadFile(filepath.Join(repositoryRoot(t), filename))
		if err != nil {
			t.Fatalf("read %s: %v", filename, err)
		}

		section, err := extractRuleSection(contents, filename)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			row := "| `" + name + "` |"
			if !strings.Contains(string(section), row) {
				t.Errorf("%s rule inventory is missing %q", filename, name)
			}
		}
	}
}

func TestDefaultRegistryReportsSuffixOnce(t *testing.T) {
	analyzers, err := Analyzers()
	if err != nil {
		t.Fatalf("load analyzers: %v", err)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/dup\n\ngo 1.20\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	source := `package dup

import (
	"os"
	"os/exec"
	"testing"
)

func TestBuild(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
	_ = exec.Command("go", "build", "-o", "app.exe")
	_, _ = os.MkdirTemp("testdata", "pattern")
}
`
	if err := os.WriteFile(filepath.Join(dir, "dup_test.go"), []byte(source), 0o644); err != nil {
		t.Fatalf("write dup_test.go: %v", err)
	}

	pkgs, err := packages.Load(&packages.Config{
		Mode:  packages.LoadAllSyntax,
		Dir:   dir,
		Tests: true,
	}, "./...")
	if err != nil {
		t.Fatalf("load packages: %v", err)
	}
	if packages.PrintErrors(pkgs) > 0 {
		t.Fatal("packages contained errors")
	}

	graph, err := checker.Analyze(analyzers, pkgs, &checker.Options{Sequential: true})
	if err != nil {
		t.Fatalf("analyze packages: %v", err)
	}

	var suffixAtApp, suffixAtExe, suffixTotal, mkdirTemp int
	for _, action := range graph.Roots {
		if action.Err != nil {
			t.Fatalf("%s: %v", action, action.Err)
		}
		for _, diagnostic := range action.Diagnostics {
			position := action.Package.Fset.Position(diagnostic.Pos)
			if !strings.HasSuffix(position.Filename, "dup_test.go") {
				continue
			}
			if strings.Contains(diagnostic.Message, "missing the .exe suffix") {
				suffixTotal++
				if strings.Contains(diagnostic.Message, `-o "app"`) {
					suffixAtApp++
				}
				if strings.Contains(diagnostic.Message, `-o "app.exe"`) {
					suffixAtExe++
				}
			}
			if strings.Contains(diagnostic.Message, "os.MkdirTemp with relative dir") {
				mkdirTemp++
			}
		}
	}
	if suffixTotal != 1 || suffixAtApp != 1 || suffixAtExe != 0 {
		t.Errorf("suffix diagnostics: total=%d at app=%d at app.exe=%d, want total=1 at app=1 at app.exe=0", suffixTotal, suffixAtApp, suffixAtExe)
	}
	if mkdirTemp != 1 {
		t.Errorf("os.MkdirTemp diagnostics = %d, want 1", mkdirTemp)
	}
}
