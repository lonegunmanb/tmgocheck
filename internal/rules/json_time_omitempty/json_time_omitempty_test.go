package json_time_omitempty_test

import (
	"errors"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lonegunmanb/tmgocheck/internal/rules/json_time_omitempty"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		json_time_omitempty.Analyzer,
		"positive",
		"negative",
		"generated",
		"generic",
		"genericimport",
		"generateduse",
		"importcollision",
		"viewsimport",
	)
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	source := `package sample

import "time"

type Event struct {
	CreatedAt time.Time ` + "`json:\"created_at,omitempty\"`" + `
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
		if _, err := json_time_omitempty.Analyzer.Run(pass); err != nil {
			t.Fatalf("Analyzer.Run with incomplete type info: %v", err)
		}
	}
}

func TestAnalyzerTerminatesOnRecursiveGenericContainer(t *testing.T) {
	source := `package sample

import "time"

type Hierarchy map[string]Hierarchy

type Response[T any] struct {
	Tree T         ` + "`json:\"tree,omitempty\"`" + `
	At   time.Time ` + "`json:\"at,omitempty\"`" + `
}

var response Response[Hierarchy]
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", source, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse source: %v", err)
	}
	info := &types.Info{
		Types:     make(map[ast.Expr]types.TypeAndValue),
		Instances: make(map[*ast.Ident]types.Instance),
	}
	conf := types.Config{
		Importer:  importer.Default(),
		GoVersion: "go1.26",
	}
	pkg, err := conf.Check("sample", fset, []*ast.File{file}, info)
	if err != nil {
		t.Fatalf("type check source: %v", err)
	}
	insp := inspector.New([]*ast.File{file})

	type runResult struct {
		diagnostics []analysis.Diagnostic
		err         error
	}
	done := make(chan runResult, 1)
	go func() {
		var diagnostics []analysis.Diagnostic
		pass := &analysis.Pass{
			Analyzer:  json_time_omitempty.Analyzer,
			Fset:      fset,
			Files:     []*ast.File{file},
			Pkg:       pkg,
			TypesInfo: info,
			ResultOf: map[*analysis.Analyzer]any{
				inspect.Analyzer: insp,
			},
			Report: func(diagnostic analysis.Diagnostic) {
				diagnostics = append(diagnostics, diagnostic)
			},
		}
		_, err := json_time_omitempty.Analyzer.Run(pass)
		done <- runResult{diagnostics: diagnostics, err: err}
	}()

	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("Analyzer.Run returned error: %v", result.err)
		}
		if len(result.diagnostics) != 1 {
			t.Fatalf("got %d diagnostics, want 1: %#v", len(result.diagnostics), result.diagnostics)
		}
		if !strings.Contains(result.diagnostics[0].Message, "Response.At") {
			t.Fatalf("diagnostic %q does not mention Response.At", result.diagnostics[0].Message)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("analyzer did not terminate on recursive generic container")
	}
}

func TestCLIReportsDistinguishableImportedGenericDiagnostics(t *testing.T) {
	binary := buildCLIBinary(t)

	t.Run("same package name from different import paths", func(t *testing.T) {
		dir := t.TempDir()
		writeFixtureFile(t, dir, "go.mod", "module example.com/cli\n\ngo 1.26\n")
		dtoSource := `package dto

type Item[T any] struct {
	At T ` + "`json:\"at,omitempty\"`" + `
}
`
		writeFixtureFile(t, dir, "v1/dto/dto.go", dtoSource)
		writeFixtureFile(t, dir, "v2/dto/dto.go", dtoSource)
		appSource := `package app

import (
	"time"

	v1dto "example.com/cli/v1/dto"
	v2dto "example.com/cli/v2/dto"
)

type Page[T any] struct {
	Left  v1dto.Item[T] ` + "`json:\"left\"`" + `
	Right v2dto.Item[T] ` + "`json:\"right\"`" + `
}

var PageValue Page[time.Time]
var PagePointer Page[*time.Time]
`
		writeFixtureFile(t, dir, "app/app.go", appSource)
		output := runCLI(t, binary, dir)
		diagnostics := parseAppDiagnostics(t, output)
		assertOriginDiagnostics(
			t,
			diagnostics,
			lineNumber(appSource, "var PageValue"),
			lineNumber(appSource, "var PagePointer"),
			[]string{"example.com/cli/v1/dto.Item.At", "example.com/cli/v2/dto.Item.At"},
		)
	})

	t.Run("distinct anonymous return aliases from generic call", func(t *testing.T) {
		dir := t.TempDir()
		writeFixtureFile(t, dir, "go.mod", "module example.com/cli\n\ngo 1.26\n")
		viewsSource := `package views

type Current[T any] = struct {
	At    T      ` + "`json:\"at,omitempty\"`" + `
	Label string ` + "`json:\"label\"`" + `
}

type Archived[T any] = struct {
	At     T      ` + "`json:\"at,omitempty\"`" + `
	Reason string ` + "`json:\"reason\"`" + `
}

func Build[T any](at T) ([]Current[T], []Archived[T]) {
	return nil, nil
}
`
		writeFixtureFile(t, dir, "views/views.go", viewsSource)
		appSource := `package app

import (
	"time"

	"example.com/cli/views"
)

var current, archived = views.Build(time.Time{})
var pointerCurrent, pointerArchived = views.Build((*time.Time)(nil))
`
		writeFixtureFile(t, dir, "app/app.go", appSource)
		output := runCLI(t, binary, dir)
		diagnostics := parseAppDiagnostics(t, output)
		assertOriginDiagnostics(
			t,
			diagnostics,
			lineNumber(appSource, "var current"),
			lineNumber(appSource, "var pointerCurrent"),
			[]string{"example.com/cli/views.Current.At", "example.com/cli/views.Archived.At"},
		)
	})

	t.Run("generic callable signature parameters and returned functions", func(t *testing.T) {
		dir := t.TempDir()
		writeFixtureFile(t, dir, "go.mod", "module example.com/cli\n\ngo 1.26\n")
		dtoSource := `package dto

import (
	"io"
	"time"
)

type Entry[T any] struct {
	At   T ` + "`json:\"at,omitempty\"`" + `
	Zero T ` + "`json:\"zero,omitempty,omitzero\"`" + `
	Dash T ` + "`json:\"-\"`" + `
}

func Write[T any](w io.Writer, at T, entries ...Entry[T]) error {
	return nil
}

func Factory[T any](at T) func() Entry[T] {
	return func() Entry[T] { return Entry[T]{At: at} }
}

type State struct {
	UpdatedAt time.Time  ` + "`json:\"updated_at,omitempty\"`" + `
	Safe      *time.Time ` + "`json:\"safe,omitempty\"`" + `
}

type Request struct {
	Previous State ` + "`json:\"previous\"`" + `
}

func Refresh[T any](request Request, patch T) State {
	return request.Previous
}

func RefreshControl[T any](patch T) State {
	return State{}
}

type Callback func() State

type Settings struct {
	Override Callback ` + "`json:\"override\"`" + `
}

func Make[T any](settings Settings, patch T) Callback {
	return settings.Override
}

func MakeControl[T any](patch T) Callback {
	return func() State { return State{} }
}
`
		writeFixtureFile(t, dir, "dto/dto.go", dtoSource)
		appSource := `package app

import (
	"encoding/json"
	"io"
	"time"

	"example.com/cli/dto"
)

func writeValue() {
	_ = dto.Write(io.Discard, time.Time{})
	_ = dto.Write(io.Discard, (*time.Time)(nil))
}

func factoryValue() {
	_, _ = json.Marshal(dto.Factory(time.Time{})())
	_, _ = json.Marshal(dto.Factory((*time.Time)(nil))())
}

func makeValue() {
	_, _ = json.Marshal(dto.Make(dto.Settings{}, "patch")())
	_, _ = json.Marshal(dto.MakeControl("patch")())
}

func refreshValue() {
	_, _ = json.Marshal(dto.Refresh(dto.Request{}, "patch"))
	_, _ = json.Marshal(dto.RefreshControl("patch"))
}
`
		writeFixtureFile(t, dir, "app/app.go", appSource)
		output := runCLI(t, binary, dir)
		all := parseCLIDiagnostics(t, output)
		diagnostics := diagnosticsForFile(all, "app.go")
		dtoDiagnostics := diagnosticsForFile(all, "/dto/dto.go")
		total := 0
		for _, messages := range diagnostics {
			total += len(messages)
		}
		dtoTotal := 0
		for _, messages := range dtoDiagnostics {
			dtoTotal += len(messages)
		}
		if len(all) != total+dtoTotal {
			t.Fatalf("unexpected diagnostics outside app and dto files: %v", all)
		}
		if len(dtoDiagnostics) != 1 || dtoTotal != 1 {
			t.Fatalf("got dto diagnostics %v, want exactly one declaration warning for State.UpdatedAt", dtoDiagnostics)
		}
		for _, messages := range dtoDiagnostics {
			if !strings.Contains(messages[0], "State.UpdatedAt") {
				t.Fatalf("dto declaration diagnostic %q does not mention State.UpdatedAt", messages[0])
			}
		}
		expected := []struct {
			marker string
			origin string
		}{
			{"dto.Write(io.Discard, time.Time{})", "example.com/cli/dto.Entry.At"},
			{"dto.Factory(time.Time{})()", "example.com/cli/dto.Entry.At"},
			{"dto.Make(dto.Settings{}, \"patch\")", "example.com/cli/dto.State.UpdatedAt"},
			{"dto.MakeControl(\"patch\")", "example.com/cli/dto.State.UpdatedAt"},
			{"dto.Refresh(dto.Request{}, \"patch\")", "example.com/cli/dto.State.UpdatedAt"},
			{"dto.RefreshControl(\"patch\")", "example.com/cli/dto.State.UpdatedAt"},
		}
		if len(diagnostics) != len(expected) {
			t.Fatalf("diagnostics at lines %v, want %d warning lines", diagnosticLines(diagnostics), len(expected))
		}
		for _, want := range expected {
			line := lineNumber(appSource, want.marker)
			if line == 0 {
				t.Fatalf("marker %q not found in app fixture", want.marker)
			}
			messages := diagnostics[line]
			if len(messages) != 1 {
				t.Fatalf("got %d diagnostics at line %d (%s), want 1: %v", len(messages), line, want.marker, messages)
			}
			if !strings.Contains(messages[0], "(imported field "+want.origin+")") {
				t.Fatalf("diagnostic at line %d missing imported origin %q: %q", line, want.origin, messages[0])
			}
			if strings.Contains(messages[0], "State.Safe") {
				t.Fatalf("unexpected diagnostic for pointer field Safe at line %d: %q", line, messages[0])
			}
		}
		pointerLines := []int{
			lineNumber(appSource, "dto.Write(io.Discard, (*time.Time)(nil))"),
			lineNumber(appSource, "dto.Factory((*time.Time)(nil))()"),
		}
		for _, line := range pointerLines {
			if _, ok := diagnostics[line]; ok {
				t.Fatalf("unexpected diagnostic at pointer line %d: %v", line, diagnostics[line])
			}
		}
	})
}

func buildCLIBinary(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "tmgocheck")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", binary, "./cmd/tmgocheck")
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build tmgocheck CLI: %v\n%s", err, output)
	}
	return binary
}

func runCLI(t *testing.T, binary, dir string) string {
	t.Helper()
	cmd := exec.Command(binary, "./...")
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run tmgocheck CLI: %v\n%s", err, output)
		}
	}
	return string(output)
}

func writeFixtureFile(t *testing.T, root, rel, contents string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create directory for %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func lineNumber(source, marker string) int {
	for index, line := range strings.Split(source, "\n") {
		if strings.Contains(line, marker) {
			return index + 1
		}
	}
	return 0
}

func parseAppDiagnostics(t *testing.T, output string) map[int][]string {
	t.Helper()
	return diagnosticsForFile(parseCLIDiagnostics(t, output), "app.go")
}

type cliDiagnostic struct {
	file    string
	line    int
	message string
}

func parseCLIDiagnostics(t *testing.T, output string) []cliDiagnostic {
	t.Helper()
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil
	}
	pattern := regexp.MustCompile(`^(.*\.go):(\d+):\d+: (.*)$`)
	diagnostics := make([]cliDiagnostic, 0)
	for _, line := range strings.Split(trimmed, "\n") {
		match := pattern.FindStringSubmatch(line)
		if match == nil {
			t.Fatalf("unexpected CLI output line: %q", line)
		}
		lineNumber, err := strconv.Atoi(match[2])
		if err != nil {
			t.Fatalf("parse CLI line number %q: %v", match[2], err)
		}
		diagnostics = append(diagnostics, cliDiagnostic{
			file:    match[1],
			line:    lineNumber,
			message: match[3],
		})
	}
	return diagnostics
}

func diagnosticsForFile(diagnostics []cliDiagnostic, suffix string) map[int][]string {
	result := make(map[int][]string)
	for _, diagnostic := range diagnostics {
		if strings.HasSuffix(diagnostic.file, suffix) {
			result[diagnostic.line] = append(result[diagnostic.line], diagnostic.message)
		}
	}
	return result
}

func assertOriginDiagnostics(t *testing.T, diagnostics map[int][]string, valueLine, pointerLine int, origins []string) {
	t.Helper()
	if valueLine == 0 || pointerLine == 0 {
		t.Fatalf("invalid fixture marker lines: value=%d pointer=%d", valueLine, pointerLine)
	}
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics at lines %v, want only value line %d", diagnosticLines(diagnostics), valueLine)
	}
	messages := diagnostics[valueLine]
	if len(messages) != len(origins) {
		t.Fatalf("got %d diagnostics at value line %d, want %d: %v", len(messages), valueLine, len(origins), messages)
	}
	for _, origin := range origins {
		found := false
		for _, message := range messages {
			if strings.Contains(message, "(imported field "+origin+")") {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing distinguishable origin %q in diagnostics %v", origin, messages)
		}
	}
	if _, ok := diagnostics[pointerLine]; ok {
		t.Fatalf("unexpected diagnostic at pointer line %d: %v", pointerLine, diagnostics[pointerLine])
	}
}

func diagnosticLines(diagnostics map[int][]string) []int {
	lines := make([]int, 0, len(diagnostics))
	for line := range diagnostics {
		lines = append(lines, line)
	}
	return lines
}
