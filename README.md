# tmgocheck

[简体中文](README.zh-CN.md)

tmgocheck is a growing collection of project-specific Go lint rules for
[sofa](https://github.com/lonegunmanb/sofa),
[r42](https://github.com/lonegunmanb/r42), and
[erya](https://github.com/lonegunmanb/erya). Its goal is to turn recurring code
review findings into reliable lint diagnostics and stop avoidable defects as
early as possible in the software-factory lifecycle.

The project follows the [`go/analysis`](https://pkg.go.dev/golang.org/x/tools/go/analysis)
contract and is distributed as a golangci-lint
[module plugin](https://golangci-lint.run/docs/plugins/module-plugins/).
Each rule is independently testable and registered once for both the plugin and
the standalone `tmgocheck` command.

## Status

The repository currently ships the rules listed below, added only through
reviewed pull requests.

## Rule inventory

Every rule **must** be documented here and in [README.zh-CN.md](README.zh-CN.md)
as part of the same pull request. The registry test fails a rule PR that does not
update both inventories.

<!-- rules:start -->
| Rule | Purpose | Status |
| --- | --- | --- |
| `defercancelctx` | Flags deferred cleanup, abort, rollback, and release calls that reuse a cancelable `context.Context` instead of a detached `context.WithoutCancel(...)` or background context | Stable |
| `deferunlock` | Flags functions that combine an unconditional deferred `sync.Mutex`/`sync.RWMutex` `Unlock`/`RUnlock` with an explicit unlock of the same lock, which can panic with double unlock | Stable |
| `dtoomitempty` | Forbids the `omitempty` option in `json` struct tags on slice and map fields of API response DTOs so empty collections remain in JSON responses | Stable |
| `file_url_windows_drive` | Flags `file://` URLs assembled by string concatenation or `fmt` formatting from filesystem paths that may be Windows drive paths (`C:\...`), which produce malformed `file://C:/...` URLs; ignores explicit `file:///` prefixes, leading-slash literals or `strings.HasPrefix(..., "/")` guards, safe constants, and `url.URL` values whose `Path` already begins with a leading slash before a drive letter | Stable |
| `grpc_server_stream_send_concurrent` | Flags `Send`/`SendMsg` calls on gRPC `ServerStream` implementations inside goroutine closures or callback function literals when no `sync.Mutex`/`sync.RWMutex` `Lock()` is held in the enclosing closure; ignores direct sequential sends, guarded sends, non-`ServerStream` receivers, `*_test.go`, and generated files | Stable |
| `http_json_decode_trailing` | Flags `json.NewDecoder(...).Decode(...)` calls in `http.ResponseWriter`/`*http.Request` handlers that do not verify trailing JSON with a subsequent `io.EOF` check or `dec.More()`; ignores streaming NDJSON loops, verified decode helpers, `*_test.go`, and generated files | Stable |
| `http_json_decode_unknown_fields` | Flags `json.NewDecoder(...).Decode(...)` calls on HTTP request bodies (`(*http.Request).Body` and readers derived from it) that do not call `DisallowUnknownFields()` on the same decoder first; ignores decodes from non-request readers, decodes into open-ended destinations such as an unassigned `any`, `map[string]any`, or `json.RawMessage`, `*_test.go`, and generated files; intentionally permissive legacy endpoints can opt out with `//nolint:tmgocheck` | Stable |
| `http_param_double_unescape` | Flags `url.PathUnescape` and `url.QueryUnescape` calls on already percent-decoded HTTP/URL values (`chi.URLParam`, `(*http.Request).PathValue`, `(*url.URL).Path`, `url.Values.Get`) passed directly or via local variables/`strings.TrimSpace`; ignores raw sources (`RawPath`, `EscapedPath`, `RequestURI`), `*_test.go`, and generated files | Stable |
| `json_time_omitempty` | Flags non-pointer `time.Time` struct fields whose `json` tag uses `omitempty` without `omitzero`; `omitempty` leaves zero timestamps in JSON output instead of omitting them, so suggests `*time.Time` or `omitzero` | Stable |
| `layerdag` | Enforces configured ordered package layers by flagging upward imports and synchronous calls from lower layers to higher layers, with optional async/outbox exemptions | Stable |
| `locked_method_without_lock` | Flags calls from non-`*Locked` functions to `*Locked` receiver helpers on types with `sync.Mutex`/`sync.RWMutex` fields when no matching receiver lock is held; recognizes `Lock`/`RLock`/`TryLock`, explicit and deferred unlocks, embedded locks, constant branches, and skips `init()` plus local receivers in `New*` constructors before escape | Stable |
| `maprangehash` | Flags writes to a shared `hash.Hash` (direct `Write`, `io.WriteString`, `io.Copy*`, or `fmt.Fprint*`) inside a `range` over a map, which mixes entries in nondeterministic map iteration order; sort map keys or use a fresh hash per entry | Stable |
| `no_ctx_call_under_lock` | Flags calls to interface methods or external functions whose first parameter is `context.Context` while holding a `sync.Mutex`/`sync.RWMutex` critical section; ignores pure context helpers, logging/telemetry calls, `*_test.go`, and generated files | Stable |
| `nondeterministic_map_first` | Flags map `range` loops that return or break on the first arbitrary entry, or conditionally select a key/value-derived result without deterministic tie-breaking; allows membership predicates, single-element guards, slice accumulation, and commutative aggregates | Stable |
| `putvaluefield` | Flags bare value fields (`bool`, integer, float, and named string enum types) on update/PUT/PATCH/policy/governance/set request DTOs so omitted JSON fields cannot silently overwrite existing state with zero values | Stable |
| `readonly_file_mode` | Flags constant file modes lacking the owner write bit (`mode & 0o200 == 0`, such as `0o444`, `0o400`, `0o555`, `0o500`) passed to `os.WriteFile`, `os.Chmod`, `os.OpenFile`, or `(*os.File).Chmod` in cross-platform Go files; on Windows such modes set `FILE_ATTRIBUTE_READONLY` and break `os.RemoveAll`, `t.TempDir()` cleanup, and overwrites; ignores zero modes, generated files, and Unix-only build-tagged or suffixed files | Stable |
| `serial_analysistest_run` | Flags `Test*` functions in `*_test.go` files that call `analysistest.Run` or `analysistest.RunWithSuggestedFixes` inside a `for`/`range` loop (unless enclosed in a parallel `t.Run` subtest) or three or more times sequentially (including non-parallel `t.Run` subtests); recommends batching fixture packages into one variadic call or marking independent subtests `t.Parallel()` | Stable |
| `shallow_clone_alias` | Flags `Clone` methods that leave slice, map, pointer, or nested reference fields aliased to the receiver, including shallow container element copies made with `slices.Clone`, `maps.Clone`, or `append([]E(nil), src...)` | Stable |
| `stringbyterune` | Flags `rune(s[i])` conversions of raw string bytes (and local variables assigned from them) that are not guarded by an ASCII fast-path check, preventing non-ASCII UTF-8 bytes from being misdecoded as runes | Stable |
| `test_bruteforce_goroutine_loop` | Flags `Test*` loops in `*_test.go` files that spawn goroutines (`go` statements) with a statically determined compile-time constant iteration count of at least 20 (including `const` values, offset or inclusive bounds, and `for range N`), advising deterministic synchronization (`close(start)` barrier + channel/hook rendezvous or `testing/synctest` with 2–4 goroutines x 1–5 rounds) or moving stress tests into `Benchmark*`; ignores `Benchmark*`, `Fuzz*`, `Example*`, non-test files, and generated files | Stable |
| `test_build_windows_exe` | Flags tests that invoke `exec.Command` or `exec.CommandContext` with `go build -o` and a statically known output path missing the Windows `.exe` suffix unless each call is proven unreachable on Windows through enclosing branch conditions, immutable local aliases or package constants, or terminating testing calls, or the file has an effective non-Windows build constraint (including custom build tags) | Stable |
| `test_exec_env_windows_base` | Flags cross-platform `*_test.go` assignments that replace `exec.Cmd.Env` with a freshly constructed `[]string` literal (or a local variable initialized from one) lacking Windows base variables `SYSTEMROOT` and at least one of `TEMP`/`TMP` (matched case-insensitively on the `KEY=` prefix); ignores generated files, Unix-only build-tagged or OS-suffixed files, nil assignments, `os.Environ()`/`cmd.Environ()` derivations, helper or loop-derived environments, and safe literals | Stable |
| `test_no_long_sleep` | Flags `time.Sleep` calls in `*_test.go` files whose compile-time constant duration is at least 250ms (configurable via the `threshold` flag or plugin settings), encouraging synchronization or polling instead of long sleeps | Stable |
| `test_no_unconditional_line1_skip` | Flags `Test*` functions and `t.Run` subtest closures whose first substantive statement (after leading `t.Parallel()` and `t.Helper()` calls) unconditionally calls `t.Skip`, `t.Skipf`, or `t.SkipNow`; environment-gated skips and post-setup `PENDING_IMPL` skips are allowed | Stable |
| `test_setenv_tmpdir_portable` | Flags cross-platform `*_test.go` files that set `TMPDIR` via `t.Setenv`, `b.Setenv`, `f.Setenv`, `testing.TB.Setenv`, or `os.Setenv` without also setting both `TMP` and `TEMP` in the same function or function literal scope; Windows `os.TempDir()` reads `TMP`/`TEMP` and ignores `TMPDIR`; ignores generated files and Unix-only build-tagged or OS-suffixed files | Stable |
| `test_tautology_assert` | Flags testify `assert`/`require` equality, identity, and boolean assertions in `*_test.go` files that compare identical compile-time constants or the same identifier, or assert compile-time constant `true`/`false`; ignores table-driven `want`/`got` comparisons, function calls, differing selectors or indices, non-testify packages, generated files, and non-test files | Stable |
| `test_tempdir_unclosed_resource` | Flags resources with a `Close()` or `Close() error` method opened under `t.TempDir()` (or derived paths) in `*_test.go` files that are not closed via `defer`, `t.Cleanup`, or direct call, returned to the caller, or handed off to a closed/returned parent | Stable |
| `test_unix_perm_assert_unconditional` | Flags cross-platform `*_test.go` comparisons (`==`, `!=`) and testify assertions (`assert.Equal`, `require.Equal`, `assert.EqualValues`, `require.EqualValues`, `assert.NotEqual`, `require.NotEqual`, and `*Assertions` methods) that compare `fs.FileMode.Perm()` or permission-masked modes (`mode & 0o777` / `os.ModePerm`), including lossless integer conversions such as `int(mode.Perm())`, against fine-grained POSIX permission constants such as `0o600`, `0o640`, `0o700`, `0o750`, or `0o755`; Windows reports `0o444` (read-only) and `0o666` (writable) files and `0o555` for read-only directories, so these assertions can fail or become vacuous on Windows unless guarded by `runtime.GOOS` (evaluated symbolically for Windows targets, including in-package constants and `runtime.GOARCH` checks) or a Unix-only build constraint; ignores Windows-observable modes (`0`, `0o444`, `0o555`, `0o666`, `0o777`), `runtime.GOOS` guards, generated files, non-test files, and Unix-only build-tagged or `*_unix_test.go`/`*_linux_test.go`/`*_darwin_test.go` files | Stable |
| `test_unix_socket_tempdir` | Flags Unix domain socket listeners (`net.Listen` with `unix`, `unixgram`, or `unixpacket`, and `net.ListenUnix`) in `*_test.go` files whose address is derived from `t.TempDir()`, `b.TempDir()`, or `testing.TB.TempDir()` directly via `filepath.Join`, `path.Join`, concatenation, or `fmt.Sprintf` (including variadic path slices), or via a local variable, following statically reachable branches, loops, local closures, and UnixAddr aliases; `t.TempDir()` incorporates the test name (or a prefix of it) and can exceed the 104/108-byte `sun_path` limit, so recommends a short `os.MkdirTemp("", "sock-*")` directory cleaned up with `t.Cleanup`; ignores TCP/UDP networks, `os.MkdirTemp`, non-temp paths, custom `TempDir` methods, generated files, and non-test files | Stable |
| `test_windows_slash_assert` | Flags `*_test.go` string assertions (`assert.Contains`, `require.Contains`, `strings.Contains`, `strings.HasPrefix`, `strings.HasSuffix`, and `*Assertions` method forms) that compare an unnormalized `filepath.Join(...)` or `t.TempDir()` path against slash-normalized output or a forward-slash literal in either operand position, plus equality assertions comparing such a path with slash-normalized output or a forward-slash literal; suggests `filepath.ToSlash(...)`; ignores paths already wrapped in `filepath.ToSlash(...)`/`filepath.Clean(...)`, OS-native path comparisons, plain error strings, single-segment literals without `/`, generated or non-test files, and `!windows`/Unix-only build-constrained files | Stable |
| `testportability` | Flags tests that pass a relative source-tree directory to `os.MkdirTemp`; its legacy `go build -o` suffix check is disabled in the default registry because `test_build_windows_exe` owns that diagnostic, but remains available when the analyzer is constructed standalone | Stable |
| `testreinvoke` | Flags references inside function bodies that invoke or pass a package-level `func TestXxx(*testing.T)` test function from the same package (direct calls, `t.Run` callbacks, or table-driven function values), advising extraction into an unexported helper instead | Stable |
| `unbounded_make_cap` | Flags `make([]T, len[, cap])` calls whose length or capacity is derived from an unclamped function parameter or parameter struct field, which can trigger unbounded allocations | Stable |
| `unbounded_package_map_cache` | Flags package-level map variables and package-level struct map fields that are written outside `init()` without any `delete`, `clear`, map replacement, or `weak.Pointer` key eviction path; ignores read-only/init-only tables, `*_test.go`, and generated files | Stable |
| `urlqueryerr` | Flags `URL.Query()` calls on incoming HTTP request URLs, which silently discard malformed query parse errors instead of requiring `url.ParseQuery(...)` error handling | Stable |
<!-- rules:end -->

## Suppressing http_json_decode_unknown_fields

`http_json_decode_unknown_fields` recommends strict request decoding with
`dec.DisallowUnknownFields()`. For intentionally permissive legacy endpoints,
prefer migrating to strict decoding; when permissive behavior must remain,
suppress the diagnostic explicitly on the decode call:

```go
_ = dec.Decode(&payload) //nolint:tmgocheck // intentionally permissive legacy endpoint
```

## Configuring layerdag

`layerdag` is a no-op until layers are configured. Declare ordered layers from
highest (index 0) to lowest in `.golangci.yml` plugin settings:

```yaml
linters:
  settings:
    custom:
      tmgocheck:
        type: module
        description: Project-specific Go lint rules for sofa, r42, and erya.
        original-url: github.com/lonegunmanb/tmgocheck
        settings:
          layerdag:
            layers:
              - ["internal/actor/operator"]
              - ["internal/actor/run"]
              - ["internal/actor/merge", "nib/actor/task"]
              - ["nib/actor/registry"]
            exemptAsync:
              - "internal/outbox"
            exemptSymbols:
              - "nib/actor/registry.PublishAsync"
```

Package patterns support prefix and glob matching. Exempt patterns may match
packages or qualified symbols (`package/path.Symbol`, `package/path.Type.Method`).
The standalone checker exposes the same settings through analyzer flags such as
`-layerdag.layers`, `-layerdag.exempt-async`, `-layerdag.exempt-symbols`.

## Configuring test_no_long_sleep

`test_no_long_sleep` reports compile-time constant `time.Sleep` durations at or
above `250ms` in test files. Override the threshold through plugin settings:

```yaml
linters:
  settings:
    custom:
      tmgocheck:
        type: module
        description: Project-specific Go lint rules for sofa, r42, and erya.
        original-url: github.com/lonegunmanb/tmgocheck
        settings:
          test_no_long_sleep:
            threshold: 500ms
```

The standalone checker accepts the same setting as
`-test_no_long_sleep.threshold=500ms`.

## test_bruteforce_goroutine_loop

`test_bruteforce_goroutine_loop` flags `for` loops inside `Test*` functions in
`*_test.go` files that spawn goroutines and execute at least 20 iterations,
deriving the iteration count from the loop's initial value, comparison
operator, and constant step where statically recognizable. Examples include
`for i := 0; i < 100; i++` (100 iterations), `for i := 0; i <= 19; i++` and
`for i := 10; i < 30; i++` (20 iterations), `for range 50`, and
`const N = 64; for i := 0; i < N; i++`. Brute-force race loops rely on timing
and make tests flaky. Prefer deterministic synchronization: a `close(start)`
barrier plus channel or hook rendezvous, or `testing/synctest` with 2–4
goroutines for 1–5 rounds. Keep genuine stress tests in `Benchmark*` functions,
which are exempt along with `Fuzz*`, `Example*`, and non-test files.

## test_tautology_assert

`test_tautology_assert` flags testify `assert` and `require` assertions in
`*_test.go` files that cannot exercise meaningful behavior: the equality and
identity helpers (`Equal`, `EqualValues`, `Exactly`, `Same`, `NotEqual`,
`NotEqualValues`, and `NotSame`) comparing identical compile-time constants or
the exact same local/package identifier, and `True`/`False` asserting a
compile-time constant that matches the helper name. Both package-level calls
such as `assert.Equal(t, "x", "x")` and `*assert.Assertions` /
`*require.Assertions` method calls such as `a.Equal("x", "x")` are checked.
Table-driven `want`/`got` comparisons, function calls, differing selectors or
indices, non-testify packages, generated files, and non-test files are ignored.

## test_unix_perm_assert_unconditional

`test_unix_perm_assert_unconditional` flags cross-platform `*_test.go`
comparisons and testify assertions that expect fine-grained Unix permission
bits that Windows cannot represent. On Windows, `os.Stat` reports writable
files as `0o666`, read-only files as `0o444`, and read-only directories as
`0o555`, so assertions such as `info.Mode().Perm() != 0o600` or
`assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())` pass on Unix but can
fail or become vacuous on Windows, depending on the comparison.

The rule checks `==` and `!=` comparisons as well as `assert.Equal`,
`require.Equal`, `assert.EqualValues`, `require.EqualValues`,
`assert.NotEqual`, `require.NotEqual`, and the corresponding `*Assertions`
method forms. It recognizes `fs.FileMode.Perm()` and permission masks such as
`info.Mode() & 0o777`, `info.Mode() & fs.ModePerm`, and
`info.Mode() & os.ModePerm` resolved through `go/types`, including immutable
function-local aliases and lossless integer conversions such as
`int(info.Mode().Perm())` or `uint32(info.Mode() & os.ModePerm)`. Narrowing
conversions such as `uint8(info.Mode().Perm())` are not treated as permission
values because they discard permission bits. Windows-observable modes (`0`,
`0o444`, `0o555`, `0o666`, `0o777`) and non-permission modes with type bits
are ignored.

Assertions are ignored when they are guarded by a `runtime.GOOS` check, such as
an earlier `if runtime.GOOS == "windows" { t.Skip(...) }` or `return`, a
non-Windows branch (`if runtime.GOOS != "windows"`, `if runtime.GOOS == "linux"`),
a `runtime.GOOS` switch, or short-circuit conditions. Guards are evaluated under
Windows target semantics rather than host-folded values, resolving in-package
constants such as `const onWindows = runtime.GOOS == "windows"`, tracking
ordered switch cases, fallthrough, `break`, and `continue` paths, and treating
`runtime.GOARCH` checks conservatively across Windows architectures so an
architecture-specific skip does not suppress diagnostics. Files gated by
Unix-only build constraints (`//go:build !windows`, `unix`, `linux`, `darwin`,
and legacy `// +build` forms) or named `*_unix_test.go`, `*_linux_test.go`, or
`*_darwin_test.go` are ignored, as are generated and non-test files.

Guard the assertion or the enclosing test:

```go
if runtime.GOOS == "windows" {
    t.Skip("Windows cannot represent fine-grained POSIX permissions")
}
assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
```

## test_windows_slash_assert

`test_windows_slash_assert` flags cross-platform `*_test.go` assertions that
compare a path built with `filepath.Join(...)` or `t.TempDir()` without
`filepath.ToSlash(...)` against slash-normalized output or a forward-slash
literal. On Linux `filepath.Join` already uses `/`, so these assertions pass in
CI but fail on Windows where the path contains `\`. The rule checks
`assert.Contains`, `require.Contains`, `strings.Contains`, `strings.HasPrefix`,
`strings.HasSuffix`, and `*assert.Assertions`/`*require.Assertions` method
forms, as well as equality assertions such as
`assert.Equal(t, "dir/file.go", filepath.Join("dir", "file.go"))` and
`assert.Equal(t, filepath.ToSlash(expected), filepath.Join("dir", "file.go"))`.
Strings explicitly normalized with `filepath.ToSlash(...)`, `path.Join(...)`,
URL/JSON output, formatting, or slash-normalization helpers are recognized on
either side of string-matching assertions and on equality assertions.
Paths already wrapped in `filepath.ToSlash(...)` or `filepath.Clean(...)`,
OS-native path comparisons, plain error strings without normalization evidence,
single-segment literals without `/`, generated files, non-test files, and
`!windows`/Unix-only build-constrained files are ignored. Wrap the path with
`filepath.ToSlash(...)` before asserting:

```go
assert.Contains(t, filepath.ToSlash(out), filepath.Join(dir, "x"))
```

## Whole-module checker: `tmgocheck-whole`

`unwritten_prod_field` runs across an entire Go module, so it is shipped as a
separate CLI instead of a per-package `go/analysis` plugin. Build and run it
from a module checkout:

```bash
go build ./cmd/tmgocheck-whole
./tmgocheck-whole [-exclude package] [module-dir]
```

`module-dir` defaults to `.`. It may name the module root or any directory
inside the module: the checker finds the nearest enclosing `go.mod` and always
analyzes the entire module root, so running from a nested package cannot report
a false clean result from only that subtree. A directory outside any Go module
is rejected with an error.

`-exclude` is repeatable and accepts full package import paths, module-relative
directory paths, globs, subtree patterns ending in `/...`, the root package
pattern `.`, and the whole-module subtree pattern `./...`. Exclusion removes
both declarations and usage evidence (reads, writes, and wrapper escape
summaries) from the excluded packages, while those packages must still load.
For example, excluding a provider that contains a field's only write can make
that field appear unwritten where it is declared and read.

The command invokes the Go toolchain offline with `CGO_ENABLED=0`,
`GOPROXY=off`, `GONOPROXY=none`, `GOSUMDB=off`, `GOTOOLCHAIN=local`,
`GOWORK=off`, and `GOPACKAGESDRIVER=off`. Inherited `GOPRIVATE` or `GONOPROXY`
settings cannot trigger direct private-module network access. The command
returns `0` for a clean module or a `-h`/`--help` request, `1` when findings
are reported or the module cannot be loaded, and `2` for command-line usage
errors.

The checker reports a struct field when production code reads the field but no
production code in the module writes it. Inside `internal` packages every
field is in scope regardless of export status. Elsewhere the only exempt fields
are exported fields of package-level exported structs, since external modules
may initialize them; unexported fields, fields of unexported named structs,
and named structs declared locally inside functions remain in scope.

Production code means compiled non-test Go files, including generated files
marked `// Code generated ... DO NOT EDIT.`. Writes in `*_test.go` files do not
satisfy production initialization, while constructors and defaulting methods in
compiled generated files do count.

Production writes include direct and compound assignments, increment/decrement
statements, keyed and positional composite literals, taking the address of
field storage (`&value.Field`), and decoder or reflection escapes. Writes and
addresses that propagate through inline array elements (`array[i]`) count as
writes to the array field. Element writes or addresses on maps and slices, and
pointer dereferences such as `*field` or `&*field`, only read the map, slice,
or pointer field.

Decoder escapes are recognized at the destination argument positions of
established APIs such as `encoding/json`, `encoding/xml`, `encoding/gob`,
`encoding/asn1`, `encoding/binary`, YAML, `mapstructure`, protobuf, TOML,
Viper, and `database/sql` `Scan`, as well as reflection APIs including
`reflect.ValueOf`. Pointer destinations passed through local forwarding wrappers
and single-assignment bound decoder method values are propagated to the caller.
A value argument passed to a lookalike `Decode...` helper is treated as a read,
not a write. Unknown external decoder-like APIs are only treated as escapes for
pointer-to-tagged-struct destinations accepted through an interface or pointer
parameter.

The checker ignores `_test.go` files, blank `_` fields, anonymous embedded
fields, empty struct values (`struct{}` and named empty structs; pointers such
as `*struct{}` remain eligible), fields that are never read, and fields or
struct declarations annotated with `//nolint:unwritten_prod_field`,
`//nolint:tmgocheck`, or `//nolint:all`. Comma-separated `nolint` rule lists may
contain spaces between entries, for example
`//nolint:other, unwritten_prod_field`.

## Repository layout

```text
.
├── cmd/tmgocheck/          # Standalone multichecker entry point
├── cmd/tmgocheck-whole/    # Whole-module unwritten_prod_field CLI
├── internal/whole/         # Whole-module checker implementation
├── internal/rules/         # Central rule registry
│   └── <rule>/             # One go/analysis rule, tests, and testdata
├── .github/workflows/      # Required pull-request and main-branch checks
├── plugin.go               # golangci-lint module-plugin entry point
├── .custom-gcl.yml         # Local custom golangci-lint build definition
└── .golangci.custom.yml    # Configuration that enables this plugin
```

Rules live in separate internal packages and export a conventional `Analyzer`
variable. `internal/rules/registry.go` explicitly imports and lists analyzers in
alphabetical order, making registration visible during review.

## Local development

Requirements:

- Go 1.26 or newer
- golangci-lint v2.16.0 or a compatible later v2 release

```bash
go mod download
go test -race ./...
go vet ./...
golangci-lint run
```

Once at least one rule is registered, build the standalone checker with:

```bash
go build ./cmd/tmgocheck
./tmgocheck ./...
```

Build the whole-module checker separately with:

```bash
go build ./cmd/tmgocheck-whole
./tmgocheck-whole .
```

## Use as a golangci-lint module plugin

Build a custom golangci-lint binary from this checkout:

```bash
golangci-lint custom
```

Then run it with the plugin-enabled configuration:

```bash
./bin/custom-golangci-lint run --config .golangci.custom.yml ./...
```

For a released version, copy the equivalent plugin declaration into the
consumer's `.custom-gcl.yml` and replace the local `path` with a `version` tag.
Consumer repositories should pin a release tag rather than a branch.

## Adding a rule

Read [CONTRIBUTING.md](CONTRIBUTING.md) before implementing a rule. A rule pull
request is complete only when it:

1. Adds `internal/rules/<rule>/<rule>.go` with one `go/analysis.Analyzer`.
2. Adds positive and negative `analysistest` cases under that rule's
   `testdata/src` directory.
3. Registers the analyzer in `internal/rules/registry.go` alphabetically.
4. Adds the rule to the inventories in **both** README files.
5. Explains the recurring review failure, gives an actionable diagnostic, and
   avoids AST mutation.
6. Passes all CI checks.

The design follows the official
[golangci-lint new-linter guidance](https://golangci-lint.run/docs/contributing/new-linters/)
and borrows proven conventions from
[Staticcheck](https://github.com/dominikh/go-tools/tree/master/staticcheck),
[go-critic](https://github.com/go-critic/go-critic/tree/master/checkers), and the
[official module-plugin example](https://github.com/golangci/example-plugin-module-linter).

## Project integration

The rules target common review concerns in the software-factory development of
sofa, r42, erya, and related projects. A rule should solve a demonstrated,
repeatable problem rather than encode a personal style preference without
project evidence.

## License

MIT. See [LICENSE](LICENSE).
