package test_build_windows_exe_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/test_build_windows_exe"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/packages"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		test_build_windows_exe.Analyzer,
		"positive",
		"negative",
		"generated",
		"nontest",
		"outputlocals",
		"goos",
		"buildheader",
		"archmatch",
		"buildmode",
		"goosconst",
		"switchdefault",
	)
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import (
	"os/exec"
	"path/filepath"
)

func TestSample() {
	_ = exec.Command("go", "build", "-o", "app")
	_ = exec.Command("go", "build", "-o", filepath.Join("bin", "app"))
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
		if _, err := test_build_windows_exe.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run with incomplete type info: %v", err)
		}
	}
}

func TestCustomBuildTagWindowsCompatibility(t *testing.T) {
	t.Setenv("GOFLAGS", "-tags=integration")
	dir := writeFixtureModule(t, map[string]string{
		"fixture.go": "package fixture\n",
		"integration_test.go": `//go:build integration

package fixture

import (
	"os/exec"
	"testing"
)

func TestIntegrationBuild(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
`,
		"integration_notwindows_test.go": `//go:build integration && !windows

package fixture

import (
	"os/exec"
	"testing"
)

func TestIntegrationNotWindowsBuild(t *testing.T) {
	_ = exec.Command("go", "build", "-o", "app")
}
`,
	})

	listCmd := exec.Command("go", "list", "-f", "{{.TestGoFiles}}", ".")
	listCmd.Dir = dir
	listCmd.Env = overrideEnv(map[string]string{
		"GOOS":        "windows",
		"GOARCH":      "amd64",
		"CGO_ENABLED": "0",
		"GOFLAGS":     "-tags=integration",
	})
	listOut, err := listCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("windows go list: %v\n%s", err, listOut)
	}
	if !strings.Contains(string(listOut), "integration_test.go") {
		t.Fatalf("windows go list did not include integration_test.go: %s", listOut)
	}
	if strings.Contains(string(listOut), "integration_notwindows_test.go") {
		t.Fatalf("windows go list unexpectedly included integration_notwindows_test.go: %s", listOut)
	}

	diagnostics := loadFixtureDiagnostics(t, dir, map[string]string{
		"GOOS":        "linux",
		"GOARCH":      "amd64",
		"CGO_ENABLED": "0",
		"GOFLAGS":     "-tags=integration",
	})
	integrationCount := countDiagnostics(diagnostics, "integration_test.go", `-o "app"`)
	notWindowsCount := countDiagnostics(diagnostics, "integration_notwindows_test.go", `-o "app"`)
	if integrationCount != 1 || notWindowsCount != 0 {
		t.Fatalf("diagnostics = %v, want one in integration_test.go and none in integration_notwindows_test.go", diagnostics)
	}
}

func TestSwitchDefaultReachabilityRegression(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	dir := writeFixtureModule(t, map[string]string{
		"fixture.go": "package fixture\n",
		"switch_test.go": `package fixture

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

func TestUnresolvedCaseDefault(t *testing.T) {
	platform := runtime.GOOS
	switch platform {
	case os.Getenv("SKIP_FIXTURE_GOOS"):
		t.Skip("configured skip")
	default:
		_ = exec.Command("go", "build", "-o", "app_unresolved")
	}
}

func TestTaglessConditionalCaseDefault(t *testing.T) {
	switch {
	case runtime.GOOS == "windows" && testing.Short():
		t.Skip("skip slow windows build")
	default:
		_ = exec.Command("go", "build", "-o", "app_tagless_cond")
	}
}

func TestGuaranteedWindowsCaseDefault(t *testing.T) {
	switch runtime.GOOS {
	case "windows":
		t.Skip("windows uses app_guaranteed.exe")
	default:
		_ = exec.Command("go", "build", "-o", "app_guaranteed")
	}
}

func TestTaglessGuaranteedWindowsCaseDefault(t *testing.T) {
	switch {
	case runtime.GOOS == "windows":
		t.Skip("windows uses app_tagless_guaranteed.exe")
	default:
		_ = exec.Command("go", "build", "-o", "app_tagless_guaranteed")
	}
}

func TestWindowsFallthroughDefault(t *testing.T) {
	switch runtime.GOOS {
	case "windows":
		fallthrough
	default:
		_ = exec.Command("go", "build", "-o", "app_fallthrough")
	}
}
`,
	})
	diagnostics := loadFixtureDiagnostics(t, dir, map[string]string{
		"GOOS":        "linux",
		"GOARCH":      "amd64",
		"CGO_ENABLED": "0",
		"GOFLAGS":     "",
	})
	expectations := map[string]int{
		"app_unresolved":         1,
		"app_tagless_cond":       1,
		"app_guaranteed":         0,
		"app_tagless_guaranteed": 0,
		"app_fallthrough":        1,
	}
	for name, want := range expectations {
		if got := countDiagnostics(diagnostics, "switch_test.go", `-o "`+name+`"`); got != want {
			t.Errorf("diagnostics for %s = %d, want %d (all diagnostics: %v)", name, got, want, diagnostics)
		}
	}
}

func TestPackageConstGOOSRegression(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	dir := writeFixtureModule(t, map[string]string{
		"fixture.go": "package fixture\n",
		"const_test.go": `package fixture

import (
	"os/exec"
	"runtime"
	"testing"
)

const onWindows = runtime.GOOS == "windows"

func TestPackageConstBranch(t *testing.T) {
	if onWindows {
		_ = exec.Command("go", "build", "-o", "app_windows")
	} else {
		_ = exec.Command("go", "build", "-o", "app_other")
	}
}

func TestPackageConstSkip(t *testing.T) {
	if onWindows {
		t.Skip("windows uses app_skipped.exe")
	}
	_ = exec.Command("go", "build", "-o", "app_skipped")
}
`,
	})
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			diagnostics := loadFixtureDiagnostics(t, dir, map[string]string{
				"GOOS":        goos,
				"GOARCH":      "amd64",
				"CGO_ENABLED": "0",
				"GOFLAGS":     "",
			})
			if got := countDiagnostics(diagnostics, "const_test.go", `-o "app_windows"`); got != 1 {
				t.Errorf("windows arm diagnostics = %d, want 1 (all: %v)", got, diagnostics)
			}
			for _, name := range []string{"app_other", "app_skipped"} {
				if got := countDiagnostics(diagnostics, "const_test.go", `-o "`+name+`"`); got != 0 {
					t.Errorf("diagnostics for %s = %d, want 0 (all: %v)", name, got, diagnostics)
				}
			}
		})
	}
}

func writeFixtureModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/fixture\n\ngo 1.20\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func overrideEnv(overrides map[string]string) []string {
	env := os.Environ()
	filtered := make([]string, 0, len(env)+len(overrides))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if _, ok := overrides[key]; ok {
			continue
		}
		filtered = append(filtered, entry)
	}
	for key, value := range overrides {
		filtered = append(filtered, key+"="+value)
	}
	return filtered
}

func loadFixtureDiagnostics(t *testing.T, dir string, env map[string]string) []string {
	t.Helper()
	pkgs, err := packages.Load(&packages.Config{
		Mode:  packages.LoadAllSyntax,
		Dir:   dir,
		Env:   overrideEnv(env),
		Tests: true,
	}, "./...")
	if err != nil {
		t.Fatalf("load packages: %v", err)
	}
	for _, pkg := range pkgs {
		for _, pkgErr := range pkg.Errors {
			t.Fatalf("load package %s: %v", pkg.ID, pkgErr)
		}
	}
	graph, err := checker.Analyze([]*analysis.Analyzer{test_build_windows_exe.Analyzer}, pkgs, &checker.Options{Sequential: true})
	if err != nil {
		t.Fatalf("analyze packages: %v", err)
	}
	var diagnostics []string
	for _, action := range graph.Roots {
		if action.Err != nil {
			t.Fatalf("analyze %s: %v", action, action.Err)
		}
		for _, diagnostic := range action.Diagnostics {
			position := action.Package.Fset.Position(diagnostic.Pos)
			diagnostics = append(diagnostics, filepath.Base(position.Filename)+":"+diagnostic.Message)
		}
	}
	return diagnostics
}

func countDiagnostics(diagnostics []string, filename, messagePart string) int {
	count := 0
	for _, diagnostic := range diagnostics {
		if strings.HasPrefix(diagnostic, filename+":") && strings.Contains(diagnostic, messagePart) {
			count++
		}
	}
	return count
}
