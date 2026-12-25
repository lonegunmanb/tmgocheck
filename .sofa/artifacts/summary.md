# Issue #14: shallow_clone_alias

## Implementation

- Added `internal/rules/shallow_clone_alias` with the `shallow_clone_alias` go/analysis analyzer.
- Inspects `Clone` methods on receiver `T` or `*T` returning `T` or `*T` in non-generated files (`ast.IsGenerated` skipped).
- Flags shallow field aliasing from `out := *in` / `out := in` (and related assignment/copy flow) when a struct field is a slice, map, pointer, or nested value/array containing reference data, unless the field is reassigned or deep-copied.
- Flags shallow element copies through `slices.Clone`, `maps.Clone`, and `append([]E(nil), src...)` when the element/value type contains slice, map, or pointer fields, unless elements are deep-copied (for example via a loop calling `.Clone()` or copying nested reference fields).
- Recognizes safe value-only structs (primitives, strings, `time.Time`) and common deep-copy patterns, including field-by-field copying, clone helpers, loop repairs, full-slice expressions with zero capacity, and pointer/struct deep copies.
- Reports each offending field once per `Clone` method with a diagnostic at the first witnessed shallow-copy position or method/return fallback.
- Added analysistest fixtures under `internal/rules/shallow_clone_alias/testdata/src/positive`, `negative`, and `generated`, covering value/pointer receivers, pointer/slice/map/nested/struct/array fields, helper-based deep copies, loop and append patterns, partial repairs, `time.Time`, and generated-file skipping.
- Registered the analyzer alphabetically in `internal/rules/registry.go` (which also wires it into the CLI), added `TestPluginExposesShallowCloneAlias` in `plugin_test.go`, and documented the rule in `README.md` and `README.zh-CN.md`.

## Verification

- `gofmt -l .` reported no unformatted files.
- `CGO_ENABLED=0 go vet ./...` passed.
- `go test -race -count=1 ./...` passed across all packages, including the new `internal/rules/shallow_clone_alias` analysistest suite.
