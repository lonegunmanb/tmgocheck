// Package rules owns the analyzer registry used by every tmgocheck entry point.
package rules

import (
	"fmt"
	"slices"

	"github.com/lonegunmanb/tmgocheck/internal/rules/defercancelctx"
	"github.com/lonegunmanb/tmgocheck/internal/rules/deferunlock"
	"github.com/lonegunmanb/tmgocheck/internal/rules/dtoomitempty"
	"github.com/lonegunmanb/tmgocheck/internal/rules/file_url_windows_drive"
	"github.com/lonegunmanb/tmgocheck/internal/rules/grpc_server_stream_send_concurrent"
	"github.com/lonegunmanb/tmgocheck/internal/rules/http_json_decode_trailing"
	"github.com/lonegunmanb/tmgocheck/internal/rules/http_json_decode_unknown_fields"
	"github.com/lonegunmanb/tmgocheck/internal/rules/http_param_double_unescape"
	"github.com/lonegunmanb/tmgocheck/internal/rules/json_time_omitempty"
	"github.com/lonegunmanb/tmgocheck/internal/rules/layerdag"
	"github.com/lonegunmanb/tmgocheck/internal/rules/locked_method_without_lock"
	"github.com/lonegunmanb/tmgocheck/internal/rules/maprangehash"
	"github.com/lonegunmanb/tmgocheck/internal/rules/no_ctx_call_under_lock"
	"github.com/lonegunmanb/tmgocheck/internal/rules/nondeterministic_map_first"
	"github.com/lonegunmanb/tmgocheck/internal/rules/putvaluefield"
	"github.com/lonegunmanb/tmgocheck/internal/rules/readonly_file_mode"
	"github.com/lonegunmanb/tmgocheck/internal/rules/serial_analysistest_run"
	"github.com/lonegunmanb/tmgocheck/internal/rules/shallow_clone_alias"
	"github.com/lonegunmanb/tmgocheck/internal/rules/stringbyterune"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_bruteforce_goroutine_loop"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_build_windows_exe"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_exec_env_windows_base"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_no_long_sleep"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_no_unconditional_line1_skip"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_setenv_tmpdir_portable"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_tautology_assert"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_tempdir_unclosed_resource"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_unix_perm_assert_unconditional"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_unix_socket_tempdir"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_windows_slash_assert"
	"github.com/lonegunmanb/tmgocheck/internal/rules/testportability"
	"github.com/lonegunmanb/tmgocheck/internal/rules/testreinvoke"
	"github.com/lonegunmanb/tmgocheck/internal/rules/unbounded_make_cap"
	"github.com/lonegunmanb/tmgocheck/internal/rules/unbounded_package_map_cache"
	"github.com/lonegunmanb/tmgocheck/internal/rules/urlqueryerr"
	"golang.org/x/tools/go/analysis"
)

// Config holds per-rule configuration supplied by plugin settings or callers
// constructing the analyzer registry programmatically.
type Config struct {
	LayerDAG        layerdag.Config           `json:"layerdag"`
	TestNoLongSleep test_no_long_sleep.Config `json:"test_no_long_sleep"`
}

// Analyzers validates and returns a copy of the registered analyzer list using
// default rule configuration.
func Analyzers() ([]*analysis.Analyzer, error) {
	return AnalyzersWithConfig(Config{})
}

// AnalyzersWithConfig validates the rule configuration and returns a copy of
// the registered analyzer list configured accordingly.
func AnalyzersWithConfig(config Config) ([]*analysis.Analyzer, error) {
	if err := config.LayerDAG.Validate(); err != nil {
		return nil, err
	}
	if err := config.TestNoLongSleep.Validate(); err != nil {
		return nil, err
	}

	// registered is deliberately explicit so each new rule is visible in
	// review. Add analyzers from internal/rules/<rule> here in alphabetical
	// order.
	registered := []*analysis.Analyzer{
		defercancelctx.Analyzer,
		deferunlock.Analyzer,
		dtoomitempty.Analyzer,
		file_url_windows_drive.Analyzer,
		grpc_server_stream_send_concurrent.Analyzer,
		http_json_decode_trailing.Analyzer,
		http_json_decode_unknown_fields.Analyzer,
		http_param_double_unescape.Analyzer,
		json_time_omitempty.Analyzer,
		layerdag.NewAnalyzer(config.LayerDAG),
		locked_method_without_lock.Analyzer,
		maprangehash.Analyzer,
		no_ctx_call_under_lock.Analyzer,
		nondeterministic_map_first.Analyzer,
		putvaluefield.Analyzer,
		readonly_file_mode.Analyzer,
		serial_analysistest_run.Analyzer,
		shallow_clone_alias.Analyzer,
		stringbyterune.Analyzer,
		test_bruteforce_goroutine_loop.Analyzer,
		test_build_windows_exe.Analyzer,
		test_exec_env_windows_base.Analyzer,
		test_no_long_sleep.NewAnalyzer(config.TestNoLongSleep),
		test_no_unconditional_line1_skip.Analyzer,
		test_setenv_tmpdir_portable.Analyzer,
		test_tautology_assert.Analyzer,
		test_tempdir_unclosed_resource.Analyzer,
		test_unix_perm_assert_unconditional.Analyzer,
		test_unix_socket_tempdir.Analyzer,
		test_windows_slash_assert.Analyzer,
		testportability.NewAnalyzer(testportability.Config{DisableGoBuildCheck: true}),
		testreinvoke.Analyzer,
		unbounded_make_cap.Analyzer,
		unbounded_package_map_cache.Analyzer,
		urlqueryerr.Analyzer,
	}
	if err := analysis.Validate(registered); err != nil {
		return nil, fmt.Errorf("validate analyzer registry: %w", err)
	}

	return slices.Clone(registered), nil
}
