package test_unix_perm_assert_unconditional

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
)

var windowsTargetArchs = []string{"386", "amd64", "arm64"}

var utf8BOM = []byte{0xef, 0xbb, 0xbf}

var archFeatureTags = map[string][]string{
	"386":      {"386.sse2", "386.softfloat"},
	"amd64":    {"amd64.v1", "amd64.v2", "amd64.v3", "amd64.v4"},
	"arm":      {"arm.5", "arm.6", "arm.7"},
	"arm64":    {"arm64.v8.0", "arm64.v8.1", "arm64.v8.2", "arm64.v8.3", "arm64.v8.4", "arm64.v8.5", "arm64.v8.6", "arm64.v8.7", "arm64.v8.8", "arm64.v8.9", "arm64.v9.0", "arm64.v9.1", "arm64.v9.2", "arm64.v9.3", "arm64.v9.4", "arm64.v9.5"},
	"mips":     {"mips.hardfloat", "mips.softfloat"},
	"mipsle":   {"mipsle.hardfloat", "mipsle.softfloat"},
	"mips64":   {"mips64.hardfloat", "mips64.softfloat"},
	"mips64le": {"mips64le.hardfloat", "mips64le.softfloat"},
	"ppc64":    {"ppc64.power8", "ppc64.power9", "ppc64.power10"},
	"ppc64le":  {"ppc64le.power8", "ppc64le.power9", "ppc64le.power10"},
	"riscv64":  {"riscv64.rva20u64", "riscv64.rva22u64", "riscv64.rva23u64"},
	"wasm":     {"wasm.satconv", "wasm.signext"},
}

var knownOS = map[string]bool{
	"aix":       true,
	"android":   true,
	"darwin":    true,
	"dragonfly": true,
	"freebsd":   true,
	"hurd":      true,
	"illumos":   true,
	"ios":       true,
	"js":        true,
	"linux":     true,
	"nacl":      true,
	"netbsd":    true,
	"openbsd":   true,
	"plan9":     true,
	"solaris":   true,
	"wasip1":    true,
	"windows":   true,
	"zos":       true,
}

var knownArch = map[string]bool{
	"386":         true,
	"amd64":       true,
	"amd64p32":    true,
	"arm":         true,
	"armbe":       true,
	"arm64":       true,
	"arm64be":     true,
	"loong64":     true,
	"mips":        true,
	"mipsle":      true,
	"mips64":      true,
	"mips64le":    true,
	"mips64p32":   true,
	"mips64p32le": true,
	"ppc":         true,
	"ppc64":       true,
	"ppc64le":     true,
	"riscv":       true,
	"riscv64":     true,
	"s390":        true,
	"s390x":       true,
	"sparc":       true,
	"sparc64":     true,
	"wasm":        true,
}

func (c *checker) fileBuildableOnWindows(file *ast.File, filename string) bool {
	if filenameExcludesWindows(filename) {
		return false
	}
	if c != nil && c.pass != nil && c.pass.ReadFile != nil {
		if source, err := c.pass.ReadFile(filename); err == nil && len(source) > 0 {
			return sourceBuildableOnWindows(source, filename)
		}
	}
	var fset *token.FileSet
	if c != nil && c.pass != nil {
		fset = c.pass.Fset
	}
	return astFileBuildableOnWindows(file, filename, fset)
}

func sourceBuildableOnWindows(source []byte, filename string) bool {
	if filenameExcludesWindows(filename) {
		return false
	}
	if len(source) == 0 {
		return true
	}
	header, err := parseFileHeader(source)
	if err != nil {
		return true
	}
	constraints, err := parseHeaderConstraints(header)
	if err != nil {
		return true
	}
	return constraints.buildableOnWindows(filename)
}

func astFileBuildableOnWindows(file *ast.File, filename string, fset *token.FileSet) bool {
	if filenameExcludesWindows(filename) {
		return false
	}
	if file == nil || fset == nil {
		return true
	}
	return collectHeaderConstraints(file, fset).buildableOnWindows(filename)
}

type headerConstraints struct {
	goBuild []constraint.Expr
	legacy  []constraint.Expr
}

func parseHeaderConstraints(header fileHeader) (headerConstraints, error) {
	if header.goBuild != nil {
		expr, err := constraint.Parse(string(header.goBuild))
		if err != nil {
			return headerConstraints{}, err
		}
		return headerConstraints{goBuild: []constraint.Expr{expr}}, nil
	}
	var constraints headerConstraints
	legacy := header.legacy
	for len(legacy) > 0 {
		line := legacy
		if i := bytes.IndexByte(line, '\n'); i >= 0 {
			line, legacy = line[:i], legacy[i+1:]
		} else {
			legacy = legacy[len(legacy):]
		}
		line = bytes.TrimSpace(line)
		if !bytes.HasPrefix(line, []byte("//")) || !bytes.Contains(line, []byte("+build")) {
			continue
		}
		text := string(line)
		if !constraint.IsPlusBuild(text) {
			continue
		}
		expr, err := constraint.Parse(text)
		if err != nil || expr == nil {
			continue
		}
		constraints.legacy = append(constraints.legacy, expr)
	}
	return constraints, nil
}

func collectHeaderConstraints(file *ast.File, fset *token.FileSet) headerConstraints {
	pkgLine := fset.PositionFor(file.Package, false).Line
	var constraints headerConstraints
	for _, group := range file.Comments {
		if group == nil {
			continue
		}
		for _, comment := range group.List {
			if comment == nil || comment.Pos() >= file.Package {
				continue
			}
			text := strings.TrimSpace(comment.Text)
			if constraint.IsGoBuild(text) {
				if expr, err := constraint.Parse(text); err == nil && expr != nil {
					constraints.goBuild = append(constraints.goBuild, expr)
				}
				continue
			}
			if !constraint.IsPlusBuild(text) {
				continue
			}
			if pkgLine-fset.PositionFor(comment.End(), false).Line < 2 {
				continue
			}
			if expr, err := constraint.Parse(text); err == nil && expr != nil {
				constraints.legacy = append(constraints.legacy, expr)
			}
		}
	}
	return constraints
}

func (h headerConstraints) buildableOnWindows(filename string) bool {
	for _, config := range windowsBuildConfigs {
		if !filenameMatchesTarget(filename, "windows", config.goarch) {
			continue
		}
		if h.matchesWindowsConfig(config) {
			return true
		}
	}
	return false
}

func (h headerConstraints) matchesWindowsConfig(config windowsBuildConfig) bool {
	switch {
	case len(h.goBuild) > 1:
		return true
	case len(h.goBuild) == 1:
		return expressionsSatisfiable([]constraint.Expr{h.goBuild[0]}, config.tags)
	default:
		return expressionsSatisfiable(h.legacy, config.tags)
	}
}

func expressionsSatisfiable(exprs []constraint.Expr, tags map[string]tagStatus) bool {
	if len(exprs) == 0 {
		return true
	}
	unknown := make(map[string]struct{})
	for _, expr := range exprs {
		collectUnknownTags(expr, tags, unknown)
	}
	names := make([]string, 0, len(unknown))
	for name := range unknown {
		names = append(names, name)
	}
	sort.Strings(names)
	assignment := make(map[string]tagStatus, len(tags)+len(names))
	for tag, status := range tags {
		assignment[tag] = status
	}
	return satisfiableWithAssignments(exprs, assignment, names, 0)
}

func collectUnknownTags(expr constraint.Expr, tags map[string]tagStatus, unknown map[string]struct{}) {
	switch typed := expr.(type) {
	case *constraint.TagExpr:
		if typed == nil {
			return
		}
		tag := normalizeBuildTag(typed.Tag)
		if tagStatusFor(tag, tags) == tagUnknown {
			unknown[tag] = struct{}{}
		}
	case *constraint.NotExpr:
		if typed != nil {
			collectUnknownTags(typed.X, tags, unknown)
		}
	case *constraint.AndExpr:
		if typed != nil {
			collectUnknownTags(typed.X, tags, unknown)
			collectUnknownTags(typed.Y, tags, unknown)
		}
	case *constraint.OrExpr:
		if typed != nil {
			collectUnknownTags(typed.X, tags, unknown)
			collectUnknownTags(typed.Y, tags, unknown)
		}
	}
}

func satisfiableWithAssignments(exprs []constraint.Expr, tags map[string]tagStatus, unknown []string, index int) bool {
	allDefinitelyTrue := true
	for _, expr := range exprs {
		canTrue, canFalse := constraintTruth(expr, tags)
		if !canTrue {
			return false
		}
		if canFalse {
			allDefinitelyTrue = false
		}
	}
	if allDefinitelyTrue {
		return true
	}
	if index >= len(unknown) {
		return true
	}
	tag := unknown[index]
	tags[tag] = tagFalse
	if satisfiableWithAssignments(exprs, tags, unknown, index+1) {
		delete(tags, tag)
		return true
	}
	tags[tag] = tagTrue
	if satisfiableWithAssignments(exprs, tags, unknown, index+1) {
		delete(tags, tag)
		return true
	}
	delete(tags, tag)
	return false
}

func filenameExcludesWindows(filename string) bool {
	if hasUnixFilenameSuffix(filename) {
		return true
	}
	for _, arch := range windowsTargetArchs {
		if filenameMatchesTarget(filename, "windows", arch) {
			return false
		}
	}
	return true
}

func hasUnixFilenameSuffix(filename string) bool {
	base := filepath.Base(filename)
	name, _, _ := strings.Cut(base, ".")
	i := strings.Index(name, "_")
	if i < 0 {
		return false
	}
	parts := strings.Split(name[i:], "_")
	if n := len(parts); n > 0 && parts[n-1] == "test" {
		parts = parts[:n-1]
	}
	return len(parts) > 0 && parts[len(parts)-1] == "unix"
}

func filenameMatchesTarget(filename, goos, goarch string) bool {
	base := filepath.Base(filename)
	base, _, _ = strings.Cut(base, ".")
	i := strings.Index(base, "_")
	if i < 0 {
		return true
	}
	name := base[i:]
	parts := strings.Split(name, "_")
	if n := len(parts); n > 0 && parts[n-1] == "test" {
		parts = parts[:n-1]
	}
	n := len(parts)
	matchTag := func(tag string) bool {
		return tag == goos || tag == goarch || tag == "gc"
	}
	if n >= 2 && knownOS[parts[n-2]] && knownArch[parts[n-1]] {
		return matchTag(parts[n-1]) && matchTag(parts[n-2])
	}
	if n >= 1 && (knownOS[parts[n-1]] || knownArch[parts[n-1]]) {
		return matchTag(parts[n-1])
	}
	return true
}

type fileHeader struct {
	legacy  []byte
	goBuild []byte
}

type tagStatus uint8

const (
	tagUnknown tagStatus = iota
	tagFalse
	tagTrue
)

func constraintTruth(expr constraint.Expr, tags map[string]tagStatus) (bool, bool) {
	switch typed := expr.(type) {
	case *constraint.TagExpr:
		if typed == nil {
			return true, true
		}
		switch tagStatusFor(typed.Tag, tags) {
		case tagTrue:
			return true, false
		case tagFalse:
			return false, true
		default:
			return true, true
		}
	case *constraint.NotExpr:
		if typed == nil {
			return true, true
		}
		canTrue, canFalse := constraintTruth(typed.X, tags)
		return canFalse, canTrue
	case *constraint.AndExpr:
		if typed == nil {
			return true, true
		}
		leftTrue, leftFalse := constraintTruth(typed.X, tags)
		rightTrue, rightFalse := constraintTruth(typed.Y, tags)
		return leftTrue && rightTrue, leftFalse || rightFalse
	case *constraint.OrExpr:
		if typed == nil {
			return true, true
		}
		leftTrue, leftFalse := constraintTruth(typed.X, tags)
		rightTrue, rightFalse := constraintTruth(typed.Y, tags)
		return leftTrue || rightTrue, leftFalse && rightFalse
	default:
		return true, true
	}
}

func tagStatusFor(tag string, tags map[string]tagStatus) tagStatus {
	tag = normalizeBuildTag(tag)
	if status, ok := tags[tag]; ok {
		return status
	}
	if strings.HasPrefix(tag, "go1.") {
		return tagFalse
	}
	return tagUnknown
}

func normalizeBuildTag(tag string) string {
	if tag == "boringcrypto" {
		return "goexperiment.boringcrypto"
	}
	return tag
}

type windowsBuildConfig struct {
	goarch string
	tags   map[string]tagStatus
}

var windowsBuildConfigs = buildWindowsBuildConfigs()

func buildWindowsBuildConfigs() []windowsBuildConfig {
	var configs []windowsBuildConfig
	for _, goarch := range windowsTargetArchs {
		for _, featureTags := range windowsArchFeatureConfigs(goarch) {
			for _, cgo := range []bool{false, true} {
				configs = append(configs, windowsBuildConfig{
					goarch: goarch,
					tags:   buildTagsForWindows(goarch, cgo, featureTags),
				})
			}
		}
	}
	return configs
}

func windowsArchFeatureConfigs(goarch string) [][]string {
	switch goarch {
	case "386":
		return [][]string{
			{"386.sse2"},
			{"386.softfloat"},
		}
	case "amd64":
		return [][]string{
			{"amd64.v1"},
			{"amd64.v1", "amd64.v2"},
			{"amd64.v1", "amd64.v2", "amd64.v3"},
			{"amd64.v1", "amd64.v2", "amd64.v3", "amd64.v4"},
		}
	case "arm64":
		var configs [][]string
		for minor := 0; minor <= 9; minor++ {
			config := make([]string, 0, minor+1)
			for i := 0; i <= minor; i++ {
				config = append(config, fmt.Sprintf("arm64.v8.%d", i))
			}
			configs = append(configs, config)
		}
		for minor := 0; minor <= 5; minor++ {
			config := make([]string, 0, minor+1+minor+6)
			for i := 0; i <= minor; i++ {
				config = append(config, fmt.Sprintf("arm64.v9.%d", i))
			}
			upper := minor + 5
			if upper > 9 {
				upper = 9
			}
			for i := 0; i <= upper; i++ {
				config = append(config, fmt.Sprintf("arm64.v8.%d", i))
			}
			configs = append(configs, config)
		}
		return configs
	default:
		return [][]string{{}}
	}
}

func buildTagsForWindows(goarch string, cgo bool, featureTags []string) map[string]tagStatus {
	tags := make(map[string]tagStatus)
	for name := range knownOS {
		tags[name] = tagFalse
	}
	tags["windows"] = tagTrue
	for name := range knownArch {
		tags[name] = tagFalse
	}
	tags[goarch] = tagTrue
	tags["unix"] = tagFalse
	tags["gc"] = tagTrue
	tags["gccgo"] = tagFalse
	if cgo {
		tags["cgo"] = tagTrue
	} else {
		tags["cgo"] = tagFalse
	}
	for _, tag := range build.Default.ReleaseTags {
		tags[tag] = tagTrue
	}
	for _, tag := range build.Default.ToolTags {
		if isArchFeatureTag(tag) || strings.HasPrefix(tag, "goexperiment.") || isInstrumentationTag(tag) {
			continue
		}
		tags[tag] = tagTrue
	}
	tags["asan"] = tagFalse
	tags["msan"] = tagFalse
	if goarch != "amd64" || !cgo {
		tags["race"] = tagFalse
	}
	for _, archTags := range archFeatureTags {
		for _, tag := range archTags {
			tags[tag] = tagFalse
		}
	}
	for _, tag := range featureTags {
		tags[tag] = tagTrue
	}
	return tags
}

func isArchFeatureTag(tag string) bool {
	arch, _, ok := strings.Cut(tag, ".")
	return ok && knownArch[arch]
}

func isInstrumentationTag(tag string) bool {
	switch tag {
	case "asan", "msan", "race":
		return true
	default:
		return false
	}
}

type headerScanner struct {
	content     []byte
	p           []byte
	end         int
	ended       bool
	inSlashStar bool
	goBuild     []byte
}

func parseFileHeader(content []byte) (fileHeader, error) {
	content = bytes.TrimPrefix(content, utf8BOM)
	scanner := headerScanner{content: content, p: content}
	for len(scanner.p) > 0 {
		keepScanning, err := scanner.processLine(scanner.nextLine())
		if err != nil {
			return fileHeader{}, err
		}
		if !keepScanning {
			break
		}
	}
	return fileHeader{legacy: content[:scanner.end], goBuild: scanner.goBuild}, nil
}

func (s *headerScanner) nextLine() []byte {
	line := s.p
	if i := bytes.IndexByte(line, '\n'); i >= 0 {
		line, s.p = line[:i], s.p[i+1:]
	} else {
		s.p = s.p[len(s.p):]
	}
	return line
}

func (s *headerScanner) processLine(raw []byte) (bool, error) {
	line := bytes.TrimSpace(raw)
	if len(line) == 0 && !s.ended {
		s.end = len(s.content) - len(s.p)
		return true, nil
	}
	if !bytes.HasPrefix(line, []byte("//")) {
		s.ended = true
	}
	if !s.inSlashStar && constraint.IsGoBuild(string(line)) {
		if s.goBuild != nil {
			return false, errors.New("multiple //go:build comments")
		}
		s.goBuild = append([]byte(nil), line...)
	}
	return s.consumeComments(line), nil
}

func (s *headerScanner) consumeComments(line []byte) bool {
	for len(line) > 0 {
		if s.inSlashStar {
			i := bytes.Index(line, []byte("*/"))
			if i < 0 {
				return true
			}
			s.inSlashStar = false
			line = bytes.TrimSpace(line[i+2:])
			continue
		}
		if bytes.HasPrefix(line, []byte("//")) {
			return true
		}
		if bytes.HasPrefix(line, []byte("/*")) {
			s.inSlashStar = true
			line = bytes.TrimSpace(line[2:])
			continue
		}
		return false
	}
	return true
}
