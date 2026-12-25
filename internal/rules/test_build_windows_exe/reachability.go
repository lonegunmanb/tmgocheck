package test_build_windows_exe

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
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
	if resolved := c.resolvePackageConstExpr(expr); resolved != expr {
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
		if typed == nil {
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
		if parent != nil && parent.Op == token.LAND && parent.Y == child {
			return !c.truthOnWindows(parent.X).canTrue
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
	}
	return false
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
	}
	return false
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
	if fn := c.calleeFunc(call); fn != nil && fn.Pkg() != nil {
		switch fn.Pkg().Path() {
		case "os":
			return fn.Name() == "Exit"
		case "runtime":
			return fn.Name() == "Goexit"
		case "testing":
			return isTestingTerminator(fn.Name())
		}
	}
	if id, ok := unwrapParens(call.Fun).(*ast.Ident); ok && id != nil {
		if obj, ok := c.pass.TypesInfo.Uses[id].(*types.Builtin); ok && obj.Name() == "panic" {
			return true
		}
	}
	return false
}

func isTestingTerminator(name string) bool {
	switch name {
	case "Skip", "Skipf", "SkipNow", "FailNow", "Fatal", "Fatalf":
		return true
	}
	return false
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
