package layerdag

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Config controls the ordered package layers and asynchronous exemptions.
type Config struct {
	// Layers lists package patterns from the highest layer (index 0) to the
	// lowest layer (last index). Patterns support prefix and glob matching on
	// package import paths.
	Layers [][]string `json:"layers,omitempty"`
	// Exempt lists package or symbol patterns exempt from upward checks.
	Exempt []string `json:"exempt,omitempty"`
	// ExemptAsync lists package or symbol patterns for asynchronous/outbox
	// notifications that are exempt from upward checks.
	ExemptAsync []string `json:"exemptAsync,omitempty"`
	// ExemptPackages lists package import path patterns exempt from checks.
	ExemptPackages []string `json:"exemptPackages,omitempty"`
	// ExemptSymbols lists function, method, and type patterns exempt from
	// synchronous call checks.
	ExemptSymbols []string `json:"exemptSymbols,omitempty"`
}

// Validate reports whether the declared layer configuration is well formed.
func (c Config) Validate() error {
	if len(c.Layers) == 0 {
		return nil
	}

	_, err := compileConfig(c)

	return err
}

// ValidateWithModule reports whether the declared layer configuration is well
// formed after resolving full import-path and module-relative pattern spellings.
func (c Config) ValidateWithModule(modulePath string) error {
	if len(c.Layers) == 0 {
		return nil
	}

	_, err := compileConfigWithModule(c, modulePath)

	return err
}

type compiledConfig struct {
	layers                []compiledLayer
	exemptPackagePatterns []*packagePattern
	exemptSymbolPatterns  []*symbolPattern
}

type compiledLayer struct {
	index    int
	patterns []*packagePattern
}

type packagePattern struct {
	raw        string
	normalized string
	body       string
	re         *regexp.Regexp
	nfa        *runeNFA
}

type symbolPattern struct {
	raw        string
	normalized string
	glob       bool
	re         *regexp.Regexp
}

func compileConfig(config Config) (*compiledConfig, error) {
	return compileConfigWithModule(config, "")
}

func compileConfigWithModule(config Config, modulePath string) (*compiledConfig, error) {
	compiled := &compiledConfig{}
	for layerIndex, layer := range config.Layers {
		if len(layer) == 0 {
			return nil, fmt.Errorf("layerdag: invalid configuration: layer %d must declare at least one package pattern", layerIndex)
		}

		compiledLayer := compiledLayer{index: layerIndex}
		for _, raw := range layer {
			pattern, err := compilePackagePattern(raw)
			if err != nil {
				return nil, fmt.Errorf("layerdag: invalid configuration: layer %d: %w", layerIndex, err)
			}
			compiledLayer.patterns = append(compiledLayer.patterns, pattern)
		}
		compiled.layers = append(compiled.layers, compiledLayer)
	}

	for higher := 0; higher < len(compiled.layers); higher++ {
		for lower := higher + 1; lower < len(compiled.layers); lower++ {
			if conflict := findLayerConflict(compiled.layers[higher], compiled.layers[lower], modulePath); conflict != nil {
				return nil, conflict
			}
		}
	}

	generalExempt := append(append([]string{}, config.Exempt...), config.ExemptAsync...)
	for _, raw := range append(append([]string{}, generalExempt...), config.ExemptPackages...) {
		pattern, err := compilePackagePattern(raw)
		if err != nil {
			return nil, fmt.Errorf("layerdag: invalid configuration: exempt package pattern: %w", err)
		}
		compiled.exemptPackagePatterns = append(compiled.exemptPackagePatterns, pattern)
	}
	for _, raw := range append(append([]string{}, generalExempt...), config.ExemptSymbols...) {
		pattern, err := compileSymbolPattern(raw)
		if err != nil {
			return nil, fmt.Errorf("layerdag: invalid configuration: exempt symbol pattern: %w", err)
		}
		compiled.exemptSymbolPatterns = append(compiled.exemptSymbolPatterns, pattern)
	}

	return compiled, nil
}

func findLayerConflict(higher, lower compiledLayer, modulePath string) error {
	for _, highPattern := range higher.patterns {
		for _, lowPattern := range lower.patterns {
			overlap, err := patternsOverlapWithModule(highPattern, lowPattern, modulePath)
			if err != nil {
				return fmt.Errorf("layerdag: invalid configuration: %w", err)
			}
			if !overlap {
				continue
			}

			return fmt.Errorf(
				"layerdag: invalid configuration: package pattern %q in layer %d conflicts with pattern %q in layer %d; each package must belong to exactly one layer (cyclic or conflicting layer assignment)",
				highPattern.raw,
				higher.index,
				lowPattern.raw,
				lower.index,
			)
		}
	}

	return nil
}

func compilePackagePattern(raw string) (*packagePattern, error) {
	normalized := normalizePackagePattern(raw)
	if normalized == "" {
		return nil, fmt.Errorf("package pattern must not be empty")
	}

	body, _, err := translateGlob(normalized, true)
	if err != nil {
		return nil, fmt.Errorf("package pattern %q: %w", raw, err)
	}
	re, err := regexp.Compile("^" + body + "(?:/.*)?$")
	if err != nil {
		return nil, fmt.Errorf("package pattern %q: %w", raw, err)
	}
	nfa, err := compileRuneNFA(body + "(?:/.*)?")
	if err != nil {
		return nil, fmt.Errorf("package pattern %q: %w", raw, err)
	}

	return &packagePattern{
		raw:        raw,
		normalized: normalized,
		body:       body,
		re:         re,
		nfa:        nfa,
	}, nil
}

func compileSymbolPattern(raw string) (*symbolPattern, error) {
	normalized := normalizeSymbolPattern(raw)
	if normalized == "" {
		return nil, fmt.Errorf("symbol pattern must not be empty")
	}

	body, glob, err := translateGlob(normalized, false)
	if err != nil {
		return nil, fmt.Errorf("symbol pattern %q: %w", raw, err)
	}
	re, err := regexp.Compile("^" + body + "$")
	if err != nil {
		return nil, fmt.Errorf("symbol pattern %q: %w", raw, err)
	}

	return &symbolPattern{
		raw:        raw,
		normalized: normalized,
		glob:       glob,
		re:         re,
	}, nil
}

func normalizePackagePattern(raw string) string {
	normalized := strings.TrimSpace(filepath.ToSlash(raw))
	normalized = strings.TrimPrefix(normalized, "./")
	for strings.HasSuffix(normalized, "/") && len(normalized) > 1 {
		normalized = strings.TrimSuffix(normalized, "/")
	}
	normalized = strings.TrimSuffix(normalized, "/...")

	return normalized
}

func normalizeSymbolPattern(raw string) string {
	normalized := strings.TrimSpace(filepath.ToSlash(raw))

	return strings.TrimPrefix(normalized, "./")
}

func translateGlob(pattern string, slashAware bool) (string, bool, error) {
	var builder strings.Builder
	glob := false

	for index := 0; index < len(pattern); {
		switch {
		case strings.HasPrefix(pattern[index:], "..."):
			glob = true
			builder.WriteString(".*")
			index += 3
		case strings.HasPrefix(pattern[index:], "**"):
			glob = true
			builder.WriteString(".*")
			index += 2
		case pattern[index] == '*':
			glob = true
			if slashAware {
				builder.WriteString("[^/]*")
			} else {
				builder.WriteString(".*")
			}
			index++
		case pattern[index] == '?':
			glob = true
			if slashAware {
				builder.WriteString("[^/]")
			} else {
				builder.WriteString(".")
			}
			index++
		case pattern[index] == '[':
			glob = true
			class, next, err := parseCharClass(pattern, index)
			if err != nil {
				return "", false, err
			}
			builder.WriteString(class)
			index = next
		default:
			r, size := utf8.DecodeRuneInString(pattern[index:])
			if r == utf8.RuneError && size == 1 {
				builder.WriteString(regexp.QuoteMeta(string(pattern[index])))
				index++
				continue
			}
			builder.WriteString(regexp.QuoteMeta(pattern[index : index+size]))
			index += size
		}
	}

	return builder.String(), glob, nil
}

func parseCharClass(pattern string, start int) (string, int, error) {
	closing := strings.IndexByte(pattern[start+1:], ']')
	if closing < 0 {
		return "", 0, fmt.Errorf("unterminated character class")
	}
	class := pattern[start+1 : start+1+closing]
	if strings.HasPrefix(class, "!") {
		class = "^" + class[1:]
	}

	return "[" + class + "]", start + closing + 2, nil
}

func (c *compiledConfig) layerFor(importPath, modulePath string) (int, bool) {
	layer, ok, _ := c.classify(importPath, modulePath)

	return layer, ok
}

func (c *compiledConfig) classify(importPath, modulePath string) (int, bool, error) {
	if layer, ok, err := c.matchPrecedence(importPath, modulePath, true); ok || err != nil {
		return layer, ok, err
	}

	return c.matchPrecedence(importPath, modulePath, false)
}

func (c *compiledConfig) matchPrecedence(importPath, modulePath string, anchored bool) (int, bool, error) {
	matchedLayer := -1
	matchedPattern := ""
	for _, layer := range c.layers {
		for _, pattern := range layer.patterns {
			if !matchesAtPrecedence(pattern, importPath, modulePath, anchored) {
				continue
			}
			if matchedLayer == -1 {
				matchedLayer = layer.index
				matchedPattern = pattern.raw
				continue
			}
			if matchedLayer != layer.index {
				return 0, false, layerConflictError(
					importPath, matchedPattern, matchedLayer, pattern.raw, layer.index, anchored,
				)
			}
		}
	}
	if matchedLayer == -1 {
		return 0, false, nil
	}

	return matchedLayer, true, nil
}

func matchesAtPrecedence(pattern *packagePattern, importPath, modulePath string, anchored bool) bool {
	if anchored {
		return pattern.matchesAnchored(importPath, modulePath)
	}

	return pattern.matchesSuffix(importPath)
}

func layerConflictError(
	importPath, firstPattern string,
	firstLayer int,
	secondPattern string,
	secondLayer int,
	anchored bool,
) error {
	mode := "suffix-fallback"
	if anchored {
		mode = "anchored"
	}

	return fmt.Errorf(
		"layerdag: invalid configuration: package %q conflicts across layers: pattern %q in layer %d conflicts with pattern %q in layer %d under %s matching; each package must belong to exactly one layer (cyclic or conflicting layer assignment)",
		importPath,
		firstPattern,
		firstLayer,
		secondPattern,
		secondLayer,
		mode,
	)
}

func (p *packagePattern) matchesImport(importPath, modulePath string) bool {
	return p.matchesAnchored(importPath, modulePath) || p.matchesSuffix(importPath)
}

func (p *packagePattern) matchesAnchored(importPath, modulePath string) bool {
	if p.re.MatchString(importPath) {
		return true
	}
	if modulePath == "" {
		return false
	}
	relative, ok := strings.CutPrefix(importPath, modulePath+"/")

	return ok && p.re.MatchString(relative)
}

func (p *packagePattern) matchesSuffix(importPath string) bool {
	for index := 0; index < len(importPath); index++ {
		if index > 0 && importPath[index-1] != '/' {
			continue
		}
		if p.re.MatchString(importPath[index:]) {
			return true
		}
	}

	return false
}

func (c *compiledConfig) isExemptPackage(importPath, modulePath string) bool {
	for _, pattern := range c.exemptPackagePatterns {
		if pattern.matchesImport(importPath, modulePath) {
			return true
		}
	}

	return false
}

func (c *compiledConfig) hasExemptSymbolPatterns() bool {
	return len(c.exemptSymbolPatterns) > 0
}

func (c *compiledConfig) isExemptSymbol(importPath, modulePath string, names []string) bool {
	if len(c.exemptSymbolPatterns) == 0 || len(names) == 0 {
		return false
	}

	candidates := symbolCandidates(importPath, modulePath, names)
	for _, pattern := range c.exemptSymbolPatterns {
		for _, candidate := range candidates {
			if pattern.re.MatchString(candidate) {
				return true
			}
		}
	}

	return false
}

func symbolCandidates(importPath, modulePath string, names []string) []string {
	packageCandidates := packageSuffixes(importPath)
	if modulePath != "" {
		if relative, ok := strings.CutPrefix(importPath, modulePath+"/"); ok {
			packageCandidates = append(packageCandidates, relative)
		}
	}

	candidates := append([]string{}, names...)
	methodName, isMethod := methodQualifiedName(names)
	for _, packageCandidate := range packageCandidates {
		if isMethod {
			candidates = append(candidates, packageCandidate+"."+methodName)
			continue
		}
		for _, name := range names {
			candidates = append(candidates, packageCandidate+"."+name)
		}
	}

	return candidates
}

func methodQualifiedName(names []string) (string, bool) {
	for _, name := range names {
		if strings.Contains(name, ".") {
			return name, true
		}
	}

	return "", false
}

func packageSuffixes(importPath string) []string {
	var suffixes []string
	for index := 0; index < len(importPath); index++ {
		if index > 0 && importPath[index-1] != '/' {
			continue
		}
		suffixes = append(suffixes, importPath[index:])
	}

	return suffixes
}
