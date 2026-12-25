## Implementation

- Added the `test_no_long_sleep` analyzer under `internal/rules/test_no_long_sleep/`.
  - Inspects `time.Sleep(d)` calls in physical `*_test.go` files, skipping generated files via `ast.IsGenerated` and using `PositionFor(..., false)` so `//line` directives cannot bypass test-file filtering.
  - Resolves compile-time constant duration expressions through `go/types` (`500 * time.Millisecond`, `2 * time.Second`, `time.Second`, `time.Second / 4`, local/package constants, duration conversions, and aliased or dot imports), while ignoring non-constant variables, parameters, and computed values.
  - Reports when the constant duration is `>= 250ms` by default (`DefaultThreshold`), with an actionable diagnostic naming the duration and threshold.
  - Supports configuration through `Config{Threshold}`, the analyzer `threshold` flag (`-test_no_long_sleep.threshold=...` in the standalone multichecker), and plugin settings (`test_no_long_sleep.threshold`, accepting duration strings or nanoseconds), validating non-negative/positive thresholds.
- Added comprehensive `analysistest` fixtures:
  - `positive`: milliseconds/seconds, exact 250ms boundary, nanoseconds, local/package constants, constant expressions, duration/float/alias conversions, parenthesized/unary-plus/division/microsecond expressions, subtests, goroutines, defers, loops, multiple calls, helpers, aliased imports, and dot imports.
  - `negative`: short sleeps (`10ms`, `50ms`, `249ms`, `249999999ns`, `999us`, `999*250us`, zero, negative), untyped nanoseconds, short expressions/constants/conversions, non-constant variables/package vars/parameters/computed values, custom `Sleep` methods, shadowed `time`, and other functions.
  - `generated`, `lined` (`//line` directive), `nontest` (production code), and `threshold` (custom 100ms configuration).
  - Unit tests for `Config.Validate`, JSON unmarshalling (duration string/nanoseconds/invalid/unknown), non-positive threshold flag errors, and missing/incomplete type information.
- Registered `test_no_long_sleep` in `internal/rules/registry.go` in sorted order (shared by the CLI multichecker and golangci-lint plugin), added plugin exposure/settings/invalid-settings tests in `plugin_test.go`, and documented the rule and threshold configuration in both `README.md` and `README.zh-CN.md`.

## Verification

- `CGO_ENABLED=0 go vet ./...` — passed.
- `go test -race -count=1 ./...` — passed, including `internal/rules/test_no_long_sleep`, registry, and plugin tests.
- `golangci-lint run ./internal/rules/test_no_long_sleep/... .` — 0 issues.
- `gofmt -l` on all new and modified Go files — clean.
