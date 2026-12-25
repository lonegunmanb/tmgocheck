package test_build_windows_exe

import (
	"bytes"
	"errors"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"os"
	"path/filepath"
	"strings"
)

var windowsTargetArchs = []string{"386", "amd64", "arm64"}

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

type parsedFileHeader struct {
	legacy  []byte
	goBuild []byte
}

func (c *checker) readSource(file *ast.File, filename string) []byte {
	if c == nil || c.pass == nil || c.pass.ReadFile == nil {
		return nil
	}
	data, err := c.pass.ReadFile(filename)
	if err != nil {
		return nil
	}
	return data
}

func fileBuildableOnWindows(source []byte, filename string) bool {
	if len(source) == 0 {
		return true
	}
	header, err := parseFileHeader(source)
	if err != nil {
		return true
	}
	for _, arch := range windowsTargetArchs {
		if !filenameMatchesTarget(filename, "windows", arch) {
			continue
		}
		if header.matchesTarget("windows", arch) {
			return true
		}
	}
	return false
}

func (header parsedFileHeader) matchesTarget(goos, goarch string) bool {
	for _, cgo := range []bool{false, true} {
		tags := buildTagsForTarget(goos, goarch, cgo)
		if header.matchesTags(tags) {
			return true
		}
	}
	return false
}

type tagStatus uint8

const (
	tagUnknown tagStatus = iota
	tagFalse
	tagTrue
)

func (header parsedFileHeader) matchesTags(tags map[string]tagStatus) bool {
	if header.goBuild != nil {
		expr, err := constraint.Parse(string(header.goBuild))
		if err != nil || expr == nil {
			return true
		}
		return constraintCanBeTrue(expr, tags)
	}
	for len(header.legacy) > 0 {
		line := header.legacy
		if i := bytes.IndexByte(line, '\n'); i >= 0 {
			line, header.legacy = line[:i], header.legacy[i+1:]
		} else {
			header.legacy = header.legacy[len(header.legacy):]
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
		if err != nil {
			continue
		}
		if expr != nil && !constraintCanBeTrue(expr, tags) {
			return false
		}
	}
	return true
}

func constraintCanBeTrue(expr constraint.Expr, tags map[string]tagStatus) bool {
	canTrue, _ := constraintTruth(expr, tags)
	return canTrue
}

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
	}
	return true, true
}

func tagStatusFor(tag string, tags map[string]tagStatus) tagStatus {
	if status, ok := tags[tag]; ok {
		return status
	}
	if strings.HasPrefix(tag, "go1.") {
		return tagFalse
	}
	return tagUnknown
}

func buildTagsForTarget(goos, goarch string, cgo bool) map[string]tagStatus {
	tags := make(map[string]tagStatus)
	for name := range knownOS {
		tags[name] = tagFalse
	}
	tags[goos] = tagTrue
	for name := range knownArch {
		tags[name] = tagFalse
	}
	tags[goarch] = tagTrue
	tags["unix"] = tagFalse
	if isUnixOS(goos) {
		tags["unix"] = tagTrue
	}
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
		tags[tag] = tagTrue
	}
	for _, tag := range enabledBuildTags() {
		tags[tag] = tagTrue
	}
	return tags
}

func isUnixOS(goos string) bool {
	switch goos {
	case "windows", "plan9", "js", "wasip1", "nacl", "zos":
		return false
	}
	return true
}

func enabledBuildTags() []string {
	tags := append([]string(nil), build.Default.BuildTags...)
	for _, field := range strings.Fields(os.Getenv("GOFLAGS")) {
		var value string
		switch {
		case strings.HasPrefix(field, "-tags="):
			value = strings.TrimPrefix(field, "-tags=")
		case strings.HasPrefix(field, "--tags="):
			value = strings.TrimPrefix(field, "--tags=")
		default:
			continue
		}
		parts := strings.FieldsFunc(value, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t' || r == '\'' || r == '"'
		})
		tags = append(tags, parts...)
	}
	return tags
}

type headerScanner struct {
	content     []byte
	p           []byte
	end         int
	ended       bool
	inSlashStar bool
	goBuild     []byte
}

func parseFileHeader(content []byte) (parsedFileHeader, error) {
	scanner := headerScanner{content: content, p: content}
	for len(scanner.p) > 0 {
		keepScanning, err := scanner.processLine(scanner.nextLine())
		if err != nil {
			return parsedFileHeader{}, err
		}
		if !keepScanning {
			break
		}
	}
	return parsedFileHeader{legacy: content[:scanner.end], goBuild: scanner.goBuild}, nil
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
