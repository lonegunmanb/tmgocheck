package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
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
