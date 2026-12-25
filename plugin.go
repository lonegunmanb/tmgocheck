// Package tmgocheck exposes the linter as a golangci-lint module plugin.
package tmgocheck

import (
	"github.com/golangci/plugin-module-register/register"
	"github.com/lonegunmanb/tmgocheck/internal/rules"
	"github.com/lonegunmanb/tmgocheck/internal/rules/layerdag"
	"github.com/lonegunmanb/tmgocheck/internal/rules/test_no_long_sleep"
	"golang.org/x/tools/go/analysis"
)

const pluginName = "tmgocheck"

func init() {
	register.Plugin(pluginName, New)
}

type settings struct {
	LayerDAG        *layerdag.Config           `json:"layerdag,omitempty"`
	TestNoLongSleep *test_no_long_sleep.Config `json:"test_no_long_sleep,omitempty"`
	Rules           *rulesSettings             `json:"rules,omitempty"`
	Layers          [][]string                 `json:"layers,omitempty"`
	Exempt          []string                   `json:"exempt,omitempty"`
	ExemptAsync     []string                   `json:"exemptAsync,omitempty"`
	ExemptPackages  []string                   `json:"exemptPackages,omitempty"`
	ExemptSymbols   []string                   `json:"exemptSymbols,omitempty"`
}

type rulesSettings struct {
	LayerDAG        *layerdag.Config           `json:"layerdag,omitempty"`
	TestNoLongSleep *test_no_long_sleep.Config `json:"test_no_long_sleep,omitempty"`
}

type plugin struct {
	config rules.Config
}

// New constructs the tmgocheck golangci-lint plugin.
func New(rawSettings any) (register.LinterPlugin, error) {
	decoded, err := register.DecodeSettings[settings](rawSettings)
	if err != nil {
		return nil, err
	}

	config := rules.Config{
		LayerDAG:        decoded.layerDAGConfig(),
		TestNoLongSleep: decoded.testNoLongSleepConfig(),
	}
	if _, err := rules.AnalyzersWithConfig(config); err != nil {
		return nil, err
	}

	return &plugin{config: config}, nil
}

func (s settings) layerDAGConfig() layerdag.Config {
	var config layerdag.Config
	if s.Rules != nil && s.Rules.LayerDAG != nil {
		config = *s.Rules.LayerDAG
	}
	if s.LayerDAG != nil {
		config = *s.LayerDAG
	}
	if s.Layers != nil {
		config.Layers = s.Layers
	}
	if s.Exempt != nil {
		config.Exempt = s.Exempt
	}
	if s.ExemptAsync != nil {
		config.ExemptAsync = s.ExemptAsync
	}
	if s.ExemptPackages != nil {
		config.ExemptPackages = s.ExemptPackages
	}
	if s.ExemptSymbols != nil {
		config.ExemptSymbols = s.ExemptSymbols
	}

	return config
}

func (s settings) testNoLongSleepConfig() test_no_long_sleep.Config {
	var config test_no_long_sleep.Config
	if s.Rules != nil && s.Rules.TestNoLongSleep != nil {
		config = *s.Rules.TestNoLongSleep
	}
	if s.TestNoLongSleep != nil {
		config = *s.TestNoLongSleep
	}

	return config
}

func (p *plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return rules.AnalyzersWithConfig(p.config)
}

func (p *plugin) GetLoadMode() string {
	// A linter-level load mode applies to every registered rule.
	return register.LoadModeTypesInfo
}
