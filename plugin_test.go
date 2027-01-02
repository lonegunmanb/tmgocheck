package tmgocheck

import (
	"path/filepath"
	"testing"

	"github.com/golangci/plugin-module-register/register"
	"github.com/lonegunmanb/tmgocheck/internal/rules"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPlugin(t *testing.T) {
	newPlugin, err := register.GetPlugin(pluginName)
	if err != nil {
		t.Fatalf("get plugin: %v", err)
	}

	linter, err := newPlugin(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}

	if got := linter.GetLoadMode(); got != register.LoadModeTypesInfo {
		t.Fatalf("load mode = %q, want %q", got, register.LoadModeTypesInfo)
	}

	got, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}

	want, err := rules.Analyzers()
	if err != nil {
		t.Fatalf("load rule registry: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("plugin analyzers = %d, registry analyzers = %d", len(got), len(want))
	}
}

func TestPluginRejectsUnknownSettings(t *testing.T) {
	_, err := New(map[string]any{"unknown": true})
	if err == nil {
		t.Fatal("New() accepted an unknown setting")
	}
}

func TestPluginLayerDAGSettings(t *testing.T) {
	linter, err := New(map[string]any{
		"layerdag": map[string]any{
			"layers": [][]string{
				{"layerdagtest/glob/high*"},
				{"layerdagtest/glob/low*"},
			},
		},
	})
	if err != nil {
		t.Fatalf("create plugin with nested layerdag settings: %v", err)
	}

	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "layerdag" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "layerdag", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(
			t,
			testdata,
			analyzer,
			"example.com/app/layerdagtest/glob/low",
		)
	}
	if !found {
		t.Fatal("plugin did not expose layerdag analyzer")
	}
}

func TestPluginLayerDAGDirectSettings(t *testing.T) {
	linter, err := New(map[string]any{
		"layers": [][]string{{"layerdagtest/glob/high*"}, {"layerdagtest/glob/low*"}},
	})
	if err != nil {
		t.Fatalf("create plugin with direct layerdag settings: %v", err)
	}
	if _, err := linter.BuildAnalyzers(); err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
}

func TestPluginRejectsInvalidLayerDAGSettings(t *testing.T) {
	_, err := New(map[string]any{
		"layerdag": map[string]any{
			"layers": [][]string{{"pkg/a"}, {"pkg/a"}},
		},
	})
	if err == nil {
		t.Fatal("New() accepted conflicting layerdag settings")
	}
}

func TestPluginLayerDAGCommaInStructuredExemption(t *testing.T) {
	linter, err := New(map[string]any{
		"layerdag": map[string]any{
			"layers": [][]string{
				{"layerdagtest/notify"},
				{"layerdagtest/notifyconsumer"},
			},
			"exemptSymbols": []string{"layerdagtest/notify.PublishV[1,2]"},
		},
	})
	if err != nil {
		t.Fatalf("create plugin with comma glob exemption: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	testdata, err := filepath.Abs(filepath.Join("internal", "rules", "layerdag", "testdata"))
	if err != nil {
		t.Fatalf("resolve testdata path: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "layerdag" {
			continue
		}
		found = true
		analysistest.Run(t, testdata, analyzer, "example.com/app/layerdagtest/notifyconsumer")
	}
	if !found {
		t.Fatal("plugin did not expose layerdag analyzer")
	}
}

func TestPluginExposesDeferUnlock(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "deferunlock" {
			return
		}
	}
	t.Fatal("plugin did not expose deferunlock analyzer")
}

func TestPluginExposesMapRangeHash(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "maprangehash" {
			return
		}
	}
	t.Fatal("plugin did not expose maprangehash analyzer")
}

func TestPluginExposesNondeterministicMapFirst(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "nondeterministic_map_first" {
			return
		}
	}
	t.Fatal("plugin did not expose nondeterministic_map_first analyzer")
}

func TestPluginExposesTestReinvoke(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "testreinvoke" {
			return
		}
	}
	t.Fatal("plugin did not expose testreinvoke analyzer")
}

func TestPluginExposesJSONTimeOmitEmpty(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "json_time_omitempty" {
			return
		}
	}
	t.Fatal("plugin did not expose json_time_omitempty analyzer")
}

func TestPluginExposesHTTPJSONDecodeTrailing(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "http_json_decode_trailing" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "http_json_decode_trailing", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive")
	}
	if !found {
		t.Fatal("plugin did not expose http_json_decode_trailing analyzer")
	}
}

func TestPluginExposesHTTPJSONDecodeUnknownFields(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "http_json_decode_unknown_fields" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "http_json_decode_unknown_fields", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive")
	}
	if !found {
		t.Fatal("plugin did not expose http_json_decode_unknown_fields analyzer")
	}
}

func TestPluginExposesUnboundedMakeCap(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "unbounded_make_cap" {
			return
		}
	}
	t.Fatal("plugin did not expose unbounded_make_cap analyzer")
}

func TestPluginExposesUnboundedPackageMapCache(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "unbounded_package_map_cache" {
			return
		}
	}
	t.Fatal("plugin did not expose unbounded_package_map_cache analyzer")
}

func TestPluginExposesTestBuildWindowsExe(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "test_build_windows_exe" {
			return
		}
	}
	t.Fatal("plugin did not expose test_build_windows_exe analyzer")
}

func TestPluginExposesTestWindowsSlashAssert(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "test_windows_slash_assert" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "test_windows_slash_assert", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive")
	}
	if !found {
		t.Fatal("plugin did not expose test_windows_slash_assert analyzer")
	}
}

func TestPluginExposesTestNoUnconditionalLine1Skip(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "test_no_unconditional_line1_skip" {
			return
		}
	}
	t.Fatal("plugin did not expose test_no_unconditional_line1_skip analyzer")
}

func TestPluginExposesTestNoLongSleep(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "test_no_long_sleep" {
			return
		}
	}
	t.Fatal("plugin did not expose test_no_long_sleep analyzer")
}

func TestPluginExposesSerialAnalysistestRun(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "serial_analysistest_run" {
			return
		}
	}
	t.Fatal("plugin did not expose serial_analysistest_run analyzer")
}

func TestPluginTestNoLongSleepSettings(t *testing.T) {
	cases := []map[string]any{
		{
			"test_no_long_sleep": map[string]any{"threshold": "100ms"},
		},
		{
			"rules": map[string]any{
				"test_no_long_sleep": map[string]any{"threshold": "100ms"},
			},
		},
	}
	for _, settings := range cases {
		linter, err := New(settings)
		if err != nil {
			t.Fatalf("create plugin with test_no_long_sleep settings: %v", err)
		}
		analyzers, err := linter.BuildAnalyzers()
		if err != nil {
			t.Fatalf("build analyzers: %v", err)
		}
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "test_no_long_sleep", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		found := false
		for _, analyzer := range analyzers {
			if analyzer.Name != "test_no_long_sleep" {
				continue
			}
			found = true
			analysistest.Run(t, testdata, analyzer, "threshold")
		}
		if !found {
			t.Fatal("plugin did not expose test_no_long_sleep analyzer")
		}
	}
}

func TestPluginRejectsInvalidTestNoLongSleepSettings(t *testing.T) {
	_, err := New(map[string]any{
		"test_no_long_sleep": map[string]any{"threshold": "-1ms"},
	})
	if err == nil {
		t.Fatal("New() accepted negative test_no_long_sleep threshold")
	}
}

func TestPluginExposesShallowCloneAlias(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "shallow_clone_alias" {
			return
		}
	}
	t.Fatal("plugin did not expose shallow_clone_alias analyzer")
}

func TestPluginExposesNoCtxCallUnderLock(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "no_ctx_call_under_lock" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "no_ctx_call_under_lock", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive")
	}
	if !found {
		t.Fatal("plugin did not expose no_ctx_call_under_lock analyzer")
	}
}

func TestPluginExposesGRPCServerStreamSendConcurrent(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "grpc_server_stream_send_concurrent" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "grpc_server_stream_send_concurrent", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive")
	}
	if !found {
		t.Fatal("plugin did not expose grpc_server_stream_send_concurrent analyzer")
	}
}

func TestPluginExposesHTTPParamDoubleUnescape(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "http_param_double_unescape" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "http_param_double_unescape", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive")
	}
	if !found {
		t.Fatal("plugin did not expose http_param_double_unescape analyzer")
	}
}

func TestPluginExposesTestTempdirUnclosedResource(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "test_tempdir_unclosed_resource" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "test_tempdir_unclosed_resource", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive")
	}
	if !found {
		t.Fatal("plugin did not expose test_tempdir_unclosed_resource analyzer")
	}
}

func TestPluginExposesTestUnixPermAssertUnconditional(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "test_unix_perm_assert_unconditional" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "test_unix_perm_assert_unconditional", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive", "negative", "generated", "nontest")
	}
	if !found {
		t.Fatal("plugin did not expose test_unix_perm_assert_unconditional analyzer")
	}
}

func TestPluginExposesTestUnixSocketTempdir(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "test_unix_socket_tempdir" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "test_unix_socket_tempdir", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive", "negative", "nontest")
	}
	if !found {
		t.Fatal("plugin did not expose test_unix_socket_tempdir analyzer")
	}
}

func TestPluginExposesTestSetenvTmpdirPortable(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "test_setenv_tmpdir_portable" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "test_setenv_tmpdir_portable", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive")
	}
	if !found {
		t.Fatal("plugin did not expose test_setenv_tmpdir_portable analyzer")
	}
}

func TestPluginExposesTestTautologyAssert(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	for _, analyzer := range analyzers {
		if analyzer.Name == "test_tautology_assert" {
			return
		}
	}
	t.Fatal("plugin did not expose test_tautology_assert analyzer")
}

func TestPluginExposesReadonlyFileMode(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "readonly_file_mode" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "readonly_file_mode", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive")
	}
	if !found {
		t.Fatal("plugin did not expose readonly_file_mode analyzer")
	}
}

func TestPluginExposesTestExecEnvWindowsBase(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "test_exec_env_windows_base" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "test_exec_env_windows_base", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(t, testdata, analyzer, "positive")
	}
	if !found {
		t.Fatal("plugin did not expose test_exec_env_windows_base analyzer")
	}
}

func TestPluginExposesFileURLWindowsDrive(t *testing.T) {
	linter, err := New(nil)
	if err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	analyzers, err := linter.BuildAnalyzers()
	if err != nil {
		t.Fatalf("build analyzers: %v", err)
	}
	found := false
	for _, analyzer := range analyzers {
		if analyzer.Name != "file_url_windows_drive" {
			continue
		}
		found = true
		testdata, err := filepath.Abs(filepath.Join("internal", "rules", "file_url_windows_drive", "testdata"))
		if err != nil {
			t.Fatalf("resolve testdata path: %v", err)
		}
		analysistest.Run(
			t,
			testdata,
			analyzer,
			"positive",
			"negative",
			"generated",
			"dedup",
			"pkgfact/provider",
			"pkgfact/consumer",
			"pkginit",
		)
	}
	if !found {
		t.Fatal("plugin did not expose file_url_windows_drive analyzer")
	}
}
