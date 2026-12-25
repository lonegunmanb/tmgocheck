// Package json_time_omitempty defines a go/analysis rule that flags
// non-pointer time.Time struct fields using json "omitempty" without "omitzero".
// encoding/json does not treat time.Time zero values as empty, so omitempty
// leaves them in the output instead of omitting them.
package json_time_omitempty

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports non-pointer time.Time fields whose json tag uses omitempty
// without omitzero; omitempty does not omit zero timestamps, so they remain in
// JSON output unless *time.Time or omitzero is used.
var Analyzer = &analysis.Analyzer{
	Name:     "json_time_omitempty",
	Doc:      "json_time_omitempty reports non-pointer time.Time struct fields whose json tag uses \"omitempty\" without \"omitzero\"; omitempty does not omit zero timestamps, so they remain in JSON output; use *time.Time or omitzero instead",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type reportKey struct {
	pos    token.Pos
	origin string
}

func run(pass *analysis.Pass) (any, error) {
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil || pass.TypesInfo == nil {
		return nil, nil
	}

	var files []*ast.File
	var generatedFiles []*ast.File
	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil {
			return
		}
		if ast.IsGenerated(file) {
			generatedFiles = append(generatedFiles, file)
			return
		}
		files = append(files, file)
	})

	reported := make(map[reportKey]bool)
	fieldByPos := make(map[token.Pos]*ast.Field)
	for _, file := range files {
		collectFieldPositions(file, fieldByPos)
		inspectFile(pass, file, reported)
	}
	inspectInstances(pass, files, generatedFiles, fieldByPos, reported)

	return nil, nil
}

func collectFieldPositions(file *ast.File, fieldByPos map[token.Pos]*ast.Field) {
	if file == nil || fieldByPos == nil {
		return
	}
	ast.Inspect(file, func(node ast.Node) bool {
		field, ok := node.(*ast.Field)
		if !ok || field == nil {
			return true
		}
		if len(field.Names) == 0 {
			if field.Pos().IsValid() {
				fieldByPos[field.Pos()] = field
			}
			return true
		}
		for _, name := range field.Names {
			if name != nil && name.Pos().IsValid() {
				fieldByPos[name.Pos()] = field
			}
		}
		return true
	})
}

func inspectFile(pass *analysis.Pass, file *ast.File, reported map[reportKey]bool) {
	if pass == nil || pass.TypesInfo == nil || file == nil {
		return
	}

	var stack []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			return true
		}
		if structType, ok := node.(*ast.StructType); ok && structType != nil {
			inspectStruct(pass, structType, enclosingFieldPath(stack), reported)
		}
		stack = append(stack, node)
		return true
	})
}

func enclosingFieldPath(stack []ast.Node) string {
	var parts []string
	for _, node := range stack {
		switch typed := node.(type) {
		case *ast.TypeSpec:
			if typed != nil && typed.Name != nil && typed.Name.Name != "" {
				parts = append(parts, typed.Name.Name)
			}
		case *ast.Field:
			if segment := fieldPathSegment(typed); segment != "" {
				parts = append(parts, segment)
			}
		}
	}
	return strings.Join(parts, ".")
}

func fieldPathSegment(field *ast.Field) string {
	if field == nil {
		return ""
	}
	for _, name := range field.Names {
		if name != nil && name.Name != "" && name.Name != "_" {
			return name.Name
		}
	}
	if len(field.Names) == 0 {
		return embeddedFieldName(field.Type)
	}
	return ""
}

func inspectStruct(pass *analysis.Pass, structType *ast.StructType, pathPrefix string, reported map[reportKey]bool) {
	if structType == nil || structType.Fields == nil {
		return
	}
	for _, field := range structType.Fields.List {
		checkField(pass, field, pathPrefix, reported)
	}
}

func checkField(pass *analysis.Pass, field *ast.Field, pathPrefix string, reported map[reportKey]bool) {
	if pass == nil || pass.TypesInfo == nil || field == nil || field.Type == nil {
		return
	}

	rawTag, ok := fieldTag(field)
	if !ok {
		return
	}
	jsonTag, hasJSONTag := lookupJSONTag(rawTag)
	if !hasJSONTag || jsonTag == "-" {
		return
	}
	if !hasJSONOption(jsonTag, "omitempty") || hasJSONOption(jsonTag, "omitzero") {
		return
	}

	embedded := len(field.Names) == 0
	fieldName, exported := exportedFieldDisplayName(field)
	if !exported {
		if !embedded {
			return
		}
		fieldName = embeddedFieldName(field.Type)
		if fieldName == "" || fieldName == "_" {
			return
		}
	}

	fieldType := pass.TypesInfo.TypeOf(field.Type)
	if !isNonPointerTime(fieldType) {
		return
	}

	pos := field.Pos()
	if !pos.IsValid() {
		return
	}
	displayName := joinPath(pathPrefix, fieldName)
	key := reportKey{pos: pos}
	if reported[key] {
		return
	}
	reported[key] = true

	pass.Reportf(pos, "%s", diagnosticMessage(displayName, embedded, ""))
}

func fieldTag(field *ast.Field) (string, bool) {
	if field == nil || field.Tag == nil {
		return "", false
	}
	tag, err := strconv.Unquote(field.Tag.Value)
	if err != nil {
		return "", false
	}
	return tag, true
}

func lookupJSONTag(rawTag string) (string, bool) {
	if rawTag == "" {
		return "", false
	}
	return reflect.StructTag(rawTag).Lookup("json")
}

func hasJSONOption(jsonTag, option string) bool {
	parts := strings.Split(jsonTag, ",")
	for _, candidate := range parts[1:] {
		if candidate == option {
			return true
		}
	}
	return false
}

func exportedFieldDisplayName(field *ast.Field) (string, bool) {
	if field == nil {
		return "", false
	}
	if len(field.Names) > 0 {
		names := make([]string, 0, len(field.Names))
		for _, name := range field.Names {
			if name != nil && ast.IsExported(name.Name) {
				names = append(names, name.Name)
			}
		}
		if len(names) == 0 {
			return "", false
		}
		return strings.Join(names, ", "), true
	}

	name := embeddedFieldName(field.Type)
	if name == "" || !ast.IsExported(name) {
		return "", false
	}
	return name, true
}

func embeddedFieldName(expr ast.Expr) string {
	if expr == nil {
		return ""
	}
	switch typed := expr.(type) {
	case *ast.Ident:
		return typed.Name
	case *ast.SelectorExpr:
		if typed.Sel != nil {
			return typed.Sel.Name
		}
		return ""
	case *ast.StarExpr:
		return embeddedFieldName(typed.X)
	case *ast.ParenExpr:
		return embeddedFieldName(typed.X)
	case *ast.IndexExpr:
		return embeddedFieldName(typed.X)
	case *ast.IndexListExpr:
		return embeddedFieldName(typed.X)
	default:
		return ""
	}
}

func isNonPointerTime(fieldType types.Type) bool {
	if fieldType == nil {
		return false
	}
	unalias := types.Unalias(fieldType)
	if unalias == nil {
		return false
	}
	named, ok := unalias.(*types.Named)
	if !ok || named == nil {
		return false
	}
	obj := named.Obj()
	if obj == nil || obj.Pkg() == nil {
		return false
	}
	return obj.Pkg().Path() == "time" && obj.Name() == "Time"
}

func joinPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	if name == "" {
		return prefix
	}
	return prefix + "." + name
}

func diagnosticMessage(fieldPath string, embedded bool, suffix string) string {
	var message string
	if embedded {
		message = "embedded field " + fieldPath + " has type time.Time with json \"omitempty\"; time.Time promotes MarshalJSON to the enclosing struct, so omitzero still serializes a scalar timestamp and an embedded *time.Time can panic when nil; use a named time.Time field with omitzero or *time.Time if the enclosing type should serialize as an object"
	} else {
		message = "field " + fieldPath + " has type time.Time with json \"omitempty\"; omitempty does not omit zero timestamps, so use *time.Time or omitzero instead"
	}
	return message + suffix
}

type instantiationContext struct {
	pass           *analysis.Pass
	files          []*ast.File
	generatedFiles []*ast.File
	fieldByPos     map[token.Pos]*ast.Field
	reported       map[reportKey]bool
	fallbackPos    token.Pos
}

func inspectInstances(pass *analysis.Pass, files, generatedFiles []*ast.File, fieldByPos map[token.Pos]*ast.Field, reported map[reportKey]bool) {
	if pass == nil || pass.TypesInfo == nil {
		return
	}
	type instanceEntry struct {
		ident    *ast.Ident
		instance types.Instance
	}
	entries := make([]instanceEntry, 0, len(pass.TypesInfo.Instances))
	for ident, instance := range pass.TypesInfo.Instances {
		if ident == nil || !posInFiles(ident.Pos(), files) {
			continue
		}
		entries = append(entries, instanceEntry{ident: ident, instance: instance})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].ident.Pos() != entries[j].ident.Pos() {
			return entries[i].ident.Pos() < entries[j].ident.Pos()
		}
		return entries[i].ident.Name < entries[j].ident.Name
	})
	for _, entry := range entries {
		if entry.instance.Type == nil {
			continue
		}
		ctx := instantiationContext{
			pass:           pass,
			files:          files,
			generatedFiles: generatedFiles,
			fieldByPos:     fieldByPos,
			reported:       reported,
			fallbackPos:    entry.ident.Pos(),
		}
		processedSignatures := make(map[types.Type]bool)
		visitedStructs := make(map[*types.Struct]bool)
		ctx.inspectType(entry.instance.Type, entry.ident.Name, processedSignatures, visitedStructs)
	}
}

func (ctx instantiationContext) inspectType(typ types.Type, fallbackName string, processedSignatures map[types.Type]bool, visitedStructs map[*types.Struct]bool) {
	if typ == nil {
		return
	}
	unaliased := types.Unalias(typ)
	if unaliased == nil {
		return
	}
	if sig := signatureUnderlying(unaliased); sig != nil {
		if processedSignatures[unaliased] {
			return
		}
		processedSignatures[unaliased] = true
		ctx.inspectTuple(sig.Params(), fallbackName, processedSignatures, visitedStructs)
		ctx.inspectTuple(sig.Results(), fallbackName, processedSignatures, visitedStructs)
		return
	}
	ctx.inspectRoot(typ, fallbackName, visitedStructs)
}

func (ctx instantiationContext) inspectTuple(tuple *types.Tuple, fallbackName string, processedSignatures map[types.Type]bool, visitedStructs map[*types.Struct]bool) {
	if tuple == nil {
		return
	}
	for i := 0; i < tuple.Len(); i++ {
		variable := tuple.At(i)
		if variable == nil {
			continue
		}
		ctx.inspectType(variable.Type(), fallbackName, processedSignatures, visitedStructs)
	}
}

func signatureUnderlying(typ types.Type) *types.Signature {
	if typ == nil {
		return nil
	}
	if sig, ok := typ.(*types.Signature); ok {
		return sig
	}
	if sig, ok := typ.Underlying().(*types.Signature); ok {
		return sig
	}
	return nil
}

type resolvedStructType struct {
	structType *types.Struct
	named      *types.Named
	alias      *types.Alias
}

func (ctx instantiationContext) inspectRoot(rootType types.Type, fallbackName string, visitedStructs map[*types.Struct]bool) {
	if rootType == nil {
		return
	}
	resolved, ok := unwrapStructType(rootType)
	if !ok || resolved.structType == nil {
		return
	}
	pathPrefix := resolved.pathPrefix(fallbackName)
	qualifiedPrefix := resolved.qualifiedPrefix(fallbackName, ctx.pass)
	origin := resolved.originIdentity(fallbackName)
	inspectInstantiatedStruct(ctx, resolved.structType, pathPrefix, qualifiedPrefix, origin, visitedStructs)
}

func (r resolvedStructType) pathPrefix(fallback string) string {
	if r.named != nil && r.named.Obj() != nil && r.named.Obj().Name() != "" {
		return r.named.Obj().Name()
	}
	if r.alias != nil && r.alias.Obj() != nil && r.alias.Obj().Name() != "" {
		return r.alias.Obj().Name()
	}
	return fallback
}

func (r resolvedStructType) qualifiedPrefix(fallback string, pass *analysis.Pass) string {
	if r.named != nil && r.named.Obj() != nil {
		return qualifiedTypePrefix(r.named, pass)
	}
	if r.alias != nil && r.alias.Obj() != nil {
		return qualifiedAliasPrefix(r.alias, fallback, pass)
	}
	return fallback
}

func (r resolvedStructType) originIdentity(fallback string) string {
	if r.named != nil && r.named.Obj() != nil {
		return typeOriginIdentity(r.named)
	}
	if r.alias != nil && r.alias.Obj() != nil {
		return aliasOriginIdentity(r.alias, fallback)
	}
	return fallback
}

func (r resolvedStructType) nestedPathPrefix(parentPrefix, fieldName string) string {
	if r.named != nil && r.named.Obj() != nil && r.named.Obj().Name() != "" {
		return r.named.Obj().Name()
	}
	if r.alias != nil && r.alias.Obj() != nil && r.alias.Obj().Name() != "" {
		return r.alias.Obj().Name()
	}
	return joinPath(parentPrefix, fieldName)
}

func (r resolvedStructType) nestedQualifiedPrefix(parentQualified, fieldName string, pass *analysis.Pass) string {
	if r.named != nil && r.named.Obj() != nil && r.named.Obj().Name() != "" {
		return qualifiedTypePrefix(r.named, pass)
	}
	if r.alias != nil && r.alias.Obj() != nil && r.alias.Obj().Name() != "" {
		return qualifiedAliasPrefix(r.alias, fieldName, pass)
	}
	return joinPath(parentQualified, fieldName)
}

func (r resolvedStructType) nestedOriginIdentity(parentOrigin, fieldName string) string {
	if r.named != nil && r.named.Obj() != nil {
		return typeOriginIdentity(r.named)
	}
	if r.alias != nil && r.alias.Obj() != nil {
		return aliasOriginIdentity(r.alias, fieldName)
	}
	return joinPath(parentOrigin, fieldName)
}

func qualifiedTypePrefix(named *types.Named, pass *analysis.Pass) string {
	if named == nil || named.Obj() == nil {
		return ""
	}
	obj := named.Obj()
	if obj.Pkg() == nil || obj.Pkg() == pass.Pkg {
		return obj.Name()
	}
	return obj.Pkg().Path() + "." + obj.Name()
}

func qualifiedAliasPrefix(alias *types.Alias, fallback string, pass *analysis.Pass) string {
	if alias == nil || alias.Obj() == nil {
		return fallback
	}
	obj := alias.Obj()
	name := obj.Name()
	if name == "" {
		name = fallback
	}
	if obj.Pkg() == nil || obj.Pkg() == pass.Pkg {
		return name
	}
	return obj.Pkg().Path() + "." + name
}

func typeOriginIdentity(named *types.Named) string {
	if named == nil || named.Obj() == nil {
		return ""
	}
	obj := named.Obj()
	if obj.Pkg() != nil {
		return obj.Pkg().Path() + "." + obj.Name()
	}
	return obj.Name()
}

func aliasOriginIdentity(alias *types.Alias, fallback string) string {
	if alias == nil || alias.Obj() == nil {
		return fallback
	}
	obj := alias.Obj()
	name := obj.Name()
	if name == "" {
		name = fallback
	}
	if obj.Pkg() != nil {
		return obj.Pkg().Path() + "." + name
	}
	return name
}

func inspectInstantiatedStruct(ctx instantiationContext, structType *types.Struct, pathPrefix, qualifiedPrefix, origin string, visited map[*types.Struct]bool) {
	if ctx.pass == nil || structType == nil || visited[structType] {
		return
	}
	visited[structType] = true
	for i := 0; i < structType.NumFields(); i++ {
		field := structType.Field(i)
		if field == nil {
			continue
		}
		rawTag := structType.Tag(i)
		jsonTag, hasJSONTag := lookupJSONTag(rawTag)
		if hasJSONTag && jsonTag != "-" && (field.Exported() || field.Embedded()) && hasJSONOption(jsonTag, "omitempty") && !hasJSONOption(jsonTag, "omitzero") && isNonPointerTime(field.Type()) {
			reportInstantiatedField(ctx, field, pathPrefix, qualifiedPrefix, origin)
		}

		nested, ok := unwrapStructType(field.Type())
		if !ok || nested.structType == nil {
			continue
		}
		if nested.named != nil && nested.named.TypeArgs().Len() == 0 {
			continue
		}
		nestedPrefix := nested.nestedPathPrefix(pathPrefix, field.Name())
		nestedQualifiedPrefix := nested.nestedQualifiedPrefix(qualifiedPrefix, field.Name(), ctx.pass)
		nestedOrigin := nested.nestedOriginIdentity(origin, field.Name())
		inspectInstantiatedStruct(ctx, nested.structType, nestedPrefix, nestedQualifiedPrefix, nestedOrigin, visited)
	}
}

func reportInstantiatedField(ctx instantiationContext, field *types.Var, pathPrefix, qualifiedPrefix, origin string) {
	if field == nil {
		return
	}
	pos := field.Pos()
	if posInFiles(pos, ctx.generatedFiles) {
		return
	}
	if posInFiles(pos, ctx.files) {
		reportPos := pos
		displayName := joinPath(pathPrefix, field.Name())
		embedded := field.Embedded()
		if astField := ctx.fieldByPos[pos]; astField != nil {
			reportPos = astField.Pos()
			if name, ok := exportedFieldDisplayName(astField); ok {
				displayName = joinPath(pathPrefix, name)
			}
			embedded = len(astField.Names) == 0
		}
		key := reportKey{pos: reportPos}
		if ctx.reported[key] {
			return
		}
		ctx.reported[key] = true
		ctx.pass.Reportf(reportPos, "%s", diagnosticMessage(displayName, embedded, ""))
		return
	}

	reportPos := ctx.fallbackPos
	if !reportPos.IsValid() {
		return
	}
	displayName := joinPath(pathPrefix, field.Name())
	qualifiedPath := joinPath(qualifiedPrefix, field.Name())
	suffix := ""
	if qualifiedPath != "" && qualifiedPath != displayName {
		suffix = " (imported field " + qualifiedPath + ")"
	}
	originKey := importedFieldDeclarationIdentity(field)
	if originKey == "" {
		originKey = joinPath(origin, field.Name())
	}
	if originKey == "" {
		originKey = strconv.Itoa(int(field.Pos()))
	}
	key := reportKey{pos: reportPos, origin: originKey}
	if ctx.reported[key] {
		return
	}
	ctx.reported[key] = true
	ctx.pass.Reportf(reportPos, "%s", diagnosticMessage(displayName, field.Embedded(), suffix))
}

func importedFieldDeclarationIdentity(field *types.Var) string {
	if field == nil {
		return ""
	}
	pkg := field.Pkg()
	if pkg == nil || !field.Pos().IsValid() {
		return ""
	}
	return pkg.Path() + ":" + strconv.Itoa(int(field.Pos())) + ":" + field.Name()
}

func unwrapStructType(typ types.Type) (resolvedStructType, bool) {
	if typ == nil {
		return resolvedStructType{}, false
	}
	visited := make(map[types.Type]bool)
	var resolved resolvedStructType
	for {
		if alias, ok := typ.(*types.Alias); ok && alias != nil && alias.Obj() != nil {
			resolved.alias = alias
		}
		typ = types.Unalias(typ)
		if typ == nil {
			return resolvedStructType{}, false
		}
		if visited[typ] {
			return resolvedStructType{}, false
		}
		visited[typ] = true

		if named, ok := typ.(*types.Named); ok && named != nil && named.Obj() != nil {
			resolved.named = named
		}
		switch typed := typ.Underlying().(type) {
		case *types.Pointer:
			if typed == nil {
				return resolvedStructType{}, false
			}
			typ = typed.Elem()
		case *types.Slice:
			if typed == nil {
				return resolvedStructType{}, false
			}
			typ = typed.Elem()
		case *types.Array:
			if typed == nil {
				return resolvedStructType{}, false
			}
			typ = typed.Elem()
		case *types.Map:
			if typed == nil {
				return resolvedStructType{}, false
			}
			typ = typed.Elem()
		case *types.Struct:
			if typed == nil {
				return resolvedStructType{}, false
			}
			resolved.structType = typed
			return resolved, true
		default:
			return resolvedStructType{}, false
		}
	}
}

func posInFiles(pos token.Pos, files []*ast.File) bool {
	if !pos.IsValid() {
		return false
	}
	for _, file := range files {
		if file == nil {
			continue
		}
		if pos >= file.Pos() && pos <= file.End() {
			return true
		}
	}
	return false
}
