package tmgocheck

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestRepositoryDoesNotImportC(t *testing.T) {
	root := repositoryRoot(t)
	violations, err := findCgoImports(root)
	if err != nil {
		t.Fatalf("scan repository for CGo imports: %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("CGo import \"C\" is forbidden; tmgocheck must remain 100%% pure Go:\n%s", strings.Join(violations, "\n"))
	}
}

func TestFindCgoImportsIgnoresBuildTags(t *testing.T) {
	root := t.TempDir()
	writeTestGoFile(t, root, filepath.Join("native", "fast.go"), `//go:build cgo

package native

import "C"

func Fast() {}
`)
	writeTestGoFile(t, root, filepath.Join("native", "fallback.go"), `package native

func Fallback() {}
`)

	violations, err := findCgoImports(root)
	if err != nil {
		t.Fatalf("scan temp tree: %v", err)
	}
	if len(violations) != 1 {
		t.Fatalf("violations = %v, want exactly one CGo import", violations)
	}
	if want := `native/fast.go:5: imports "C"`; violations[0] != want {
		t.Fatalf("violation = %q, want %q", violations[0], want)
	}
}

func TestFindCgoImportsIgnoresCommentsAndStrings(t *testing.T) {
	root := t.TempDir()
	writeTestGoFile(t, root, "safe.go", `package safe

// import "C" in a comment is not an import.
const text = "import \"C\""
`)

	violations, err := findCgoImports(root)
	if err != nil {
		t.Fatalf("scan temp tree: %v", err)
	}
	if len(violations) != 0 {
		t.Fatalf("violations = %v, want none", violations)
	}
}

func findCgoImports(root string) ([]string, error) {
	var violations []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry == nil {
			return nil
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") {
			return nil
		}
		found, err := scanGoFileForCImport(root, path)
		if err != nil {
			return err
		}
		violations = append(violations, found...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return violations, nil
}

func scanGoFileForCImport(root, path string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	var violations []string
	for _, spec := range file.Imports {
		if spec == nil || spec.Path == nil {
			continue
		}
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("unquote import path in %s: %w", path, err)
		}
		if importPath == "C" {
			line := fset.Position(spec.Pos()).Line
			violations = append(violations, fmt.Sprintf("%s:%d: imports \"C\"", filepath.ToSlash(rel), line))
		}
	}
	return violations, nil
}

func writeTestGoFile(t *testing.T, root, rel, contents string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create directory for %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func TestRepositoryDoesNotImportCWithTrimpath(t *testing.T) {
	root := repositoryRoot(t)
	cmd := exec.Command("go", "test", "-trimpath", "-count=1", "-run", "^TestRepositoryDoesNotImportC$", ".")
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("trimpath repository scan failed: %v\n%s", err, output)
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("cannot determine repository root: %v", err)
	}
	return root
}
