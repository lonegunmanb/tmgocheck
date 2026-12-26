#!/usr/bin/env bash
set -euo pipefail
cd /workspace
repros=$(cd -- "$(dirname -- "$0")" && pwd)
scratch=$(mktemp -d "$repros/r1-http-json.XXXXXX")
trap 'rm -rf -- "$scratch"' EXIT
pkg=internal/rules/http_json_decode_trailing
printf '{"Replace":{"%s/%s/qc_round1_test.go":"%s/fixture_test.go"}}' "$PWD" "$pkg" "$scratch" > "$scratch/overlay.json"
cat > "$scratch/fixture_test.go" <<'GO'
package http_json_decode_trailing_test
import (
 "go/ast"; "go/importer"; "go/parser"; "go/token"; "go/types"; "strings"; "testing"
 "github.com/lonegunmanb/tmgocheck/internal/rules/http_json_decode_trailing"
 "golang.org/x/tools/go/analysis"
 "golang.org/x/tools/go/analysis/passes/inspect"
 "golang.org/x/tools/go/ast/inspector"
)
func TestQCJSONTrailing(t *testing.T) {
 cfg := types.Config{Importer: importer.Default()}
 for _, tc := range []struct{ name, body string }{
  {"path_optional_eof", `
   dec := json.NewDecoder(r.Body)
   if err := dec.Decode(new(any)); err != nil { w.WriteHeader(400); return } // diag
   if r.URL.Query().Get("mode") == "strict" {
    if dec.Decode(new(any)) != io.EOF { w.WriteHeader(400); return }
   }
   w.WriteHeader(204)`},
  {"path_short_circuit_more", `
   dec := json.NewDecoder(r.Body)
   if err := dec.Decode(new(any)); err != nil { w.WriteHeader(400); return } // diag
   if r.URL.Query().Get("mode") == "strict" && dec.More() { w.WriteHeader(400); return }
   w.WriteHeader(204)`},
  {"path_sibling", `
   dec := json.NewDecoder(r.Body)
   if r.URL.Query().Has("preview") {
    if err := dec.Decode(new(any)); err != nil { w.WriteHeader(400); return } // diag
    w.WriteHeader(204)
   } else {
    if err := dec.Decode(new(any)); err != nil { w.WriteHeader(400); return } // clean
    if dec.Decode(new(any)) != io.EOF { w.WriteHeader(400); return }
    w.WriteHeader(204)
   }`},
  {"path_deferred", `
   dec := json.NewDecoder(r.Body)
   if err := dec.Decode(new(any)); err != nil { w.WriteHeader(400); return } // diag
   defer func() { if dec.More() { w.WriteHeader(400) } }()
   w.WriteHeader(204)`},
  {"control_guarded_eof", `
   dec := json.NewDecoder(r.Body)
   if err := dec.Decode(new(any)); err != nil { w.WriteHeader(400); return } // clean
   if dec.Decode(new(any)) != io.EOF { w.WriteHeader(400); return } // clean
   w.WriteHeader(204)`},
  {"control_guarded_more", `
   dec := json.NewDecoder(r.Body)
   if err := dec.Decode(new(any)); err != nil { w.WriteHeader(400); return } // clean
   extra := dec.More()
   if extra { w.WriteHeader(400); return }
   w.WriteHeader(204)`},
 } {
  t.Run(tc.name, func(t *testing.T) {
   src := `package fixture
import ("encoding/json"; "io"; "net/http"; "compress/gzip"; "strings")
var _ = gzip.NewReader; var _ = io.EOF; var _ = strings.NewReader
func observe(bool) {}
func finishStream(w http.ResponseWriter, err error) { if err == io.EOF { w.WriteHeader(204); return }; w.WriteHeader(400) }
func handle(w http.ResponseWriter, r *http.Request) {`+tc.body+`
}`
   fset := token.NewFileSet()
   file, err := parser.ParseFile(fset, "fixture.go", src, parser.ParseComments)
   if err != nil { t.Fatal(err) }
   info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
   pkg, err := cfg.Check("fixture", fset, []*ast.File{file}, info)
   if err != nil { t.Fatal(err) }
   got := map[int]int{}
   pass := &analysis.Pass{Fset: fset, Files: []*ast.File{file}, Pkg: pkg, TypesInfo: info,
    ResultOf: map[*analysis.Analyzer]any{inspect.Analyzer: inspector.New([]*ast.File{file})},
    Report: func(d analysis.Diagnostic) { got[fset.Position(d.Pos).Line]++ }}
   if _, err := http_json_decode_trailing.Analyzer.Run(pass); err != nil { t.Fatal(err) }
   for i, line := range strings.Split(src, "\n") {
    if strings.HasSuffix(line, "// diag") && got[i+1] != 1 { t.Errorf("line %d: got %d diagnostics, want 1", i+1, got[i+1]) }
    if strings.HasSuffix(line, "// clean") && got[i+1] != 0 { t.Errorf("line %d: got %d diagnostics, want 0", i+1, got[i+1]) }
   }
  })
 }
}
GO
go test -overlay "$scratch/overlay.json" -count=1 -run "^TestQCJSONTrailing$/^(${1:-.*})$" "./$pkg"
