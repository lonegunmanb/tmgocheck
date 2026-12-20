// Package tmgocheck exposes the linter as a golangci-lint module plugin.
package tmgocheck

import (
	"github.com/golangci/plugin-module-register/register"
	"github.com/lonegunmanb/tmgocheck/internal/rules"
	"golang.org/x/tools/go/analysis"
)

const pluginName = "tmgocheck"

func init() {
	register.Plugin(pluginName, New)
}

type settings struct{}

type plugin struct{}

// New constructs the tmgocheck golangci-lint plugin.
func New(rawSettings any) (register.LinterPlugin, error) {
	if _, err := register.DecodeSettings[settings](rawSettings); err != nil {
		return nil, err
	}

	return &plugin{}, nil
}

func (p *plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return rules.Analyzers()
}

func (p *plugin) GetLoadMode() string {
	// A linter-level load mode applies to every registered rule.
	return register.LoadModeTypesInfo
}
