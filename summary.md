# Issue #13: unbounded_make_cap

## Implementation

- Added `internal/rules/unbounded_make_cap` analyzer implementing `unbounded_make_cap`.
- Flags `make([]T, len[, cap])` when length/capacity derives from an unclamped function parameter or parameter struct-field selector (including nested fields, aliases, arithmetic, conversions, closures, and loop-carried values), while allowing constants, `len`/`cap`, clamped variables/fields, and non-parameter locals.
- Skips generated files via `ast.IsGenerated` and `_test.go` files.
- Added analysistest fixtures under `testdata/src/{positive,negative,generated,testfile}` plus missing-types-info panic coverage.
- Registered the analyzer in `internal/rules/registry.go`, added plugin exposure test in `plugin_test.go`, and documented it in `README.md` and `README.zh-CN.md`.

## Verification

- Pending execution of `CGO_ENABLED=0 go vet ./...` and `go test -race -count=1 ./...`.
