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
  {"loop_eof_on_other_reader", `
   dec := json.NewDecoder(r.Body)
   Meta := strings.NewReader(r.Header.Get("X-Meta"))
   for attempts := 0; attempts < 1; attempts++ {
    if err := dec.Decode(new(any)); err != nil { w.WriteHeader(400); return } // diag
    if _, err := Meta.ReadByte(); err != nil && err != io.EOF { w.WriteHeader(400); return }
   }
   w.WriteHeader(204)`},
  {"loop_decode_condition_once", `
   dec := json.NewDecoder(r.Body)
   for dec.Decode(new(any)) == nil { // diag
    w.WriteHeader(204); return
   }
   w.WriteHeader(400)`},
  {"control_loop_eof", `
   dec := json.NewDecoder(r.Body)
   for {
    err := dec.Decode(new(any)) // clean
    if err == io.EOF { break }
    if err != nil { w.WriteHeader(400); return }
   }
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
