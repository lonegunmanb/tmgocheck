package test_unix_perm_assert_unconditional

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"

	"golang.org/x/tools/go/analysis"
)

type truthSet struct {
	canTrue  bool
	canFalse bool
}

var (
	alwaysTrue   = truthSet{canTrue: true}
	alwaysFalse  = truthSet{canFalse: true}
	unknownTruth = truthSet{canTrue: true, canFalse: true}
)

func (t truthSet) negate() truthSet {
	return truthSet{canTrue: t.canFalse, canFalse: t.canTrue}
}

func boolTruth(value bool) truthSet {
	if value {
		return alwaysTrue
	}
	return alwaysFalse
}

type localBinding struct {
	expr    ast.Expr
	mutable bool
}

type localCollector struct {
	info     *types.Info
	bindings map[types.Object]*localBinding
}

// collectLocalBindings records immutable function-local variable initializers.
// Package-level variables are intentionally excluded: companion files or init
// functions can reassign them before tests run on another platform.
func collectLocalBindings(pass *analysis.Pass, file *ast.File) map[types.Object]*localBinding {
	bindings := make(map[types.Object]*localBinding)
	if pass == nil || pass.TypesInfo == nil || file == nil {
		return bindings
	}
	collector := &localCollector{info: pass.TypesInfo, bindings: bindings}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn == nil || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, collector.inspect)
	}
	return bindings
}

func (c *localCollector) inspect(node ast.Node) bool {
	switch typed := node.(type) {
	case *ast.AssignStmt:
		c.recordAssign(typed)
	case *ast.ValueSpec:
		c.recordValueSpec(typed)
	case *ast.IncDecStmt:
		if typed != nil {
			c.markMutable(typed.X)
		}
	case *ast.RangeStmt:
		if typed != nil && typed.Tok != token.DEFINE {
			c.markMutable(typed.Key)
			c.markMutable(typed.Value)
		}
	case *ast.UnaryExpr:
		if typed != nil && typed.Op == token.AND {
			c.markMutable(typed.X)
		}
	}
	return true
}

func (c *localCollector) recordAssign(stmt *ast.AssignStmt) {
	if stmt == nil {
		return
	}
	if stmt.Tok != token.DEFINE {
		for _, lhs := range stmt.Lhs {
			c.markMutable(lhs)
		}
		return
	}
	for i, lhs := range stmt.Lhs {
		id, ok := lhs.(*ast.Ident)
		if !ok || id == nil {
			c.markMutable(lhs)
			continue
		}
		if obj := c.info.Defs[id]; obj != nil {
			var expr ast.Expr
			if len(stmt.Lhs) == len(stmt.Rhs) {
				expr = stmt.Rhs[i]
			}
			c.add(obj, expr)
		} else {
			c.markObject(c.info.Uses[id])
		}
	}
}

func (c *localCollector) recordValueSpec(spec *ast.ValueSpec) {
	if spec == nil {
		return
	}
	for i, name := range spec.Names {
		obj := c.info.Defs[name]
		if obj == nil {
			continue
		}
		if _, isConst := obj.(*types.Const); isConst {
			continue
		}
		var expr ast.Expr
		if len(spec.Names) == len(spec.Values) {
			expr = spec.Values[i]
		} else if len(spec.Names) == 1 && len(spec.Values) == 1 {
			expr = spec.Values[0]
		}
		c.add(obj, expr)
	}
}

func (c *localCollector) add(obj types.Object, expr ast.Expr) {
	if obj == nil {
		return
	}
	if existing := c.bindings[obj]; existing != nil {
		existing.mutable = true
		return
	}
	c.bindings[obj] = &localBinding{expr: expr, mutable: expr == nil}
}

func (c *localCollector) markObject(obj types.Object) {
	if binding := c.bindings[obj]; binding != nil {
		binding.mutable = true
	}
}

func (c *localCollector) markMutable(expr ast.Expr) {
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed != nil {
			c.markObject(c.info.Uses[typed])
		}
	case *ast.SelectorExpr:
		if typed != nil {
			c.markMutable(typed.X)
		}
	case *ast.IndexExpr:
		if typed != nil {
			c.markMutable(typed.X)
		}
	case *ast.StarExpr:
		if typed != nil {
			c.markMutable(typed.X)
		}
	}
}

// collectConstBindings maps in-package constants to their AST initializers so
// guards such as `const onWindows = runtime.GOOS == "windows"` can be evaluated
// symbolically instead of through go/types' host-folded constant value.
func collectConstBindings(pass *analysis.Pass) map[types.Object]ast.Expr {
	consts := make(map[types.Object]ast.Expr)
	if pass == nil || pass.TypesInfo == nil {
		return consts
	}
	for _, file := range pass.Files {
		if file == nil {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			decl, ok := node.(*ast.GenDecl)
			if !ok || decl == nil || decl.Tok != token.CONST {
				return true
			}
			var previousValues []ast.Expr
			for _, spec := range decl.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || vs == nil {
					continue
				}
				values := vs.Values
				if len(values) == 0 && len(previousValues) > 0 && !exprsContainIota(previousValues) {
					values = previousValues
				}
				if len(vs.Values) > 0 {
					previousValues = vs.Values
				}
				for i, name := range vs.Names {
					obj := pass.TypesInfo.Defs[name]
					if obj == nil {
						continue
					}
					if _, isConst := obj.(*types.Const); !isConst {
						continue
					}
					var expr ast.Expr
					switch {
					case len(values) == len(vs.Names):
						expr = values[i]
					case len(vs.Names) == 1 && len(values) == 1:
						expr = values[0]
					}
					if expr != nil {
						consts[obj] = expr
					}
				}
			}
			return false
		})
	}
	return consts
}

func exprsContainIota(exprs []ast.Expr) bool {
	for _, expr := range exprs {
		found := false
		ast.Inspect(expr, func(node ast.Node) bool {
			if found {
				return false
			}
			if id, ok := node.(*ast.Ident); ok && id != nil && id.Name == "iota" {
				found = true
				return false
			}
			return true
		})
		if found {
			return true
		}
	}
	return false
}

func (c *checker) resolveLocalExpr(expr ast.Expr) ast.Expr {
	return c.resolveLocalExprDepth(expr, 0)
}

func (c *checker) resolveConstExpr(expr ast.Expr) ast.Expr {
	for depth := 0; depth < 24; depth++ {
		expr = unwrapParens(expr)
		resolved := c.resolveLocalExprDepth(expr, 0)
		if resolved != expr {
			expr = resolved
			continue
		}
		if id, ok := expr.(*ast.Ident); ok {
			if init, ok := c.constInitializer(id); ok {
				expr = init
				continue
			}
		}
		return expr
	}
	return unwrapParens(expr)
}

func (c *checker) resolveLocalExprDepth(expr ast.Expr, depth int) ast.Expr {
	if depth > 24 {
		return unwrapParens(expr)
	}
	expr = unwrapParens(expr)
	id, ok := expr.(*ast.Ident)
	if !ok || id == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return expr
	}
	obj := c.pass.TypesInfo.Uses[id]
	if obj == nil {
		obj = c.pass.TypesInfo.Defs[id]
	}
	binding := c.locals[obj]
	if binding == nil || binding.mutable || binding.expr == nil {
		return expr
	}
	return c.resolveLocalExprDepth(binding.expr, depth+1)
}

func (c *checker) constInitializer(id *ast.Ident) (ast.Expr, bool) {
	if id == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil || c.consts == nil {
		return nil, false
	}
	obj := c.pass.TypesInfo.Uses[id]
	if obj == nil {
		obj = c.pass.TypesInfo.Defs[id]
	}
	if obj == nil {
		return nil, false
	}
	if _, isConst := obj.(*types.Const); !isConst {
		return nil, false
	}
	expr, ok := c.consts[obj]
	return expr, ok
}

func (c *checker) truthOnWindows(expr ast.Expr) truthSet {
	return c.truthOnWindowsDepth(expr, 0)
}

func (c *checker) truthOnWindowsDepth(expr ast.Expr, depth int) truthSet {
	if depth > 24 || c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return unknownTruth
	}
	expr = unwrapParens(expr)
	if resolved := c.resolveLocalExprDepth(expr, 0); resolved != expr {
		return c.truthOnWindowsDepth(resolved, depth+1)
	}
	if id, ok := expr.(*ast.Ident); ok {
		if init, ok := c.constInitializer(id); ok {
			return c.truthOnWindowsDepth(init, depth+1)
		}
	}
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary != nil && unary.Op == token.NOT {
		return c.truthOnWindowsDepth(unary.X, depth+1).negate()
	}
	if bin, ok := expr.(*ast.BinaryExpr); ok && bin != nil {
		switch bin.Op {
		case token.LAND:
			left := c.truthOnWindowsDepth(bin.X, depth+1)
			right := c.truthOnWindowsDepth(bin.Y, depth+1)
			return truthSet{
				canTrue:  left.canTrue && right.canTrue,
				canFalse: left.canFalse || right.canFalse,
			}
		case token.LOR:
			left := c.truthOnWindowsDepth(bin.X, depth+1)
			right := c.truthOnWindowsDepth(bin.Y, depth+1)
			return truthSet{
				canTrue:  left.canTrue || right.canTrue,
				canFalse: left.canFalse && right.canFalse,
			}
		case token.EQL, token.NEQ:
			if result, ok := c.goosComparison(bin); ok {
				return result
			}
			if result, ok := c.goarchComparison(bin); ok {
				return result
			}
			if c.isBoolExpr(bin.X) && c.isBoolExpr(bin.Y) {
				left := c.truthOnWindowsDepth(bin.X, depth+1)
				right := c.truthOnWindowsDepth(bin.Y, depth+1)
				equal := truthSet{
					canTrue:  (left.canTrue && right.canTrue) || (left.canFalse && right.canFalse),
					canFalse: (left.canTrue && right.canFalse) || (left.canFalse && right.canTrue),
				}
				if bin.Op == token.NEQ {
					return equal.negate()
				}
				return equal
			}
		}
	}
	if !c.exprMayDependOnTarget(expr, 0) {
		if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.Bool {
			return boolTruth(constant.BoolVal(tv.Value))
		}
	}
	return unknownTruth
}

func (c *checker) goosComparison(bin *ast.BinaryExpr) (truthSet, bool) {
	if bin == nil || (bin.Op != token.EQL && bin.Op != token.NEQ) {
		return unknownTruth, false
	}
	leftGOOS := c.isRuntimeGOOS(bin.X)
	rightGOOS := c.isRuntimeGOOS(bin.Y)
	if leftGOOS && rightGOOS {
		if bin.Op == token.NEQ {
			return alwaysFalse, true
		}
		return alwaysTrue, true
	}
	var other ast.Expr
	switch {
	case leftGOOS:
		other = bin.Y
	case rightGOOS:
		other = bin.X
	default:
		return unknownTruth, false
	}
	result := unknownTruth
	if value, ok := c.resolvedString(other); ok {
		result = boolTruth(value == "windows")
	}
	if bin.Op == token.NEQ {
		result = result.negate()
	}
	return result, true
}

func (c *checker) goarchComparison(bin *ast.BinaryExpr) (truthSet, bool) {
	if bin == nil || (bin.Op != token.EQL && bin.Op != token.NEQ) {
		return unknownTruth, false
	}
	leftArch := c.isRuntimeGOARCH(bin.X)
	rightArch := c.isRuntimeGOARCH(bin.Y)
	if leftArch && rightArch {
		if bin.Op == token.NEQ {
			return alwaysFalse, true
		}
		return alwaysTrue, true
	}
	var other ast.Expr
	switch {
	case leftArch:
		other = bin.Y
	case rightArch:
		other = bin.X
	default:
		return unknownTruth, false
	}
	result := unknownTruth
	if value, ok := c.resolvedString(other); ok {
		if slices.Contains(windowsTargetArchs, value) {
			result = unknownTruth
		} else {
			result = alwaysFalse
		}
	}
	if bin.Op == token.NEQ {
		result = result.negate()
	}
	return result, true
}

func (c *checker) isRuntimeGOOS(expr ast.Expr) bool {
	return c.isRuntimeSymbol(expr, "GOOS")
}

func (c *checker) isRuntimeGOARCH(expr ast.Expr) bool {
	return c.isRuntimeSymbol(expr, "GOARCH")
}

func (c *checker) isRuntimeSymbol(expr ast.Expr, name string) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return false
	}
	expr = unwrapParens(c.resolveConstExpr(expr))
	switch typed := expr.(type) {
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil {
			return false
		}
		obj := c.pass.TypesInfo.Uses[typed.Sel]
		return obj != nil && obj.Name() == name && obj.Pkg() != nil && obj.Pkg().Path() == "runtime"
	case *ast.Ident:
		if typed == nil {
			return false
		}
		obj := c.pass.TypesInfo.Uses[typed]
		return obj != nil && obj.Name() == name && obj.Pkg() != nil && obj.Pkg().Path() == "runtime"
	}
	return false
}

func (c *checker) isBoolExpr(expr ast.Expr) bool {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	tv, ok := c.pass.TypesInfo.Types[unwrapParens(expr)]
	if !ok || tv.Type == nil {
		return false
	}
	basic, ok := types.Unalias(tv.Type).Underlying().(*types.Basic)
	return ok && basic != nil && basic.Kind() == types.Bool
}

func (c *checker) resolvedString(expr ast.Expr) (string, bool) {
	return c.staticStringDepth(expr, 0)
}

func (c *checker) staticStringDepth(expr ast.Expr, depth int) (string, bool) {
	if depth > 24 || c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return "", false
	}
	expr = unwrapParens(expr)
	if resolved := c.resolveLocalExprDepth(expr, 0); resolved != expr {
		return c.staticStringDepth(resolved, depth+1)
	}
	if id, ok := expr.(*ast.Ident); ok {
		if init, ok := c.constInitializer(id); ok {
			return c.staticStringDepth(init, depth+1)
		}
	}
	if c.exprMayDependOnTarget(expr, 0) {
		return "", false
	}
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), true
	}
	if lit, ok := expr.(*ast.BasicLit); ok && lit != nil && lit.Kind == token.STRING {
		if value, err := strconv.Unquote(lit.Value); err == nil {
			return value, true
		}
	}
	if bin, ok := expr.(*ast.BinaryExpr); ok && bin != nil && bin.Op == token.ADD {
		left, ok := c.staticStringDepth(bin.X, depth+1)
		if !ok {
			return "", false
		}
		right, ok := c.staticStringDepth(bin.Y, depth+1)
		if !ok {
			return "", false
		}
		return left + right, true
	}
	return "", false
}

func (c *checker) exprMayDependOnTarget(expr ast.Expr, depth int) bool {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil || depth > 24 {
		return false
	}
	dependent := false
	ast.Inspect(expr, func(node ast.Node) bool {
		if dependent || node == nil {
			return false
		}
		switch typed := node.(type) {
		case *ast.SelectorExpr:
			if typed == nil || typed.Sel == nil {
				return false
			}
			if isRuntimeTargetObject(c.pass.TypesInfo.Uses[typed.Sel]) {
				dependent = true
				return false
			}
		case *ast.Ident:
			if typed == nil {
				return false
			}
			obj := c.pass.TypesInfo.Uses[typed]
			if obj == nil {
				obj = c.pass.TypesInfo.Defs[typed]
			}
			if isRuntimeTargetObject(obj) {
				dependent = true
				return false
			}
			if _, isConst := obj.(*types.Const); isConst && obj != nil && obj.Pkg() != nil {
				if init, ok := c.consts[obj]; ok {
					if c.exprMayDependOnTarget(init, depth+1) {
						dependent = true
						return false
					}
				} else if c.pass.Pkg == nil || obj.Pkg().Path() != c.pass.Pkg.Path() {
					dependent = true
					return false
				}
			}
		}
		return true
	})
	return dependent
}

func isRuntimeTargetObject(obj types.Object) bool {
	if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != "runtime" {
		return false
	}
	return obj.Name() == "GOOS" || obj.Name() == "GOARCH"
}

type flowResult struct {
	fall        bool
	exit        bool
	fallThrough bool
	other       bool
	breaks      uint32
	continues   uint32
}

func (r *flowResult) merge(other flowResult) {
	if other.fall {
		r.fall = true
	}
	if other.exit {
		r.exit = true
	}
	if other.fallThrough {
		r.fallThrough = true
	}
	if other.other {
		r.other = true
	}
	r.breaks |= other.breaks
	r.continues |= other.continues
}

type controlKind uint8

const (
	controlLoop controlKind = iota
	controlSwitch
	controlSelect
)

type controlFrame struct {
	kind  controlKind
	label string
}

func (c *checker) computeWindowsReachability(file *ast.File) {
	if c == nil || file == nil {
		return
	}
	c.reachable = make(map[ast.Node]bool)
	c.frames = nil
	c.pendingLabel = ""
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			if typed == nil || typed.Body == nil {
				continue
			}
			c.walkFuncBody(typed.Body)
		case *ast.GenDecl:
			if typed == nil {
				continue
			}
			for _, spec := range typed.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || vs == nil {
					continue
				}
				for _, value := range vs.Values {
					c.markExpr(value, true)
				}
			}
		}
	}
}

func (c *checker) walkFuncBody(body *ast.BlockStmt) {
	if body == nil {
		return
	}
	savedFrames := c.frames
	savedLabel := c.pendingLabel
	c.frames = nil
	c.pendingLabel = ""
	c.walkStmtList(body.List, true)
	c.frames = savedFrames
	c.pendingLabel = savedLabel
}

func (c *checker) markNode(node ast.Node) {
	if c == nil || node == nil || c.reachable == nil {
		return
	}
	c.reachable[node] = true
}

func (c *checker) walkStmtList(statements []ast.Stmt, live bool) flowResult {
	var result flowResult
	current := live
	for _, stmt := range statements {
		if !current || stmt == nil {
			continue
		}
		out := c.walkStmt(stmt, true)
		falls := out.fall
		out.fall = false
		result.merge(out)
		current = falls
	}
	if current {
		result.fall = true
	}
	return result
}

func (c *checker) walkStmt(stmt ast.Stmt, live bool) flowResult {
	if stmt == nil || !live {
		return flowResult{}
	}
	c.markNode(stmt)
	switch typed := stmt.(type) {
	case *ast.BlockStmt:
		return c.walkStmtList(typed.List, true)
	case *ast.ExprStmt:
		c.markExpr(typed.X, true)
		if c.exprTerminates(typed.X) {
			return flowResult{exit: true}
		}
		return flowResult{fall: true}
	case *ast.AssignStmt:
		for _, lhs := range typed.Lhs {
			c.markExpr(lhs, true)
		}
		for _, rhs := range typed.Rhs {
			c.markExpr(rhs, true)
		}
		return flowResult{fall: true}
	case *ast.DeclStmt:
		if decl, ok := typed.Decl.(*ast.GenDecl); ok && decl != nil {
			for _, spec := range decl.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || vs == nil {
					continue
				}
				for _, value := range vs.Values {
					c.markExpr(value, true)
				}
			}
		}
		return flowResult{fall: true}
	case *ast.ReturnStmt:
		for _, result := range typed.Results {
			c.markExpr(result, true)
		}
		return flowResult{exit: true}
	case *ast.BranchStmt:
		return c.walkBranch(typed)
	case *ast.IfStmt:
		return c.walkIf(typed)
	case *ast.SwitchStmt:
		return c.walkSwitch(typed)
	case *ast.TypeSwitchStmt:
		return c.walkTypeSwitch(typed)
	case *ast.SelectStmt:
		return c.walkSelect(typed)
	case *ast.ForStmt:
		return c.walkFor(typed)
	case *ast.RangeStmt:
		return c.walkRange(typed)
	case *ast.GoStmt:
		c.markExpr(typed.Call, true)
		return flowResult{fall: true}
	case *ast.DeferStmt:
		c.markExpr(typed.Call, true)
		return flowResult{fall: true}
	case *ast.SendStmt:
		c.markExpr(typed.Chan, true)
		c.markExpr(typed.Value, true)
		return flowResult{fall: true}
	case *ast.IncDecStmt:
		c.markExpr(typed.X, true)
		return flowResult{fall: true}
	case *ast.LabeledStmt:
		return c.walkLabeled(typed)
	case *ast.EmptyStmt:
		return flowResult{fall: true}
	default:
		return flowResult{fall: true}
	}
}

func (c *checker) walkLabeled(stmt *ast.LabeledStmt) flowResult {
	if stmt == nil {
		return flowResult{fall: true}
	}
	switch stmt.Stmt.(type) {
	case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
		saved := c.pendingLabel
		c.pendingLabel = ""
		if stmt.Label != nil {
			c.pendingLabel = stmt.Label.Name
		}
		out := c.walkStmt(stmt.Stmt, true)
		c.pendingLabel = saved
		return out
	default:
		return c.walkStmt(stmt.Stmt, true)
	}
}

func (c *checker) takePendingLabel() string {
	label := c.pendingLabel
	c.pendingLabel = ""
	return label
}

func (c *checker) walkIf(stmt *ast.IfStmt) flowResult {
	if stmt == nil {
		return flowResult{}
	}
	if stmt.Init != nil {
		initOut := c.walkStmt(stmt.Init, true)
		if !initOut.fall {
			return initOut
		}
	}
	truth := c.truthOnWindows(stmt.Cond)
	c.markExpr(stmt.Cond, true)
	var result flowResult
	if truth.canTrue {
		result.merge(c.walkStmt(stmt.Body, true))
	}
	if stmt.Else != nil {
		if truth.canFalse {
			result.merge(c.walkStmt(stmt.Else, true))
		}
	} else if truth.canFalse {
		result.fall = true
	}
	return result
}

func (c *checker) walkSwitch(stmt *ast.SwitchStmt) flowResult {
	if stmt == nil {
		return flowResult{}
	}
	label := c.takePendingLabel()
	if stmt.Init != nil {
		initOut := c.walkStmt(stmt.Init, true)
		if !initOut.fall {
			return initOut
		}
	}
	if stmt.Tag != nil {
		c.markExpr(stmt.Tag, true)
	}
	var clauses []*ast.CaseClause
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			if clause, ok := item.(*ast.CaseClause); ok && clause != nil {
				clauses = append(clauses, clause)
			}
		}
	}
	tag := unwrapParens(stmt.Tag)
	tagless := tag == nil
	tagGOOS := tag != nil && c.isRuntimeGOOS(tag)
	matchTruths := make([]truthSet, len(clauses))
	hasDefault := false
	anyGuaranteedCase := false
	for i, clause := range clauses {
		if len(clause.List) == 0 {
			hasDefault = true
			continue
		}
		match := c.caseClauseMatchTruth(clause, tagless, tagGOOS)
		matchTruths[i] = match
		if match.canTrue && !match.canFalse {
			anyGuaranteedCase = true
		}
	}
	c.frames = append(c.frames, controlFrame{kind: controlSwitch, label: label})
	defer func() { c.frames = c.frames[:len(c.frames)-1] }()

	var result flowResult
	fallthroughLive := false
	earlierGuaranteed := false
	for i, clause := range clauses {
		isDefault := len(clause.List) == 0
		blockedByEarlier := earlierGuaranteed
		if !isDefault {
			if !blockedByEarlier {
				c.markCaseExprs(clause.List, tagless)
			}
			if matchTruths[i].canTrue && !matchTruths[i].canFalse {
				earlierGuaranteed = true
			}
		}
		var bodyLive bool
		if isDefault {
			bodyLive = fallthroughLive || !anyGuaranteedCase
		} else {
			bodyLive = fallthroughLive || (!blockedByEarlier && matchTruths[i].canTrue)
		}
		fallthroughLive = false
		if !bodyLive {
			continue
		}
		out := c.walkStmtList(clause.Body, true)
		if out.fall || out.breaks&1 != 0 {
			result.fall = true
		}
		if out.fallThrough {
			fallthroughLive = true
		}
		result.exit = result.exit || out.exit
		result.other = result.other || out.other
		result.breaks |= out.breaks >> 1
		result.continues |= out.continues >> 1
	}
	if !hasDefault && !anyGuaranteedCase {
		result.fall = true
	}
	return result
}

func (c *checker) caseClauseMatchTruth(clause *ast.CaseClause, tagless, tagGOOS bool) truthSet {
	if clause == nil || len(clause.List) == 0 {
		return unknownTruth
	}
	result := alwaysFalse
	for _, expr := range clause.List {
		var item truthSet
		switch {
		case tagless:
			item = c.truthOnWindows(expr)
		case tagGOOS:
			if c.isRuntimeGOOS(expr) {
				item = alwaysTrue
			} else if value, ok := c.resolvedString(expr); ok {
				item = boolTruth(value == "windows")
			} else {
				item = unknownTruth
			}
		default:
			item = unknownTruth
		}
		result = truthSet{
			canTrue:  result.canTrue || item.canTrue,
			canFalse: result.canFalse && item.canFalse,
		}
	}
	return result
}

func (c *checker) markCaseExprs(exprs []ast.Expr, tagless bool) {
	remaining := true
	for _, expr := range exprs {
		if !remaining {
			break
		}
		c.markExpr(expr, true)
		if tagless {
			remaining = c.truthOnWindows(expr).canFalse
		}
	}
}

func (c *checker) walkTypeSwitch(stmt *ast.TypeSwitchStmt) flowResult {
	if stmt == nil {
		return flowResult{}
	}
	label := c.takePendingLabel()
	if stmt.Init != nil {
		initOut := c.walkStmt(stmt.Init, true)
		if !initOut.fall {
			return initOut
		}
	}
	if stmt.Assign != nil {
		c.walkStmt(stmt.Assign, true)
	}
	var clauses []*ast.CaseClause
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			if clause, ok := item.(*ast.CaseClause); ok && clause != nil {
				clauses = append(clauses, clause)
			}
		}
	}
	c.frames = append(c.frames, controlFrame{kind: controlSwitch, label: label})
	defer func() { c.frames = c.frames[:len(c.frames)-1] }()
	var result flowResult
	hasDefault := false
	for _, clause := range clauses {
		if len(clause.List) == 0 {
			hasDefault = true
		}
		out := c.walkStmtList(clause.Body, true)
		if out.fall || out.breaks&1 != 0 {
			result.fall = true
		}
		result.exit = result.exit || out.exit
		result.other = result.other || out.other
		result.breaks |= out.breaks >> 1
		result.continues |= out.continues >> 1
	}
	if !hasDefault {
		result.fall = true
	}
	return result
}

func (c *checker) walkSelect(stmt *ast.SelectStmt) flowResult {
	if stmt == nil {
		return flowResult{}
	}
	label := c.takePendingLabel()
	c.frames = append(c.frames, controlFrame{kind: controlSelect, label: label})
	defer func() { c.frames = c.frames[:len(c.frames)-1] }()
	if stmt.Body == nil || len(stmt.Body.List) == 0 {
		return flowResult{}
	}
	var result flowResult
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		if clause.Comm != nil {
			c.walkStmt(clause.Comm, true)
		}
		out := c.walkStmtList(clause.Body, true)
		if out.fall || out.breaks&1 != 0 {
			result.fall = true
		}
		result.exit = result.exit || out.exit
		result.other = result.other || out.other
		result.breaks |= out.breaks >> 1
		result.continues |= out.continues >> 1
	}
	return result
}

func (c *checker) walkFor(stmt *ast.ForStmt) flowResult {
	if stmt == nil {
		return flowResult{}
	}
	label := c.takePendingLabel()
	if stmt.Init != nil {
		initOut := c.walkStmt(stmt.Init, true)
		if !initOut.fall {
			return initOut
		}
	}
	condTruth := alwaysTrue
	if stmt.Cond != nil {
		condTruth = c.truthOnWindows(stmt.Cond)
		c.markExpr(stmt.Cond, true)
	}
	c.frames = append(c.frames, controlFrame{kind: controlLoop, label: label})
	var bodyOut flowResult
	if condTruth.canTrue {
		bodyOut = c.walkStmt(stmt.Body, true)
	}
	c.frames = c.frames[:len(c.frames)-1]
	var postOut flowResult
	if stmt.Post != nil && (bodyOut.fall || bodyOut.continues&1 != 0) {
		postOut = c.walkStmt(stmt.Post, true)
	}
	var result flowResult
	result.exit = bodyOut.exit || postOut.exit
	result.other = bodyOut.other || postOut.other
	result.breaks = (bodyOut.breaks >> 1) | (postOut.breaks >> 1)
	result.continues = (bodyOut.continues >> 1) | (postOut.continues >> 1)
	if condTruth.canFalse || bodyOut.breaks&1 != 0 {
		result.fall = true
	}
	return result
}

func (c *checker) walkRange(stmt *ast.RangeStmt) flowResult {
	if stmt == nil {
		return flowResult{}
	}
	label := c.takePendingLabel()
	c.markExpr(stmt.X, true)
	if stmt.Tok == token.ASSIGN {
		c.markExpr(stmt.Key, true)
		c.markExpr(stmt.Value, true)
	}
	c.frames = append(c.frames, controlFrame{kind: controlLoop, label: label})
	bodyOut := c.walkStmt(stmt.Body, true)
	c.frames = c.frames[:len(c.frames)-1]
	var result flowResult
	result.exit = bodyOut.exit
	result.other = bodyOut.other
	result.breaks = bodyOut.breaks >> 1
	result.continues = bodyOut.continues >> 1
	mayBeEmpty := true
	if value, ok := c.constantInt64(stmt.X); ok && value > 0 {
		mayBeEmpty = false
	}
	if mayBeEmpty || bodyOut.fall || bodyOut.breaks&1 != 0 {
		result.fall = true
	}
	return result
}

func (c *checker) walkBranch(stmt *ast.BranchStmt) flowResult {
	if stmt == nil {
		return flowResult{fall: true}
	}
	switch stmt.Tok {
	case token.BREAK:
		if index, ok := c.findBranchTarget(stmt.Label, false); ok {
			if distance := len(c.frames) - 1 - index; distance >= 0 && distance < 32 {
				return flowResult{breaks: 1 << uint(distance)}
			}
		}
		return flowResult{other: true}
	case token.CONTINUE:
		if index, ok := c.findBranchTarget(stmt.Label, true); ok {
			if distance := len(c.frames) - 1 - index; distance >= 0 && distance < 32 {
				return flowResult{continues: 1 << uint(distance)}
			}
		}
		return flowResult{other: true}
	case token.FALLTHROUGH:
		return flowResult{fallThrough: true}
	case token.GOTO:
		return flowResult{other: true}
	default:
		return flowResult{fall: true}
	}
}

func (c *checker) findBranchTarget(label *ast.Ident, loopOnly bool) (int, bool) {
	if label != nil {
		for i := len(c.frames) - 1; i >= 0; i-- {
			frame := c.frames[i]
			if frame.label == label.Name {
				if loopOnly && frame.kind != controlLoop {
					return -1, false
				}
				return i, true
			}
		}
		return -1, false
	}
	for i := len(c.frames) - 1; i >= 0; i-- {
		if loopOnly && c.frames[i].kind != controlLoop {
			continue
		}
		return i, true
	}
	return -1, false
}

func (c *checker) markExpr(expr ast.Expr, live bool) {
	if expr == nil || !live {
		return
	}
	c.markNode(expr)
	switch typed := expr.(type) {
	case *ast.ParenExpr:
		c.markExpr(typed.X, true)
	case *ast.UnaryExpr:
		c.markExpr(typed.X, true)
	case *ast.BinaryExpr:
		c.markExpr(typed.X, true)
		switch typed.Op {
		case token.LAND:
			c.markExpr(typed.Y, c.truthOnWindows(typed.X).canTrue)
		case token.LOR:
			c.markExpr(typed.Y, c.truthOnWindows(typed.X).canFalse)
		default:
			c.markExpr(typed.Y, true)
		}
	case *ast.CallExpr:
		c.markExpr(typed.Fun, true)
		for _, arg := range typed.Args {
			c.markExpr(arg, true)
		}
	case *ast.SelectorExpr:
		c.markExpr(typed.X, true)
	case *ast.IndexExpr:
		c.markExpr(typed.X, true)
		c.markExpr(typed.Index, true)
	case *ast.IndexListExpr:
		c.markExpr(typed.X, true)
		for _, index := range typed.Indices {
			c.markExpr(index, true)
		}
	case *ast.SliceExpr:
		c.markExpr(typed.X, true)
		c.markExpr(typed.Low, true)
		c.markExpr(typed.High, true)
		c.markExpr(typed.Max, true)
	case *ast.StarExpr:
		c.markExpr(typed.X, true)
	case *ast.TypeAssertExpr:
		c.markExpr(typed.X, true)
	case *ast.KeyValueExpr:
		c.markExpr(typed.Key, true)
		c.markExpr(typed.Value, true)
	case *ast.CompositeLit:
		for _, elt := range typed.Elts {
			c.markExpr(elt, true)
		}
	case *ast.FuncLit:
		c.walkFuncBody(typed.Body)
	}
}

func (c *checker) constantInt64(expr ast.Expr) (int64, bool) {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return 0, false
	}
	tv, ok := c.pass.TypesInfo.Types[unwrapParens(expr)]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	return constant.Int64Val(tv.Value)
}

func (c *checker) exprTerminates(expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	expr = unwrapParens(expr)
	call, ok := expr.(*ast.CallExpr)
	if !ok || call == nil {
		return false
	}
	if id, ok := unwrapParens(call.Fun).(*ast.Ident); ok && id != nil && c.pass != nil && c.pass.TypesInfo != nil {
		if builtin, ok := c.pass.TypesInfo.Uses[id].(*types.Builtin); ok && builtin.Name() == "panic" {
			return true
		}
	}
	fn := c.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	switch fn.Pkg().Path() {
	case "os":
		return fn.Name() == "Exit"
	case "runtime":
		return fn.Name() == "Goexit"
	case "testing":
		return isTestingTerminator(fn.Name())
	default:
		return false
	}
}

func isTestingTerminator(name string) bool {
	switch name {
	case "Skip", "Skipf", "SkipNow", "FailNow", "Fatal", "Fatalf":
		return true
	default:
		return false
	}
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
		if fun == nil || fun.Sel == nil {
			return nil
		}
		fn, _ := c.pass.TypesInfo.Uses[fun.Sel].(*types.Func)
		return fn
	default:
		return nil
	}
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
