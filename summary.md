## Implementation

- Implemented the `test_build_windows_exe` analyzer under `internal/rules/test_build_windows_exe/` with dedicated helpers for reachability, build headers, and output classification.
  - Detects `os/exec` `Command`/`CommandContext` calls in `*_test.go` files (including aliased imports) that run `go build` with `-o`/`--o` and a statically known output missing `.exe`.
  - Evaluates call-specific Windows reachability instead of a function-wide GOOS scan: enclosing branches, switch cases, preceding terminating statements, immutable local boolean/string aliases, package-level constants derived from `runtime.GOOS` (resolved to initializers before go/types host folding), `runtime.GOOS` comparisons, and testing terminators (`Skip`, `Fatal`, `FailNow`, etc.).
  - Treats switch defaults conservatively: a default clause is suppressed only when a non-default case is proven to match on Windows, unknown cases remain reachable, and fallthrough paths to default are honored.
  - Matches Go build-header semantics using the active `//go:build` expression when present, otherwise only validly separated legacy `+build` constraints, reading source through `analysis.Pass.ReadFile` for overlays.
  - Evaluates constraints with known target tags and conservative unknown/custom tags, and propagates tags enabled via `GOFLAGS=-tags=...`, so cross-platform tests loaded with custom tags remain Windows-buildable while constraints such as `integration && !windows` or `linux` still exclude.
  - Enumerates supported Windows architectures (`386`, `amd64`, `arm64`) and requires one target satisfying both filename filters and effective build constraints.
  - Resolves immutable single-definition local output initializers, normalizes `filepath.Join` components (including `.`/`..`), handles inline `-o=` concatenations, `os.DevNull`, and uses the effective final `-buildmode` for non-executable suppression.
  - Skips generated files (`ast.IsGenerated`), non-test files, and files not buildable on Windows.
- Added analysistest fixtures for positive/negative/generated/non-test behavior plus dedicated regression packages: `goos`, `buildheader`, `archmatch`, `buildmode`, `outputlocals`, `goosconst`, and `switchdefault`; added build-header/custom-tag/architecture unit tests and direct analyzer regression tests for custom build tags (with Windows `go list` verification), switch default reachability, and package-constant GOOS handling under both `GOOS=linux` and `GOOS=windows`.
- Registered the rule in `internal/rules/registry.go` (CLI and plugin), with `testportability` configured with `DisableGoBuildCheck: true` in the default suite so exactly one suffix diagnostic is emitted while its `os.MkdirTemp` check remains active. Added default-registry duplicate-diagnostic regression coverage in `internal/rules/registry_test.go`.
- Updated `README.md` and `README.zh-CN.md` rule descriptions for call-specific Windows reachability, package constants, custom build tags, and the default registration split.

## Verification

- `CGO_ENABLED=0 go vet ./...` — passed.
- `go test -race -count=1 ./...` — passed.
- `golangci-lint run --new-from-rev HEAD^ ./...` — 0 issues.
- QC Round 1 blocker repro scripts passed: `r1_goos_guard.sh`, `r1_tag_header.sh`, `r1_tag_arch.sh`, `r1_output_locals.sh`, `r1_buildmode_override.sh`, `r1_duplicate.sh` (plus optional `r1_join_cleaning.sh`).
- QC Round 2 blocker repro scripts passed: `r2_custom_build_tag.sh`, `r2_switch_default.sh`, `r2_goos_const_alias.sh`.
