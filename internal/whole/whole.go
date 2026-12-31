// Package whole provides the whole-module unwritten production field checker.
package whole

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

const ruleName = "unwritten_prod_field"

// Finding describes a production struct field that is read but never written.
type Finding struct {
	Rule       string
	Type       string
	Field      string
	Decl       string
	SampleRead string
}

// Check inspects a module rooted at dir and returns unwritten production fields.
func Check(ctx context.Context, dir string, excludes []string) ([]Finding, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("whole: resolve module dir %q: %w", dir, err)
	}
	info, err := os.Stat(absDir)
	if err != nil {
		return nil, fmt.Errorf("whole: inspect module dir %q: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("whole: module path %q is not a directory", dir)
	}

	root, err := findModuleRoot(absDir)
	if err != nil {
		return nil, err
	}

	pkgs, err := loadPackages(ctx, root)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	checker := newChecker(root, excludes, pkgs)
	checker.buildCalleeBindings()
	checker.buildWrapperSummaries()
	checker.collectCandidates()
	checker.collectUsage()
	return checker.findings(), nil
}

func findModuleRoot(absDir string) (string, error) {
	for current := absDir; ; {
		goMod := filepath.Join(current, "go.mod")
		info, err := os.Stat(goMod)
		switch {
		case err == nil && !info.IsDir():
			return current, nil
		case err == nil && info.IsDir():
			return "", fmt.Errorf("whole: %q is a directory, not a go.mod file", goMod)
		case err != nil && !os.IsNotExist(err):
			return "", fmt.Errorf("whole: inspect %q: %w", goMod, err)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("whole: no go.mod found in %q or any parent directory", absDir)
		}
		current = parent
	}
}

func loadPackages(ctx context.Context, absDir string) ([]*packages.Package, error) {
	cfg := &packages.Config{
		Mode:    packages.LoadSyntax,
		Context: ctx,
		Dir:     absDir,
		Env:     moduleLoadEnv(),
		Tests:   false,
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, fmt.Errorf("whole: load module %q: %w", absDir, err)
	}

	var loadErrors []string
	seenErrors := make(map[string]bool)
	for _, pkg := range pkgs {
		if pkg == nil {
			continue
		}
		for _, pkgErr := range pkg.Errors {
			if pkgErr.Msg == "" && pkgErr.Pos == "" {
				continue
			}
			if len(pkg.GoFiles) == 0 && len(pkg.CompiledGoFiles) == 0 && isNoGoFilesError(pkgErr.Msg) {
				continue
			}
			message := pkgErr.Error()
			if seenErrors[message] {
				continue
			}
			seenErrors[message] = true
			loadErrors = append(loadErrors, message)
		}
	}
	if len(loadErrors) > 0 {
		sort.Strings(loadErrors)
		return nil, fmt.Errorf("whole: load module %q: %s", absDir, strings.Join(loadErrors, "; "))
	}

	return pkgs, nil
}

func moduleLoadEnv() []string {
	overrides := map[string]string{
		"CGO_ENABLED":      "0",
		"GO111MODULE":      "on",
		"GONOPROXY":        "none",
		"GOPACKAGESDRIVER": "off",
		"GOPROXY":          "off",
		"GOSUMDB":          "off",
		"GOTOOLCHAIN":      "local",
		"GOWORK":           "off",
	}
	env := os.Environ()
	filtered := make([]string, 0, len(env)+len(overrides))
	for _, entry := range env {
		key, _, ok := strings.Cut(entry, "=")
		if ok {
			if _, replace := overrides[key]; replace {
				continue
			}
		}
		filtered = append(filtered, entry)
	}
	keys := make([]string, 0, len(overrides))
	for key := range overrides {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		filtered = append(filtered, key+"="+overrides[key])
	}
	return filtered
}

func isNoGoFilesError(message string) bool {
	lower := strings.ToLower(message)
	return strings.Contains(lower, "no go files") || strings.Contains(lower, "no non-test go files")
}
