# Issue #13: unbounded_make_cap

## Implementation

- Added `internal/rules/unbounded_make_cap` with the `unbounded_make_cap` go/analysis analyzer.
- Flags `make([]T, len[, cap])` calls whose length or capacity derives from an unclamped function parameter or a struct-field selector rooted at a function parameter.
- Repaired QC-001..QC-009 boundary behavior:
  - Numeric range/provenance transfers for widening, signed lower bounds (negation after an upper-only clamp), float scaling, variable right shifts, and small constant masks.
  - Fixed-point loop header analysis over entry/normal/continue edges with condition facts reapplied per iteration and preserved on normal exits.
  - Branch-flow modeling for tagless switch guards, exhaustive switch clamps, switch fallthrough, `goto` labels, and isolated `select` arms.
  - Storage identity via canonical field selection paths, alias/pointer tracking, promoted-field consistency, and fieldwise struct copy/replacement.
  - Closure analysis at invocation/escape sites plus synchronous closure write merging.
  - Source provenance through indexing, range values, map comma-ok lookups, type assertions, type-switch bindings (including `Info.Implicits` and Uses fallback), and struct literals.
  - Generic slice/integer type-parameter support constrained to slices and integers (maps/channels remain ignored).
  - Expression guard facts for conversions, computed sizes, unsigned same-width upper guards, and short-circuit operand evaluation conditions.
  - Physical filename test-file exemption using `PositionFor(pos, false)` so `//line` directives do not change test status.
- Skips generated files with `ast.IsGenerated` and physical `_test.go` files.
- Added analysistest fixtures under `testdata/src/positive`, `testdata/src/negative`, `testdata/src/generated`, and `testdata/src/testfile`, plus `TestRunDoesNotPanicWithMissingTypeInfo` and `TestPhysicalFilenameTestExemption`.
- Registered the analyzer alphabetically in `internal/rules/registry.go`, added `TestPluginExposesUnboundedMakeCap` in `plugin_test.go`, and documented the rule in `README.md` and `README.zh-CN.md`.

## Verification

- `gofmt -l .` — no files reported.
- All QC repro scripts (`r1_numeric_bounds`, `r1_loop_flow`, `r1_branch_flow`, `r1_storage`, `r1_closure`, `r1_sources`, `r1_generics`, `r1_guards`, `r1_physical_filename`) pass.
- `CGO_ENABLED=0 go vet ./...` — passed.
- `go test -race -count=1 ./...` — passed for all packages, including `github.com/lonegunmanb/tmgocheck/internal/rules/unbounded_make_cap` and the rule registry/plugin tests.
