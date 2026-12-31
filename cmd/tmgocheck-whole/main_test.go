package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRunCLICleanModuleExitCode(t *testing.T) {
	t.Skip("pending implementation in next worker")
	root := cliFixture(t, `package clean\ntype Record struct { value int }\nfunc Read(r Record) int { return r.value }\nfunc Write(r *Record) { r.value = 1 }\n`)
	var stdout, stderr bytes.Buffer
	if code := RunCLI([]string{root}, &stdout, &stderr); code != 0 {
		t.Fatalf("RunCLI exit = %d, want 0; stderr=%s", code, stderr.String())
	}
}

func TestRunCLIFindingExitCode(t *testing.T) {
	t.Skip("pending implementation in next worker")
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
	t.Skip("pending implementation in next worker")
	var stdout, stderr bytes.Buffer
	if code := RunCLI([]string{"one", "two"}, &stdout, &stderr); code != 2 {
		t.Fatalf("RunCLI exit = %d, want usage code 2", code)
	}
}

func TestRunCLIExcludeFlag(t *testing.T) {
	t.Skip("pending implementation in next worker")
	root := cliFixture(t, `package excluded\ntype Record struct { value int }\nfunc Read(r Record) int { return r.value }\n`)
	var stdout, stderr bytes.Buffer
	args := []string{"-exclude", "github.com/lonegunmanb/tmgocheck/internal/model", root}
	if code := RunCLI(args, &stdout, &stderr); code != 0 {
		t.Fatalf("excluded package exit = %d, want 0; stderr=%s", code, stderr.String())
	}
}

func cliFixture(t *testing.T, source string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/lonegunmanb/tmgocheck\n\ngo 1.26.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "internal", "model"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal", "model", "model.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}
