package whole

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

type location struct {
	file string
	line int
	col  int
}

func (l location) String() string {
	if l.line > 0 {
		return fmt.Sprintf("%s:%d:%d", l.file, l.line, l.col)
	}
	return l.file
}

func (l location) less(other location) bool {
	if l.file != other.file {
		return l.file < other.file
	}
	if l.line != other.line {
		return l.line < other.line
	}
	return l.col < other.col
}

type fieldInfo struct {
	typeName  string
	fieldName string
	decl      location
	read      *location
	written   bool
	suppress  bool
}

type fileData struct {
	file *ast.File
}

type packageData struct {
	pkg      *packages.Package
	relDir   string
	internal bool
	excluded bool
	files    []fileData
}

type checker struct {
	root         string
	excludes     []string
	packages     []*packageData
	fields       map[*types.Var]*fieldInfo
	order        []*fieldInfo
	localCallees map[*types.Var]calleeBinding
	moduleFuncs  map[*types.Func]bool
	summaries    map[*types.Func]*escapeSummary
}

func newChecker(root string, excludes []string, pkgs []*packages.Package) *checker {
	c := &checker{
		root:     root,
		excludes: normalizeExcludes(excludes),
		fields:   make(map[*types.Var]*fieldInfo),
	}
	for _, pkg := range pkgs {
		if pkg == nil {
			continue
		}
		dir := packageDir(pkg)
		relDir := c.relativeDir(dir)
		pd := &packageData{
			pkg:      pkg,
			relDir:   relDir,
			internal: hasPathSegment(pkg.PkgPath, "internal") || hasPathSegment(relDir, "internal"),
			excluded: c.matchesExclude(pkg.PkgPath, relDir),
		}
		if pkg.Fset != nil && pkg.TypesInfo != nil {
			for _, file := range pkg.Syntax {
				if file == nil {
					continue
				}
				filename := pkg.Fset.PositionFor(file.Pos(), false).Filename
				if filename == "" {
					continue
				}
				if strings.HasSuffix(filepath.ToSlash(filename), "_test.go") {
					continue
				}
				pd.files = append(pd.files, fileData{file: file})
			}
		}
		c.packages = append(c.packages, pd)
	}
	return c
}

func (c *checker) collectCandidates() {
	for _, pd := range c.packages {
		if pd == nil || pd.excluded || pd.pkg == nil || pd.pkg.Fset == nil || pd.pkg.TypesInfo == nil {
			continue
		}
		for _, fd := range pd.files {
			c.collectFileFields(pd, fd)
		}
	}
}

func (c *checker) collectFileFields(pd *packageData, fd fileData) {
	ast.Inspect(fd.file, func(node ast.Node) bool {
		genDecl, ok := node.(*ast.GenDecl)
		if !ok || genDecl == nil || genDecl.Tok != token.TYPE {
			return true
		}
		c.collectTypeDecl(pd, genDecl, hasNolint(genDecl.Doc))
		return true
	})
}

func (c *checker) collectTypeDecl(pd *packageData, genDecl *ast.GenDecl, declSuppress bool) {
	for _, spec := range genDecl.Specs {
		typeSpec, ok := spec.(*ast.TypeSpec)
		if !ok || typeSpec == nil {
			continue
		}
		c.collectTypeSpecFields(pd, typeSpec, declSuppress)
	}
}

func (c *checker) collectTypeSpecFields(pd *packageData, typeSpec *ast.TypeSpec, declSuppress bool) {
	structAST, ok := typeSpec.Type.(*ast.StructType)
	if !ok || structAST == nil || structAST.Fields == nil {
		return
	}
	typeObj, ok := pd.pkg.TypesInfo.Defs[typeSpec.Name].(*types.TypeName)
	if !ok || typeObj == nil || typeObj.Type() == nil {
		return
	}
	structType := underlyingStruct(typeObj.Type())
	if structType == nil {
		return
	}
	typeExported := isExportedPackageType(pd, typeObj)
	typeSuppress := declSuppress || hasNolint(typeSpec.Doc) || hasNolint(typeSpec.Comment)
	fieldIndex := 0
	for _, astField := range structAST.Fields.List {
		fieldIndex = c.collectFieldGroup(pd, typeSpec.Name.Name, structType, astField, fieldIndex, typeExported, typeSuppress)
	}
}

func (c *checker) collectFieldGroup(
	pd *packageData,
	typeName string,
	structType *types.Struct,
	astField *ast.Field,
	fieldIndex int,
	typeExported bool,
	typeSuppress bool,
) int {
	if astField == nil {
		return fieldIndex
	}
	count := len(astField.Names)
	if count == 0 {
		count = 1
	}
	fieldSuppress := typeSuppress || hasNolint(astField.Doc) || hasNolint(astField.Comment)
	for range count {
		if fieldIndex >= structType.NumFields() {
			break
		}
		fieldVar := structType.Field(fieldIndex)
		fieldIndex++
		c.collectField(pd, typeName, fieldVar, astField, typeExported, fieldSuppress)
	}
	return fieldIndex
}

func (c *checker) collectField(
	pd *packageData,
	typeName string,
	fieldVar *types.Var,
	astField *ast.Field,
	typeExported bool,
	suppress bool,
) {
	if fieldVar == nil {
		return
	}
	if fieldVar.Embedded() {
		return
	}
	name := fieldVar.Name()
	if name == "_" || isEmptyStructValue(fieldVar.Type()) {
		return
	}
	if !pd.internal && typeExported && fieldVar.Exported() {
		return
	}
	obj := fieldVar.Origin()
	if obj == nil {
		obj = fieldVar
	}
	if _, exists := c.fields[obj]; exists {
		return
	}
	pos := fieldVar.Pos()
	if !pos.IsValid() {
		pos = astField.Pos()
	}
	fi := &fieldInfo{
		typeName:  typeName,
		fieldName: name,
		decl:      c.posLocation(pd.pkg.Fset, pos),
		suppress:  suppress,
	}
	c.fields[obj] = fi
	c.order = append(c.order, fi)
}

func (c *checker) collectUsage() {
	for _, pd := range c.packages {
		if pd == nil || pd.excluded || pd.pkg == nil || pd.pkg.Fset == nil || pd.pkg.TypesInfo == nil {
			continue
		}
		for _, fd := range pd.files {
			c.visitFile(pd, fd)
		}
	}
}

func (c *checker) visitFile(pd *packageData, fd fileData) {
	info := pd.pkg.TypesInfo
	fset := pd.pkg.Fset
	skipReads := make(map[*ast.SelectorExpr]bool)

	ast.Inspect(fd.file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				c.markWriteTarget(info, lhs, skipReads)
			}
		case *ast.IncDecStmt:
			c.markWriteTarget(info, n.X, skipReads)
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN {
				if n.Key != nil {
					c.markWriteTarget(info, n.Key, skipReads)
				}
				if n.Value != nil {
					c.markWriteTarget(info, n.Value, skipReads)
				}
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				c.markAddressTarget(info, n.X, skipReads)
			}
		case *ast.CallExpr:
			c.handleCall(info, n, skipReads)
		case *ast.CompositeLit:
			c.markCompositeLit(info, n)
		case *ast.SelectorExpr:
			c.handleSelectorRead(fset, info, n, skipReads)
		}
		return true
	})
}

func (c *checker) markWriteTarget(info *types.Info, expr ast.Expr, skip map[*ast.SelectorExpr]bool) {
	if expr == nil {
		return
	}
	expr = ast.Unparen(expr)
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		selection, ok := info.Selections[e]
		if !ok || selection == nil || selection.Kind() != types.FieldVal {
			return
		}
		if fieldVar, ok := selection.Obj().(*types.Var); ok && fieldVar != nil {
			if fi := c.fields[fieldVar.Origin()]; fi != nil {
				fi.written = true
			}
		}
		skip[e] = true
		if e.X != nil && !isPointerType(info.TypeOf(e.X)) {
			c.markWriteTarget(info, e.X, skip)
		}
	case *ast.IndexExpr:
		if e.X != nil && isInlineArrayType(info.TypeOf(e.X)) {
			c.markWriteTarget(info, e.X, skip)
		}
	case *ast.IndexListExpr:
		if e.X != nil && isInlineArrayType(info.TypeOf(e.X)) {
			c.markWriteTarget(info, e.X, skip)
		}
	case *ast.ParenExpr:
		c.markWriteTarget(info, e.X, skip)
	case *ast.StarExpr:
		// Assigning through a pointer mutates the pointee, not the pointer field.
	}
}

func (c *checker) markAddressTarget(info *types.Info, expr ast.Expr, skip map[*ast.SelectorExpr]bool) {
	c.markAddressChain(info, expr, skip, true)
}

func (c *checker) markAddressChain(info *types.Info, expr ast.Expr, skip map[*ast.SelectorExpr]bool, escape bool) {
	if expr == nil {
		return
	}
	expr = ast.Unparen(expr)
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		selection, ok := info.Selections[e]
		if !ok || selection == nil || selection.Kind() != types.FieldVal {
			return
		}
		if fieldVar, ok := selection.Obj().(*types.Var); ok && fieldVar != nil {
			if fi := c.fields[fieldVar.Origin()]; fi != nil {
				fi.written = true
				if escape {
					c.escapeType(fieldVar.Type(), make(map[types.Type]bool))
				}
			}
		}
		skip[e] = true
		if e.X != nil && !isPointerType(info.TypeOf(e.X)) {
			c.markAddressChain(info, e.X, skip, false)
		}
	case *ast.IndexExpr:
		if e.X != nil && isInlineArrayType(info.TypeOf(e.X)) {
			c.markAddressChain(info, e.X, skip, escape)
		}
	case *ast.IndexListExpr:
		if e.X != nil && isInlineArrayType(info.TypeOf(e.X)) {
			c.markAddressChain(info, e.X, skip, escape)
		}
	case *ast.ParenExpr:
		c.markAddressChain(info, e.X, skip, escape)
	case *ast.StarExpr:
		// Taking &*ptr reads the pointer; it does not initialize the pointer field.
	}
}

func (c *checker) markCompositeLit(info *types.Info, lit *ast.CompositeLit) {
	if lit == nil || len(lit.Elts) == 0 {
		return
	}
	structType := compositeStructType(info.TypeOf(lit))
	if structType == nil || structType.NumFields() == 0 {
		return
	}
	if hasKeyedCompositeElements(lit.Elts) {
		c.markKeyedCompositeFields(lit.Elts, structType)
		return
	}
	c.markPositionalCompositeFields(lit.Elts, structType)
}

func hasKeyedCompositeElements(elts []ast.Expr) bool {
	for _, elt := range elts {
		if _, ok := elt.(*ast.KeyValueExpr); ok {
			return true
		}
	}
	return false
}

func (c *checker) markKeyedCompositeFields(elts []ast.Expr, structType *types.Struct) {
	for _, elt := range elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok || kv == nil {
			continue
		}
		keyIdent, ok := ast.Unparen(kv.Key).(*ast.Ident)
		if !ok || keyIdent == nil {
			continue
		}
		for i := 0; i < structType.NumFields(); i++ {
			fieldVar := structType.Field(i)
			if fieldVar == nil || fieldVar.Name() != keyIdent.Name {
				continue
			}
			c.markFieldWritten(fieldVar)
			break
		}
	}
}

func (c *checker) markPositionalCompositeFields(elts []ast.Expr, structType *types.Struct) {
	for i, elt := range elts {
		if elt == nil || i >= structType.NumFields() {
			break
		}
		c.markFieldWritten(structType.Field(i))
	}
}

func (c *checker) markFieldWritten(fieldVar *types.Var) {
	if fieldVar == nil {
		return
	}
	if fi := c.fields[fieldVar.Origin()]; fi != nil {
		fi.written = true
	}
}

func (c *checker) handleCall(info *types.Info, call *ast.CallExpr, skip map[*ast.SelectorExpr]bool) {
	if call == nil {
		return
	}

	if selExpr, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && selExpr != nil {
		if selection, ok := info.Selections[selExpr]; ok && selection != nil && selection.Kind() == types.MethodVal {
			if fn, ok := selection.Obj().(*types.Func); ok && fn != nil {
				if signature, ok := fn.Type().(*types.Signature); ok && signature.Recv() != nil && isPointerType(signature.Recv().Type()) {
					recvType := info.TypeOf(selExpr.X)
					if recvType != nil && !isPointerType(recvType) {
						c.markAddressChain(info, selExpr.X, skip, false)
					}
				}
			}
		}
	}

	target := c.resolveCallTarget(info, call.Fun)
	if target == nil || target.fn == nil {
		return
	}
	if isReflectEscape(target.fn) {
		for _, arg := range call.Args {
			c.escapeArg(info, arg, false)
		}
		return
	}
	if spec, ok := decoderSpecFor(target.fn); ok {
		c.markDecoderSpecArgs(info, call, target, spec)
		return
	}
	if summary, ok := c.summaries[target.fn]; ok {
		c.markWrapperArgs(info, call, target, summary)
		return
	}
	if c.moduleFuncs[target.fn] {
		return
	}
	c.handleFallbackDecoder(info, call, target)
}

func (c *checker) escapeArg(info *types.Info, arg ast.Expr, pointerOnly bool) {
	if arg == nil {
		return
	}
	argType := info.TypeOf(arg)
	if argType == nil {
		return
	}
	if pointerOnly && !isPointerType(argType) {
		return
	}
	c.escapeType(argType, make(map[types.Type]bool))
}

func (c *checker) escapeType(t types.Type, seen map[types.Type]bool) {
	if t == nil {
		return
	}
	t = types.Unalias(t)
	if t == nil || seen[t] {
		return
	}
	seen[t] = true

	if pointer, ok := t.(*types.Pointer); ok {
		c.escapeType(pointer.Elem(), seen)
		return
	}
	if named, ok := t.(*types.Named); ok {
		underlying := named.Underlying()
		if underlying == nil || seen[underlying] {
			return
		}
		seen[underlying] = true
		t = underlying
	}

	switch typed := t.(type) {
	case *types.Struct:
		for i := 0; i < typed.NumFields(); i++ {
			fieldVar := typed.Field(i)
			if fieldVar == nil {
				continue
			}
			if fi := c.fields[fieldVar.Origin()]; fi != nil && !fi.suppress {
				fi.written = true
			}
			c.escapeType(fieldVar.Type(), seen)
		}
	case *types.Slice:
		c.escapeType(typed.Elem(), seen)
	case *types.Array:
		c.escapeType(typed.Elem(), seen)
	case *types.Map:
		c.escapeType(typed.Key(), seen)
		c.escapeType(typed.Elem(), seen)
	case *types.Pointer:
		c.escapeType(typed.Elem(), seen)
	}
}

func (c *checker) handleSelectorRead(fset *token.FileSet, info *types.Info, sel *ast.SelectorExpr, skip map[*ast.SelectorExpr]bool) {
	if sel == nil || skip[sel] {
		return
	}
	selection, ok := info.Selections[sel]
	if !ok || selection == nil || selection.Kind() != types.FieldVal {
		return
	}
	fieldVar, ok := selection.Obj().(*types.Var)
	if !ok || fieldVar == nil {
		return
	}
	fi := c.fields[fieldVar.Origin()]
	if fi == nil || fi.suppress {
		return
	}
	pos := sel.Sel.Pos()
	if !pos.IsValid() {
		pos = sel.Pos()
	}
	loc := c.posLocation(fset, pos)
	if fi.read == nil || loc.less(*fi.read) {
		read := loc
		fi.read = &read
	}
}

func (c *checker) findings() []Finding {
	selected := make([]*fieldInfo, 0)
	for _, fi := range c.order {
		if fi == nil || fi.suppress || fi.written || fi.read == nil {
			continue
		}
		selected = append(selected, fi)
	}
	sort.Slice(selected, func(i, j int) bool {
		left, right := selected[i], selected[j]
		if left.decl.file != right.decl.file {
			return left.decl.file < right.decl.file
		}
		if left.decl.line != right.decl.line {
			return left.decl.line < right.decl.line
		}
		if left.decl.col != right.decl.col {
			return left.decl.col < right.decl.col
		}
		if left.typeName != right.typeName {
			return left.typeName < right.typeName
		}
		return left.fieldName < right.fieldName
	})

	findings := make([]Finding, 0, len(selected))
	for _, fi := range selected {
		findings = append(findings, Finding{
			Rule:       ruleName,
			Type:       fi.typeName,
			Field:      fi.fieldName,
			Decl:       fi.decl.String(),
			SampleRead: fi.read.String(),
		})
	}
	return findings
}

func (c *checker) posLocation(fset *token.FileSet, pos token.Pos) location {
	if fset == nil || !pos.IsValid() {
		return location{}
	}
	position := fset.PositionFor(pos, false)
	return location{
		file: relativePath(c.root, position.Filename),
		line: position.Line,
		col:  position.Column,
	}
}

func (c *checker) relativeDir(dir string) string {
	if dir == "" {
		return ""
	}
	rel, err := filepath.Rel(c.root, dir)
	if err != nil {
		return filepath.ToSlash(dir)
	}
	if rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (c *checker) matchesExclude(pkgPath, relDir string) bool {
	for _, pattern := range c.excludes {
		if matchExcludePattern(pattern, pkgPath, relDir) {
			return true
		}
	}
	return false
}

func compositeStructType(t types.Type) *types.Struct {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if pointer, ok := t.(*types.Pointer); ok {
		t = types.Unalias(pointer.Elem())
	}
	if named, ok := t.(*types.Named); ok {
		t = named.Underlying()
	}
	structType, _ := t.(*types.Struct)
	return structType
}

func underlyingStruct(t types.Type) *types.Struct {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if t == nil {
		return nil
	}
	structType, _ := t.Underlying().(*types.Struct)
	return structType
}

func isEmptyStructValue(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if t == nil {
		return false
	}
	structType, ok := t.Underlying().(*types.Struct)
	return ok && structType != nil && structType.NumFields() == 0
}

func isExportedPackageType(pd *packageData, typeObj *types.TypeName) bool {
	if typeObj == nil || !typeObj.Exported() {
		return false
	}
	if pd != nil && pd.pkg != nil && pd.pkg.Types != nil && typeObj.Parent() != nil {
		return typeObj.Parent() == pd.pkg.Types.Scope()
	}
	return true
}

func isInlineArrayType(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if t == nil {
		return false
	}
	underlying := t.Underlying()
	if underlying == nil {
		return false
	}
	_, ok := underlying.(*types.Array)
	return ok
}

func isPointerType(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if _, ok := t.(*types.Pointer); ok {
		return true
	}
	if underlying := t.Underlying(); underlying != nil {
		_, ok := underlying.(*types.Pointer)
		return ok
	}
	return false
}

func packageDir(pkg *packages.Package) string {
	if pkg == nil {
		return ""
	}
	if pkg.Dir != "" {
		return pkg.Dir
	}
	if len(pkg.GoFiles) > 0 {
		return filepath.Dir(pkg.GoFiles[0])
	}
	if len(pkg.CompiledGoFiles) > 0 {
		return filepath.Dir(pkg.CompiledGoFiles[0])
	}
	return ""
}

func relativePath(root, filename string) string {
	if filename == "" {
		return ""
	}
	rel, err := filepath.Rel(root, filename)
	if err == nil && rel != "" && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(filename)
}

func normalizeExcludes(excludes []string) []string {
	out := make([]string, 0, len(excludes))
	seen := make(map[string]bool)
	for _, raw := range excludes {
		pattern := strings.TrimSpace(raw)
		if pattern == "" {
			continue
		}
		pattern = filepath.ToSlash(pattern)
		switch pattern {
		case ".", "./":
			pattern = "."
		case "...", "./...":
			pattern = "./..."
		default:
			pattern = strings.TrimPrefix(pattern, "./")
			pattern = strings.TrimSuffix(pattern, "/")
		}
		if pattern == "" || seen[pattern] {
			continue
		}
		seen[pattern] = true
		out = append(out, pattern)
	}
	sort.Strings(out)
	return out
}

func matchExcludePattern(pattern, pkgPath, relDir string) bool {
	if pattern == "." {
		return relDir == ""
	}
	if pattern == "..." || pattern == "./..." {
		return true
	}
	if pattern == pkgPath || (relDir != "" && pattern == relDir) {
		return true
	}
	if strings.HasSuffix(pattern, "/...") {
		prefix := strings.TrimSuffix(pattern, "/...")
		if prefix == "" {
			return true
		}
		return pkgPath == prefix || strings.HasPrefix(pkgPath, prefix+"/") ||
			relDir == prefix || strings.HasPrefix(relDir, prefix+"/")
	}
	if strings.ContainsAny(pattern, "*?[") {
		if matched, err := path.Match(pattern, pkgPath); err == nil && matched {
			return true
		}
		if relDir != "" {
			if matched, err := path.Match(pattern, relDir); err == nil && matched {
				return true
			}
		}
	}
	return false
}

func hasPathSegment(value, segment string) bool {
	if value == "" {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(value), "/") {
		if part == segment {
			return true
		}
	}
	return false
}
