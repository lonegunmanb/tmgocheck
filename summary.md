# Issue #13: unbounded_make_cap

## Implementation

- Added `internal/rules/unbounded_make_cap` with the `unbounded_make_cap` go/analysis analyzer.
- Flags `make([]T, len[, cap])` calls whose length or capacity derives from an unclamped function parameter or a struct-field selector rooted at a function parameter (including nested fields, pointer dereferences, local aliases, arithmetic/conversions, closures, and loop-carried values).
- Recognizes prior upper-bound clamps from `min(...)`, constant/`len`/`cap` bounds, `if`/`else` comparison guards, early `return`/`panic`/branch exits, field/variable assignments, and join/loop analysis; does not flag constants, `len(slice)`/`len(map)`/`cap(slice)`, bounded operations, narrow integer types, non-parameter locals/globals, or non-slice `make` calls.
- Skips generated files with `ast.IsGenerated` and `_test.go` files.
- Added analysistest fixtures under `testdata/src/positive`, `testdata/src/negative`, `testdata/src/generated`, and `testdata/src/testfile`, plus `TestRunDoesNotPanicWithMissingTypeInfo`.
- Registered the analyzer alphabetically in `internal/rules/registry.go`, added `TestPluginExposesUnboundedMakeCap` in `plugin_test.go`, and documented the rule in `README.md` and `README.zh-CN.md`.

## Verification

- `gofmt -l .` — no files reported.
- `CGO_ENABLED=0 go vet ./...` — passed.
- `go test -race -count=1 ./...` — passed for all packages, including `github.com/lonegunmanb/tmgocheck/internal/rules/unbounded_make_cap` and the rule registry/plugin tests.
