package file_url_windows_drive

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path"
	"strings"

	"golang.org/x/tools/go/analysis"
)

type varFacts map[types.Object]string

func cloneFacts(facts varFacts) varFacts {
	out := make(varFacts, len(facts))
	for obj, value := range facts {
		out[obj] = value
	}
	return out
}

func intersectFacts(a, b varFacts) varFacts {
	out := make(varFacts)
	for obj, value := range a {
		if other, ok := b[obj]; ok && other == value {
			out[obj] = value
		}
	}
	return out
}

func unparen(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok || paren == nil {
			return expr
		}
		expr = paren.X
	}
}

func identObject(pass *analysis.Pass, ident *ast.Ident) types.Object {
	if pass == nil || pass.TypesInfo == nil || ident == nil {
		return nil
	}
	if obj := pass.TypesInfo.Defs[ident]; obj != nil {
		return obj
	}
	return pass.TypesInfo.Uses[ident]
}

func (c *checker) identObject(ident *ast.Ident) types.Object {
	if c == nil {
		return nil
	}
	return identObject(c.pass, ident)
}

func (c *checker) selectionObject(expr *ast.SelectorExpr) types.Object {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil || expr.Sel == nil {
		return nil
	}
	if selection := c.pass.TypesInfo.Selections[expr]; selection != nil {
		return selection.Obj()
	}
	return c.pass.TypesInfo.Uses[expr.Sel]
}

func assignedObject(pass *analysis.Pass, expr ast.Expr) types.Object {
	expr = unparen(expr)
	if expr == nil || pass == nil || pass.TypesInfo == nil {
		return nil
	}
	switch e := expr.(type) {
	case *ast.Ident:
		return identObject(pass, e)
	case *ast.SelectorExpr:
		if selection := pass.TypesInfo.Selections[e]; selection != nil {
			return selection.Obj()
		}
		return pass.TypesInfo.Uses[e.Sel]
	case *ast.IndexExpr:
		return assignedObject(pass, e.X)
	case *ast.StarExpr:
		return assignedObject(pass, e.X)
	default:
		return nil
	}
}

func (c *checker) assignedObject(expr ast.Expr) types.Object {
	if c == nil {
		return nil
	}
	return assignedObject(c.pass, expr)
}

func constantStringValue(pass *analysis.Pass, expr ast.Expr) (string, bool) {
	if pass == nil || pass.TypesInfo == nil || expr == nil {
		return "", false
	}
	tv, ok := pass.TypesInfo.Types[unparen(expr)]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

func (c *checker) exprType(expr ast.Expr) types.Type {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return nil
	}
	if tv, ok := c.pass.TypesInfo.Types[unparen(expr)]; ok {
		return tv.Type
	}
	return nil
}

func (c *checker) evalString(expr ast.Expr, facts varFacts) (string, bool) {
	expr = unparen(expr)
	if expr == nil {
		return "", false
	}
	if c.pass != nil && c.pass.TypesInfo != nil {
		if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
			return constant.StringVal(tv.Value), true
		}
	}
	switch e := expr.(type) {
	case *ast.Ident:
		if obj := c.identObject(e); obj != nil {
			if value, ok := facts[obj]; ok {
				return value, true
			}
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			left, leftOK := c.evalString(e.X, facts)
			right, rightOK := c.evalString(e.Y, facts)
			if leftOK && rightOK {
				return left + right, true
			}
		}
	}
	return "", false
}

func (c *checker) exprKey(expr ast.Expr) string {
	var builder strings.Builder
	c.writeExprKey(&builder, expr)
	return builder.String()
}

func (c *checker) writeExprKey(builder *strings.Builder, expr ast.Expr) {
	expr = unparen(expr)
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.Ident:
		c.writeIdentKey(builder, e)
	case *ast.SelectorExpr:
		c.writeSelectorKey(builder, e)
	case *ast.CallExpr:
		c.writeCallKey(builder, e)
	case *ast.BinaryExpr:
		c.writeBinaryKey(builder, e)
	case *ast.UnaryExpr:
		builder.WriteString(e.Op.String())
		c.writeExprKey(builder, e.X)
	default:
		c.writeCompoundExprKey(builder, expr)
	}
}

func (c *checker) writeIdentKey(builder *strings.Builder, ident *ast.Ident) {
	if obj := c.identObject(ident); obj != nil {
		fmt.Fprintf(builder, "obj:%p", obj)
		return
	}
	builder.WriteString(ident.Name)
}

func (c *checker) writeSelectorKey(builder *strings.Builder, expr *ast.SelectorExpr) {
	if obj := c.selectionObject(expr); obj != nil {
		fmt.Fprintf(builder, "sel:%p:", obj)
		c.writeExprKey(builder, expr.X)
		return
	}
	c.writeExprKey(builder, expr.X)
	builder.WriteByte('.')
	builder.WriteString(expr.Sel.Name)
}

func (c *checker) writeCallKey(builder *strings.Builder, call *ast.CallExpr) {
	fmt.Fprintf(builder, "call@%d:", call.Pos())
	c.writeExprKey(builder, call.Fun)
	builder.WriteByte('(')
	for i, arg := range call.Args {
		if i > 0 {
			builder.WriteByte(',')
		}
		c.writeExprKey(builder, arg)
	}
	if call.Ellipsis != token.NoPos {
		builder.WriteString("...")
	}
	builder.WriteByte(')')
}

func (c *checker) writeBinaryKey(builder *strings.Builder, expr *ast.BinaryExpr) {
	c.writeExprKey(builder, expr.X)
	builder.WriteString(expr.Op.String())
	c.writeExprKey(builder, expr.Y)
}

func (c *checker) writeCompoundExprKey(builder *strings.Builder, expr ast.Expr) {
	switch e := expr.(type) {
	case *ast.IndexExpr:
		c.writeExprKey(builder, e.X)
		builder.WriteByte('[')
		c.writeExprKey(builder, e.Index)
		builder.WriteByte(']')
	case *ast.SliceExpr:
		c.writeExprKey(builder, e.X)
		builder.WriteByte('[')
		if e.Low != nil {
			c.writeExprKey(builder, e.Low)
		}
		builder.WriteByte(':')
		if e.High != nil {
			c.writeExprKey(builder, e.High)
		}
		if e.Slice3 {
			builder.WriteByte(':')
			if e.Max != nil {
				c.writeExprKey(builder, e.Max)
			}
		}
		builder.WriteByte(']')
	case *ast.StarExpr:
		builder.WriteByte('*')
		c.writeExprKey(builder, e.X)
	case *ast.TypeAssertExpr:
		c.writeExprKey(builder, e.X)
		builder.WriteString(".(")
		if e.Type != nil {
			builder.WriteString(types.ExprString(e.Type))
		}
		builder.WriteByte(')')
	case *ast.CompositeLit:
		if e.Type != nil {
			builder.WriteString(types.ExprString(e.Type))
		}
		builder.WriteByte('{')
		for i, elt := range e.Elts {
			if i > 0 {
				builder.WriteByte(',')
			}
			c.writeExprKey(builder, elt)
		}
		builder.WriteByte('}')
	case *ast.KeyValueExpr:
		c.writeExprKey(builder, e.Key)
		builder.WriteByte(':')
		c.writeExprKey(builder, e.Value)
	default:
		builder.WriteString(types.ExprString(expr))
	}
}

func (c *checker) exprDeps(expr ast.Expr) map[types.Object]bool {
	deps := make(map[types.Object]bool)
	ast.Inspect(expr, func(node ast.Node) bool {
		ident, ok := node.(*ast.Ident)
		if !ok || ident == nil {
			return true
		}
		if obj := c.identObject(ident); obj != nil {
			deps[obj] = true
		}
		return true
	})
	return deps
}

func (c *checker) calledFunc(call *ast.CallExpr) *types.Func {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return nil
	}
	switch fun := unparen(call.Fun).(type) {
	case *ast.Ident:
		fn, _ := c.pass.TypesInfo.Uses[fun].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if selection := c.pass.TypesInfo.Selections[fun]; selection != nil {
			fn, _ := selection.Obj().(*types.Func)
			return fn
		}
		fn, _ := c.pass.TypesInfo.Uses[fun.Sel].(*types.Func)
		return fn
	default:
		return nil
	}
}

func (c *checker) isPkgFunc(call *ast.CallExpr, pkgPath, name string) bool {
	fn := c.calledFunc(call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == pkgPath && fn.Name() == name
}

func (c *checker) isStringsHasPrefixCall(call *ast.CallExpr) bool {
	return c.isPkgFunc(call, "strings", "HasPrefix")
}

func (c *checker) isFilepathNormalizeCall(call *ast.CallExpr) bool {
	fn := c.calledFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "path/filepath" {
		return false
	}
	return fn.Name() == "ToSlash" || fn.Name() == "Clean"
}

func (c *checker) isJoinCall(call *ast.CallExpr) bool {
	fn := c.calledFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Name() != "Join" {
		return false
	}
	path := fn.Pkg().Path()
	return path == "path/filepath" || path == "path"
}

type part struct {
	known         bool
	value         string
	safeFromDrive bool
}

func (c *checker) concatParts(expr ast.Expr, state flowState) []part {
	var parts []part
	c.appendConcatParts(expr, state, &parts)
	return mergeKnownParts(parts)
}

func (c *checker) appendConcatParts(expr ast.Expr, state flowState, parts *[]part) {
	expr = unparen(expr)
	if expr == nil {
		return
	}
	if bin, ok := expr.(*ast.BinaryExpr); ok && bin.Op == token.ADD {
		c.appendConcatParts(bin.X, state, parts)
		c.appendConcatParts(bin.Y, state, parts)
		return
	}
	if value, ok := c.evalString(expr, state.facts); ok {
		*parts = append(*parts, part{known: true, value: value})
		return
	}
	*parts = append(*parts, part{safeFromDrive: c.driveSafeExpr(expr, state)})
}

func mergeKnownParts(parts []part) []part {
	out := make([]part, 0, len(parts))
	for _, current := range parts {
		if current.known {
			if current.value == "" {
				continue
			}
			if len(out) > 0 && out[len(out)-1].known {
				out[len(out)-1].value += current.value
				continue
			}
		}
		out = append(out, current)
	}
	return out
}

func hasFileURLRisk(parts []part) bool {
	parts = mergeKnownParts(parts)
	for i, current := range parts {
		if !current.known {
			continue
		}
		offset := 0
		for {
			idx := strings.Index(current.value[offset:], "file://")
			if idx < 0 {
				break
			}
			start := offset + idx + len("file://")
			rest := current.value[start:]
			if rest == "" {
				if startsDriveRisk(parts[i+1:]) {
					return true
				}
			} else if rest[0] != '/' && driveRiskInText(rest, parts[i+1:]) {
				return true
			}
			offset = start
		}
	}
	return false
}

func driveRiskInText(rest string, following []part) bool {
	if startsDrivePrefix(rest) {
		return true
	}
	if len(rest) != 1 || !isASCIIAlpha(rest[0]) || len(following) == 0 {
		return false
	}
	next := following[0]
	return !next.known && !next.safeFromDrive
}

func startsDriveRisk(parts []part) bool {
	parts = mergeKnownParts(parts)
	if len(parts) == 0 {
		return false
	}
	first := parts[0]
	if !first.known {
		return !first.safeFromDrive
	}
	if first.value[0] == '/' {
		return false
	}
	if startsDrivePrefix(first.value) {
		return true
	}
	if len(first.value) != 1 || !isASCIIAlpha(first.value[0]) || len(parts) == 1 {
		return false
	}
	next := parts[1]
	return !next.known && !next.safeFromDrive
}

func startsDrivePrefix(value string) bool {
	return len(value) >= 2 && isASCIIAlpha(value[0]) && value[1] == ':'
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func (c *checker) driveSafeExpr(expr ast.Expr, state flowState) bool {
	expr = unparen(expr)
	if expr == nil {
		return false
	}
	if value, ok := c.evalString(expr, state.facts); ok {
		return constantDriveSafe(value)
	}
	if _, ok := state.guards[c.exprKey(expr)]; ok {
		return true
	}
	if c.slashRootedExpr(expr, state) {
		return true
	}
	if call, ok := expr.(*ast.CallExpr); ok {
		if c.isFilepathNormalizeCall(call) && len(call.Args) == 1 {
			return c.driveSafeExpr(call.Args[0], state)
		}
		if c.isJoinCall(call) {
			return c.joinDriveSafe(call.Args, state)
		}
	}
	if bin, ok := expr.(*ast.BinaryExpr); ok && bin.Op == token.ADD {
		parts := c.concatParts(bin, state)
		if len(parts) == 0 {
			return false
		}
		if len(parts) == 1 && parts[0].known {
			return constantDriveSafe(parts[0].value)
		}
		return !startsDriveRisk(parts)
	}
	return false
}

func (c *checker) slashRootedExpr(expr ast.Expr, state flowState) bool {
	expr = unparen(expr)
	if expr == nil {
		return false
	}
	if value, ok := c.evalString(expr, state.facts); ok {
		return strings.HasPrefix(value, "/")
	}
	if _, ok := state.rooted[c.exprKey(expr)]; ok {
		return true
	}
	if call, ok := expr.(*ast.CallExpr); ok {
		if c.isFilepathNormalizeCall(call) && len(call.Args) == 1 {
			return c.slashRootedExpr(call.Args[0], state)
		}
		if c.isJoinCall(call) {
			return c.joinDriveSafe(call.Args, state)
		}
		if c.isFmtSprintfCall(call) {
			return c.fmtSprintfRooted(call, state)
		}
		if c.isFmtSprintCall(call) {
			return c.fmtSprintRooted(call, state)
		}
		if fn := c.calledFunc(call); fn != nil && c.summaries[funcOrigin(fn)] {
			return true
		}
	}
	if bin, ok := expr.(*ast.BinaryExpr); ok && bin.Op == token.ADD {
		return c.concatSlashRooted(bin, state)
	}
	return false
}

func (c *checker) concatSlashRooted(expr ast.Expr, state flowState) bool {
	var leaves []ast.Expr
	c.collectConcatLeaves(expr, &leaves)
	for _, leaf := range leaves {
		if value, ok := c.evalString(leaf, state.facts); ok {
			if value == "" {
				continue
			}
			return strings.HasPrefix(value, "/")
		}
		return c.slashRootedExpr(leaf, state)
	}
	return false
}

func (c *checker) isFmtSprintfCall(call *ast.CallExpr) bool {
	fn := c.calledFunc(call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" && fn.Name() == "Sprintf"
}

func (c *checker) isFmtSprintCall(call *ast.CallExpr) bool {
	fn := c.calledFunc(call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" && fn.Name() == "Sprint"
}

func (c *checker) fmtSprintfRooted(call *ast.CallExpr, state flowState) bool {
	if len(call.Args) == 0 {
		return false
	}
	format, ok := c.evalString(call.Args[0], state.facts)
	if !ok {
		return false
	}
	segments := parseFormat(format)
	if len(segments) == 0 {
		return false
	}
	first := segments[0]
	if !first.isVerb {
		return strings.HasPrefix(first.literal, "/")
	}
	if first.verb != 's' && first.verb != 'v' {
		return false
	}
	resolved := c.resolveFmtArgs(call, 1, state)
	if first.arg < 0 || first.arg >= len(resolved.args) {
		return false
	}
	arg := resolved.args[first.arg]
	typ := c.exprType(arg)
	if c.hasFormatterMethod(typ) || hasStringResultMethod(typ, "Error") || hasStringResultMethod(typ, "String") {
		return false
	}
	return c.slashRootedExpr(arg, state)
}

func (c *checker) fmtSprintRooted(call *ast.CallExpr, state flowState) bool {
	resolved := c.resolveFmtArgs(call, 0, state)
	if len(resolved.args) == 0 {
		return false
	}
	first := resolved.args[0]
	typ := c.exprType(first)
	if c.hasFormatterMethod(typ) || hasStringResultMethod(typ, "Error") || hasStringResultMethod(typ, "String") {
		return false
	}
	return c.slashRootedExpr(first, state)
}

func (c *checker) joinDriveSafe(args []ast.Expr, state flowState) bool {
	allKnown := true
	values := make([]string, 0, len(args))
	var firstNonEmpty ast.Expr
	firstKnown := false
	firstValue := ""
	for _, arg := range args {
		if value, ok := c.evalString(arg, state.facts); ok {
			values = append(values, value)
			if firstNonEmpty == nil && value != "" {
				firstNonEmpty = arg
				firstKnown = true
				firstValue = value
			}
			continue
		}
		allKnown = false
		if firstNonEmpty == nil {
			firstNonEmpty = arg
		}
	}
	if allKnown {
		if len(values) == 0 {
			return false
		}
		return constantDriveSafe(path.Join(values...))
	}
	if firstNonEmpty == nil {
		return false
	}
	if firstKnown {
		return strings.HasPrefix(firstValue, "/")
	}
	return c.slashRootedExpr(firstNonEmpty, state)
}

func constantDriveSafe(value string) bool {
	if value == "" {
		return false
	}
	if value[0] == '/' {
		return true
	}
	if startsDrivePrefix(value) {
		return false
	}
	return len(value) != 1 || !isASCIIAlpha(value[0])
}

func (c *checker) isStringLikeTypeForVerb(verb rune, typ types.Type) bool {
	if typ == nil {
		return true
	}
	typ = types.Unalias(typ)
	if verb == 's' && isByteSequenceType(typ) {
		return true
	}
	if basic, ok := typ.Underlying().(*types.Basic); ok {
		return basic.Info()&types.IsString != 0
	}
	if _, ok := typ.Underlying().(*types.Interface); ok {
		return true
	}
	return hasStringResultMethod(typ, "String") || hasStringResultMethod(typ, "Error")
}

func isByteSequenceType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	switch t := types.Unalias(typ).Underlying().(type) {
	case *types.Slice:
		return isUint8Kind(t.Elem())
	case *types.Array:
		return isUint8Kind(t.Elem())
	default:
		return false
	}
}

func isUint8Kind(typ types.Type) bool {
	if typ == nil {
		return false
	}
	basic, ok := types.Unalias(typ).Underlying().(*types.Basic)
	return ok && basic.Kind() == types.Uint8
}

func hasStringResultMethod(typ types.Type, name string) bool {
	if typ == nil {
		return false
	}
	obj, _, _ := types.LookupFieldOrMethod(types.Unalias(typ), false, nil, name)
	fn, ok := obj.(*types.Func)
	if !ok || fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Params().Len() != 0 || sig.Results().Len() != 1 {
		return false
	}
	basic, ok := types.Unalias(sig.Results().At(0).Type()).(*types.Basic)
	return ok && basic.Info()&types.IsString != 0
}

func (c *checker) hasFormatterMethod(typ types.Type) bool {
	if typ == nil {
		return false
	}
	obj, _, _ := types.LookupFieldOrMethod(types.Unalias(typ), false, nil, "Format")
	fn, ok := obj.(*types.Func)
	if !ok || fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Params().Len() != 2 || sig.Results().Len() != 0 {
		return false
	}
	stateType := types.Unalias(sig.Params().At(0).Type())
	named, ok := stateType.(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "fmt" || named.Obj().Name() != "State" {
		return false
	}
	verbType, ok := types.Unalias(sig.Params().At(1).Type()).Underlying().(*types.Basic)
	return ok && verbType.Kind() == types.Int32
}

func funcOrigin(fn *types.Func) *types.Func {
	if fn == nil {
		return nil
	}
	if origin := fn.Origin(); origin != nil {
		return origin
	}
	return fn
}

func (c *checker) collectConcatLeaves(expr ast.Expr, leaves *[]ast.Expr) {
	expr = unparen(expr)
	if bin, ok := expr.(*ast.BinaryExpr); ok && bin.Op == token.ADD {
		c.collectConcatLeaves(bin.X, leaves)
		c.collectConcatLeaves(bin.Y, leaves)
		return
	}
	*leaves = append(*leaves, expr)
}

func (c *checker) isTerminatingExpr(expr ast.Expr) bool {
	call, ok := unparen(expr).(*ast.CallExpr)
	if !ok || call == nil {
		return false
	}
	if ident, ok := unparen(call.Fun).(*ast.Ident); ok && c.pass != nil && c.pass.TypesInfo != nil {
		if builtin, ok := c.pass.TypesInfo.Uses[ident].(*types.Builtin); ok && builtin != nil && builtin.Name() == "panic" {
			return true
		}
	}
	fn := c.calledFunc(call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	switch fn.Pkg().Path() {
	case "os":
		return fn.Name() == "Exit"
	case "runtime":
		return fn.Name() == "Goexit"
	case "log":
		switch fn.Name() {
		case "Fatal", "Fatalf", "Fatalln":
			return true
		}
	case "testing":
		switch fn.Name() {
		case "Fatal", "Fatalf", "FailNow", "Skip", "Skipf", "SkipNow":
			return true
		}
	}
	return false
}
