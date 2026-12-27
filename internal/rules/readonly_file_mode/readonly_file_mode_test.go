package readonly_file_mode_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/readonly_file_mode"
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
		readonly_file_mode.Analyzer,
		"positive",
		"negative",
		"generated",
	)
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import "os"

func sample() {
	_ = os.WriteFile("a.txt", nil, 0o444)
	_ = os.Chmod("a.txt", 0o400)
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
		if _, err := readonly_file_mode.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run with incomplete type info: %v", err)
		}
	}
}

func TestUTF8BOMBuildConstraints(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	cases := []struct {
		name   string
		header string
		want   int
	}{
		{
			name:   "bom linux only",
			header: "\ufeff//go:build linux",
			want:   0,
		},
		{
			name:   "bom linux or windows",
			header: "\ufeff//go:build linux || windows",
			want:   1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeFixtureModule(t, map[string]string{
				"fixture.go": "package fixture\n",
				"mode.go": tc.header + `

package fixture

import "os"

func writeFixture() error {
	return os.WriteFile("cache.txt", nil, 0o444)
}
`,
			})
			diagnostics := loadFixtureDiagnostics(t, dir, map[string]string{
				"GOOS":        "linux",
				"GOARCH":      "amd64",
				"GOAMD64":     "v1",
				"CGO_ENABLED": "0",
				"GOFLAGS":     "",
			})
			if got := countDiagnostics(diagnostics, "mode.go"); got != tc.want {
				t.Fatalf("mode.go diagnostics = %d, want %d (all diagnostics: %v)", got, tc.want, diagnostics)
			}
		})
	}
}

func TestWindowsArchitectureFeatureTags(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	dir := writeFixtureModule(t, map[string]string{
		"fixture.go": "package fixture\n",
		"arch.go": `//go:build linux || !amd64.v1

package fixture

import "os"

func arch() error {
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
		"linux_only.go": `//go:build linux

package fixture

import "os"

func linuxOnly() error {
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
		"amd64_v1_excluded.go": `//go:build linux || (windows && amd64 && !amd64.v1)

package fixture

import "os"

func amd64V1Excluded() error {
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
		"arm64_v9_5_excluded.go": `//go:build linux || (windows && arm64.v9.5 && !arm64.v8.0)

package fixture

import "os"

func arm64V95Excluded() error {
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
	})

	linuxAMD64 := map[string]string{
		"GOOS":        "linux",
		"GOARCH":      "amd64",
		"GOAMD64":     "v1",
		"CGO_ENABLED": "0",
		"GOFLAGS":     "",
	}
	windowsAMD64 := map[string]string{
		"GOOS":        "windows",
		"GOARCH":      "amd64",
		"GOAMD64":     "v1",
		"CGO_ENABLED": "0",
		"GOFLAGS":     "",
	}
	windowsARM64 := map[string]string{
		"GOOS":        "windows",
		"GOARCH":      "arm64",
		"CGO_ENABLED": "0",
		"GOFLAGS":     "",
	}
	if !goListIncludesFile(t, dir, windowsARM64, "arch.go") {
		t.Fatal("go list should include arch.go on windows/arm64")
	}
	if goListIncludesFile(t, dir, windowsAMD64, "arch.go") {
		t.Fatal("go list should exclude arch.go on windows/amd64 with GOAMD64=v1")
	}
	if goListIncludesFile(t, dir, windowsARM64, "linux_only.go") {
		t.Fatal("go list should exclude linux_only.go on windows/arm64")
	}

	diagnostics := loadFixtureDiagnostics(t, dir, linuxAMD64)
	expected := map[string]int{
		"arch.go":                1,
		"linux_only.go":          0,
		"amd64_v1_excluded.go":   0,
		"arm64_v9_5_excluded.go": 0,
	}
	for filename, want := range expected {
		if got := countDiagnostics(diagnostics, filename); got != want {
			t.Errorf("%s diagnostics = %d, want %d (all diagnostics: %v)", filename, got, want, diagnostics)
		}
	}
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, want exactly one", diagnostics)
	}
}

func TestHostBuildTagsDoNotExcludeWindows(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	dir := writeFixtureModule(t, map[string]string{
		"fixture.go": "package fixture\n",
		"hostflags.go": `//go:build linux || !integration

package fixture

import "os"

func hostFlags() error {
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
		"integration_not_windows.go": `//go:build integration && !windows

package fixture

import "os"

func integrationNotWindows() error {
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
	})

	windowsDefault := map[string]string{
		"GOOS":        "windows",
		"GOARCH":      "amd64",
		"CGO_ENABLED": "0",
		"GOFLAGS":     "",
	}
	if !goListIncludesFile(t, dir, windowsDefault, "hostflags.go") {
		t.Fatal("go list should include hostflags.go in the default windows build")
	}
	if goListIncludesFile(t, dir, windowsDefault, "integration_not_windows.go") {
		t.Fatal("go list should exclude integration_not_windows.go in the default windows build")
	}

	diagnostics := loadFixtureDiagnostics(t, dir, map[string]string{
		"GOOS":        "linux",
		"GOARCH":      "amd64",
		"GOAMD64":     "v1",
		"CGO_ENABLED": "0",
		"GOFLAGS":     "-tags=integration",
	})
	expected := map[string]int{
		"hostflags.go":               1,
		"integration_not_windows.go": 0,
	}
	for filename, want := range expected {
		if got := countDiagnostics(diagnostics, filename); got != want {
			t.Errorf("%s diagnostics = %d, want %d (all diagnostics: %v)", filename, got, want, diagnostics)
		}
	}
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, want exactly one", diagnostics)
	}
}

func TestCgoSourceFiles(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	if !hasCCompiler(t) {
		t.Skip("C compiler unavailable for cgo regression test")
	}
	dir := writeFixtureModule(t, map[string]string{
		"fixture.go": "package fixture\n",
		"portable_cgo.go": `package fixture

// #include <stdlib.h>
import "C"

import "os"

func portableCgo() error {
	C.srand(1)
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
		"linux_cgo.go": `//go:build linux

package fixture

// #include <stdlib.h>
import "C"

import "os"

func linuxCgo() error {
	C.srand(1)
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
		"linux_or_windows_cgo.go": `//go:build linux || windows

package fixture

// #include <stdlib.h>
import "C"

import "os"

func linuxOrWindowsCgo() error {
	C.srand(1)
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
		"generated.go": `// Code generated by fixture. DO NOT EDIT.

package fixture

import "os"

func generated() error {
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
		"generated_cgo.go": `// Code generated by fixture. DO NOT EDIT.

package fixture

// #include <stdlib.h>
import "C"

import "os"

func generatedCgo() error {
	C.srand(1)
	return os.WriteFile("a.txt", nil, 0o444)
}
`,
	})

	diagnostics := loadFixtureDiagnostics(t, dir, map[string]string{
		"GOOS":        "linux",
		"GOARCH":      "amd64",
		"GOAMD64":     "v1",
		"CGO_ENABLED": "1",
		"GOFLAGS":     "",
	})
	expected := map[string]int{
		"portable_cgo.go":         1,
		"linux_or_windows_cgo.go": 1,
		"linux_cgo.go":            0,
		"generated.go":            0,
		"generated_cgo.go":        0,
	}
	for filename, want := range expected {
		if got := countDiagnostics(diagnostics, filename); got != want {
			t.Errorf("%s diagnostics = %d, want %d (all diagnostics: %v)", filename, got, want, diagnostics)
		}
	}
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostics = %v, want exactly two at portable cgo files", diagnostics)
	}
}

func TestCgoGeneratedMarkerWithLineDirective(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	if !hasCCompiler(t) {
		t.Skip("C compiler unavailable for cgo regression test")
	}
	dir := writeFixtureModule(t, map[string]string{
		"bindings.go": `// Code generated by bindgen. DO NOT EDIT.

//line bindings.def:1
package fixture
// #include <stdlib.h>
import "C"
import "os"
func writeGenerated() error { C.srand(1); return os.WriteFile("cache.txt", nil, 0o444) }
`,
		"handwritten.go": `//line handwritten.def:1
package fixture
// #include <stdlib.h>
import "C"
import "os"
func writeHandwritten() error { C.srand(1); return os.WriteFile("cache.txt", nil, 0o444) }
`,
	})

	env := map[string]string{
		"GOOS":        "linux",
		"GOARCH":      "amd64",
		"GOAMD64":     "v1",
		"CGO_ENABLED": "1",
		"GOFLAGS":     "",
	}
	if !goListIncludesFile(t, dir, env, "bindings.go") {
		t.Fatal("go list should include bindings.go")
	}
	if !goListIncludesFile(t, dir, env, "handwritten.go") {
		t.Fatal("go list should include handwritten.go")
	}

	diagnostics := loadFixtureDiagnostics(t, dir, env)
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, want exactly one", diagnostics)
	}
	if got := countDiagnostics(diagnostics, "bindings.def"); got != 0 {
		t.Errorf("bindings.def diagnostics = %d, want 0 (all diagnostics: %v)", got, diagnostics)
	}
	if got := countDiagnostics(diagnostics, "handwritten.def"); got != 1 {
		t.Errorf("handwritten.def diagnostics = %d, want 1 (all diagnostics: %v)", got, diagnostics)
	}
}

func TestLineDirectiveDoesNotChangeBuildEligibility(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	dir := writeFixtureModule(t, map[string]string{
		"fixture.go": "package fixture\n",
		"portable.go": `//line templates/write_linux.go.tmpl:1
package fixture
import "os"
func portable() error { return os.WriteFile("cache.txt", nil, 0o444) }
`,
		"native_linux.go": `//line templates/native.go.tmpl:1
package fixture
import "os"
func native() error { return os.WriteFile("cache.txt", nil, 0o444) }
`,
	})

	linux := map[string]string{
		"GOOS":        "linux",
		"GOARCH":      "amd64",
		"GOAMD64":     "v1",
		"CGO_ENABLED": "0",
		"GOFLAGS":     "",
	}
	windows := map[string]string{
		"GOOS":        "windows",
		"GOARCH":      "amd64",
		"GOAMD64":     "v1",
		"CGO_ENABLED": "0",
		"GOFLAGS":     "",
	}
	if !goListIncludesFile(t, dir, linux, "portable.go") {
		t.Fatal("go list should include portable.go on linux")
	}
	if !goListIncludesFile(t, dir, linux, "native_linux.go") {
		t.Fatal("go list should include native_linux.go on linux")
	}
	if !goListIncludesFile(t, dir, windows, "portable.go") {
		t.Fatal("go list should include portable.go on windows")
	}
	if goListIncludesFile(t, dir, windows, "native_linux.go") {
		t.Fatal("go list should exclude native_linux.go on windows")
	}

	diagnostics := loadFixtureDiagnostics(t, dir, linux)
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, want exactly one", diagnostics)
	}
	if got := countDiagnostics(diagnostics, "write_linux.go.tmpl"); got != 1 {
		t.Errorf("write_linux.go.tmpl diagnostics = %d, want 1 (all diagnostics: %v)", got, diagnostics)
	}
	if got := countDiagnostics(diagnostics, "native.go.tmpl"); got != 0 {
		t.Errorf("native.go.tmpl diagnostics = %d, want 0 (all diagnostics: %v)", got, diagnostics)
	}
}

func TestCrossGOOSBuildConstraints(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	dir := writeFixtureModule(t, crossGOOSFixtureFiles())

	cases := []struct {
		name     string
		env      map[string]string
		expected map[string]int
	}{
		{
			name: "linux amd64",
			env: map[string]string{
				"GOOS":        "linux",
				"GOARCH":      "amd64",
				"CGO_ENABLED": "0",
				"GOFLAGS":     "",
			},
			expected: map[string]int{
				"portable.go":                      1,
				"windows_only.go":                  0,
				"linux_only.go":                    0,
				"not_windows.go":                   0,
				"not_linux_build.go":               0,
				"darwin_only.go":                   0,
				"filename_linux.go":                0,
				"filename_unix.go":                 0,
				"filename_windows.go":              0,
				"filename_amd64.go":                1,
				"filename_darwin.go":               0,
				"legacy_linux_build.go":            0,
				"legacy_notwindows.go":             0,
				"modern_windows_stale_legacy.go":   1,
				"modern_linux_stale_legacy.go":     0,
				"custom_integration.go":            0,
				"custom_integration_notwindows.go": 0,
				"attached_legacy.go":               1,
				"generated.go":                     0,
				"testfile_test.go":                 1,
			},
		},
		{
			name: "windows amd64",
			env: map[string]string{
				"GOOS":        "windows",
				"GOARCH":      "amd64",
				"CGO_ENABLED": "0",
				"GOFLAGS":     "",
			},
			expected: map[string]int{
				"portable.go":                      1,
				"windows_only.go":                  1,
				"linux_only.go":                    0,
				"not_windows.go":                   0,
				"not_linux_build.go":               1,
				"darwin_only.go":                   0,
				"filename_linux.go":                0,
				"filename_unix.go":                 0,
				"filename_windows.go":              1,
				"filename_amd64.go":                1,
				"filename_darwin.go":               0,
				"legacy_linux_build.go":            0,
				"legacy_notwindows.go":             0,
				"modern_windows_stale_legacy.go":   1,
				"modern_linux_stale_legacy.go":     0,
				"custom_integration.go":            0,
				"custom_integration_notwindows.go": 0,
				"attached_legacy.go":               1,
				"generated.go":                     0,
				"testfile_test.go":                 1,
			},
		},
		{
			name: "darwin amd64",
			env: map[string]string{
				"GOOS":        "darwin",
				"GOARCH":      "amd64",
				"CGO_ENABLED": "0",
				"GOFLAGS":     "",
			},
			expected: map[string]int{
				"portable.go":                      1,
				"windows_only.go":                  0,
				"linux_only.go":                    0,
				"not_windows.go":                   0,
				"not_linux_build.go":               1,
				"darwin_only.go":                   0,
				"filename_linux.go":                0,
				"filename_unix.go":                 0,
				"filename_windows.go":              0,
				"filename_amd64.go":                1,
				"filename_darwin.go":               0,
				"legacy_linux_build.go":            0,
				"legacy_notwindows.go":             0,
				"modern_windows_stale_legacy.go":   0,
				"modern_linux_stale_legacy.go":     0,
				"custom_integration.go":            0,
				"custom_integration_notwindows.go": 0,
				"attached_legacy.go":               1,
				"generated.go":                     0,
				"testfile_test.go":                 1,
			},
		},
		{
			name: "linux amd64 with integration tag",
			env: map[string]string{
				"GOOS":        "linux",
				"GOARCH":      "amd64",
				"CGO_ENABLED": "0",
				"GOFLAGS":     "-tags=integration",
			},
			expected: map[string]int{
				"portable.go":                      1,
				"windows_only.go":                  0,
				"linux_only.go":                    0,
				"not_windows.go":                   0,
				"not_linux_build.go":               0,
				"darwin_only.go":                   0,
				"filename_linux.go":                0,
				"filename_unix.go":                 0,
				"filename_windows.go":              0,
				"filename_amd64.go":                1,
				"filename_darwin.go":               0,
				"legacy_linux_build.go":            0,
				"legacy_notwindows.go":             0,
				"modern_windows_stale_legacy.go":   1,
				"modern_linux_stale_legacy.go":     0,
				"custom_integration.go":            1,
				"custom_integration_notwindows.go": 0,
				"attached_legacy.go":               1,
				"generated.go":                     0,
				"testfile_test.go":                 1,
			},
		},
		{
			name: "windows amd64 with integration tag",
			env: map[string]string{
				"GOOS":        "windows",
				"GOARCH":      "amd64",
				"CGO_ENABLED": "0",
				"GOFLAGS":     "-tags=integration",
			},
			expected: map[string]int{
				"portable.go":                      1,
				"windows_only.go":                  1,
				"linux_only.go":                    0,
				"not_windows.go":                   0,
				"not_linux_build.go":               1,
				"darwin_only.go":                   0,
				"filename_linux.go":                0,
				"filename_unix.go":                 0,
				"filename_windows.go":              1,
				"filename_amd64.go":                1,
				"filename_darwin.go":               0,
				"legacy_linux_build.go":            0,
				"legacy_notwindows.go":             0,
				"modern_windows_stale_legacy.go":   1,
				"modern_linux_stale_legacy.go":     0,
				"custom_integration.go":            1,
				"custom_integration_notwindows.go": 0,
				"attached_legacy.go":               1,
				"generated.go":                     0,
				"testfile_test.go":                 1,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diagnostics := loadFixtureDiagnostics(t, dir, tc.env)
			for filename, want := range tc.expected {
				if got := countDiagnostics(diagnostics, filename); got != want {
					t.Errorf("%s diagnostics = %d, want %d (all diagnostics: %v)", filename, got, want, diagnostics)
				}
			}
		})
	}
}

func crossGOOSFixtureFiles() map[string]string {
	return map[string]string{
		"fixture.go": "package fixture\n",
		"portable.go": `package fixture

import "os"

func portable() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"windows_only.go": `//go:build windows

package fixture

import "os"

func windowsOnly() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"linux_only.go": `//go:build linux

package fixture

import "os"

func linuxOnly() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"not_windows.go": `//go:build !windows

package fixture

import "os"

func notWindows() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"not_linux_build.go": `//go:build !linux

package fixture

import "os"

func notLinux() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"darwin_only.go": `//go:build darwin

package fixture

import "os"

func darwinOnly() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"filename_linux.go": `package fixture

import "os"

func filenameLinux() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"filename_unix.go": `package fixture

import "os"

func filenameUnix() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"filename_windows.go": `package fixture

import "os"

func filenameWindows() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"filename_amd64.go": `package fixture

import "os"

func filenameAMD64() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"filename_darwin.go": `package fixture

import "os"

func filenameDarwin() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"legacy_linux_build.go": `// +build linux

package fixture

import "os"

func legacyLinux() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"legacy_notwindows.go": `// +build !windows

package fixture

import "os"

func legacyNotWindows() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"modern_windows_stale_legacy.go": `//go:build windows || linux
// +build linux

package fixture

import "os"

func modernWindowsStaleLinux() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"modern_linux_stale_legacy.go": `//go:build linux
// +build windows

package fixture

import "os"

func modernLinuxStaleWindows() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"custom_integration.go": `//go:build integration

package fixture

import "os"

func customIntegration() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"custom_integration_notwindows.go": `//go:build integration && !windows

package fixture

import "os"

func customIntegrationNotWindows() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"attached_legacy.go": `// +build !windows
package fixture

import "os"

func attachedLegacy() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"generated.go": `// Code generated by fixture. DO NOT EDIT.

package fixture

import "os"

func generated() {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
		"testfile_test.go": `package fixture

import (
	"os"
	"testing"
)

func TestFileViolation(t *testing.T) {
	_ = os.WriteFile("a.txt", nil, 0o444)
}
`,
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

func goListIncludesFile(t *testing.T, dir string, env map[string]string, filename string) bool {
	t.Helper()
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles,
		Dir:  dir,
		Env:  overrideEnv(env),
	}, ".")
	if err != nil {
		t.Fatalf("load package file list: %v", err)
	}
	for _, pkg := range pkgs {
		for _, pkgErr := range pkg.Errors {
			t.Fatalf("load package %s: %v", pkg.ID, pkgErr)
		}
		for _, file := range pkg.GoFiles {
			if filepath.Base(file) == filename {
				return true
			}
		}
	}
	return false
}

func hasCCompiler(t *testing.T) bool {
	t.Helper()
	cc := strings.TrimSpace(os.Getenv("CC"))
	if cc == "" {
		if out, err := exec.Command("go", "env", "CC").Output(); err == nil {
			cc = strings.TrimSpace(string(out))
		}
	}
	if cc == "" {
		cc = "gcc"
	}
	_, err := exec.LookPath(cc)
	return err == nil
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

	graph, err := checker.Analyze([]*analysis.Analyzer{readonly_file_mode.Analyzer}, pkgs, &checker.Options{Sequential: true})
	if err != nil {
		t.Fatalf("analyze packages: %v", err)
	}

	seen := make(map[string]bool)
	var diagnostics []string
	for _, action := range graph.Roots {
		if action.Err != nil {
			t.Fatalf("%s: %v", action, action.Err)
		}
		for _, diag := range action.Diagnostics {
			pos := action.Package.Fset.Position(diag.Pos)
			key := fmt.Sprintf("%s:%d:%s", pos.Filename, pos.Line, diag.Message)
			if seen[key] {
				continue
			}
			seen[key] = true
			diagnostics = append(diagnostics, filepath.Base(pos.Filename)+": "+diag.Message)
		}
	}
	return diagnostics
}

func countDiagnostics(diagnostics []string, filename string) int {
	count := 0
	for _, diagnostic := range diagnostics {
		if strings.HasPrefix(diagnostic, filename+": ") {
			count++
		}
	}
	return count
}
