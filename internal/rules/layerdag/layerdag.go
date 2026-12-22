// Package layerdag defines a config-driven go/analysis rule that prevents
// upward package dependencies and synchronous calls across declared layers.
//
// Layers are ordered from highest (index 0) to lowest (last index). A package
// in a lower layer (higher index) must not directly import or synchronously
// invoke a package in a higher layer (lower index); upward notifications should
// go through asynchronous Outbox/PubSub mechanisms instead.
package layerdag

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports upward imports and synchronous cross-layer calls when layers
// are configured through flags. With no configuration it is a no-op.
var Analyzer = NewAnalyzer(Config{})

// NewAnalyzer constructs a layerdag analyzer configured with the given layers
// and async exemptions. Command-line flags may still override the settings.
func NewAnalyzer(config Config) *analysis.Analyzer {
	layers := &trackedStringFlag{value: encodeLayers(config.Layers)}
	exempt := &trackedStringFlag{value: strings.Join(config.Exempt, ",")}
	exemptAsync := &trackedStringFlag{value: strings.Join(config.ExemptAsync, ",")}
	exemptPackages := &trackedStringFlag{value: strings.Join(config.ExemptPackages, ",")}
	exemptSymbols := &trackedStringFlag{value: strings.Join(config.ExemptSymbols, ",")}

	analyzer := &analysis.Analyzer{
		Name:     "layerdag",
		Doc:      "layerdag reports upward package imports and synchronous cross-layer calls that violate an ordered layer configuration",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
	}
	analyzer.Flags.Var(layers, "layers", "JSON array of ordered layer package-pattern arrays, or semicolon-separated layer groups")
	analyzer.Flags.Var(exempt, "exempt", "comma-separated exempt package or symbol patterns")
	analyzer.Flags.Var(exemptAsync, "exempt-async", "comma-separated exempt async/outbox package or symbol patterns")
	analyzer.Flags.Var(exemptPackages, "exempt-packages", "comma-separated exempt package import path patterns")
	analyzer.Flags.Var(exemptSymbols, "exempt-symbols", "comma-separated exempt symbol patterns")
	analyzer.Run = func(pass *analysis.Pass) (any, error) {
		flagConfig, err := configFromFlags(config, layers, exempt, exemptAsync, exemptPackages, exemptSymbols)
		if err != nil {
			return nil, err
		}

		return run(pass, flagConfig)
	}

	return analyzer
}

type trackedStringFlag struct {
	value string
	set   bool
}

func (f *trackedStringFlag) String() string {
	return f.value
}

func (f *trackedStringFlag) Set(value string) error {
	f.value = value
	f.set = true
	return nil
}

func configFromFlags(
	defaults Config,
	layers, exempt, exemptAsync, exemptPackages, exemptSymbols *trackedStringFlag,
) (Config, error) {
	config := defaults
	if layers.set {
		parsed, err := parseLayersFlag(layers.value)
		if err != nil {
			return Config{}, err
		}
		config.Layers = parsed
	}
	if exempt.set {
		config.Exempt = parseCSVList(exempt.value)
	}
	if exemptAsync.set {
		config.ExemptAsync = parseCSVList(exemptAsync.value)
	}
	if exemptPackages.set {
		config.ExemptPackages = parseCSVList(exemptPackages.value)
	}
	if exemptSymbols.set {
		config.ExemptSymbols = parseCSVList(exemptSymbols.value)
	}

	return config, nil
}

func run(pass *analysis.Pass, config Config) (any, error) {
	if len(config.Layers) == 0 {
		return nil, nil
	}
	modulePath := ""
	if pass != nil && pass.Module != nil {
		modulePath = pass.Module.Path
	}
	compiled, err := compileConfigWithModule(config, modulePath)
	if err != nil {
		return nil, err
	}
	if pass == nil || pass.Pkg == nil {
		return nil, nil
	}

	callerPackage := pass.Pkg.Path()
	callerLayer, ok, err := compiled.classify(callerPackage, modulePath)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	if pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil {
		return nil, nil
	}

	checker := &checker{
		pass:          pass,
		config:        compiled,
		modulePath:    modulePath,
		callerPackage: callerPackage,
		callerLayer:   callerLayer,
	}
	return nil, checker.checkFiles(insp)
}

func encodeLayers(layers [][]string) string {
	if len(layers) == 0 {
		return "[]"
	}
	encoded, err := json.Marshal(layers)
	if err != nil {
		return "[]"
	}

	return string(encoded)
}

func parseLayersFlag(value string) ([][]string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var layers [][]string
		if err := json.Unmarshal([]byte(trimmed), &layers); err != nil {
			return nil, fmt.Errorf("layerdag: invalid layers flag: %w", err)
		}

		return layers, nil
	}

	groups := strings.Split(trimmed, ";")
	layers := make([][]string, 0, len(groups))
	for _, group := range groups {
		layers = append(layers, parseCSVList(group))
	}

	return layers, nil
}

func parseCSVList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}

	parts := splitCSVList(value)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}

	return out
}

func splitCSVList(value string) []string {
	var parts []string
	start := 0
	inClass := false
	for index, r := range value {
		switch r {
		case '[':
			if !inClass {
				inClass = true
			}
		case ']':
			if inClass {
				inClass = false
			}
		case ',':
			if !inClass {
				parts = append(parts, value[start:index])
				start = index + 1
			}
		}
	}

	return append(parts, value[start:])
}

func unquoteImportPath(spec string) (string, bool) {
	value, err := strconv.Unquote(spec)
	if err != nil {
		return "", false
	}

	return value, true
}
