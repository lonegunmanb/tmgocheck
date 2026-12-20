// Package putvaluefield defines a go/analysis rule that flags bare value
// fields on update/PUT/PATCH request DTOs.
package putvaluefield

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports update/PUT request DTO fields that use bare value types.
var Analyzer = &analysis.Analyzer{
	Name:     "putvaluefield",
	Doc:      "putvaluefield reports update/PUT request DTO fields that use bare value types and cannot distinguish omitted fields from explicit zero values",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type reportKey struct {
	pos  token.Pos
	name string
}

func run(pass *analysis.Pass) (any, error) {
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil || pass.TypesInfo == nil {
		return nil, nil
	}

	var files []*ast.File
	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil || ast.IsGenerated(file) {
			return
		}
		files = append(files, file)
	})

	reported := make(map[reportKey]bool)
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			typeSpec, ok := node.(*ast.TypeSpec)
			if !ok || typeSpec == nil || typeSpec.Name == nil {
				return true
			}
			if typeSpec.Assign.IsValid() {
				return true
			}
			if _, ok := ast.Unparen(typeSpec.Type).(*ast.StructType); !ok {
				return true
			}
			if !isMutationRequestName(typeSpec.Name.Name) {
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
			if !structHasJSONTaggedExportedField(structType) {
				return true
			}

			inspectStruct(pass, file, typeSpec.Name.Name, structType, typeSpec, reported)
			return true
		})
	}

	return nil, nil
}

func underlyingStruct(t types.Type) (*types.Struct, bool) {
	if t == nil {
		return nil, false
	}
	t = types.Unalias(t)
	if t == nil {
		return nil, false
	}
	structType, ok := t.Underlying().(*types.Struct)
	if !ok || structType == nil {
		return nil, false
	}
	return structType, true
}

func nestedStructType(t types.Type) (*types.Struct, bool) {
	if t == nil {
		return nil, false
	}
	t = types.Unalias(t)
	if t == nil {
		return nil, false
	}
	if structType, ok := t.(*types.Struct); ok && structType != nil {
		return structType, true
	}
	ptr, ok := t.(*types.Pointer)
	if !ok || ptr == nil || ptr.Elem() == nil {
		return nil, false
	}
	elem := types.Unalias(ptr.Elem())
	if elem == nil {
		return nil, false
	}
	structType, ok := elem.(*types.Struct)
	if !ok || structType == nil {
		return nil, false
	}
	return structType, true
}

func structHasJSONTaggedExportedField(structType *types.Struct) bool {
	if structType == nil {
		return false
	}
	for i := 0; i < structType.NumFields(); i++ {
		field := structType.Field(i)
		if field == nil || !field.Exported() {
			continue
		}
		if _, hasJSONTag := lookupJSONTag(structType.Tag(i)); hasJSONTag {
			return true
		}
		nested, ok := nestedStructType(field.Type())
		if !ok || nested == nil {
			continue
		}
		for j := 0; j < nested.NumFields(); j++ {
			nestedField := nested.Field(j)
			if nestedField == nil || !nestedField.Exported() {
				continue
			}
			if _, hasJSONTag := lookupJSONTag(nested.Tag(j)); hasJSONTag {
				return true
			}
		}
	}
	return false
}

func inspectStruct(pass *analysis.Pass, file *ast.File, structName string, structType *types.Struct, scope ast.Node, reported map[reportKey]bool) {
	inspectFields(pass, file, structName, structType, scope, true, reported)
}

func inspectFields(pass *analysis.Pass, file *ast.File, structName string, structType *types.Struct, scope ast.Node, allowNested bool, reported map[reportKey]bool) {
	if structType == nil {
		return
	}

	for i := 0; i < structType.NumFields(); i++ {
		field := structType.Field(i)
		if field == nil {
			continue
		}
		rawTag := structType.Tag(i)
		jsonTag, hasJSONTag := lookupJSONTag(rawTag)

		if field.Exported() && hasJSONTag && jsonTag != "-" && isFlaggedFieldType(field.Type()) {
			reportField(pass, file, structName, field, scope, reported)
		}

		if !allowNested {
			continue
		}
		if !field.Exported() || (hasJSONTag && jsonTag == "-") {
			continue
		}
		nested, ok := nestedStructType(field.Type())
		if !ok || nested == nil {
			continue
		}
		inspectFields(pass, file, structName, nested, scope, false, reported)
	}
}

func isFlaggedFieldType(fieldType types.Type) bool {
	if fieldType == nil {
		return false
	}
	unalias := types.Unalias(fieldType)
	if unalias == nil {
		return false
	}
	basic, ok := unalias.Underlying().(*types.Basic)
	if !ok || basic == nil {
		return false
	}

	switch basic.Kind() {
	case types.Bool,
		types.Int, types.Int8, types.Int16, types.Int32, types.Int64,
		types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64, types.Uintptr,
		types.Float32, types.Float64:
		return true
	case types.String:
		_, named := unalias.(*types.Named)
		return named
	default:
		return false
	}
}

func reportField(pass *analysis.Pass, file *ast.File, structName string, field *types.Var, scope ast.Node, reported map[reportKey]bool) {
	if pass == nil || field == nil {
		return
	}
	pos := field.Pos()
	if !pos.IsValid() {
		return
	}
	if scope != nil && (pos < scope.Pos() || pos >= scope.End()) {
		return
	}
	key := reportKey{pos: pos, name: field.Name()}
	if reported[key] {
		return
	}
	reported[key] = true

	typeString := types.TypeString(field.Type(), fileQualifier(pass, file))
	pass.Reportf(
		pos,
		"update/PUT request DTO field %s.%s (%s) uses bare value type; use a pointer (*%s) so omitted fields cannot silently overwrite existing state with zero values",
		structName,
		field.Name(),
		typeString,
		typeString,
	)
}

func fileQualifier(pass *analysis.Pass, file *ast.File) types.Qualifier {
	names := make(map[string]string)
	dots := make(map[string]bool)
	if file != nil {
		for _, spec := range file.Imports {
			if spec == nil || spec.Path == nil {
				continue
			}
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			if spec.Name == nil {
				continue
			}
			switch spec.Name.Name {
			case "_":
				continue
			case ".":
				dots[path] = true
			default:
				names[path] = spec.Name.Name
			}
		}
	}

	return func(other *types.Package) string {
		if other == nil || (pass != nil && other == pass.Pkg) {
			return ""
		}
		if name, ok := names[other.Path()]; ok {
			return name
		}
		if dots[other.Path()] {
			return ""
		}
		return other.Name()
	}
}

func lookupJSONTag(rawTag string) (string, bool) {
	if rawTag == "" {
		return "", false
	}
	return reflect.StructTag(rawTag).Lookup("json")
}

func isMutationRequestName(name string) bool {
	for _, suffix := range [...]string{
		"PutRequest",
		"PutReq",
		"UpdateRequest",
		"UpdateReq",
		"PatchRequest",
		"PatchReq",
		"PolicyRequest",
		"PolicyReq",
		"GovernanceRequest",
		"GovernanceReq",
		"SetRequest",
		"SetReq",
	} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}
