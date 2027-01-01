package test_windows_slash_assert

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

type localBinding struct {
	expr     ast.Expr
	assigned bool
	mutable  bool
}

type localCollector struct {
	info     *types.Info
	pkg      *types.Package
	bindings map[types.Object]*localBinding
}

func collectLocalBindings(pass *analysis.Pass, file *ast.File) map[types.Object]*localBinding {
	bindings := make(map[types.Object]*localBinding)
	if pass == nil || pass.TypesInfo == nil || file == nil {
		return bindings
	}
	collector := &localCollector{
		info:     pass.TypesInfo,
		pkg:      pass.Pkg,
		bindings: bindings,
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.ValueSpec:
			collector.recordValueSpec(typed)
		case *ast.AssignStmt:
			collector.recordAssign(typed)
		case *ast.RangeStmt:
			if typed != nil && typed.Tok != token.DEFINE {
				collector.markMutable(typed.Key)
				collector.markMutable(typed.Value)
			}
		case *ast.IncDecStmt:
			if typed != nil {
				collector.markMutable(typed.X)
			}
		case *ast.UnaryExpr:
			if typed != nil && typed.Op == token.AND {
				collector.markMutable(typed.X)
			}
		}
		return true
	})
	return bindings
}

func (c *localCollector) binding(obj types.Object) *localBinding {
	if c == nil || obj == nil {
		return nil
	}
	binding := c.bindings[obj]
	if binding == nil {
		binding = &localBinding{}
		c.bindings[obj] = binding
	}
	return binding
}

func (c *localCollector) isLocalVar(obj types.Object) bool {
	if c == nil || obj == nil || c.pkg == nil {
		return false
	}
	variable, ok := obj.(*types.Var)
	if !ok || variable == nil || variable.Pkg() == nil || variable.Pkg() != c.pkg {
		return false
	}
	return variable.Parent() != nil && variable.Parent() != variable.Pkg().Scope()
}

func (c *localCollector) recordValueSpec(spec *ast.ValueSpec) {
	if c == nil || c.info == nil || spec == nil {
		return
	}
	for index, name := range spec.Names {
		if name == nil {
			continue
		}
		obj := c.info.Defs[name]
		if !c.isLocalVar(obj) {
			continue
		}
		binding := c.binding(obj)
		switch {
		case len(spec.Values) == len(spec.Names):
			if binding.expr == nil && !binding.mutable {
				binding.expr = spec.Values[index]
				binding.assigned = true
			} else {
				binding.mutable = true
			}
		case index == 0 && len(spec.Values) == 1 && len(spec.Names) > 1 && isJSONMarshalCallWithInfo(c.info, spec.Values[0]):
			if binding.expr == nil && !binding.mutable {
				binding.expr = spec.Values[0]
				binding.assigned = true
			} else {
				binding.mutable = true
			}
		}
	}
}

func (c *localCollector) recordAssign(stmt *ast.AssignStmt) {
	if c == nil || c.info == nil || stmt == nil {
		return
	}
	if stmt.Tok == token.DEFINE {
		c.recordDefine(stmt)
		return
	}
	for index, lhs := range stmt.Lhs {
		ident, ok := unwrapParens(lhs).(*ast.Ident)
		if !ok || ident == nil {
			c.markMutable(lhs)
			continue
		}
		obj := c.info.Uses[ident]
		if obj == nil || !c.isLocalVar(obj) {
			continue
		}
		binding := c.binding(obj)
		if stmt.Tok == token.ASSIGN && len(stmt.Lhs) == len(stmt.Rhs) && !binding.assigned && !binding.mutable && binding.expr == nil {
			binding.expr = stmt.Rhs[index]
			binding.assigned = true
			continue
		}
		binding.mutable = true
	}
}

func (c *localCollector) recordDefine(stmt *ast.AssignStmt) {
	if len(stmt.Lhs) == len(stmt.Rhs) {
		for index, lhs := range stmt.Lhs {
			c.recordDefineOne(lhs, stmt.Rhs[index])
		}
		return
	}
	if len(stmt.Rhs) == 1 && len(stmt.Lhs) > 1 && isJSONMarshalCallWithInfo(c.info, stmt.Rhs[0]) {
		for index, lhs := range stmt.Lhs {
			var expr ast.Expr
			if index == 0 {
				expr = stmt.Rhs[0]
			}
			c.recordDefineOne(lhs, expr)
		}
		return
	}
	for _, lhs := range stmt.Lhs {
		c.recordDefineOne(lhs, nil)
	}
}

func (c *localCollector) recordDefineOne(lhs, rhs ast.Expr) {
	ident, ok := unwrapParens(lhs).(*ast.Ident)
	if !ok || ident == nil {
		c.markMutable(lhs)
		return
	}
	if obj := c.info.Defs[ident]; obj != nil {
		if !c.isLocalVar(obj) {
			return
		}
		binding := c.binding(obj)
		if rhs != nil && binding.expr == nil && !binding.mutable {
			binding.expr = rhs
			binding.assigned = true
		}
		return
	}
	if obj := c.info.Uses[ident]; obj != nil {
		c.markMutableObject(obj)
	}
}

func (c *localCollector) markMutable(expr ast.Expr) {
	if c == nil || c.info == nil || expr == nil {
		return
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed == nil {
			return
		}
		obj := c.info.Uses[typed]
		if obj == nil {
			obj = c.info.Defs[typed]
		}
		c.markMutableObject(obj)
	case *ast.SelectorExpr:
		if typed != nil {
			c.markMutable(typed.X)
		}
	case *ast.IndexExpr:
		if typed != nil {
			c.markMutable(typed.X)
		}
	case *ast.SliceExpr:
		if typed != nil {
			c.markMutable(typed.X)
		}
	case *ast.StarExpr:
		if typed != nil {
			c.markMutable(typed.X)
		}
	}
}

func (c *localCollector) markMutableObject(obj types.Object) {
	if c == nil || !c.isLocalVar(obj) {
		return
	}
	binding := c.binding(obj)
	binding.mutable = true
}

func (c *checker) resolveLocalExpr(expr ast.Expr) (ast.Expr, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return nil, false
	}
	expr = unwrapParens(expr)
	ident, ok := expr.(*ast.Ident)
	if !ok || ident == nil {
		return nil, false
	}
	obj := c.pass.TypesInfo.Uses[ident]
	if obj == nil {
		obj = c.pass.TypesInfo.Defs[ident]
	}
	binding := c.locals[obj]
	if binding == nil || binding.mutable || !binding.assigned || binding.expr == nil {
		return nil, false
	}
	return binding.expr, true
}

func (c *checker) constantString(expr ast.Expr) (string, bool) {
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
	return "", false
}

type pathInfo struct {
	raw         bool
	derived     bool
	normalized  bool
	wrappedPath bool
}

func (c *checker) classifyPath(expr ast.Expr) pathInfo {
	return c.classifyPathDepth(expr, 0)
}

func (c *checker) classifyPathDepth(expr ast.Expr, depth int) pathInfo {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil || depth > 16 {
		return pathInfo{}
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if resolved, ok := c.resolveLocalExpr(typed); ok {
			return c.classifyPathDepth(resolved, depth+1)
		}
		return pathInfo{}
	case *ast.BinaryExpr:
		if typed == nil || typed.Op != token.ADD {
			return pathInfo{}
		}
		left := c.classifyPathDepth(typed.X, depth+1)
		right := c.classifyPathDepth(typed.Y, depth+1)
		return pathInfo{
			derived:     left.derived || right.derived,
			normalized:  left.normalized || right.normalized,
			wrappedPath: left.wrappedPath || right.wrappedPath,
		}
	case *ast.CallExpr:
		return c.classifyCall(typed, depth)
	default:
		return pathInfo{}
	}
}

func (c *checker) classifyCall(call *ast.CallExpr, depth int) pathInfo {
	if call == nil {
		return pathInfo{}
	}
	if c.isFilepathCall(call, "Join") || c.isTempDirCall(call) {
		return pathInfo{raw: true, derived: true}
	}
	if c.isStringConversion(call) {
		if len(call.Args) == 1 {
			return c.classifyPathDepth(call.Args[0], depth+1)
		}
		return pathInfo{}
	}
	if c.isFilepathCall(call, "ToSlash") {
		inner := pathInfo{}
		if len(call.Args) > 0 {
			inner = c.classifyPathDepth(call.Args[0], depth+1)
		}
		return pathInfo{derived: inner.derived, normalized: true, wrappedPath: inner.derived}
	}
	if c.isFilepathCall(call, "Clean") {
		inner := pathInfo{}
		if len(call.Args) > 0 {
			inner = c.classifyPathDepth(call.Args[0], depth+1)
		}
		return pathInfo{derived: inner.derived, wrappedPath: inner.derived}
	}
	if c.isPkgFunc(call, "path", "Join") {
		return pathInfo{derived: c.argumentsDerived(call, depth), normalized: true}
	}
	if c.isSlashReplaceCall(call) {
		inner := pathInfo{}
		if len(call.Args) > 0 {
			inner = c.classifyPathDepth(call.Args[0], depth+1)
		}
		return pathInfo{derived: inner.derived, normalized: true}
	}
	if c.isURLNormalizationCall(call) || c.isJSONMarshalCall(call) {
		return pathInfo{normalized: true}
	}
	if c.isFmtCall(call) {
		info := pathInfo{derived: c.argumentsDerived(call, depth)}
		for _, arg := range call.Args {
			if c.classifyPathDepth(arg, depth+1).normalized {
				info.normalized = true
				break
			}
		}
		if !info.normalized && c.isSprintfCall(call) && len(call.Args) > 0 {
			if format, ok := c.constantString(call.Args[0]); ok && strings.Contains(format, "/") {
				info.normalized = true
			}
		}
		return info
	}
	if c.isTransparentStringWrapper(call) && len(call.Args) > 0 {
		return c.classifyPathDepth(call.Args[0], depth+1)
	}
	if c.isNormalizedHelperCall(call) {
		derived := c.argumentsDerived(call, depth)
		return pathInfo{derived: derived, normalized: true, wrappedPath: derived}
	}
	return pathInfo{}
}

func (c *checker) argumentsDerived(call *ast.CallExpr, depth int) bool {
	if call == nil {
		return false
	}
	for _, arg := range call.Args {
		if c.classifyPathDepth(arg, depth+1).derived {
			return true
		}
	}
	return false
}

func (c *checker) isPkgFunc(call *ast.CallExpr, pkgPath, name string) bool {
	fn := calleeFuncWithInfo(c.pass.TypesInfo, call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == pkgPath && fn.Name() == name && isPackageFunction(fn)
}

func (c *checker) isFilepathCall(call *ast.CallExpr, name string) bool {
	return c.isPkgFunc(call, "path/filepath", name)
}

func (c *checker) isTempDirCall(call *ast.CallExpr) bool {
	fn := calleeFuncWithInfo(c.pass.TypesInfo, call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "testing" || fn.Name() != "TempDir" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() == nil || sig.Results() == nil || sig.Results().Len() != 1 {
		return false
	}
	return isStringType(sig.Results().At(0).Type())
}

func (c *checker) isSlashReplaceCall(call *ast.CallExpr) bool {
	fn := calleeFuncWithInfo(c.pass.TypesInfo, call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "strings" || !isPackageFunction(fn) {
		return false
	}
	if fn.Name() != "ReplaceAll" && fn.Name() != "Replace" {
		return false
	}
	if len(call.Args) < 3 {
		return false
	}
	oldValue, ok := c.constantString(call.Args[1])
	if !ok || oldValue != `\` {
		return false
	}
	newValue, ok := c.constantString(call.Args[2])
	if !ok || newValue != "/" {
		return false
	}
	if fn.Name() == "ReplaceAll" {
		return true
	}
	if len(call.Args) < 4 || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	tv, ok := c.pass.TypesInfo.Types[call.Args[3]]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return false
	}
	count, ok := constant.Int64Val(tv.Value)
	return ok && count == -1
}

func (c *checker) isURLNormalizationCall(call *ast.CallExpr) bool {
	fn := calleeFuncWithInfo(c.pass.TypesInfo, call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "net/url" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil {
		return false
	}
	if sig.Recv() == nil {
		switch fn.Name() {
		case "PathEscape", "QueryEscape":
			return true
		default:
			return false
		}
	}
	if !isURLType(sig.Recv().Type()) {
		return false
	}
	switch fn.Name() {
	case "String", "EscapedPath", "RequestURI", "Redacted":
		return true
	default:
		return false
	}
}

func isURLType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if ptr, ok := typ.(*types.Pointer); ok && ptr != nil {
		typ = types.Unalias(ptr.Elem())
	}
	named, ok := typ.(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Name() == "URL" && named.Obj().Pkg().Path() == "net/url"
}

func (c *checker) isJSONMarshalCall(call *ast.CallExpr) bool {
	fn := calleeFuncWithInfo(c.pass.TypesInfo, call)
	return isJSONMarshalFunc(fn)
}

func isJSONMarshalCallWithInfo(info *types.Info, expr ast.Expr) bool {
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil {
		return false
	}
	return isJSONMarshalFunc(calleeFuncWithInfo(info, call))
}

func isJSONMarshalFunc(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "encoding/json" || !isPackageFunction(fn) {
		return false
	}
	return fn.Name() == "Marshal" || fn.Name() == "MarshalIndent"
}

func (c *checker) isStringConversion(call *ast.CallExpr) bool {
	if call == nil || len(call.Args) != 1 || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	funType, ok := c.pass.TypesInfo.Types[call.Fun]
	if !ok || !funType.IsType() {
		return false
	}
	callType, ok := c.pass.TypesInfo.Types[call]
	return ok && isStringType(callType.Type)
}

func (c *checker) isFmtCall(call *ast.CallExpr) bool {
	fn := calleeFuncWithInfo(c.pass.TypesInfo, call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "fmt" || !isPackageFunction(fn) {
		return false
	}
	switch fn.Name() {
	case "Sprintf", "Sprint", "Sprintln":
		return true
	default:
		return false
	}
}

func (c *checker) isSprintfCall(call *ast.CallExpr) bool {
	fn := calleeFuncWithInfo(c.pass.TypesInfo, call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" && fn.Name() == "Sprintf" && isPackageFunction(fn)
}

func (c *checker) isTransparentStringWrapper(call *ast.CallExpr) bool {
	fn := calleeFuncWithInfo(c.pass.TypesInfo, call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "strings" || !isPackageFunction(fn) {
		return false
	}
	switch fn.Name() {
	case "Clone", "ToLower", "ToUpper", "Trim", "TrimLeft", "TrimPrefix", "TrimRight", "TrimSpace", "TrimSuffix":
		return true
	default:
		return false
	}
}

func (c *checker) isNormalizedHelperCall(call *ast.CallExpr) bool {
	fn := calleeFuncWithInfo(c.pass.TypesInfo, call)
	if fn == nil || !functionReturnsString(fn) {
		return false
	}
	if c.normalizedHelpers != nil && c.normalizedHelpers[fn] {
		return true
	}
	return isSlashNormalizingName(fn.Name())
}

func isSlashNormalizingName(name string) bool {
	lower := strings.ToLower(name)
	if strings.Contains(lower, "fromslash") {
		return false
	}
	if strings.Contains(lower, "slash") || strings.Contains(lower, "normalizepath") {
		return true
	}
	switch lower {
	case "normalizedpath", "posixpath", "portablepath", "toposixpath", "toportablepath", "unixpath":
		return true
	default:
		return false
	}
}

func functionReturnsString(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Results() == nil || sig.Results().Len() == 0 {
		return false
	}
	return isStringType(sig.Results().At(0).Type())
}

func collectNormalizedHelpers(pass *analysis.Pass) map[*types.Func]bool {
	helpers := make(map[*types.Func]bool)
	if pass == nil || pass.TypesInfo == nil {
		return helpers
	}
	helperChecker := &checker{pass: pass}
	for _, file := range pass.Files {
		if file == nil {
			continue
		}
		helperChecker.locals = collectLocalBindings(pass, file)
		for _, decl := range file.Decls {
			fnDecl, ok := decl.(*ast.FuncDecl)
			if !ok || fnDecl == nil || fnDecl.Body == nil || fnDecl.Name == nil {
				continue
			}
			fn, ok := pass.TypesInfo.Defs[fnDecl.Name].(*types.Func)
			if !ok || fn == nil || !functionReturnsString(fn) {
				continue
			}
			if helperReturnsNormalized(helperChecker, fnDecl.Body) {
				helpers[fn] = true
			}
		}
	}
	return helpers
}

func helperReturnsNormalized(c *checker, body *ast.BlockStmt) bool {
	if c == nil || body == nil {
		return false
	}
	found := false
	normalized := true
	ast.Inspect(body, func(node ast.Node) bool {
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}
		ret, ok := node.(*ast.ReturnStmt)
		if !ok || ret == nil {
			return true
		}
		found = true
		if len(ret.Results) == 0 || !c.classifyPath(ret.Results[0]).normalized {
			normalized = false
		}
		return true
	})
	return found && normalized
}
