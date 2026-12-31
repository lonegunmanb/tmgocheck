package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCLICleanModuleExitCode(t *testing.T) {
	root := cliFixture(t, `package clean\ntype Record struct { value int }\nfunc Read(r Record) int { return r.value }\nfunc Write(r *Record) { r.value = 1 }\n`)
	var stdout, stderr bytes.Buffer
	if code := RunCLI([]string{root}, &stdout, &stderr); code != 0 {
		t.Fatalf("RunCLI exit = %d, want 0; stderr=%s", code, stderr.String())
	}
}

func TestRunCLIFindingExitCode(t *testing.T) {
	root := cliFixture(t, `package finding\ntype Record struct { value int }\nfunc Read(r Record) int { return r.value }\n`)
	var stdout, stderr bytes.Buffer
	if code := RunCLI([]string{root}, &stdout, &stderr); code != 1 {
		t.Fatalf("RunCLI exit = %d, want 1; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatal("expected finding output")
	}
}

func TestRunCLIUsageErrorExitCode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := RunCLI([]string{"one", "two"}, &stdout, &stderr); code != 2 {
		t.Fatalf("RunCLI exit = %d, want usage code 2", code)
	}
}

func TestRunCLIHelpExitCode(t *testing.T) {
	for _, arg := range []string{"-h", "--help"} {
		var stdout, stderr bytes.Buffer
		if code := RunCLI([]string{arg}, &stdout, &stderr); code != 0 {
			t.Fatalf("RunCLI(%q) exit = %d, want 0; stderr=%s", arg, code, stderr.String())
		}
		if stderr.Len() == 0 {
			t.Fatalf("RunCLI(%q) produced no help output", arg)
		}
	}
}

func TestRunCLILoadErrorExitCode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := RunCLI([]string{t.TempDir()}, &stdout, &stderr); code != 1 {
		t.Fatalf("RunCLI exit = %d, want 1; stderr=%s", code, stderr.String())
	}
	if stderr.Len() == 0 {
		t.Fatal("expected diagnostic for directory outside a module")
	}
}

func TestRunCLIExcludeFlag(t *testing.T) {
	root := cliFixture(t, `package excluded\ntype Record struct { value int }\nfunc Read(r Record) int { return r.value }\n`)
	var stdout, stderr bytes.Buffer
	args := []string{"-exclude", "github.com/lonegunmanb/tmgocheck/internal/model", root}
	if code := RunCLI(args, &stdout, &stderr); code != 0 {
		t.Fatalf("excluded package exit = %d, want 0; stderr=%s", code, stderr.String())
	}
}

func TestRunCLIFromSubdirectoryChecksModuleRoot(t *testing.T) {
	root := cliModuleFixture(t, map[string]string{
		"cmd/app/main.go":         "package main\nfunc main() {}\n",
		"internal/model/model.go": `package model\ntype Record struct { Value int }\nfunc Read(r Record) int { return r.Value }\n`,
	})
	t.Chdir(filepath.Join(root, "cmd", "app"))

	var stdout, stderr bytes.Buffer
	if code := RunCLI(nil, &stdout, &stderr); code != 1 {
		t.Fatalf("RunCLI from subdirectory exit = %d, want 1; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Record.Value") {
		t.Fatalf("stdout = %q, want sibling module finding", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := RunCLI([]string{root}, &stdout, &stderr); code != 1 {
		t.Fatalf("RunCLI at root exit = %d, want 1; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Record.Value") {
		t.Fatalf("root stdout = %q, want Record.Value", stdout.String())
	}
}

func TestRunCLIExcludeRootAndModuleSubtree(t *testing.T) {
	root := cliModuleFixture(t, map[string]string{
		"root.go":        "package project\ntype Root struct { value int }\nfunc Read(r Root) int { return r.value }\n",
		"child/child.go": "package child\ntype Child struct { value int }\nfunc Read(c Child) int { return c.value }\n",
	})

	var stdout, stderr bytes.Buffer
	if code := RunCLI([]string{"-exclude", ".", root}, &stdout, &stderr); code != 1 {
		t.Fatalf("-exclude . exit = %d, want 1; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Child.value") {
		t.Fatalf("stdout = %q, want Child.value", stdout.String())
	}
	if strings.Contains(stdout.String(), "Root.value") {
		t.Fatalf("stdout = %q, root finding should be excluded", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := RunCLI([]string{"-exclude", "./...", root}, &stdout, &stderr); code != 0 {
		t.Fatalf("-exclude ./... exit = %d, want 0; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("-exclude ./... stdout = %q, want empty", stdout.String())
	}
}

func cliFixture(t *testing.T, source string) string {
	t.Helper()
	return cliModuleFixture(t, map[string]string{"internal/model/model.go": source})
}

func cliModuleFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/lonegunmanb/tmgocheck\n\ngo 1.26.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, source := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.ReplaceAll(source, `\n`, "\n")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
