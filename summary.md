# Issue #14: shallow_clone_alias

## Implementation

- Added `internal/rules/shallow_clone_alias` with the `shallow_clone_alias` go/analysis analyzer.
- Inspects `Clone` methods on receiver `T` or `*T` returning `T` or `*T` in non-generated files (`ast.IsGenerated` skipped).
- Flags shallow field aliasing from `out := *in` / `out := in` (and related assignment/copy flow) when a struct field is a slice, map, pointer, or nested value/array containing reference data, unless the field is reassigned or deep-copied.
- Flags shallow element copies through `slices.Clone`, `maps.Clone`, and `append([]E(nil), src...)` when the element/value type contains slice, map, or pointer fields, unless elements are deep-copied (for example via a loop calling `.Clone()` or copying nested reference fields).
- Recognizes safe value-only structs (primitives, strings, `time.Time`) and common deep-copy patterns, including field-by-field copying, clone helpers, loop repairs, full-slice expressions with zero capacity, and pointer/struct deep copies.
- Reports each offending field once per `Clone` method with a diagnostic at the first witnessed shallow-copy position or method/return fallback.
- Repaired QC Round 1 blockers: cycle-safe recursive type expansion; generic type-parameter reference handling; proof-based loop coverage and conservative partial writes; local storage/must-alias tracking; lvalue-derived address provenance; per-constant fixed-array index facts; nil-guard edge refinement and continue flow; bulk `copy`/`maps.Copy` destination propagation; map key provenance; callable alias resolution; and comma-ok map lookup provenance.
- Added analysistest fixtures under `internal/rules/shallow_clone_alias/testdata/src/positive`, `negative`, and `generated`, covering value/pointer receivers, pointer/slice/map/nested/struct/array fields, generic and recursive types, helper-based deep copies, full/partial loop repairs, nil guards, pointer/local aliases, fixed-array indices, bulk copies, map keys and comma-ok lookups, callable aliases, `time.Time`, and generated-file skipping.
- Registered the analyzer alphabetically in `internal/rules/registry.go` (which also wires it into the CLI), added `TestPluginExposesShallowCloneAlias` in `plugin_test.go`, and documented the rule in `README.md` and `README.zh-CN.md`.

## Verification

- All 11 QC Round 1 blocker repro scripts (`r1_recursive.sh`, `r1_generic.sh`, `r1_loop_coverage.sh`, `r1_storage.sh`, `r1_address.sh`, `r1_indexed_updates.sh`, `r1_nil_guard.sh`, `r1_copy_destinations.sh`, `r1_map_keys.sh`, `r1_function_values.sh`, `r1_comma_ok.sh`) passed with expected diagnostics.
- `gofmt -l .` reported no unformatted files.
- `CGO_ENABLED=0 go vet ./...` passed.
- `go test -race -count=1 ./...` passed across all packages, including the new `internal/rules/shallow_clone_alias` analysistest suite with QC regression fixtures.
