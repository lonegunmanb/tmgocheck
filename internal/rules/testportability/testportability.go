// Package testportability defines a go/analysis rule that reports test code
// which is not portable across operating systems.
//
// The rule flags tests that pass a non-empty relative directory to
// os.MkdirTemp (writing temporary data into the source tree) and tests that
// invoke "go build -o" with a literal output path missing the Windows ".exe"
// suffix unless the build is gated to non-Windows platforms or the output is
// handled through a runtime.GOOS branch.
package testportability

import (
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Config controls optional allowlists for the analyzer.
type Config struct {
	// AllowedDirs lists relative directories permitted in os.MkdirTemp calls.
	AllowedDirs []string
	// AllowedHelpers lists function names whose bodies are exempt from checks.
	AllowedHelpers []string
	// DisableGoBuildCheck skips the legacy go build -o suffix check when the
	// dedicated test_build_windows_exe rule owns that diagnostic.
	DisableGoBuildCheck bool
}

// Analyzer reports non-portable os.MkdirTemp and go build -o usage in tests.
var Analyzer = NewAnalyzer(Config{})

// NewAnalyzer constructs a testportability analyzer with the given allowlists.
func NewAnalyzer(config Config) *analysis.Analyzer {
	allowedDirs := strings.Join(config.AllowedDirs, ",")
	allowedHelpers := strings.Join(config.AllowedHelpers, ",")
	analyzer := &analysis.Analyzer{
		Name:     "testportability",
		Doc:      "testportability reports test code that writes temporary directories into the source tree with os.MkdirTemp or builds test binaries without a Windows .exe suffix",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
	}
	analyzer.Flags.StringVar(&allowedDirs, "allow-dirs", allowedDirs, "comma-separated relative directories permitted in os.MkdirTemp")
	analyzer.Flags.StringVar(&allowedHelpers, "allow-helpers", allowedHelpers, "comma-separated helper function names exempt from checks")
	disableGoBuildCheck := config.DisableGoBuildCheck
	analyzer.Run = func(pass *analysis.Pass) (any, error) {
		return run(pass, parseList(allowedDirs), parseList(allowedHelpers), disableGoBuildCheck)
	}

	return analyzer
}

type checker struct {
	pass                *analysis.Pass
	allowedDirs         []string
	allowedHelpers      map[string]bool
	reported            map[token.Pos]bool
	disableGoBuildCheck bool
}

func run(pass *analysis.Pass, allowedDirs, allowedHelpers []string, disableGoBuildCheck bool) (any, error) {
	if pass == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil {
		return nil, nil
	}
	c := &checker{
		pass:                pass,
		allowedDirs:         normalizeAllowedDirs(allowedDirs),
		allowedHelpers:      stringSet(allowedHelpers),
		reported:            make(map[token.Pos]bool),
		disableGoBuildCheck: disableGoBuildCheck,
	}
	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil || c.skipFile(file) {
			return
		}
		c.checkFile(file)
	})

	return nil, nil
}

func parseList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func stringSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			set[value] = true
		}
	}
	return set
}

func normalizeAllowedDirs(dirs []string) []string {
	out := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		out = append(out, filepath.ToSlash(filepath.Clean(dir)))
	}
	return out
}

func (c *checker) skipFile(file *ast.File) bool {
	if file == nil || ast.IsGenerated(file) {
		return true
	}
	if c.pass == nil || c.pass.Fset == nil {
		return true
	}
	filename := c.pass.Fset.Position(file.Pos()).Filename
	return !strings.HasSuffix(filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	filename := c.pass.Fset.Position(file.Pos()).Filename
	excludeWindows := buildTagsExcludeWindows(file) || filenameExcludesWindows(filename)
	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			return true
		}
		if call, ok := node.(*ast.CallExpr); ok && call != nil {
			c.checkCall(call, stack, excludeWindows)
		}
		stack = append(stack, node)
		return true
	})
}

func (c *checker) checkCall(call *ast.CallExpr, stack []ast.Node, excludeWindows bool) {
	if c == nil || call == nil || c.reported[call.Pos()] || c.inAllowedHelper(stack) {
		return
	}
	if c.isMkdirTempCall(call) {
		c.checkMkdirTemp(call)
	}
	if !c.disableGoBuildCheck && !excludeWindows && c.isGoBuildCall(call) {
		state := c.stateFromAncestors(stack)
		if !state.nonWindows {
			c.checkGoBuild(call)
		}
	}
}

func (c *checker) inAllowedHelper(stack []ast.Node) bool {
	if c == nil || len(c.allowedHelpers) == 0 {
		return false
	}
	for _, node := range stack {
		decl, ok := node.(*ast.FuncDecl)
		if ok && decl != nil && decl.Name != nil && c.allowedHelpers[decl.Name.Name] {
			return true
		}
	}
	return false
}

func (c *checker) report(call *ast.CallExpr, message string) {
	if c == nil || call == nil || c.pass == nil || c.pass.Report == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Report(analysis.Diagnostic{Pos: call.Pos(), Message: message})
}

func (c *checker) calleeFunc(call *ast.CallExpr) *types.Func {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil || call.Fun == nil {
		return nil
	}
	switch fun := unwrapParens(call.Fun).(type) {
	case *ast.Ident:
		fn, _ := c.pass.TypesInfo.Uses[fun].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if fun == nil {
			return nil
		}
		fn, _ := c.pass.TypesInfo.Uses[fun.Sel].(*types.Func)
		return fn
	}
	return nil
}

func (c *checker) isPkgFunc(call *ast.CallExpr, pkgPath, name string) bool {
	fn := c.calleeFunc(call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == pkgPath && fn.Name() == name
}

func (c *checker) isFilepathCall(call *ast.CallExpr, name string) bool {
	return c.isPkgFunc(call, "path/filepath", name)
}

func unwrapParens(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok || paren == nil {
			return expr
		}
		expr = paren.X
	}
}

func (c *checker) staticString(expr ast.Expr) (string, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return "", false
	}
	expr = unwrapParens(expr)
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), true
	}
	if lit, ok := expr.(*ast.BasicLit); ok && lit != nil && lit.Kind == token.STRING {
		if value, err := strconv.Unquote(lit.Value); err == nil {
			return value, true
		}
	}
	if call, ok := expr.(*ast.CallExpr); ok && call != nil && c.isFilepathCall(call, "Join") {
		return c.evalFilepathJoin(call)
	}
	return "", false
}

func (c *checker) evalFilepathJoin(call *ast.CallExpr) (string, bool) {
	if call == nil {
		return "", false
	}
	if len(call.Args) == 0 {
		return "", true
	}
	parts := make([]string, 0, len(call.Args))
	for _, arg := range call.Args {
		value, ok := c.staticString(arg)
		if !ok {
			return "", false
		}
		parts = append(parts, value)
	}
	return filepath.ToSlash(filepath.Join(parts...)), true
}

func (c *checker) isMkdirTempCall(call *ast.CallExpr) bool {
	return c != nil && call != nil && len(call.Args) >= 2 && c.isPkgFunc(call, "os", "MkdirTemp")
}

type dirKind uint8

const (
	dirUnknown dirKind = iota
	dirSafe
	dirRelative
)

func (c *checker) checkMkdirTemp(call *ast.CallExpr) {
	dir := call.Args[0]
	if c.classifyMkdirTempDir(dir) != dirRelative {
		return
	}
	relative := c.relativeDirText(dir)
	if c.isAllowedDir(relative) {
		return
	}
	c.report(call, fmt.Sprintf(
		"os.MkdirTemp with relative dir %q writes into the source tree; use \"\", t.TempDir(), or os.TempDir() instead",
		relative,
	))
}

func (c *checker) classifyMkdirTempDir(expr ast.Expr) dirKind {
	if value, ok := c.staticString(expr); ok {
		return classifyDirValue(value)
	}
	if prefix, ok := c.concatStaticPrefix(expr); ok {
		return classifyDirValue(prefix)
	}
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil || !c.isFilepathCall(call, "Join") {
		return dirUnknown
	}
	return c.classifyJoinedDir(call.Args)
}

func classifyDirValue(value string) dirKind {
	if value == "" || isAbsolutePath(value) {
		return dirSafe
	}
	return dirRelative
}

func (c *checker) classifyJoinedDir(args []ast.Expr) dirKind {
	prefix := ""
	for _, arg := range args {
		value, ok := c.staticString(arg)
		if !ok {
			if concat, ok := c.concatStaticPrefix(arg); ok && concat != "" {
				return classifyDirValue(concat)
			}
			return dirUnknown
		}
		prefix = filepath.ToSlash(filepath.Join(prefix, value))
		if prefix == "" {
			continue
		}
		return classifyDirValue(prefix)
	}
	return classifyDirValue(prefix)
}

func (c *checker) relativeDirText(expr ast.Expr) string {
	if value, ok := c.staticString(expr); ok {
		return value
	}
	if prefix, ok := c.concatStaticPrefix(expr); ok {
		return prefix
	}
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil || !c.isFilepathCall(call, "Join") {
		return ""
	}
	prefix := ""
	for _, arg := range call.Args {
		if value, ok := c.staticString(arg); ok {
			prefix = filepath.ToSlash(filepath.Join(prefix, value))
			if prefix != "" {
				return prefix
			}
			continue
		}
		if concat, ok := c.concatStaticPrefix(arg); ok && concat != "" {
			prefix = filepath.ToSlash(filepath.Join(prefix, concat))
			if prefix != "" {
				return prefix
			}
		}
		break
	}
	return prefix
}

func (c *checker) concatStaticPrefix(expr ast.Expr) (string, bool) {
	parts := flattenConcat(expr)
	if len(parts) < 2 {
		return "", false
	}
	var prefix strings.Builder
	for _, part := range parts {
		value, ok := c.staticString(part)
		if !ok {
			if prefix.Len() == 0 {
				return "", false
			}
			return prefix.String(), true
		}
		prefix.WriteString(value)
	}
	if prefix.Len() == 0 {
		return "", false
	}
	return prefix.String(), true
}

func flattenConcat(expr ast.Expr) []ast.Expr {
	expr = unwrapParens(expr)
	if bin, ok := expr.(*ast.BinaryExpr); ok && bin != nil && bin.Op == token.ADD {
		parts := flattenConcat(bin.X)
		return append(parts, flattenConcat(bin.Y)...)
	}
	if expr == nil {
		return nil
	}
	return []ast.Expr{expr}
}

func (c *checker) isAllowedDir(dir string) bool {
	if c == nil || dir == "" {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(dir))
	for _, allowed := range c.allowedDirs {
		if clean == allowed || strings.HasPrefix(clean, allowed+"/") {
			return true
		}
	}
	return false
}

func isAbsolutePath(value string) bool {
	if value == "" {
		return false
	}
	if filepath.IsAbs(value) {
		return true
	}
	if strings.HasPrefix(value, "/") || strings.HasPrefix(value, `\`) {
		return true
	}
	if len(value) >= 3 && isASCIIAlpha(value[0]) && value[1] == ':' && (value[2] == '\\' || value[2] == '/') {
		return true
	}
	return false
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func (c *checker) isGoBuildCall(call *ast.CallExpr) bool {
	if call == nil {
		return false
	}
	fn := c.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "os/exec" {
		return false
	}
	var goIndex int
	switch fn.Name() {
	case "Command":
		goIndex = 0
	case "CommandContext":
		goIndex = 1
	default:
		return false
	}
	if len(call.Args) <= goIndex+1 {
		return false
	}
	command, ok := c.staticString(call.Args[goIndex])
	if !ok || command != "go" {
		return false
	}
	subcommand, ok := c.staticString(call.Args[goIndex+1])
	return ok && subcommand == "build"
}

type buildOutput struct {
	found  bool
	static bool
	value  string
	expr   ast.Expr
}

func (c *checker) checkGoBuild(call *ast.CallExpr) {
	goIndex := 0
	if fn := c.calleeFunc(call); fn != nil && fn.Name() == "CommandContext" {
		goIndex = 1
	}
	flags := call.Args[goIndex+2:]
	if c.nonExecutableBuildMode(flags) {
		return
	}
	out := c.findBuildOutput(flags)
	if !out.found || c.outputHasExe(out) {
		return
	}
	c.report(call, fmt.Sprintf(
		"go build -o %s is missing the .exe suffix required on Windows; add runtime.GOOS suffix handling or gate the test with //go:build !windows",
		c.describeBuildOutput(out),
	))
}

func (c *checker) nonExecutableBuildMode(args []ast.Expr) bool {
	mode := ""
	for i := 0; i < len(args); i++ {
		value, ok := c.staticString(args[i])
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(value, "-buildmode="):
			mode = strings.TrimPrefix(value, "-buildmode=")
		case strings.HasPrefix(value, "--buildmode="):
			mode = strings.TrimPrefix(value, "--buildmode=")
		case value == "-buildmode" || value == "--buildmode":
			if i+1 < len(args) {
				if next, ok := c.staticString(args[i+1]); ok {
					mode = next
				}
				i++
			}
		}
	}
	switch mode {
	case "archive", "c-archive", "c-shared", "plugin", "shared":
		return true
	default:
		return false
	}
}

func (c *checker) findBuildOutput(args []ast.Expr) buildOutput {
	var out buildOutput
	for i := 0; i < len(args); i++ {
		value, ok := c.staticString(args[i])
		if !ok {
			if inlineOut, ok := c.inlineBuildOutput(args[i]); ok {
				out = inlineOut
			}
			continue
		}
		flag, inline, hasInline := outputFlag(value)
		if !flag {
			continue
		}
		if hasInline {
			if inline == "" {
				out = buildOutput{}
			} else {
				out = buildOutput{found: true, static: true, value: inline}
			}
			continue
		}
		if i+1 >= len(args) {
			return buildOutput{}
		}
		if outValue, ok := c.staticString(args[i+1]); ok && outValue == "" {
			out = buildOutput{}
		} else {
			out = buildOutput{found: true, expr: args[i+1]}
		}
		i++
	}
	return out
}

func (c *checker) inlineBuildOutput(expr ast.Expr) (buildOutput, bool) {
	parts := flattenConcat(expr)
	if len(parts) < 2 {
		return buildOutput{}, false
	}
	prefix := ""
	consumed := 0
	for consumed < len(parts) {
		value, ok := c.staticString(parts[consumed])
		if !ok {
			break
		}
		prefix += value
		consumed++
		if inlineFlagDelimiterLen(prefix) > 0 {
			break
		}
		if !isFlagPrefixCandidate(prefix) {
			return buildOutput{}, false
		}
	}
	delim := inlineFlagDelimiterLen(prefix)
	if delim == 0 {
		return buildOutput{}, false
	}
	pathExpr := concatAST(prefix[delim:], parts[consumed:])
	if pathExpr == nil {
		return buildOutput{}, false
	}
	return buildOutput{found: true, expr: pathExpr}, true
}

func inlineFlagDelimiterLen(prefix string) int {
	switch {
	case strings.HasPrefix(prefix, "-o="):
		return len("-o=")
	case strings.HasPrefix(prefix, "--o="):
		return len("--o=")
	default:
		return 0
	}
}

func isFlagPrefixCandidate(prefix string) bool {
	switch prefix {
	case "", "-", "-o", "--", "--o":
		return true
	default:
		return false
	}
}

func concatAST(prefix string, parts []ast.Expr) ast.Expr {
	var expr ast.Expr
	if prefix != "" {
		expr = &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(prefix)}
	}
	for _, part := range parts {
		if part == nil {
			continue
		}
		if expr == nil {
			expr = part
			continue
		}
		expr = &ast.BinaryExpr{X: expr, Op: token.ADD, Y: part}
	}
	return expr
}

func outputFlag(value string) (flag bool, inline string, hasInline bool) {
	switch {
	case value == "-o" || value == "--o":
		return true, "", false
	case strings.HasPrefix(value, "-o="):
		return true, strings.TrimPrefix(value, "-o="), true
	case strings.HasPrefix(value, "--o="):
		return true, strings.TrimPrefix(value, "--o="), true
	default:
		return false, "", false
	}
}

func (c *checker) outputHasExe(out buildOutput) bool {
	if !out.found {
		return true
	}
	if out.static {
		return outputPathHasExeOrDir(out.value)
	}
	if out.expr == nil {
		return true
	}
	if value, ok := c.staticString(out.expr); ok {
		return outputPathHasExeOrDir(value)
	}
	if suffix, ok := c.staticSuffix(out.expr); ok {
		if suffixIndicatesDirectory(suffix) {
			return true
		}
		return hasExeSuffix(suffix)
	}
	call, ok := unwrapParens(out.expr).(*ast.CallExpr)
	if !ok || call == nil || !c.isFilepathCall(call, "Join") || len(call.Args) == 0 {
		return true
	}
	last := c.lastEffectiveJoinArg(call.Args)
	if last == nil {
		return true
	}
	if value, ok := c.staticString(last); ok {
		if isJoinDirectoryTail(value) {
			return true
		}
		return hasExeSuffix(value)
	}
	if suffix, ok := c.staticSuffix(last); ok {
		return hasExeSuffix(suffix)
	}
	return true
}

func (c *checker) lastEffectiveJoinArg(args []ast.Expr) ast.Expr {
	for i := len(args) - 1; i >= 0; i-- {
		if value, ok := c.staticString(args[i]); ok && filepath.Clean(value) == "." {
			continue
		}
		return args[i]
	}
	return nil
}

func outputPathHasExeOrDir(value string) bool {
	return outputPathIsDirectory(value) || hasExeSuffix(value)
}

func outputPathIsDirectory(value string) bool {
	if suffixIndicatesDirectory(value) {
		return true
	}
	if value == "" {
		return false
	}
	clean := filepath.Clean(value)
	return clean == "." || clean == ".."
}

func suffixIndicatesDirectory(value string) bool {
	if value == "" {
		return false
	}
	if strings.HasSuffix(value, "/") || strings.HasSuffix(value, `\`) {
		return true
	}
	return strings.HasSuffix(value, "/.") || strings.HasSuffix(value, `\.`) ||
		strings.HasSuffix(value, "/..") || strings.HasSuffix(value, `\..`)
}

func isJoinDirectoryTail(value string) bool {
	if strings.Trim(value, `/\`) == "" {
		return true
	}
	clean := filepath.Clean(value)
	return clean == "." || clean == ".."
}

func (c *checker) staticSuffix(expr ast.Expr) (string, bool) {
	expr = unwrapParens(expr)
	if value, ok := c.staticString(expr); ok {
		return value, true
	}
	parts := flattenConcat(expr)
	var trailing []string
	for i := len(parts) - 1; i >= 0; i-- {
		value, ok := c.staticString(parts[i])
		if !ok {
			break
		}
		trailing = append(trailing, value)
	}
	if len(trailing) == 0 {
		return "", false
	}
	var suffix strings.Builder
	for i := len(trailing) - 1; i >= 0; i-- {
		suffix.WriteString(trailing[i])
	}
	return suffix.String(), true
}

func hasExeSuffix(value string) bool {
	return strings.HasSuffix(strings.ToLower(value), ".exe")
}

func (c *checker) describeBuildOutput(out buildOutput) string {
	if out.static {
		return strconv.Quote(out.value)
	}
	if out.expr != nil {
		if value, ok := c.staticString(out.expr); ok {
			return strconv.Quote(value)
		}
		call, ok := unwrapParens(out.expr).(*ast.CallExpr)
		if ok && call != nil && c.isFilepathCall(call, "Join") {
			if last := c.lastEffectiveJoinArg(call.Args); last != nil {
				if value, ok := c.staticString(last); ok {
					return strconv.Quote(value)
				}
			}
		}
	}
	return "path"
}

type boolRange struct {
	possibleTrue  bool
	possibleFalse bool
}

func filenameExcludesWindows(filename string) bool {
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
	n := len(parts)
	if n >= 2 && knownGOOS(parts[n-2]) && knownGOARCH(parts[n-1]) {
		return parts[n-2] != "windows" || !windowsGOARCH(parts[n-1])
	}
	if n >= 1 {
		last := parts[n-1]
		if knownGOOS(last) {
			return last != "windows"
		}
		if knownGOARCH(last) {
			return !windowsGOARCH(last)
		}
	}
	return false
}

func knownGOOS(value string) bool {
	switch value {
	case "aix", "android", "darwin", "dragonfly", "freebsd", "hurd", "illumos",
		"ios", "js", "linux", "nacl", "netbsd", "openbsd", "plan9", "solaris",
		"wasip1", "windows", "zos":
		return true
	default:
		return false
	}
}

func knownGOARCH(value string) bool {
	switch value {
	case "386", "amd64", "amd64p32", "arm", "armbe", "arm64", "arm64be",
		"loong64", "mips", "mipsle", "mips64", "mips64le", "mips64p32",
		"mips64p32le", "ppc", "ppc64", "ppc64le", "riscv", "riscv64", "s390",
		"s390x", "sparc", "sparc64", "wasm":
		return true
	default:
		return false
	}
}

func windowsGOARCH(value string) bool {
	switch value {
	case "386", "amd64", "arm64":
		return true
	default:
		return false
	}
}

func buildTagsExcludeWindows(file *ast.File) bool {
	if file == nil {
		return false
	}
	for _, group := range file.Comments {
		if group == nil {
			continue
		}
		for _, comment := range group.List {
			if comment == nil || comment.Pos() >= file.Package {
				continue
			}
			text := strings.TrimSpace(comment.Text)
			if !constraint.IsGoBuild(text) && !constraint.IsPlusBuild(text) {
				continue
			}
			expr, err := constraint.Parse(text)
			if err != nil {
				continue
			}
			if !evalPossibleOnWindows(expr).possibleTrue {
				return true
			}
		}
	}
	return false
}

func evalPossibleOnWindows(expr constraint.Expr) boolRange {
	switch typed := expr.(type) {
	case *constraint.TagExpr:
		if typed == nil {
			return boolRange{}
		}
		return tagRange(typed.Tag)
	case *constraint.NotExpr:
		if typed == nil {
			return boolRange{}
		}
		r := evalPossibleOnWindows(typed.X)
		return boolRange{possibleTrue: r.possibleFalse, possibleFalse: r.possibleTrue}
	case *constraint.AndExpr:
		if typed == nil {
			return boolRange{}
		}
		x, y := evalPossibleOnWindows(typed.X), evalPossibleOnWindows(typed.Y)
		return boolRange{possibleTrue: x.possibleTrue && y.possibleTrue, possibleFalse: x.possibleFalse || y.possibleFalse}
	case *constraint.OrExpr:
		if typed == nil {
			return boolRange{}
		}
		x, y := evalPossibleOnWindows(typed.X), evalPossibleOnWindows(typed.Y)
		return boolRange{possibleTrue: x.possibleTrue || y.possibleTrue, possibleFalse: x.possibleFalse && y.possibleFalse}
	default:
		return boolRange{possibleTrue: true, possibleFalse: true}
	}
}

func tagRange(tag string) boolRange {
	switch tag {
	case "windows":
		return boolRange{possibleTrue: true}
	case "unix", "aix", "android", "darwin", "dragonfly", "freebsd", "hurd", "illumos",
		"ios", "js", "linux", "nacl", "netbsd", "openbsd", "plan9", "solaris", "wasip1", "zos":
		return boolRange{possibleFalse: true}
	default:
		return boolRange{possibleTrue: true, possibleFalse: true}
	}
}

type truthSet struct {
	canTrue  bool
	canFalse bool
}

func unknownTruth() truthSet {
	return truthSet{canTrue: true, canFalse: true}
}

func (t truthSet) negate() truthSet {
	return truthSet{canTrue: t.canFalse, canFalse: t.canTrue}
}

func andTruth(a, b truthSet) truthSet {
	return truthSet{canTrue: a.canTrue && b.canTrue, canFalse: a.canFalse || b.canFalse}
}

func orTruth(a, b truthSet) truthSet {
	return truthSet{canTrue: a.canTrue || b.canTrue, canFalse: a.canFalse && b.canFalse}
}

func (c *checker) truthOnWindows(expr ast.Expr) truthSet {
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.UnaryExpr:
		if typed != nil && typed.Op == token.NOT {
			return c.truthOnWindows(typed.X).negate()
		}
	case *ast.BinaryExpr:
		if typed == nil {
			break
		}
		switch typed.Op {
		case token.LAND:
			return andTruth(c.truthOnWindows(typed.X), c.truthOnWindows(typed.Y))
		case token.LOR:
			return orTruth(c.truthOnWindows(typed.X), c.truthOnWindows(typed.Y))
		case token.EQL, token.NEQ:
			if truth, ok := c.goosComparison(typed); ok {
				return truth
			}
		}
	}
	return unknownTruth()
}

func (c *checker) goosComparison(bin *ast.BinaryExpr) (truthSet, bool) {
	if bin == nil {
		return truthSet{}, false
	}
	left, right := unwrapParens(bin.X), unwrapParens(bin.Y)
	value := ""
	ok := false
	switch {
	case c.isRuntimeGOOS(left):
		value, ok = c.staticString(right)
	case c.isRuntimeGOOS(right):
		value, ok = c.staticString(left)
	default:
		return truthSet{}, false
	}
	if !ok {
		return truthSet{}, false
	}
	truth := truthSet{canFalse: true}
	if value == "windows" {
		truth = truthSet{canTrue: true}
	}
	if bin.Op == token.NEQ {
		truth = truth.negate()
	}
	return truth, true
}

func (c *checker) isRuntimeGOOS(expr ast.Expr) bool {
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil || typed.Sel.Name != "GOOS" {
			return false
		}
		if c.pass != nil && c.pass.TypesInfo != nil {
			if obj := c.pass.TypesInfo.Uses[typed.Sel]; obj != nil && obj.Pkg() != nil {
				return obj.Pkg().Path() == "runtime"
			}
		}
		if id, ok := typed.X.(*ast.Ident); ok && id != nil {
			return id.Name == "runtime"
		}
	case *ast.Ident:
		if typed == nil || typed.Name != "GOOS" {
			return false
		}
		if c.pass != nil && c.pass.TypesInfo != nil {
			if obj := c.pass.TypesInfo.Uses[typed]; obj != nil && obj.Pkg() != nil {
				return obj.Pkg().Path() == "runtime"
			}
		}
	}
	return false
}

type walkState struct {
	nonWindows bool
}

func (c *checker) stateFromAncestors(stack []ast.Node) walkState {
	var state walkState
	for i, node := range stack {
		switch typed := node.(type) {
		case *ast.IfStmt:
			c.applyIfBranch(&state, typed, nextNode(stack, i))
		case *ast.BinaryExpr:
			c.applyShortCircuit(&state, typed, nextNode(stack, i))
		case *ast.CaseClause:
			next := nextNode(stack, i)
			if next != nil && isCaseClauseBodyNode(typed, next) {
				if sw := nearestValueSwitch(stack[:i]); sw != nil && c.caseOnlyNonWindows(sw, typed) {
					state.nonWindows = true
				}
			}
		case *ast.BlockStmt:
			if next := nextNode(stack, i); next != nil && c.blockStatementOnlyNonWindows(typed, next) {
				state.nonWindows = true
			}
		}
	}
	return state
}

func nextNode(stack []ast.Node, index int) ast.Node {
	if index+1 >= len(stack) {
		return nil
	}
	return stack[index+1]
}

func isCaseClauseBodyNode(clause *ast.CaseClause, child ast.Node) bool {
	if clause == nil || child == nil {
		return false
	}
	for _, stmt := range clause.Body {
		if ast.Node(stmt) == child {
			return true
		}
	}
	return false
}

func (c *checker) applyIfBranch(state *walkState, stmt *ast.IfStmt, next ast.Node) {
	if state == nil || stmt == nil || next == nil {
		return
	}
	truth := c.truthOnWindows(stmt.Cond)
	if next == ast.Node(stmt.Body) {
		if !truth.canTrue {
			state.nonWindows = true
		}
		return
	}
	if stmt.Else != nil && next == ast.Node(stmt.Else) && !truth.canFalse {
		state.nonWindows = true
	}
}

func (c *checker) applyShortCircuit(state *walkState, expr *ast.BinaryExpr, next ast.Node) {
	if state == nil || expr == nil || next == nil || next != ast.Node(expr.Y) {
		return
	}
	truth := c.truthOnWindows(expr.X)
	switch expr.Op {
	case token.LAND:
		if !truth.canTrue {
			state.nonWindows = true
		}
	case token.LOR:
		if !truth.canFalse {
			state.nonWindows = true
		}
	}
}

func (c *checker) blockStatementOnlyNonWindows(block *ast.BlockStmt, child ast.Node) bool {
	if block == nil || child == nil {
		return false
	}
	index := -1
	for i, stmt := range block.List {
		if ast.Node(stmt) == child {
			index = i
			break
		}
	}
	if index <= 0 {
		return false
	}
	for _, stmt := range block.List[:index] {
		ifStmt, ok := stmt.(*ast.IfStmt)
		if !ok || ifStmt == nil {
			continue
		}
		truth := c.truthOnWindows(ifStmt.Cond)
		if c.blockAlwaysExits(ifStmt.Body) && !truth.canFalse {
			return true
		}
		if !c.blockAlwaysExits(ifStmt.Body) && ifStmt.Else != nil && c.stmtAlwaysExits(ifStmt.Else) && !truth.canTrue {
			return true
		}
	}
	return false
}

func (c *checker) stmtAlwaysExits(stmt ast.Stmt) bool {
	switch typed := stmt.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BlockStmt:
		return c.blockAlwaysExits(typed)
	case *ast.IfStmt:
		return typed != nil && c.blockAlwaysExits(typed.Body) && typed.Else != nil && c.stmtAlwaysExits(typed.Else)
	case *ast.ExprStmt:
		return typed != nil && c.exprAlwaysExits(typed.X)
	case *ast.LabeledStmt:
		return typed != nil && c.stmtAlwaysExits(typed.Stmt)
	}
	return false
}

func (c *checker) blockAlwaysExits(block *ast.BlockStmt) bool {
	if block == nil {
		return false
	}
	for _, stmt := range block.List {
		if c.stmtAlwaysExits(stmt) {
			return true
		}
	}
	return false
}

func (c *checker) exprAlwaysExits(expr ast.Expr) bool {
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil {
		return false
	}
	if c.isBuiltinCall(call, "panic") {
		return true
	}
	fn := c.calleeFunc(call)
	if fn == nil {
		return false
	}
	pkgPath := ""
	if fn.Pkg() != nil {
		pkgPath = fn.Pkg().Path()
	}
	switch pkgPath {
	case "os":
		return fn.Name() == "Exit"
	case "runtime":
		return fn.Name() == "Goexit"
	case "testing":
		switch fn.Name() {
		case "Skip", "Skipf", "SkipNow", "FailNow", "Fatal", "Fatalf":
			return true
		}
	}
	return false
}

func (c *checker) isBuiltinCall(call *ast.CallExpr, name string) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return false
	}
	if id, ok := unwrapParens(call.Fun).(*ast.Ident); ok && id != nil {
		builtin, ok := c.pass.TypesInfo.Uses[id].(*types.Builtin)
		return ok && builtin.Name() == name
	}
	return false
}

func nearestValueSwitch(ancestors []ast.Node) *ast.SwitchStmt {
	for i := len(ancestors) - 1; i >= 0; i-- {
		switch typed := ancestors[i].(type) {
		case *ast.SwitchStmt:
			return typed
		case *ast.TypeSwitchStmt:
			return nil
		}
	}
	return nil
}

func switchClauses(sw *ast.SwitchStmt) []*ast.CaseClause {
	if sw == nil || sw.Body == nil {
		return nil
	}
	clauses := make([]*ast.CaseClause, 0, len(sw.Body.List))
	for _, stmt := range sw.Body.List {
		if clause, ok := stmt.(*ast.CaseClause); ok && clause != nil {
			clauses = append(clauses, clause)
		}
	}
	return clauses
}

func (c *checker) caseOnlyNonWindows(sw *ast.SwitchStmt, clause *ast.CaseClause) bool {
	if sw == nil || clause == nil || switchHasFallthrough(sw) {
		return false
	}
	if sw.Tag != nil {
		if !c.isRuntimeGOOS(sw.Tag) {
			return false
		}
		return c.taggedGoosCaseOnlyNonWindows(sw, clause)
	}
	return c.taglessGoosCaseOnlyNonWindows(sw, clause)
}

func switchHasFallthrough(sw *ast.SwitchStmt) bool {
	for _, clause := range switchClauses(sw) {
		for _, stmt := range clause.Body {
			if branch, ok := stmt.(*ast.BranchStmt); ok && branch != nil && branch.Tok == token.FALLTHROUGH {
				return true
			}
		}
	}
	return false
}

func (c *checker) taggedGoosCaseOnlyNonWindows(sw *ast.SwitchStmt, target *ast.CaseClause) bool {
	hasWindowsCase := false
	for _, clause := range switchClauses(sw) {
		if c.taggedClauseMatchesWindows(clause) {
			hasWindowsCase = true
		}
	}
	if target == nil {
		return false
	}
	if len(target.List) == 0 {
		return hasWindowsCase
	}
	allStatic := true
	for _, expr := range target.List {
		value, ok := c.staticString(expr)
		if !ok {
			allStatic = false
			continue
		}
		if value == "windows" {
			return false
		}
	}
	return allStatic
}

func (c *checker) taggedClauseMatchesWindows(clause *ast.CaseClause) bool {
	if clause == nil {
		return false
	}
	for _, expr := range clause.List {
		if value, ok := c.staticString(expr); ok && value == "windows" {
			return true
		}
	}
	return false
}

func (c *checker) taglessGoosCaseOnlyNonWindows(sw *ast.SwitchStmt, target *ast.CaseClause) bool {
	if target == nil {
		return false
	}
	if len(target.List) > 0 {
		return !c.caseClauseTruthOnWindows(target).canTrue
	}
	combined := truthSet{canFalse: true}
	hasCase := false
	for _, clause := range switchClauses(sw) {
		if len(clause.List) == 0 {
			continue
		}
		truth := c.caseClauseTruthOnWindows(clause)
		if !hasCase {
			combined = truth
			hasCase = true
		} else {
			combined = orTruth(combined, truth)
		}
	}
	return hasCase && !combined.canFalse
}

func (c *checker) caseClauseTruthOnWindows(clause *ast.CaseClause) truthSet {
	truth := truthSet{canFalse: true}
	if clause == nil {
		return truth
	}
	for _, expr := range clause.List {
		truth = orTruth(truth, c.truthOnWindows(expr))
	}
	return truth
}
