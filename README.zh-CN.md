# tmgocheck

[English](README.md)

tmgocheck 是一组持续扩展的 Go 项目定制 lint 规则，服务于
[sofa](https://github.com/lonegunmanb/sofa)、
[r42](https://github.com/lonegunmanb/r42) 和
[erya](https://github.com/lonegunmanb/erya)。项目目标是把软件工厂开发过程中
反复出现的代码审查问题转换为稳定的 lint 诊断，尽可能在 lint 阶段提前阻止可避免的错误。

项目遵循
[`go/analysis`](https://pkg.go.dev/golang.org/x/tools/go/analysis) 接口，并以
golangci-lint [模块插件](https://golangci-lint.run/docs/plugins/module-plugins/)
的方式分发。每条规则都可以独立测试，并通过同一个注册表同时提供给插件和
独立 `tmgocheck` 命令。

## 当前状态

仓库目前包含下方规则清单中的规则，后续规则只通过经过审查的 pull request 加入。

## 规则清单

每条新增规则 **必须** 在同一个 pull request 中同时更新本文件和
[README.md](README.md)。如果规则 PR 没有更新两个清单，注册表测试会失败。

<!-- rules:start -->
| 规则 | 用途 | 状态 |
| --- | --- | --- |
| `defercancelctx` | 禁止延迟执行的清理、中止、回滚和释放调用复用可取消的 `context.Context`，应改用 `context.WithoutCancel(...)` 或后台上下文 | 稳定 |
| `deferunlock` | 标记同一函数体中对同一把锁同时使用无条件 `defer` 解锁和显式解锁的代码，避免 `sync.Mutex`/`sync.RWMutex` 重复 `Unlock`/`RUnlock` 触发 panic | 稳定 |
| `dtoomitempty` | 禁止在 API 响应 DTO 的切片和 map 字段的 `json` 结构体标签中使用 `omitempty` 选项，避免空集合从 JSON 响应中消失 | 稳定 |
| `file_url_windows_drive` | 标记通过字符串拼接或 `fmt` 格式化把可能为 Windows 盘符路径（`C:\...`）的文件系统路径拼成 `file://` URL、从而产生错误的 `file://C:/...` URL 的代码；忽略显式 `file:///` 前缀、以 `/` 开头的字面量或 `strings.HasPrefix(..., "/")` 保护、安全的常量，以及 `Path` 在盘符前已以 `/` 开头的 `url.URL` 值 | 稳定 |
| `grpc_server_stream_send_concurrent` | 标记在 goroutine 闭包或回调函数字面量中对 gRPC `ServerStream` 实现调用 `Send`/`SendMsg`、且所在闭包未持有 `sync.Mutex`/`sync.RWMutex` `Lock()` 的代码；忽略直接顺序发送、已加锁发送、非 `ServerStream` 接收者、`*_test.go` 和生成文件 | 稳定 |
| `http_json_decode_trailing` | 标记 `http.ResponseWriter`/`*http.Request` 处理函数中的 `json.NewDecoder(...).Decode(...)` 调用未通过后续 `io.EOF` 检查或 `dec.More()` 验证尾随 JSON；豁免流式 NDJSON 循环、已验证的解码辅助函数、`*_test.go` 和生成文件 | 稳定 |
| `http_json_decode_unknown_fields` | 标记对 HTTP 请求体（`(*http.Request).Body` 及其派生的 reader）调用 `json.NewDecoder(...).Decode(...)` 前未在同一解码器上调用 `DisallowUnknownFields()` 的代码；忽略非请求体 reader 的解码、解码到未赋值的 `any`、`map[string]any` 或 `json.RawMessage` 等开放式目标的情况、`*_test.go` 和生成文件；刻意保持宽松行为的旧接口可用 `//nolint:tmgocheck` 显式豁免 | 稳定 |
| `http_param_double_unescape` | 标记对已完成百分号解码的 HTTP/URL 值（`chi.URLParam`、`(*http.Request).PathValue`、`(*url.URL).Path`、`url.Values.Get`）直接或经局部变量/`strings.TrimSpace` 传入 `url.PathUnescape` 或 `url.QueryUnescape` 的重复解码调用；忽略原始来源（`RawPath`、`EscapedPath`、`RequestURI`）、`*_test.go` 和生成文件 | 稳定 |
| `json_time_omitempty` | 标记 `json` 标签使用 `omitempty` 且未使用 `omitzero` 的非指针 `time.Time` 结构体字段；`omitempty` 不会省略零值时间戳，而是仍将其输出到 JSON 中，建议改用 `*time.Time` 或 `omitzero` | 稳定 |
| `layerdag` | 校验配置的有序包层级，标记低层包向高层包的上行导入和同步调用，并支持异步/outbox 豁免模式 | 稳定 |
| `locked_method_without_lock` | 标记非 `*Locked` 函数调用带有 `sync.Mutex`/`sync.RWMutex` 字段类型的 `*Locked` 接收者辅助方法，但调用方未持有匹配的接收者锁；识别 `Lock`/`RLock`/`TryLock`、显式及延迟解锁、嵌入锁和常量分支，并跳过 `init()` 以及接收者在逃逸前的 `New*` 构造器内调用 | 稳定 |
| `maprangehash` | 标记在 `range` 遍历 map 时向共享 `hash.Hash` 写入（直接 `Write`、`io.WriteString`、`io.Copy*` 或 `fmt.Fprint*`）的代码，避免因 map 迭代顺序不确定而混合条目；应先排序 map 键或为每个条目创建新的 hash | 稳定 |
| `no_ctx_call_under_lock` | 标记持有 `sync.Mutex`/`sync.RWMutex` 临界区时调用首个参数为 `context.Context` 的接口方法或外部函数；豁免纯 context 辅助函数、日志/遥测调用、`*_test.go` 和生成文件 | 稳定 |
| `nondeterministic_map_first` | 标记 map 的 `range` 循环在首轮返回或跳出以选中任意条目，或在条件分支中选择由 key/value 派生的结果但缺少确定性决胜规则；允许成员判断、单元素保护、切片收集和可交换聚合 | 稳定 |
| `putvaluefield` | 标记 update/PUT/PATCH/policy/governance/set 请求 DTO 中的裸值类型字段（`bool`、整数、浮点数及命名 string 枚举类型），避免 JSON 中省略的字段以零值静默覆盖现有状态 | 稳定 |
| `readonly_file_mode` | 标记跨平台 Go 文件中传给 `os.WriteFile`、`os.Chmod`、`os.OpenFile` 或 `(*os.File).Chmod` 且缺少所有者写位（`mode & 0o200 == 0`，如 `0o444`、`0o400`、`0o555`、`0o500`）的常量文件模式；在 Windows 上此类模式会设置 `FILE_ATTRIBUTE_READONLY`，导致 `os.RemoveAll`、`t.TempDir()` 清理和覆盖操作失败；忽略零值模式、生成文件以及仅限 Unix 的构建标签或文件名后缀文件 | 稳定 |
| `serial_analysistest_run` | 标记 `*_test.go` 文件中的 `Test*` 函数在 `for`/`range` 循环内（除非位于调用 `t.Parallel()` 的 `t.Run` 子测试中）或同一函数内顺序调用 `analysistest.Run`、`analysistest.RunWithSuggestedFixes` 三次及以上；建议将多个 fixture 包合并到一次可变参数调用，或将独立子测试标记为 `t.Parallel()` | 稳定 |
| `shallow_clone_alias` | 标记 `Clone` 方法将切片、map、指针或嵌套引用字段仍与接收者共享别名，包括使用 `slices.Clone`、`maps.Clone` 或 `append([]E(nil), src...)` 浅拷贝容器元素的情况 | 稳定 |
| `stringbyterune` | 标记未做 ASCII 快速路径检查的 `rune(s[i])` 原始字符串字节转换（以及直接由 `s[i]` 赋值的局部变量），避免非 ASCII UTF-8 字节被错误解码为 rune | 稳定 |
| `test_bruteforce_goroutine_loop` | 标记 `*_test.go` 文件中 `Test*` 函数内的 `for` 循环：循环体包含 `go` 语句且可静态确定的编译期常量迭代次数不小于 20（包括 `const` 值、偏移上界或包含上界以及 `for range N`）；建议改用确定性同步（`close(start)` 屏障配合 channel/hook 会合，或使用 `testing/synctest` 运行 2–4 个 goroutine × 1–5 轮），或将压力测试移入 `Benchmark*`；忽略 `Benchmark*`、`Fuzz*`、`Example*`、非测试文件和生成文件 | 稳定 |
| `test_build_windows_exe` | 标记测试中通过 `exec.Command` 或 `exec.CommandContext` 执行 `go build -o` 时，输出路径可静态确定且缺少 Windows `.exe` 后缀，同时该调用无法通过外层分支条件、不可变局部别名或包级常量、终止测试的调用证明在 Windows 上不可达，且文件没有生效的非 Windows 构建约束（包括自定义构建标签）的代码 | 稳定 |
| `test_exec_env_windows_base` | 标记跨平台 `*_test.go` 中将 `exec.Cmd.Env` 替换为新建 `[]string` 字面量（或由该字面量初始化的局部变量）却缺少 Windows 基础环境变量 `SYSTEMROOT` 及 `TEMP`/`TMP` 中至少一个（按 `KEY=` 前缀不区分大小写匹配）的赋值；忽略生成文件、仅限 Unix 的构建标签或操作系统文件名后缀文件、`nil` 赋值、派生自 `os.Environ()`/`cmd.Environ()` 的环境、辅助函数或循环派生的环境以及安全字面量 | 稳定 |
| `test_no_long_sleep` | 标记 `*_test.go` 文件中编译期常量时长不小于 250ms 的 `time.Sleep` 调用（可通过 `threshold` 参数或插件设置配置），建议改用同步机制或轮询而非长时间休眠 | 稳定 |
| `test_no_unconditional_line1_skip` | 标记首个实质语句（跳过开头的 `t.Parallel()` 与 `t.Helper()` 调用后）无条件调用 `t.Skip`、`t.Skipf` 或 `t.SkipNow` 的 `Test*` 函数和 `t.Run` 子测试闭包；允许环境条件跳过以及准备后带 `PENDING_IMPL` 的跳过 | 稳定 |
| `test_setenv_tmpdir_portable` | 标记跨平台 `*_test.go` 文件中通过 `t.Setenv`、`b.Setenv`、`f.Setenv`、`testing.TB.Setenv` 或 `os.Setenv` 设置 `TMPDIR`、但同一函数或函数字面量作用域内未同时设置 `TMP` 与 `TEMP` 的代码；Windows 的 `os.TempDir()` 读取 `TMP`/`TEMP` 并忽略 `TMPDIR`；忽略生成文件以及仅限 Unix 的构建标签或操作系统文件名后缀文件 | 稳定 |
| `test_tautology_assert` | 标记 `*_test.go` 文件中比较相同编译期常量或同一标识符的 testify `assert`/`require` 相等性与同一性断言，以及断言编译期常量 `true`/`false` 的布尔断言；忽略表驱动 `want`/`got` 比较、函数调用、不同选择器或索引、非 testify 包、生成文件和非测试文件 | 稳定 |
| `test_tempdir_unclosed_resource` | 标记 `*_test.go` 文件中基于 `t.TempDir()`（或其派生路径）打开、且类型具有 `Close()` 或 `Close() error` 方法却未通过 `defer`、`t.Cleanup` 或直接调用关闭、未返回给调用方、也未移交给已关闭/已返回父对象的资源 | 稳定 |
| `test_unix_perm_assert_unconditional` | 标记跨平台 `*_test.go` 中的比较（`==`、`!=`）以及 testify 断言（`assert.Equal`、`require.Equal`、`assert.EqualValues`、`require.EqualValues`、`assert.NotEqual`、`require.NotEqual` 及 `*Assertions` 方法）将 `fs.FileMode.Perm()` 或权限掩码模式（`mode & 0o777` / `os.ModePerm`，包括 `int(mode.Perm())` 等无损整数转换）与细粒度 POSIX 权限常量（如 `0o600`、`0o640`、`0o700`、`0o750`、`0o755`）比较；Windows 对文件报告只读 `0o444` 或可写 `0o666`，对只读目录报告 `0o555`，因此未通过 `runtime.GOOS`（按 Windows 目标语义符号求值，支持包内常量及 `runtime.GOARCH` 检查）或仅限 Unix 构建约束保护的断言在 Windows 上可能失败或失去验证意义；忽略 Windows 可观察模式（`0`、`0o444`、`0o555`、`0o666`、`0o777`）、`runtime.GOOS` 保护、生成文件、非测试文件，以及仅限 Unix 的构建标签或 `*_unix_test.go`/`*_linux_test.go`/`*_darwin_test.go` 文件 | 稳定 |
| `test_unix_socket_tempdir` | 标记 `*_test.go` 文件中 Unix 域套接字监听调用（网络为 `unix`、`unixgram` 或 `unixpacket` 的 `net.Listen`，以及 `net.ListenUnix`）的地址直接通过 `filepath.Join`、`path.Join`、字符串拼接或 `fmt.Sprintf`（包括可变参数路径切片），或经由局部变量派生自 `t.TempDir()`、`b.TempDir()` 或 `testing.TB.TempDir()` 的代码，并跟踪静态可达分支、循环、局部闭包和 UnixAddr 别名；`t.TempDir()` 会包含测试名称（或其前缀）并可能超过 104/108 字节的 `sun_path` 限制，建议使用通过 `t.Cleanup` 清理的短 `os.MkdirTemp("", "sock-*")` 目录；忽略 TCP/UDP 网络、`os.MkdirTemp`、非临时路径、自定义 `TempDir` 方法、生成文件及非测试文件 | 稳定 |
| `test_windows_slash_assert` | 标记 `*_test.go` 字符串断言（`assert.Contains`、`require.Contains`、`strings.Contains`、`strings.HasPrefix`、`strings.HasSuffix` 及 `*Assertions` 方法形式）在任一操作数位置将未经 `filepath.ToSlash(...)` 处理的 `filepath.Join(...)` 或 `t.TempDir()` 路径与斜杠规范化输出或含 `/` 字面量比较，以及将此类路径与斜杠规范化输出或含 `/` 字面量比较的相等断言；建议使用 `filepath.ToSlash(...)`；忽略已由 `filepath.ToSlash(...)`/`filepath.Clean(...)` 包裹的路径、操作系统原生路径比较、普通错误字符串、不含 `/` 的单段字面量、生成文件和非测试文件，以及 `!windows`/仅限 Unix 构建约束的文件 | 稳定 |
| `testportability` | 标记测试中向 `os.MkdirTemp` 传入源码树相对目录；其旧版 `go build -o` 后缀检查在默认注册表中已禁用以避免与 `test_build_windows_exe` 重复，但单独构造该分析器时仍可使用 | 稳定 |
| `testreinvoke` | 标记函数体内调用或传递同包包级 `func TestXxx(*testing.T)` 测试函数（直接调用、`t.Run` 回调或表驱动函数值等）的代码，建议将共享测试逻辑提取为未导出辅助函数 | 稳定 |
| `unbounded_make_cap` | 标记 `make([]T, len[, cap])` 调用中长度或容量来自未做上界限制的函数参数或参数字段，可能触发不受控内存分配 | 稳定 |
| `unbounded_package_map_cache` | 标记在 `init()` 之外被写入且没有任何 `delete`、`clear`、map 替换或 `weak.Pointer` 键回收路径的包级 map 变量及包级结构体 map 字段；忽略只读/仅在 `init()` 中初始化的表、`*_test.go` 和生成文件 | 稳定 |
| `urlqueryerr` | 标记对入站 HTTP 请求 URL 调用 `URL.Query()` 的代码，该调用会静默丢弃查询参数解析错误，应改用 `url.ParseQuery(...)` 并显式处理错误 | 稳定 |
<!-- rules:end -->

## 豁免 http_json_decode_unknown_fields

`http_json_decode_unknown_fields` 建议通过 `dec.DisallowUnknownFields()` 严格解码请求体。
对于刻意保持宽松行为的旧接口，优先迁移到严格解码；确需保留宽松行为时，请在解码调用上显式豁免：

```go
_ = dec.Decode(&payload) //nolint:tmgocheck // intentionally permissive legacy endpoint
```

## 配置 layerdag

`layerdag` 在未配置层级时为空操作。在 `.golangci.yml` 插件设置中按从高层（索引 0）到低层的顺序声明层级：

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

包模式支持前缀和 glob 匹配。豁免模式可以匹配包或限定符号
（`package/path.Symbol`、`package/path.Type.Method`）。独立检查器通过
`-layerdag.layers`、`-layerdag.exempt-async`、`-layerdag.exempt-symbols` 等
分析器参数暴露相同设置。

## 配置 test_no_long_sleep

`test_no_long_sleep` 标记测试文件中编译期常量时长不小于 `250ms` 的
`time.Sleep` 调用。可通过插件设置覆盖阈值：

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

独立检查器通过 `-test_no_long_sleep.threshold=500ms` 接受相同设置。

## test_bruteforce_goroutine_loop

`test_bruteforce_goroutine_loop` 标记 `*_test.go` 文件中 `Test*` 函数（以及其中的闭包/局部函数）内含 `go` 语句、且可静态确定的编译期常量迭代次数不小于 20 的 `for` 循环；在可识别时，迭代次数由循环初始值、比较运算符和常量步长计算得出。例如 `for i := 0; i < 100; i++`（100 次）、`for i := 0; i <= 19; i++` 和 `for i := 10; i < 30; i++`（20 次）、`for range 50` 或 `const N = 64; for i := 0; i < N; i++`。暴力轮询式竞态循环依赖时序，容易使测试不稳定。应改用确定性同步：`close(start)` 屏障加上 channel 或 hook 会合，或使用 `testing/synctest` 运行 2–4 个 goroutine、1–5 轮。真正的压力测试应放入 `Benchmark*` 函数；`Benchmark*`、`Fuzz*`、`Example*` 以及非测试文件均不受该规则检查。

## test_tautology_assert

`test_tautology_assert` 标记 `*_test.go` 文件中无法验证有意义行为的 testify `assert`/`require` 断言：相等性与同一性辅助函数（`Equal`、`EqualValues`、`Exactly`、`Same`、`NotEqual`、`NotEqualValues`、`NotSame`）比较相同的编译期常量或完全相同的局部/包级标识符，以及 `True`/`False` 断言与辅助函数名匹配的编译期常量。既检查 `assert.Equal(t, "x", "x")` 这类包级函数调用，也检查 `a.Equal("x", "x")` 这类 `*assert.Assertions`/`*require.Assertions` 方法调用。表驱动 `want`/`got` 比较、函数调用、不同选择器或索引、非 testify 包、生成文件和非测试文件均会被忽略。

## test_unix_perm_assert_unconditional

`test_unix_perm_assert_unconditional` 标记跨平台 `*_test.go` 中期望 Windows
无法表示的细粒度 Unix 权限位的比较和 testify 断言。在 Windows 上，`os.Stat`
对可写文件报告 `0o666`，对只读文件报告 `0o444`，对只读目录报告 `0o555`，因此
`info.Mode().Perm() != 0o600` 或
`assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())` 等断言在 Unix 上
通过，但在 Windows 上可能失败或失去验证意义（取决于比较形式）。

该规则检查 `==` 和 `!=` 比较，以及 `assert.Equal`、`require.Equal`、
`assert.EqualValues`、`require.EqualValues`、`assert.NotEqual`、
`require.NotEqual` 和对应的 `*Assertions` 方法形式。规则通过 `go/types`
识别 `fs.FileMode.Perm()` 和权限掩码表达式（如 `info.Mode() & 0o777`、
`info.Mode() & fs.ModePerm`、`info.Mode() & os.ModePerm`），并解析不可变的
函数局部变量别名和无损整数转换（如 `int(info.Mode().Perm())`、
`uint32(info.Mode() & os.ModePerm)`）。`uint8(info.Mode().Perm())` 等截断转换
会丢弃权限位，因此不会被视为权限值。Windows 可观察模式（`0`、`0o444`、
`0o555`、`0o666`、`0o777`）以及包含类型位的非权限模式会被忽略。

如果断言受 `runtime.GOOS` 检查保护，例如之前的
`if runtime.GOOS == "windows" { t.Skip(...) }` 或 `return`、非 Windows 分支
（`if runtime.GOOS != "windows"`、`if runtime.GOOS == "linux"`）、
`runtime.GOOS` switch 或短路条件，则不会报告。保护条件按 Windows 目标语义
符号求值，而不是使用宿主机折叠值，支持 `const onWindows = runtime.GOOS == "windows"`
等包内常量，跟踪有序 switch 分支、fallthrough、`break` 和 `continue` 路径，
并对 `runtime.GOARCH` 检查按所有 Windows 架构保守处理，避免仅针对特定架构的
跳过抑制诊断。受仅限 Unix 的构建约束（`//go:build !windows`、`unix`、`linux`、
`darwin` 及旧式 `// +build` 形式）限制的文件，以及命名为 `*_unix_test.go`、
`*_linux_test.go`、`*_darwin_test.go` 的文件、生成文件和非测试文件也会被忽略。

请为断言或外层测试添加保护：

```go
if runtime.GOOS == "windows" {
    t.Skip("Windows cannot represent fine-grained POSIX permissions")
}
assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
```

## test_windows_slash_assert

`test_windows_slash_assert` 标记跨平台 `*_test.go` 中将未经
`filepath.ToSlash(...)` 处理的 `filepath.Join(...)` 或 `t.TempDir()` 路径与
斜杠规范化输出或含 `/` 字面量比较的断言。在 Linux 上 `filepath.Join` 已使用
`/`，因此这些断言会在 CI 中通过，但在 Windows 上因路径包含 `\` 而失败。该规则检查
`assert.Contains`、`require.Contains`、`strings.Contains`、`strings.HasPrefix`、
`strings.HasSuffix` 及 `*assert.Assertions`/`*require.Assertions` 方法形式，也检查
`assert.Equal(t, "dir/file.go", filepath.Join("dir", "file.go"))` 和
`assert.Equal(t, filepath.ToSlash(expected), filepath.Join("dir", "file.go"))`
这类相等断言。规则可识别通过 `filepath.ToSlash(...)`、`path.Join(...)`、URL/JSON
输出、格式化或斜杠规范化辅助函数显式规范化的字符串，并在字符串断言的任一操作数
位置以及相等断言中检测原始路径与这类规范化输出的比较；忽略已由 `filepath.ToSlash(...)` 或
`filepath.Clean(...)` 包裹的路径、操作系统原生路径比较、没有规范化证据的普通错误
字符串、不含 `/` 的单段字面量、生成文件、非测试文件，以及 `!windows`/仅限 Unix
构建约束的文件。断言前请使用 `filepath.ToSlash(...)` 包裹路径：

```go
assert.Contains(t, filepath.ToSlash(out), filepath.Join(dir, "x"))
```

## 仓库结构

```text
.
├── cmd/tmgocheck/          # 独立 multichecker 命令入口
├── internal/rules/         # 中央规则注册表
│   └── <rule>/             # 单条 go/analysis 规则、测试和 testdata
├── .github/workflows/      # pull request 和 main 分支必需检查
├── plugin.go               # golangci-lint 模块插件入口
├── .custom-gcl.yml         # 本地构建自定义 golangci-lint 的定义
└── .golangci.custom.yml    # 启用本插件的配置
```

每条规则位于独立 internal package 中，按惯例导出 `Analyzer`。在
`internal/rules/registry.go` 中显式导入并按字母顺序注册，使每次注册变更在审查时清晰可见。

## 本地开发

环境要求：

- Go 1.26 或更高版本
- golangci-lint v2.16.0 或兼容的后续 v2 版本

```bash
go mod download
go test -race ./...
go vet ./...
golangci-lint run
```

至少注册一条规则后，可以构建独立检查器：

```bash
go build ./cmd/tmgocheck
./tmgocheck ./...
```

## 作为 golangci-lint 模块插件使用

从当前仓库构建自定义 golangci-lint：

```bash
golangci-lint custom
```

使用启用插件的配置运行：

```bash
./bin/custom-golangci-lint run --config .golangci.custom.yml ./...
```

使用正式发布版本时，应在消费方的 `.custom-gcl.yml` 中保留等价插件声明，并将本地
`path` 替换为 `version` tag。消费方应固定正式版本，避免直接跟踪分支。

## 添加规则

实现规则前请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。一个规则 pull request 只有在满足
以下条件后才算完整：

1. 在 `internal/rules/<rule>/<rule>.go` 中添加一个 `go/analysis.Analyzer`。
2. 在该规则的 `testdata/src` 目录下添加包含正例和反例的 `analysistest` 用例。
3. 在 `internal/rules/registry.go` 中按字母顺序注册分析器。
4. 在**两个** README 的规则清单中记录该规则。
5. 说明它要避免的常见审查问题，诊断信息可直接指导修改，并且不修改 AST。
6. 通过全部 CI 检查。

项目结构参考了
[golangci-lint 新 linter 官方指南](https://golangci-lint.run/docs/contributing/new-linters/)、
[Staticcheck](https://github.com/dominikh/go-tools/tree/master/staticcheck)、
[go-critic](https://github.com/go-critic/go-critic/tree/master/checkers)
以及 [golangci 官方模块插件示例](https://github.com/golangci/example-plugin-module-linter)
的成熟约定。

## 项目集成目标

规则主要针对 sofa、r42、erya 及相关项目软件工厂开发中的常见审查问题。新增规则应解决有证据、
可复现、反复出现的问题，而不是在缺乏项目依据时强加个人代码风格。

## 许可证

MIT。详见 [LICENSE](LICENSE)。
