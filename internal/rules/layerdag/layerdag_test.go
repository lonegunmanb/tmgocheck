package layerdag_test

import (
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/lonegunmanb/tmgocheck/internal/rules/layerdag"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func mainConfig() layerdag.Config {
	return layerdag.Config{
		Layers: [][]string{
			{"internal/actor/operator", "internal/outbox"},
			{"internal/actor/run"},
			{"internal/actor/merge", "nib/actor/task"},
			{"nib/actor/registry"},
		},
		ExemptAsync:   []string{"internal/outbox"},
		ExemptSymbols: []string{"internal/actor/run.AsyncNotify", "internal/actor/run.NotifyÉquipe", "internal/actor/run.Publish"},
	}
}

func TestAnalyzerConfiguration(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		layerdag.NewAnalyzer(mainConfig()),
		"example.com/app/internal/actor/operator",
		"example.com/app/internal/outbox",
		"example.com/app/internal/actor/run",
		"example.com/app/internal/actor/merge",
		"example.com/app/nib/actor/task",
		"example.com/app/nib/actor/registry",
		"example.com/app/nib/actor/registry/exempt",
		"example.com/app/nib/actor/registry/goasync",
		"example.com/app/nib/actor/registry/asyncpkg",
		"example.com/app/nib/actor/registry/blankside",
		"example.com/app/nib/actor/registry/dotexempt",
		"example.com/app/nib/actor/registry/unicodeexempt",
		"example.com/app/nib/actor/registry/asyncblank",
		"example.com/app/nib/actor/registry/samemethod",
		"example.com/app/cmd/tool",
	)
}

func TestAnalyzerUnconfiguredNoop(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		layerdag.Analyzer,
		"example.com/app/layerdagtest/noop",
	)
}

func TestAnalyzerFlagConfiguration(t *testing.T) {
	analyzer := layerdag.NewAnalyzer(layerdag.Config{})
	flags := map[string]string{
		"layers":         `[["internal/actor/operator","internal/outbox"],["internal/actor/run"],["internal/actor/merge","nib/actor/task"],["nib/actor/registry"]]`,
		"exempt-async":   "internal/outbox",
		"exempt-symbols": "internal/actor/run.AsyncNotify,internal/actor/run.NotifyÉquipe,internal/actor/run.Publish,internal/actor/run.PublishV[1,2]",
	}
	for name, value := range flags {
		if err := analyzer.Flags.Set(name, value); err != nil {
			t.Fatalf("set %s: %v", name, err)
		}
	}

	analysistest.Run(
		t,
		analysistest.TestData(),
		analyzer,
		"example.com/app/nib/actor/registry",
		"example.com/app/nib/actor/registry/exempt",
		"example.com/app/nib/actor/registry/goasync",
		"example.com/app/nib/actor/registry/asyncpkg",
		"example.com/app/nib/actor/registry/blankside",
		"example.com/app/nib/actor/registry/dotexempt",
		"example.com/app/nib/actor/registry/unicodeexempt",
		"example.com/app/nib/actor/registry/asyncblank",
		"example.com/app/nib/actor/registry/samemethod",
		"example.com/app/nib/actor/registry/commaexempt",
	)
}

func TestAnalyzerSemicolonLayerFlag(t *testing.T) {
	analyzer := layerdag.NewAnalyzer(layerdag.Config{})
	if err := analyzer.Flags.Set("layers", "layerdagtest/glob/high*;layerdagtest/glob/low*"); err != nil {
		t.Fatalf("set layers: %v", err)
	}

	analysistest.Run(t, analysistest.TestData(), analyzer, "example.com/app/layerdagtest/glob/low")
}

func TestAnalyzerMethodSymbolExemption(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		layerdag.NewAnalyzer(layerdag.Config{
			Layers: [][]string{
				{"internal/actor/run"},
				{"nib/actor/registry/methodexempt"},
			},
			ExemptSymbols: []string{
				"internal/actor/run.Publish",
				"internal/actor/run.Webhook",
				"internal/actor/run.WebhookClient.Publish",
			},
		}),
		"example.com/app/nib/actor/registry/methodexempt",
	)
}

func TestAnalyzerGlobConfiguration(t *testing.T) {
	analysistest.Run(
		t,
		analysistest.TestData(),
		layerdag.NewAnalyzer(layerdag.Config{
			Layers: [][]string{
				{"layerdagtest/glob/high*"},
				{"layerdagtest/glob/low*"},
			},
		}),
		"example.com/app/layerdagtest/glob/low",
	)
}

func TestInvalidConfigs(t *testing.T) {
	cases := []struct {
		name    string
		config  layerdag.Config
		wantErr string
	}{
		{
			name:    "empty layer",
			config:  layerdag.Config{Layers: [][]string{{"pkg/a"}, {}}},
			wantErr: "must declare at least one package pattern",
		},
		{
			name:    "blank pattern",
			config:  layerdag.Config{Layers: [][]string{{"   "}}},
			wantErr: "must not be empty",
		},
		{
			name:    "duplicate across layers",
			config:  layerdag.Config{Layers: [][]string{{"pkg/a"}, {"pkg/a"}}},
			wantErr: "conflicts",
		},
		{
			name:    "prefix conflict",
			config:  layerdag.Config{Layers: [][]string{{"pkg"}, {"pkg/sub"}}},
			wantErr: "conflicts",
		},
		{
			name:    "glob conflict",
			config:  layerdag.Config{Layers: [][]string{{"pkg/*"}, {"pkg/foo"}}},
			wantErr: "conflicts",
		},
		{
			name:    "cyclic duplicate assignment",
			config:  layerdag.Config{Layers: [][]string{{"pkg/a"}, {"pkg/b"}, {"pkg/a"}}},
			wantErr: "cyclic or conflicting layer assignment",
		},
		{
			name:    "overlapping wildcard globs",
			config:  layerdag.Config{Layers: [][]string{{"internal/*/api"}, {"internal/payments/*"}}},
			wantErr: "conflicts",
		},
		{
			name:    "overlapping glob and concrete path",
			config:  layerdag.Config{Layers: [][]string{{"internal/*/api"}, {"internal/identity/api"}}},
			wantErr: "conflicts",
		},
		{
			name:    "overlapping char class and literal",
			config:  layerdag.Config{Layers: [][]string{{"internal/rpc/v[12]"}, {"internal/rpc/v1"}}},
			wantErr: "conflicts",
		},
		{
			name:    "invalid glob",
			config:  layerdag.Config{Layers: [][]string{{"pkg/["}}},
			wantErr: "unterminated character class",
		},
		{
			name:    "empty exempt pattern",
			config:  layerdag.Config{Layers: [][]string{{"pkg/a"}}, ExemptAsync: []string{""}},
			wantErr: "must not be empty",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.config.Validate()
			if err == nil {
				t.Fatalf("Validate() = nil, want error containing %q", testCase.wantErr)
			}
			if !strings.Contains(err.Error(), testCase.wantErr) {
				t.Fatalf("Validate() error = %q, want substring %q", err, testCase.wantErr)
			}
		})
	}
}

func TestValidConfigs(t *testing.T) {
	cases := []layerdag.Config{
		{},
		{Layers: [][]string{}},
		{Layers: [][]string{{"pkg/a"}, {"pkg/b"}}},
		{Layers: [][]string{{"pkg/*"}, {"other/**"}}},
		{Layers: [][]string{{"internal/rpc/v[12]"}, {"internal/rpc/vx"}}},
		{Layers: [][]string{{"internal/rpc/v[12]"}, {"internal/rpc/v[34]"}}},
		{Layers: [][]string{{"internal/*/api"}, {"internal/payments/worker"}}},
		{Layers: [][]string{{"internal/actor/operator"}, {"internal/actor/run"}}, ExemptAsync: []string{"internal/outbox", "internal/actor/run.AsyncNotify*"}},
	}
	for index, config := range cases {
		if err := config.Validate(); err != nil {
			t.Fatalf("case %d: Validate() unexpected error: %v", index, err)
		}
	}
}

func TestAnalyzerReturnsConfigError(t *testing.T) {
	analyzer := layerdag.NewAnalyzer(layerdag.Config{
		Layers: [][]string{{"pkg/a"}, {"pkg/a"}},
	})
	pass := &analysis.Pass{
		Fset:      token.NewFileSet(),
		Pkg:       types.NewPackage("example.com/app/low", "low"),
		TypesInfo: &types.Info{},
		Report:    func(analysis.Diagnostic) {},
	}

	_, err := analyzer.Run(pass)
	if err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("Analyzer.Run() error = %v, want configuration conflict error", err)
	}
}

func TestMixedSpellingConfigConflict(t *testing.T) {
	config := layerdag.Config{
		Layers: [][]string{
			{"example.com/app/internal/identity/api", "example.com/app/internal/payments/api"},
			{"internal/payments/api"},
		},
	}
	if err := config.Validate(); err != nil {
		t.Fatalf("module-independent Validate() unexpected error: %v", err)
	}

	for name, cfg := range map[string]layerdag.Config{
		"mixed concrete duplicate": config,
		"mixed glob duplicate": {
			Layers: [][]string{
				{"example.com/app/internal/*/api"},
				{"internal/payments/*"},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := cfg.ValidateWithModule("example.com/app")
			if err == nil || !strings.Contains(err.Error(), "conflicts") {
				t.Fatalf("ValidateWithModule() error = %v, want conflicts error", err)
			}

			analyzer := layerdag.NewAnalyzer(cfg)
			pass := &analysis.Pass{
				Fset:      token.NewFileSet(),
				Pkg:       types.NewPackage("example.com/app/internal/payments/api", "api"),
				TypesInfo: &types.Info{},
				Module:    &analysis.Module{Path: "example.com/app"},
				Report:    func(analysis.Diagnostic) {},
			}
			if _, err := analyzer.Run(pass); err == nil || !strings.Contains(err.Error(), "conflicts") {
				t.Fatalf("Analyzer.Run() error = %v, want module-aware conflicts error", err)
			}
		})
	}
}

func TestMixedSpellingDisjointConfigValid(t *testing.T) {
	config := layerdag.Config{
		Layers: [][]string{
			{"example.com/app/internal/identity/api"},
			{"internal/payments/api"},
			{"internal/rpc/v[12]"},
			{"internal/rpc/vx"},
		},
	}
	if err := config.ValidateWithModule("example.com/app"); err != nil {
		t.Fatalf("ValidateWithModule() unexpected error: %v", err)
	}
}

func TestAnalyzerRejectsSuffixLayerConflict(t *testing.T) {
	analyzer := layerdag.NewAnalyzer(layerdag.Config{
		Layers: [][]string{
			{"example.com/app/internal/identity/api", "payments/api"},
			{"services/payments/api"},
		},
	})
	pass := &analysis.Pass{
		Fset:   token.NewFileSet(),
		Pkg:    types.NewPackage("example.com/app/internal/services/payments/api", "api"),
		Module: &analysis.Module{Path: "example.com/app"},
		Report: func(analysis.Diagnostic) {},
	}

	_, err := analyzer.Run(pass)
	if err == nil || !strings.Contains(err.Error(), "suffix-fallback") || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("Analyzer.Run() error = %v, want suffix-fallback config conflict error", err)
	}
}

func TestAnalyzerRejectsInvalidLayersFlag(t *testing.T) {
	analyzer := layerdag.NewAnalyzer(layerdag.Config{})
	if err := analyzer.Flags.Set("layers", "[not-json"); err != nil {
		t.Fatalf("set layers: %v", err)
	}

	pass := &analysis.Pass{
		Fset:      token.NewFileSet(),
		Pkg:       types.NewPackage("example.com/app/low", "low"),
		TypesInfo: &types.Info{},
		Report:    func(analysis.Diagnostic) {},
	}
	_, err := analyzer.Run(pass)
	if err == nil || !strings.Contains(err.Error(), "invalid layers flag") {
		t.Fatalf("Analyzer.Run() error = %v, want invalid layers flag error", err)
	}
}

func TestRunDoesNotPanicWithMissingTypeInfo(t *testing.T) {
	analyzer := layerdag.NewAnalyzer(mainConfig())
	pass := &analysis.Pass{
		Fset:   token.NewFileSet(),
		Pkg:    types.NewPackage("example.com/app/nib/actor/registry", "registry"),
		Report: func(analysis.Diagnostic) {},
	}

	if _, err := analyzer.Run(pass); err != nil {
		t.Fatalf("Analyzer.Run with missing type info: %v", err)
	}
}
