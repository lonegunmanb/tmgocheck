// Package dtoomitempty defines a go/analysis rule that forbids json
// "omitempty" on slice and map fields of API response DTOs.
package dtoomitempty

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports json "omitempty" on slice or map fields of response DTOs.
var Analyzer = &analysis.Analyzer{
	Name:     "dtoomitempty",
	Doc:      "dtoomitempty reports API response DTO slice/map fields that use json \"omitempty\" and would disappear from responses when empty",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type reportKey struct {
	pos  token.Pos
	name string
}

type analysisState struct {
	fields   map[token.Pos]*ast.Field
	reported map[reportKey]bool
}

func run(pass *analysis.Pass) (any, error) {
	inspector, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || inspector == nil || pass.TypesInfo == nil {
		return nil, nil
	}

	var files []*ast.File
	inspector.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil || ast.IsGenerated(file) {
			return
		}
		files = append(files, file)
	})

	state := &analysisState{
		fields:   make(map[token.Pos]*ast.Field),
		reported: make(map[reportKey]bool),
	}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			if field, ok := node.(*ast.Field); ok && field != nil {
				state.recordField(field)
			}
			return true
		})
	}

	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			typeSpec, ok := node.(*ast.TypeSpec)
			if !ok || typeSpec == nil || typeSpec.Name == nil {
				return true
			}
			if !isResponseDTOName(typeSpec.Name.Name) {
				return true
			}

			typeName, ok := pass.TypesInfo.Defs[typeSpec.Name].(*types.TypeName)
			if !ok || typeName == nil {
				return true
			}
			structType, ok := underlyingStruct(typeName.Type())
			if !ok || structType == nil {
				return true
			}

			state.inspectStruct(pass, typeSpec.Name.Name, structType, typeSpec.Name.Pos(), true, "")
			return true
		})
	}

	return nil, nil
}

func underlyingStruct(fieldType types.Type) (*types.Struct, bool) {
	if fieldType == nil {
		return nil, false
	}
	fieldType = types.Unalias(fieldType)
	if fieldType == nil {
		return nil, false
	}
	structType, ok := fieldType.Underlying().(*types.Struct)
	if !ok || structType == nil {
		return nil, false
	}
	return structType, true
}

func (state *analysisState) recordField(field *ast.Field) {
	if field == nil {
		return
	}
	if len(field.Names) > 0 {
		for _, name := range field.Names {
			if name != nil {
				state.fields[name.Pos()] = field
			}
		}
		return
	}

	state.fields[field.Pos()] = field
	recordEmbeddedExprPositions(field.Type, field, state.fields)
}

func recordEmbeddedExprPositions(expr ast.Expr, field *ast.Field, fields map[token.Pos]*ast.Field) {
	if expr == nil || field == nil {
		return
	}
	fields[expr.Pos()] = field
	switch typed := expr.(type) {
	case *ast.Ident:
		return
	case *ast.SelectorExpr:
		recordEmbeddedExprPositions(typed.X, field, fields)
		if typed.Sel != nil {
			fields[typed.Sel.Pos()] = field
		}
	case *ast.StarExpr:
		recordEmbeddedExprPositions(typed.X, field, fields)
	case *ast.ParenExpr:
		recordEmbeddedExprPositions(typed.X, field, fields)
	case *ast.IndexExpr:
		recordEmbeddedExprPositions(typed.X, field, fields)
	case *ast.IndexListExpr:
		recordEmbeddedExprPositions(typed.X, field, fields)
	}
}

func (state *analysisState) inspectStruct(pass *analysis.Pass, structName string, structType *types.Struct, fallbackPos token.Pos, inspectNested bool, enclosingPath string) {
	if structType == nil {
		return
	}

	for i := 0; i < structType.NumFields(); i++ {
		field := structType.Field(i)
		if field == nil {
			continue
		}
		rawTag := structType.Tag(i)

		state.checkField(pass, structName, field, rawTag, fallbackPos, enclosingPath)

		if !inspectNested || !isStructFieldVisibleToJSON(field, rawTag) {
			continue
		}
		nested, ok := field.Type().(*types.Struct)
		if !ok || nested == nil {
			continue
		}
		nestedPath := field.Name()
		if enclosingPath != "" {
			nestedPath = enclosingPath + "." + field.Name()
		}
		state.inspectStruct(pass, structName, nested, fallbackPos, false, nestedPath)
	}
}

func (state *analysisState) checkField(pass *analysis.Pass, structName string, field *types.Var, rawTag string, fallbackPos token.Pos, enclosingPath string) {
	if field == nil {
		return
	}
	jsonTag, hasJSONTag := lookupJSONTag(rawTag)
	if !hasJSONTag || jsonTag == "-" || !field.Exported() || !hasOmitEmpty(jsonTag) {
		return
	}

	fieldType := field.Type()
	if fieldType == nil || !isFlaggedCollection(fieldType) {
		return
	}

	localField := state.fields[field.Pos()]
	reportPos := fallbackPos
	fieldName := field.Name()
	fallbackName := fieldName
	if enclosingPath != "" {
		fallbackName = enclosingPath + "." + fieldName
	}
	if localField != nil {
		if localField.Pos().IsValid() {
			reportPos = localField.Pos()
		}
		fieldName = exportedFieldDisplayName(localField, fieldName)
	} else {
		fieldName = fallbackName
	}
	if !reportPos.IsValid() {
		return
	}
	key := reportKey{pos: reportPos, name: fallbackName}
	if localField != nil && localField.Pos().IsValid() {
		key = reportKey{pos: localField.Pos()}
	}
	if state.reported[key] {
		return
	}
	state.reported[key] = true

	typeString := types.TypeString(fieldType, types.RelativeTo(pass.Pkg))
	pass.Reportf(
		reportPos,
		"API response DTO field %s.%s (%s) must not use json \"omitempty\" on slice/map; empty collections are omitted from JSON (use a pointer *%s if optional, or drop omitempty)",
		structName,
		fieldName,
		typeString,
		typeString,
	)
}

func exportedFieldDisplayName(field *ast.Field, fallback string) string {
	if field == nil || len(field.Names) <= 1 {
		return fallback
	}
	names := make([]string, 0, len(field.Names))
	for _, name := range field.Names {
		if name != nil && ast.IsExported(name.Name) {
			names = append(names, name.Name)
		}
	}
	if len(names) == 0 {
		return fallback
	}
	return strings.Join(names, ", ")
}

func isStructFieldVisibleToJSON(field *types.Var, rawTag string) bool {
	if field == nil || !field.Exported() {
		return false
	}
	jsonTag, hasJSONTag := lookupJSONTag(rawTag)
	return !hasJSONTag || jsonTag != "-"
}

func lookupJSONTag(rawTag string) (string, bool) {
	if rawTag == "" {
		return "", false
	}
	return reflect.StructTag(rawTag).Lookup("json")
}

func hasOmitEmpty(jsonTag string) bool {
	parts := strings.Split(jsonTag, ",")
	for _, option := range parts[1:] {
		if option == "omitempty" {
			return true
		}
	}
	return false
}

func isResponseDTOName(name string) bool {
	switch {
	case strings.HasSuffix(name, "Response"),
		strings.HasSuffix(name, "Resp"),
		strings.HasSuffix(name, "DTO"),
		strings.HasSuffix(name, "View"),
		strings.HasSuffix(name, "Summary"),
		strings.HasSuffix(name, "Result"),
		strings.HasSuffix(name, "Payload"),
		strings.HasSuffix(name, "Event"),
		strings.HasSuffix(name, "Frame"),
		strings.HasSuffix(name, "Item"),
		strings.HasSuffix(name, "Record"),
		strings.HasSuffix(name, "Snapshot"),
		strings.HasSuffix(name, "Envelope"),
		strings.HasSuffix(name, "Status"):
		return true
	default:
		return false
	}
}

func isFlaggedCollection(fieldType types.Type) bool {
	if fieldType == nil || isRawMessage(fieldType) {
		return false
	}

	switch underlying := fieldType.Underlying().(type) {
	case *types.Slice:
		return !isByteSlice(underlying)
	case *types.Map:
		return true
	default:
		return false
	}
}

func isByteSlice(slice *types.Slice) bool {
	if slice == nil {
		return false
	}
	elem := types.Unalias(slice.Elem())
	if elem == nil {
		return false
	}
	basic, ok := elem.Underlying().(*types.Basic)
	if !ok || basic.Kind() != types.Uint8 {
		return false
	}
	if _, ok := elem.(*types.Named); ok && implementsJSONOrTextMarshaler(types.NewPointer(elem)) {
		return false
	}
	return true
}

func implementsJSONOrTextMarshaler(fieldType types.Type) bool {
	if fieldType == nil {
		return false
	}
	methodSet := types.NewMethodSet(fieldType)
	if methodSet == nil {
		return false
	}
	for i := 0; i < methodSet.Len(); i++ {
		fn, ok := methodSet.At(i).Obj().(*types.Func)
		if !ok || fn == nil {
			continue
		}
		switch fn.Name() {
		case "MarshalJSON", "MarshalText":
			if isMarshalMethodSignature(fn.Type()) {
				return true
			}
		}
	}
	return false
}

func isMarshalMethodSignature(methodType types.Type) bool {
	signature, ok := methodType.(*types.Signature)
	if !ok || signature == nil {
		return false
	}
	if signature.Params().Len() != 0 || signature.Results().Len() != 2 {
		return false
	}
	errType := types.Universe.Lookup("error").Type()
	if errType == nil {
		return false
	}
	bytesType := types.NewSlice(types.Typ[types.Uint8])
	return types.Identical(signature.Results().At(0).Type(), bytesType) &&
		types.Identical(signature.Results().At(1).Type(), errType)
}

func isRawMessage(fieldType types.Type) bool {
	unalias := types.Unalias(fieldType)
	named, ok := unalias.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	if obj == nil || obj.Pkg() == nil {
		return false
	}
	return obj.Pkg().Path() == "encoding/json" && obj.Name() == "RawMessage"
}
