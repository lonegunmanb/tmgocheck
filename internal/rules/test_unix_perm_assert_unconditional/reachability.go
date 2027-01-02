package test_unix_perm_assert_unconditional

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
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

type localBinding struct {
	expr    ast.Expr
	mutable bool
}

type localCollector struct {
	info     *types.Info
	bindings map[types.Object]*localBinding
}

func collectLocalBindings(pass *analysis.Pass, file *ast.File) map[types.Object]*localBinding {
	bindings := make(map[types.Object]*localBinding)
	if pass == nil || pass.TypesInfo == nil || file == nil {
		return bindings
	}
	collector := &localCollector{info: pass.TypesInfo, bindings: bindings}
	ast.Inspect(file, collector.inspect)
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

func (c *checker) resolveLocalExpr(expr ast.Expr) ast.Expr {
	return c.resolveLocalExprDepth(expr, 0)
}

func (c *checker) resolveConstExpr(expr ast.Expr) ast.Expr {
	for depth := 0; depth < 16; depth++ {
		expr = unwrapParens(expr)
		resolved := c.resolveLocalExprDepth(expr, 0)
		if resolved == expr {
			return expr
		}
		expr = resolved
	}
	return unwrapParens(expr)
}

func (c *checker) resolveLocalExprDepth(expr ast.Expr, depth int) ast.Expr {
	if depth > 16 {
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

func (c *checker) truthOnWindows(expr ast.Expr) truthSet {
	return c.truthOnWindowsDepth(expr, 0)
}

func (c *checker) truthOnWindowsDepth(expr ast.Expr, depth int) truthSet {
	if depth > 16 || c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return unknownTruth
	}
	expr = unwrapParens(expr)
	if resolved := c.resolveLocalExprDepth(expr, 0); resolved != expr {
		return c.truthOnWindowsDepth(resolved, depth+1)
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
		}
	}
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.Bool {
		if constant.BoolVal(tv.Value) {
			return alwaysTrue
		}
		return alwaysFalse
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
		result := alwaysTrue
		if bin.Op == token.NEQ {
			result = alwaysFalse
		}
		return result, true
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
		if value == "windows" {
			result = alwaysTrue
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
		return obj != nil && obj.Name() == "GOOS" && obj.Pkg() != nil && obj.Pkg().Path() == "runtime"
	case *ast.Ident:
		if typed == nil {
			return false
		}
		obj := c.pass.TypesInfo.Uses[typed]
		return obj != nil && obj.Name() == "GOOS" && obj.Pkg() != nil && obj.Pkg().Path() == "runtime"
	}
	return false
}

func (c *checker) resolvedString(expr ast.Expr) (string, bool) {
	return c.staticStringDepth(expr, 0)
}

func (c *checker) staticStringDepth(expr ast.Expr, depth int) (string, bool) {
	if depth > 16 || c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return "", false
	}
	expr = unwrapParens(expr)
	if resolved := c.resolveLocalExprDepth(expr, 0); resolved != expr {
		return c.staticStringDepth(resolved, depth+1)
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

func (c *checker) unreachableOnWindows(stack []ast.Node) bool {
	if c == nil {
		return false
	}
	for i := len(stack) - 1; i >= 0; i-- {
		if c.branchUnreachableOnWindows(stack, i) {
			return true
		}
	}
	return c.precedingTerminatesOnWindows(stack)
}

func (c *checker) branchUnreachableOnWindows(stack []ast.Node, index int) bool {
	if index < 0 || index+1 >= len(stack) {
		return false
	}
	child := stack[index+1]
	switch parent := stack[index].(type) {
	case *ast.IfStmt:
		if parent == nil {
			return false
		}
		if parent.Body == child {
			return !c.truthOnWindows(parent.Cond).canTrue
		}
		if parent.Else == child {
			return !c.truthOnWindows(parent.Cond).canFalse
		}
	case *ast.BinaryExpr:
		if parent == nil {
			return false
		}
		if parent.Op == token.LAND && parent.Y == child {
			return !c.truthOnWindows(parent.X).canTrue
		}
		if parent.Op == token.LOR && parent.Y == child {
			return !c.truthOnWindows(parent.X).canFalse
		}
	case *ast.SwitchStmt:
		if parent == nil {
			return false
		}
		if clause := caseClauseInStack(stack, index); clause != nil {
			return !c.switchClauseReachableOnWindows(parent, clause)
		}
	}
	return false
}

func caseClauseInStack(stack []ast.Node, index int) *ast.CaseClause {
	for i := index + 1; i < len(stack); i++ {
		if clause, ok := stack[i].(*ast.CaseClause); ok {
			return clause
		}
		if _, ok := stack[i].(*ast.FuncLit); ok {
			return nil
		}
	}
	return nil
}

func (c *checker) switchClauseReachableOnWindows(stmt *ast.SwitchStmt, clause *ast.CaseClause) bool {
	if stmt == nil || clause == nil {
		return true
	}
	if len(clause.List) == 0 {
		return c.defaultClauseReachableOnWindows(stmt)
	}
	tag := unwrapParens(stmt.Tag)
	if tag == nil {
		for _, expr := range clause.List {
			if c.truthOnWindows(expr).canTrue {
				return true
			}
		}
		return false
	}
	if c.isRuntimeGOOS(tag) {
		for _, expr := range clause.List {
			if c.isRuntimeGOOS(expr) {
				return true
			}
			value, ok := c.resolvedString(expr)
			if !ok || value == "windows" {
				return true
			}
		}
		return false
	}
	return true
}

func (c *checker) defaultClauseReachableOnWindows(stmt *ast.SwitchStmt) bool {
	if stmt == nil || stmt.Body == nil {
		return true
	}
	if c.defaultReachedByFallthrough(stmt) {
		return true
	}
	tag := unwrapParens(stmt.Tag)
	if tag == nil {
		return !c.taglessSwitchGuaranteedOnWindows(stmt)
	}
	if c.isRuntimeGOOS(tag) {
		return !c.goosSwitchGuaranteedOnWindows(stmt)
	}
	return true
}

func (c *checker) defaultReachedByFallthrough(stmt *ast.SwitchStmt) bool {
	if stmt == nil || stmt.Body == nil {
		return false
	}
	var clauses []*ast.CaseClause
	defaultIndex := -1
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if len(clause.List) == 0 && defaultIndex < 0 {
			defaultIndex = len(clauses)
		}
		clauses = append(clauses, clause)
	}
	if defaultIndex <= 0 {
		return false
	}
	for i := defaultIndex - 1; i >= 0; i-- {
		if !clauseEndsWithFallthrough(clauses[i]) {
			return false
		}
		if c.switchClauseReachableOnWindows(stmt, clauses[i]) {
			return true
		}
	}
	return false
}

func clauseEndsWithFallthrough(clause *ast.CaseClause) bool {
	if clause == nil || len(clause.Body) == 0 {
		return false
	}
	branch, ok := clause.Body[len(clause.Body)-1].(*ast.BranchStmt)
	return ok && branch != nil && branch.Tok == token.FALLTHROUGH
}

func (c *checker) precedingTerminatesOnWindows(stack []ast.Node) bool {
	for i := 0; i+1 < len(stack); i++ {
		child := stack[i+1]
		switch parent := stack[i].(type) {
		case *ast.BlockStmt:
			if parent == nil {
				continue
			}
			if _, isClause := child.(*ast.CaseClause); isClause {
				continue
			}
			if _, isClause := child.(*ast.CommClause); isClause {
				continue
			}
			if c.statementsTerminateBeforeOnWindows(parent.List, child) {
				return true
			}
		case *ast.CaseClause:
			if parent == nil {
				continue
			}
			if c.statementsTerminateBeforeOnWindows(parent.Body, child) {
				return true
			}
		case *ast.CommClause:
			if parent == nil {
				continue
			}
			if c.statementsTerminateBeforeOnWindows(parent.Body, child) {
				return true
			}
		}
	}
	return false
}

func (c *checker) statementsTerminateBeforeOnWindows(statements []ast.Stmt, child ast.Node) bool {
	for i, stmt := range statements {
		if stmt == nil {
			continue
		}
		if stmt == child || nodeContains(stmt, child) {
			for _, prior := range statements[:i] {
				if c.stmtAlwaysExitsOnWindows(prior) {
					return true
				}
			}
			return false
		}
	}
	return false
}

func nodeContains(root ast.Node, target ast.Node) bool {
	if root == nil || target == nil {
		return false
	}
	if root == target {
		return true
	}
	found := false
	ast.Inspect(root, func(node ast.Node) bool {
		if found {
			return false
		}
		if node == target {
			found = true
			return false
		}
		return true
	})
	return found
}

func (c *checker) stmtAlwaysExitsOnWindows(stmt ast.Stmt) bool {
	if stmt == nil {
		return false
	}
	switch typed := stmt.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BlockStmt:
		return c.blockAlwaysExitsOnWindows(typed)
	case *ast.IfStmt:
		return c.ifAlwaysExitsOnWindows(typed)
	case *ast.SwitchStmt:
		return c.switchAlwaysExitsOnWindows(typed)
	case *ast.LabeledStmt:
		if typed == nil {
			return false
		}
		return c.stmtAlwaysExitsOnWindows(typed.Stmt)
	case *ast.ExprStmt:
		if typed == nil {
			return false
		}
		return c.exprAlwaysExitsOnWindows(typed.X)
	default:
		return false
	}
}

func (c *checker) blockAlwaysExitsOnWindows(block *ast.BlockStmt) bool {
	if block == nil {
		return false
	}
	for _, stmt := range block.List {
		if c.stmtAlwaysExitsOnWindows(stmt) {
			return true
		}
	}
	return false
}

func (c *checker) ifAlwaysExitsOnWindows(stmt *ast.IfStmt) bool {
	if stmt == nil {
		return false
	}
	truth := c.truthOnWindows(stmt.Cond)
	bodyExits := c.blockAlwaysExitsOnWindows(stmt.Body)
	elseExits := false
	if stmt.Else != nil {
		elseExits = c.stmtAlwaysExitsOnWindows(stmt.Else)
	}
	switch {
	case truth.canTrue && truth.canFalse:
		return bodyExits && elseExits
	case truth.canTrue:
		return bodyExits
	case truth.canFalse:
		return stmt.Else != nil && elseExits
	default:
		return false
	}
}

func (c *checker) exprAlwaysExitsOnWindows(expr ast.Expr) bool {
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

func (c *checker) switchAlwaysExitsOnWindows(stmt *ast.SwitchStmt) bool {
	if stmt == nil || stmt.Body == nil {
		return false
	}
	possible := 0
	allExit := true
	defaultPossible := false
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		isDefault := len(clause.List) == 0
		if !c.switchClauseReachableOnWindows(stmt, clause) {
			continue
		}
		possible++
		if isDefault {
			defaultPossible = true
		}
		if !c.caseClauseExitsOnWindows(clause) {
			allExit = false
		}
	}
	if possible == 0 || !allExit {
		return false
	}
	if defaultPossible {
		return true
	}
	tag := unwrapParens(stmt.Tag)
	if tag == nil {
		return c.taglessSwitchGuaranteedOnWindows(stmt)
	}
	if c.isRuntimeGOOS(tag) {
		return c.goosSwitchGuaranteedOnWindows(stmt)
	}
	return false
}

func (c *checker) caseClauseExitsOnWindows(clause *ast.CaseClause) bool {
	if clause == nil {
		return false
	}
	for _, stmt := range clause.Body {
		if c.stmtAlwaysExitsOnWindows(stmt) {
			return true
		}
	}
	return false
}

func (c *checker) taglessSwitchGuaranteedOnWindows(stmt *ast.SwitchStmt) bool {
	if stmt == nil || stmt.Body == nil {
		return false
	}
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil || len(clause.List) == 0 {
			continue
		}
		for _, expr := range clause.List {
			if truth := c.truthOnWindows(expr); truth.canTrue && !truth.canFalse {
				return true
			}
		}
	}
	return false
}

func (c *checker) goosSwitchGuaranteedOnWindows(stmt *ast.SwitchStmt) bool {
	if stmt == nil || stmt.Body == nil {
		return false
	}
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil || len(clause.List) == 0 {
			continue
		}
		for _, expr := range clause.List {
			if c.isRuntimeGOOS(expr) {
				return true
			}
			if value, ok := c.resolvedString(expr); ok && value == "windows" {
				return true
			}
		}
	}
	return false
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
