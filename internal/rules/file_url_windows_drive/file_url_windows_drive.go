// Package file_url_windows_drive defines a go/analysis rule that flags file://
// URLs constructed from filesystem paths that may be Windows drive paths.
package file_url_windows_drive

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const diagnosticMessage = "file URL built from a filesystem path may become file://C:/... for Windows drive paths; prefix the path with a leading slash (e.g. \"file:///\" + strings.TrimLeft(filepath.ToSlash(path), \"/\")), or for url.URL ensure Path already begins with a leading slash before a drive letter (e.g. Path: \"/\" + strings.TrimLeft(filepath.ToSlash(path), \"/\"))"

// Analyzer reports file:// URL construction from filesystem paths that can
// produce malformed file://C:/... URLs on Windows.
var Analyzer = &analysis.Analyzer{
	Name:     "file_url_windows_drive",
	Doc:      "file_url_windows_drive reports file:// URLs built by string concatenation or fmt formatting from filesystem paths that may be Windows drive paths (C:\\...), which produce malformed file://C:/... URLs; prefix the path with a leading slash (e.g. file:/// + path without its leading slash), or with url.URL ensure Path already begins with a leading slash before a drive letter (e.g. Path: \"/\" + strings.TrimLeft(filepath.ToSlash(path), \"/\"))",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass              *analysis.Pass
	reported          map[token.Pos]bool
	pkgFacts          varFacts
	pkgMutated        map[types.Object]bool
	summaries         map[*types.Func]bool
	gotoLabels        map[string]bool
	suppressReports   bool
	collectingReturns bool
	allReturnsRooted  bool
	returnCount       int
	currentBody       *ast.BlockStmt
}

func run(pass *analysis.Pass) (any, error) {
	if pass == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil {
		return nil, nil
	}

	mutated := collectMutatedPackageObjects(pass)
	c := &checker{
		pass:       pass,
		reported:   make(map[token.Pos]bool),
		pkgFacts:   collectPackageFacts(pass, mutated),
		pkgMutated: mutated,
	}
	c.summaries = c.collectSlashHelperSummaries()
	c.checkPackageInitializers()
	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil {
			return
		}
		c.checkFile(file)
	})

	return nil, nil
}

func (c *checker) checkFile(file *ast.File) {
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Body != nil {
				c.checkFunctionBody(d.Body)
			}
		case *ast.GenDecl:
			if d.Tok != token.CONST {
				continue
			}
			state := flowState{guards: make(proofEnv), rooted: make(proofEnv), facts: cloneFacts(c.pkgFacts)}
			for _, spec := range d.Specs {
				valueSpec, ok := spec.(*ast.ValueSpec)
				if !ok || valueSpec == nil {
					continue
				}
				for _, value := range valueSpec.Values {
					c.walkExpr(value, state)
				}
			}
		}
	}
}

func (c *checker) checkPackageInitializers() {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	initFacts := make(varFacts)
	for _, init := range c.pass.TypesInfo.InitOrder {
		if init == nil || init.Rhs == nil {
			continue
		}
		hasCall := exprContainsCall(init.Rhs)
		if hasCall {
			c.invalidateMutatedFacts(initFacts)
		}
		state := flowState{
			guards: make(proofEnv),
			rooted: make(proofEnv),
			facts:  cloneFacts(initFacts),
		}
		c.walkExpr(init.Rhs, state)
		if len(init.Lhs) == 1 && init.Lhs[0] != nil {
			if value, ok := c.evalString(init.Rhs, initFacts); ok {
				initFacts[init.Lhs[0]] = value
			} else {
				delete(initFacts, init.Lhs[0])
			}
		} else {
			for _, lhs := range init.Lhs {
				if lhs != nil {
					delete(initFacts, lhs)
				}
			}
		}
		if hasCall {
			c.invalidateMutatedFacts(initFacts)
		}
	}
}

func (c *checker) invalidateMutatedFacts(facts varFacts) {
	for obj := range c.pkgMutated {
		delete(facts, obj)
	}
}

func exprContainsCall(expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	found := false
	ast.Inspect(expr, func(node ast.Node) bool {
		if _, ok := node.(*ast.CallExpr); ok {
			found = true
			return false
		}
		return true
	})
	return found
}

func (c *checker) checkFunctionBody(body *ast.BlockStmt) {
	previousLabels := c.gotoLabels
	c.gotoLabels = c.collectGotoLabels(body)
	defer func() { c.gotoLabels = previousLabels }()
	previousBody := c.currentBody
	c.currentBody = body
	defer func() { c.currentBody = previousBody }()

	addressTaken, closureMutated := c.functionMetadata(body)
	state := flowState{
		guards:         make(proofEnv),
		rooted:         make(proofEnv),
		facts:          cloneFacts(c.pkgFacts),
		addressTaken:   addressTaken,
		closureMutated: closureMutated,
	}
	c.walkBlockOut(body.List, state)
}

func (c *checker) report(pos token.Pos, message string) {
	if c == nil || c.suppressReports || c.pass == nil || pos == token.NoPos {
		return
	}
	if c.reported[pos] {
		return
	}
	c.reported[pos] = true
	c.pass.Reportf(pos, "%s", message)
}

func collectPackageFacts(pass *analysis.Pass, mutated map[types.Object]bool) varFacts {
	facts := make(varFacts)
	if pass == nil || pass.TypesInfo == nil {
		return facts
	}
	for _, file := range pass.Files {
		collectFilePackageFacts(pass, file, facts)
	}
	if len(facts) == 0 {
		return facts
	}
	for obj := range mutated {
		delete(facts, obj)
	}
	return facts
}

func collectFilePackageFacts(pass *analysis.Pass, file *ast.File, facts varFacts) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen == nil || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok || valueSpec == nil {
				continue
			}
			collectValueSpecFacts(pass, valueSpec, facts)
		}
	}
}

func collectValueSpecFacts(pass *analysis.Pass, valueSpec *ast.ValueSpec, facts varFacts) {
	if len(valueSpec.Names) != len(valueSpec.Values) {
		return
	}
	for i, name := range valueSpec.Names {
		if name == nil || name.Name == "_" {
			continue
		}
		obj := identObject(pass, name)
		if obj == nil {
			continue
		}
		if obj.Exported() {
			continue
		}
		if value, ok := constantStringValue(pass, valueSpec.Values[i]); ok {
			facts[obj] = value
		}
	}
}

func collectMutatedPackageObjects(pass *analysis.Pass) map[types.Object]bool {
	mutated := make(map[types.Object]bool)
	if pass == nil || pass.TypesInfo == nil {
		return mutated
	}
	for _, file := range pass.Files {
		ast.Inspect(file, func(node ast.Node) bool {
			markMutatedNode(pass, node, mutated)
			return true
		})
	}
	return mutated
}

func markMutatedNode(pass *analysis.Pass, node ast.Node, mutated map[types.Object]bool) {
	switch n := node.(type) {
	case *ast.AssignStmt:
		for _, lhs := range n.Lhs {
			markAssigned(pass, lhs, mutated)
		}
	case *ast.IncDecStmt:
		markAssigned(pass, n.X, mutated)
	case *ast.RangeStmt:
		markAssigned(pass, n.Key, mutated)
		markAssigned(pass, n.Value, mutated)
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			markAssigned(pass, n.X, mutated)
		}
	}
}

func markAssigned(pass *analysis.Pass, expr ast.Expr, assigned map[types.Object]bool) {
	if expr == nil {
		return
	}
	if obj := assignedObject(pass, expr); obj != nil {
		assigned[obj] = true
	}
}
