package whole_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/whole"
)

func TestCrossPackageSiblingReadWithoutProductionWrite(t *testing.T) {
	t.Skip("pending implementation in next worker")
	root := fixtureModule(t, map[string]string{
		"internal/spi/model.go":    `package spi\ntype Record struct { Name string }\n`,
		"internal/engine/read.go":  `package engine\nimport "github.com/lonegunmanb/tmgocheck/internal/spi"\nfunc Read(r spi.Record) string { return r.Name }\n`,
		"providers/gh/provider.go": `package gh\nimport "github.com/lonegunmanb/tmgocheck/internal/spi"\nvar _ = spi.Record{}\n`,
	})
	findings := check(t, root)
	assertFinding(t, findings, "Record", "Name", "internal/spi/model.go", "internal/engine/read.go")
}

func TestTestOnlyWritesDoNotSatisfyProductionWrite(t *testing.T) {
	t.Skip("pending implementation in next worker")
	root := fixtureModule(t, map[string]string{
		"internal/model/model.go":      `package model\ntype Record struct { name string }\nfunc Read(r Record) string { return r.name }\n`,
		"internal/model/model_test.go": `package model\nfunc (r *Record) set() { r.name = "test" }\n`,
	})
	findings := check(t, root)
	assertFinding(t, findings, "Record", "name", "internal/model/model.go", "internal/model/model.go")
}

func TestIgnoredAndSatisfiedFieldCases(t *testing.T) {
	t.Skip("pending implementation in next worker")
	root := fixtureModule(t, map[string]string{
		"public/api.go":           `package public\ntype API struct { Exported int; hidden int }\nfunc Use(a API) int { return a.Exported }\n`,
		"internal/model/model.go": `package model\nimport ("encoding/json"; "reflect")\ntype Row struct { Name string; Count int; _ int; Empty struct{}; Embedded; ignored int }\ntype Embedded struct { Value int }\n//nolint:unwritten_prod_field\ntype Linted struct { Value int }\nfunc Read(r Row, p *Row, data []byte, v any) { _ = r.Name; _ = r.Count; _ = p.Name; _ = r.Embedded; _ = r.Value; _ = r.ignored; _ = Linted{}.Value; _ = json.Unmarshal(data, &r); _ = json.Unmarshal(data, p); _ = reflect.ValueOf(v) }\nfunc Scan(r *Row, rows interface{ Scan(...any) error }) { _ = rows.Scan(&r.Name) }\nfunc Composite() Row { return Row{ "x", 1, 0, struct{}{}, Embedded{}, 0 } }\nfunc (r *Row) Set() { r.Name = "set"; r.Count++; r.ignored = 1 }\n`,
	})
	findings := check(t, root)
	if len(findings) != 0 {
		t.Fatalf("expected no findings for ignored/satisfied cases, got %#v", findings)
	}
}

func TestTaggedStructDecoderEscapeSuppressesFindings(t *testing.T) {
	t.Skip("pending implementation in next worker")
	root := fixtureModule(t, map[string]string{
		"internal/model/decode.go": `package model\nimport ("encoding/json"; "reflect")\ntype Tagged struct { Value int ` + "`json:\"value\"`" + ` }\nfunc Decode(data []byte, v any, x *Tagged) { _ = x.Value; _ = json.Unmarshal(data, x); _ = reflect.ValueOf(x); _ = v }\n`,
	})
	findings := check(t, root)
	if len(findings) != 0 {
		t.Fatalf("expected decoder/reflection escape to satisfy write, got %#v", findings)
	}
}

func TestExcludePackagePath(t *testing.T) {
	t.Skip("pending implementation in next worker")
	root := fixtureModule(t, map[string]string{
		"internal/model/model.go": `package model\ntype Record struct { name int }\nfunc Read(r Record) int { return r.name }\n`,
	})
	findings, err := whole.Check(context.Background(), root, []string{"github.com/lonegunmanb/tmgocheck/internal/model"})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Fatalf("excluded package produced findings: %#v", findings)
	}
}

func fixtureModule(t *testing.T, files map[string]string) string {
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

func check(t *testing.T, root string) []whole.Finding {
	t.Helper()
	findings, err := whole.Check(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func assertFinding(t *testing.T, findings []whole.Finding, typ, field, decl, read string) {
	t.Helper()
	for _, finding := range findings {
		if finding.Type == typ && finding.Field == field {
			if !strings.Contains(finding.Decl, decl) || !strings.Contains(finding.SampleRead, read) {
				t.Fatalf("finding locations = decl %q read %q; want %q and %q", finding.Decl, finding.SampleRead, decl, read)
			}
			return
		}
	}
	t.Fatalf("missing finding %s.%s in %#v", typ, field, findings)
}
