## Implementation

- Added the `test_no_unconditional_line1_skip` analyzer under `internal/rules/test_no_unconditional_line1_skip/`.
  - Inspects top-level `Test*` functions with the standard `func TestXxx(*testing.T)` signature and direct `t.Run(...)` subtest closure bodies in physical `*_test.go` files, skipping generated files via `ast.IsGenerated` and using `PositionFor(..., false)` so `//line` directives cannot bypass filename filtering.
  - Skips leading zero-argument `t.Parallel()` and `t.Helper()` calls (and empty statements), reporting only when the first substantive statement is a direct unconditional `t.Skip`, `t.Skipf`, or `t.SkipNow` call on the test or subtest receiver.
  - Verifies methods through `go/types` selections belong to the `testing` package, so custom types with `Run`/`Skip` methods are ignored; also verifies the `t.Run` signature `func(string, func(*testing.T)) bool` and closure parameter type.
  - Leaves environment-gated skips (`if testing.Short()`, `runtime.GOOS`, `os.Getenv`, switch/else), post-setup `PENDING_IMPL` skips, skips after work/goroutine/defer, non-test functions, benchmarks, fuzz tests, `TestMain`, generated files, and non-test files untouched.
- Added comprehensive `analysistest` fixtures:
  - `positive`: `Skip`/`Skipf`/`SkipNow`, renamed receiver, comments before skip, leading `Parallel`/`Helper`, parenthesized callee, and `t.Run` closures covering renamed receivers, leading setup calls, table-driven loops, nested subtests, and closures inside helpers.
  - `negative`: environment-gated skips, post-setup `PENDING_IMPL` skips, skips after work, goroutine/defer/switch/else skips, gated subtests, parallel/helper-only tests, `TestMain`, helpers, benchmarks, fuzz tests, and custom runner/skip receiver types.
  - `generated`, `lined` (`//line` directive), and `nontest` fixture packages.
  - Unit test confirming `Analyzer.Run` does not panic with missing or incomplete type information.
- Registered `test_no_unconditional_line1_skip` in `internal/rules/registry.go` in sorted order (shared by the CLI multichecker and golangci-lint plugin), added plugin exposure coverage in `plugin_test.go`, and documented the rule in both `README.md` and `README.zh-CN.md` inventories.

## Verification

- `CGO_ENABLED=0 go vet ./...` — passed.
- `go test -race -count=1 ./...` — passed, including all packages and `internal/rules/test_no_unconditional_line1_skip`.
- `CGO_ENABLED=0 go test -count=1 ./internal/rules/test_no_unconditional_line1_skip/...` — passed.
- Applied `gofmt` to all new and modified Go files.
