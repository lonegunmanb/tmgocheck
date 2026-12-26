// Package test_tempdir_unclosed_resource defines a go/analysis rule that flags
// resources opened under t.TempDir() in *_test.go files that are never closed,
// returned, or handed off to a closed/returned parent.
//
// Leaving file or database handles open under t.TempDir() leaks descriptors and
// causes t.TempDir() cleanup (os.RemoveAll) to fail on Windows with sharing
// violations.
package test_tempdir_unclosed_resource

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports closer resources opened under t.TempDir() in test files that
// are not closed, returned, or handed off to a closed or returned parent.
var Analyzer = &analysis.Analyzer{
	Name: "test_tempdir_unclosed_resource",
	Doc: "test_tempdir_unclosed_resource reports resources with a Close() method opened under t.TempDir() " +
		"in *_test.go files that are not closed via defer, t.Cleanup, or direct call, returned to the caller, " +
		"or handed off to a parent whose Close() is registered or returned",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type paramCloseKey struct {
	fn  *types.Func
	idx int
}

type checker struct {
	pass           *analysis.Pass
	reported       map[token.Pos]bool
	funcDecls      map[*types.Func]*ast.FuncDecl
	selfCleanMemo  map[*types.Func]bool
	paramCloseMemo map[paramCloseKey]bool
	fluentMemo     map[*types.Func]bool
}

func run(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil {
		return nil, nil
	}

	c := &checker{
		pass:           pass,
		reported:       make(map[token.Pos]bool),
		funcDecls:      indexFuncDecls(pass),
		selfCleanMemo:  make(map[*types.Func]bool),
		paramCloseMemo: make(map[paramCloseKey]bool),
		fluentMemo:     make(map[*types.Func]bool),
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

func indexFuncDecls(pass *analysis.Pass) map[*types.Func]*ast.FuncDecl {
	decls := make(map[*types.Func]*ast.FuncDecl)
	if pass == nil || pass.TypesInfo == nil {
		return decls
	}
	for _, file := range pass.Files {
		if file == nil {
			continue
		}
		for _, decl := range file.Decls {
			fnDecl, ok := decl.(*ast.FuncDecl)
			if !ok || fnDecl == nil || fnDecl.Name == nil {
				continue
			}
			if fnObj, ok := pass.TypesInfo.Defs[fnDecl.Name].(*types.Func); ok && fnObj != nil {
				decls[fnObj] = fnDecl
			}
		}
	}
	return decls
}

func (c *checker) skipFile(file *ast.File) bool {
	if file == nil || ast.IsGenerated(file) {
		return true
	}
	return !c.isPhysicalTestFile(file.Pos())
}

func (c *checker) isPhysicalTestFile(pos token.Pos) bool {
	if c == nil || c.pass == nil || c.pass.Fset == nil {
		return false
	}
	return strings.HasSuffix(c.pass.Fset.PositionFor(pos, false).Filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			if typed != nil && typed.Body != nil {
				c.analyzeFunc(typed.Type, typed.Recv, typed.Body, nil, nil)
			}
		case *ast.GenDecl:
			c.checkGenDecl(typed)
		}
	}
}

func (c *checker) checkGenDecl(decl *ast.GenDecl) {
	if decl == nil || decl.Tok != token.VAR {
		return
	}
	for _, spec := range decl.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || vs == nil {
			continue
		}
		for _, val := range vs.Values {
			c.inspectTopLevelExpr(val)
		}
	}
}

func (c *checker) inspectTopLevelExpr(expr ast.Expr) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(node ast.Node) bool {
		lit, ok := node.(*ast.FuncLit)
		if !ok || lit == nil || lit.Body == nil {
			return true
		}
		c.analyzeFunc(lit.Type, nil, lit.Body, nil, nil)
		return false
	})
}

func (c *checker) report(call *ast.CallExpr, typeName string) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(
		call.Pos(),
		"resource of type %s opened under t.TempDir() is not closed; close it with defer or t.Cleanup so temporary directory cleanup does not fail on open handles",
		typeName,
	)
}
