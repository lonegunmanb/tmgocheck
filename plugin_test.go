package tmgocheck

import (
	"testing"

	"github.com/golangci/plugin-module-register/register"
	"github.com/lonegunmanb/tmgocheck/internal/rules"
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
