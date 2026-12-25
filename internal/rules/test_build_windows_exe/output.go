package test_build_windows_exe

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

type outputStatus int

const (
	outputUnknown outputStatus = iota
	outputSafe
	outputMissingExe
)

type buildOutput struct {
	expr        ast.Expr
	static      string
	hasStatic   bool
	basename    string
	hasBasename bool
	hasSuffix   bool
	suffix      string
	isDir       bool
	isNull      bool
	unknown     bool
}

func (c *checker) findBuildOutput(flags []ast.Expr) buildOutput {
	var out buildOutput
	for i := 0; i < len(flags); i++ {
		arg := flags[i]
		if value, ok := c.staticString(arg); ok {
			switch {
			case value == "-o" || value == "--o":
				if i+1 >= len(flags) {
					out = buildOutput{static: "", hasStatic: true}
					continue
				}
				i++
				out = c.outputFromExpr(flags[i])
				continue
			case strings.HasPrefix(value, "-o=") || strings.HasPrefix(value, "--o="):
				path := value[strings.Index(value, "=")+1:]
				out = buildOutput{static: path, hasStatic: true}
				continue
			}
		}
		if inline, ok := c.inlineOutputFromExpr(arg); ok {
			out = inline
		}
	}
	return out
}

func (c *checker) inlineOutputFromExpr(expr ast.Expr) (buildOutput, bool) {
	parts := flattenConcat(expr)
	if len(parts) < 2 {
		return buildOutput{}, false
	}
	var prefix strings.Builder
	idx := 0
	for idx < len(parts) {
		value, ok := c.staticString(parts[idx])
		if !ok {
			break
		}
		prefix.WriteString(value)
		idx++
	}
	pref := prefix.String()
	var flag string
	switch {
	case strings.HasPrefix(pref, "--o="):
		flag = "--o="
	case strings.HasPrefix(pref, "-o="):
		flag = "-o="
	default:
		return buildOutput{}, false
	}
	if pref != flag {
		if idx < len(parts) {
			return buildOutput{unknown: true, expr: expr}, true
		}
		return buildOutput{static: strings.TrimPrefix(pref, flag), hasStatic: true}, true
	}
	rest := parts[idx:]
	if len(rest) == 0 {
		return buildOutput{static: "", hasStatic: true}, true
	}
	if len(rest) == 1 {
		return c.outputFromExpr(rest[0]), true
	}
	if suffix, ok := c.staticConcatSuffix(rest); ok {
		return buildOutput{hasSuffix: true, suffix: suffix, expr: expr}, true
	}
	return buildOutput{unknown: true, expr: expr}, true
}

func (c *checker) outputFromExpr(expr ast.Expr) buildOutput {
	if expr == nil {
		return buildOutput{unknown: true}
	}
	expr = c.resolveLocalExpr(expr)
	if c.isOsDevNull(expr) {
		return buildOutput{isNull: true}
	}
	if value, ok := c.staticString(expr); ok {
		return buildOutput{static: value, hasStatic: true}
	}
	if call, ok := unwrapParens(expr).(*ast.CallExpr); ok && call != nil && c.isFilepathCall(call, "Join") {
		return c.outputFromJoin(call)
	}
	parts := flattenConcat(expr)
	if len(parts) > 1 {
		if suffix, ok := c.staticConcatSuffix(parts); ok {
			return buildOutput{hasSuffix: true, suffix: suffix, expr: expr}
		}
	}
	return buildOutput{unknown: true, expr: expr}
}

func (c *checker) isOsDevNull(expr ast.Expr) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return false
	}
	expr = unwrapParens(c.resolveLocalExpr(expr))
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel == nil {
		return false
	}
	obj := c.pass.TypesInfo.Uses[sel.Sel]
	return obj != nil && obj.Name() == "DevNull" && obj.Pkg() != nil && obj.Pkg().Path() == "os"
}

func (c *checker) outputFromJoin(call *ast.CallExpr) buildOutput {
	if call == nil {
		return buildOutput{unknown: true}
	}
	args := call.Args
	lastUnknown := -1
	for i, arg := range args {
		if _, ok := c.staticString(arg); !ok {
			lastUnknown = i
		}
	}
	if lastUnknown < 0 {
		if joined, ok := c.evalFilepathJoin(call); ok {
			return buildOutput{static: joined, hasStatic: true}
		}
		return buildOutput{unknown: true, expr: call}
	}
	if lastUnknown == len(args)-1 {
		return buildOutput{unknown: true, expr: call}
	}
	trailing := make([]string, 0, len(args)-lastUnknown-1)
	for _, arg := range args[lastUnknown+1:] {
		value, ok := c.staticString(arg)
		if !ok {
			return buildOutput{unknown: true, expr: call}
		}
		trailing = append(trailing, value)
	}
	components := normalizePathComponents(trailing)
	if len(components) == 0 {
		return buildOutput{isDir: true}
	}
	base := components[len(components)-1]
	if base == "." || base == ".." || base == "" {
		return buildOutput{isDir: true}
	}
	if hasExeSuffix(base) {
		return buildOutput{basename: base, hasBasename: true}
	}
	return buildOutput{basename: base, hasBasename: true, expr: call}
}

func (c *checker) classifyBuildOutput(out buildOutput) outputStatus {
	if out.isNull || out.isDir {
		return outputSafe
	}
	if out.hasStatic {
		status, _, _ := classifyPathString(out.static)
		return status
	}
	if out.hasBasename {
		if out.basename == "" || out.basename == "." || out.basename == ".." || hasExeSuffix(out.basename) {
			return outputSafe
		}
		return outputMissingExe
	}
	if out.hasSuffix {
		status, _, _ := classifyPathString(out.suffix)
		return status
	}
	return outputUnknown
}

func (c *checker) describeBuildOutput(out buildOutput) string {
	if out.hasStatic {
		if out.static == "" {
			return "path"
		}
		return strconv.Quote(out.static)
	}
	if out.hasBasename {
		return strconv.Quote(out.basename)
	}
	return "path"
}

func classifyPathString(path string) (outputStatus, string, bool) {
	if path == "" {
		return outputSafe, "", true
	}
	if strings.HasSuffix(path, "/") || strings.HasSuffix(path, `\`) {
		return outputSafe, "", true
	}
	components := normalizePathComponents([]string{path})
	if len(components) == 0 {
		return outputSafe, "", true
	}
	base := components[len(components)-1]
	if base == "" || base == "." || base == ".." {
		return outputSafe, "", true
	}
	if hasExeSuffix(base) {
		return outputSafe, base, false
	}
	return outputMissingExe, base, false
}

func normalizePathComponents(parts []string) []string {
	stack := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.ReplaceAll(part, `\`, "/")
		for _, component := range strings.Split(part, "/") {
			switch component {
			case "", ".":
				continue
			case "..":
				if len(stack) > 0 && stack[len(stack)-1] != ".." {
					stack = stack[:len(stack)-1]
				} else {
					stack = append(stack, "..")
				}
			default:
				stack = append(stack, component)
			}
		}
	}
	return stack
}

func hasExeSuffix(base string) bool {
	return strings.HasSuffix(strings.ToLower(base), ".exe")
}

func flattenConcat(expr ast.Expr) []ast.Expr {
	expr = unwrapParens(expr)
	bin, ok := expr.(*ast.BinaryExpr)
	if !ok || bin == nil || bin.Op != token.ADD {
		return []ast.Expr{expr}
	}
	parts := flattenConcat(bin.X)
	return append(parts, flattenConcat(bin.Y)...)
}

func (c *checker) staticConcatSuffix(parts []ast.Expr) (string, bool) {
	if len(parts) == 0 {
		return "", false
	}
	suffix := ""
	i := len(parts) - 1
	for ; i >= 0; i-- {
		value, ok := c.staticString(parts[i])
		if !ok {
			break
		}
		suffix = value + suffix
	}
	if i == len(parts)-1 || suffix == "" {
		return "", false
	}
	return suffix, true
}

func (c *checker) nonExecutableBuildMode(flags []ast.Expr) bool {
	mode, known := c.effectiveBuildMode(flags)
	if !known {
		return false
	}
	switch mode {
	case "archive", "c-archive", "c-shared", "plugin", "shared":
		return true
	}
	return false
}

func (c *checker) effectiveBuildMode(flags []ast.Expr) (string, bool) {
	mode := ""
	known := false
	for i := 0; i < len(flags); i++ {
		arg := flags[i]
		if value, ok := c.staticString(arg); ok {
			switch {
			case value == "-buildmode" || value == "--buildmode":
				if i+1 >= len(flags) {
					mode, known = "", false
					continue
				}
				i++
				if next, ok := c.staticString(flags[i]); ok {
					mode, known = next, true
				} else {
					mode, known = "", false
				}
				continue
			case strings.HasPrefix(value, "-buildmode=") || strings.HasPrefix(value, "--buildmode="):
				mode = value[strings.Index(value, "=")+1:]
				known = true
				continue
			}
		}
		if value, ok, matched := c.inlineBuildMode(arg); matched {
			mode, known = value, ok
		}
	}
	return mode, known
}

func (c *checker) inlineBuildMode(expr ast.Expr) (string, bool, bool) {
	parts := flattenConcat(expr)
	if len(parts) < 2 {
		return "", false, false
	}
	var prefix strings.Builder
	idx := 0
	for idx < len(parts) {
		value, ok := c.staticString(parts[idx])
		if !ok {
			break
		}
		prefix.WriteString(value)
		idx++
	}
	pref := prefix.String()
	var flag string
	switch {
	case strings.HasPrefix(pref, "--buildmode="):
		flag = "--buildmode="
	case strings.HasPrefix(pref, "-buildmode="):
		flag = "-buildmode="
	default:
		return "", false, false
	}
	if pref == flag {
		if idx >= len(parts) {
			return "", true, true
		}
		return "", false, true
	}
	if idx < len(parts) {
		return "", false, true
	}
	return strings.TrimPrefix(pref, flag), true, true
}
