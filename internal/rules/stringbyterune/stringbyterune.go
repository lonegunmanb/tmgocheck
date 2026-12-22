// Package stringbyterune defines a go/analysis rule that flags rune
// conversions of raw string bytes without an ASCII guard.
package stringbyterune

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports rune conversions of raw string bytes that misdecode
// non-ASCII UTF-8 when no ASCII fast-path guard is present.
var Analyzer = &analysis.Analyzer{
	Name:     "stringbyterune",
	Doc:      "stringbyterune reports rune(s[i]) conversions of raw string bytes without an ASCII guard, which misdecode non-ASCII UTF-8",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

var predeclaredRune = types.Universe.Lookup("rune")

type taintInfo struct {
	origins       map[string]bool
	ascii         bool
	definite      bool
	taintedAlways bool
}

func (t *taintInfo) clone() *taintInfo {
	if t == nil {
		return nil
	}
	out := &taintInfo{
		origins:       make(map[string]bool, len(t.origins)),
		ascii:         t.ascii,
		definite:      t.definite,
		taintedAlways: t.taintedAlways,
	}
	for origin := range t.origins {
		out.origins[origin] = true
	}
	return out
}

func (t *taintInfo) singleOrigin() (string, bool) {
	if t == nil || !t.definite || len(t.origins) != 1 {
		return "", false
	}
	for origin := range t.origins {
		return origin, true
	}
	return "", false
}

func (t *taintInfo) allOriginsGuarded(g guardSet) bool {
	if t == nil || !t.taintedAlways || len(t.origins) == 0 {
		return false
	}
	for origin := range t.origins {
		if !g[origin] {
			return false
		}
	}
	return true
}

type env map[types.Object]*taintInfo

func (e env) clone() env {
	out := make(env, len(e))
	for obj, info := range e {
		out[obj] = info.clone()
	}
	return out
}

func mergeEnv(a, b env) env {
	out := make(env)
	for obj, info := range a {
		if other, ok := b[obj]; ok {
			out[obj] = mergeTaint(info, other)
		} else {
			out[obj] = &taintInfo{
				origins:       cloneOrigins(info.origins),
				definite:      false,
				taintedAlways: false,
			}
		}
	}
	for obj, info := range b {
		if _, ok := a[obj]; ok {
			continue
		}
		out[obj] = &taintInfo{
			origins:       cloneOrigins(info.origins),
			definite:      false,
			taintedAlways: false,
		}
	}
	return out
}

func mergeTaint(a, b *taintInfo) *taintInfo {
	out := &taintInfo{
		origins:       cloneOrigins(a.origins),
		ascii:         a.ascii && b.ascii,
		taintedAlways: a.taintedAlways && b.taintedAlways,
	}
	for origin := range b.origins {
		out.origins[origin] = true
	}
	if originA, okA := a.singleOrigin(); okA {
		if originB, okB := b.singleOrigin(); okB && originA == originB {
			out.definite = true
		}
	}
	return out
}

func cloneOrigins(origins map[string]bool) map[string]bool {
	out := make(map[string]bool, len(origins))
	for origin := range origins {
		out[origin] = true
	}
	return out
}

type guardSet map[string]bool

func (g guardSet) clone() guardSet {
	out := make(guardSet, len(g))
	for key := range g {
		out[key] = true
	}
	return out
}

func (g guardSet) add(keys ...string) {
	for _, key := range keys {
		if key != "" {
			g[key] = true
		}
	}
}

func intersectGuards(a, b guardSet) guardSet {
	out := make(guardSet)
	for key := range a {
		if b[key] {
			out[key] = true
		}
	}
	return out
}

type flow struct {
	env      env
	guards   guardSet
	versions map[types.Object]int
	exits    bool
}

func newFlow() flow {
	return flow{
		env:      make(env),
		guards:   make(guardSet),
		versions: make(map[types.Object]int),
	}
}

func (f flow) clone() flow {
	return flow{
		env:      f.env.clone(),
		guards:   f.guards.clone(),
		versions: cloneVersions(f.versions),
		exits:    f.exits,
	}
}

func cloneVersions(versions map[types.Object]int) map[types.Object]int {
	out := make(map[types.Object]int, len(versions))
	for obj, version := range versions {
		out[obj] = version
	}
	return out
}

func mergeVersions(a, b map[types.Object]int) map[types.Object]int {
	out := make(map[types.Object]int, len(a)+len(b))
	for obj, version := range a {
		other := b[obj]
		switch {
		case version == other:
			out[obj] = version
		case version > other:
			out[obj] = version + 1
		default:
			out[obj] = other + 1
		}
	}
	for obj, version := range b {
		if _, ok := a[obj]; !ok {
			out[obj] = version
		}
	}
	return out
}

func (f flow) version(obj types.Object) int {
	if f.versions == nil || obj == nil {
		return 0
	}
	return f.versions[obj]
}

func (f flow) varKey(obj types.Object) string {
	if obj == nil {
		return ""
	}
	return fmt.Sprintf("%s#%d", objKey(obj), f.version(obj))
}

func (f *flow) bump(obj types.Object) {
	if f == nil || obj == nil {
		return
	}
	if f.versions == nil {
		f.versions = make(map[types.Object]int)
	}
	f.versions[obj]++
}

type checker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
}

func run(pass *analysis.Pass) (any, error) {
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}

	c := &checker{
		pass:     pass,
		reported: make(map[token.Pos]bool),
	}
	insp.Preorder([]ast.Node{(*ast.File)(nil)}, func(node ast.Node) {
		file, ok := node.(*ast.File)
		if !ok || file == nil || ast.IsGenerated(file) {
			return
		}
		c.checkFile(file)
	})

	return nil, nil
}

func (c *checker) checkFile(file *ast.File) {
	if file == nil {
		return
	}
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			if typed == nil || typed.Body == nil {
				continue
			}
			c.walkBlock(typed.Body.List, newFlow())
		case *ast.GenDecl:
			if typed == nil {
				continue
			}
			c.checkGenDecl(typed)
		}
	}
}

func (c *checker) checkGenDecl(decl *ast.GenDecl) {
	for _, spec := range decl.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		f := newFlow()
		for _, value := range valueSpec.Values {
			c.checkExpr(value, f)
		}
	}
}

func (c *checker) walkBlock(stmts []ast.Stmt, f flow) flow {
	for _, stmt := range stmts {
		if f.exits {
			break
		}
		f = c.walkStmt(stmt, f)
	}
	return f
}

func (c *checker) walkStmt(stmt ast.Stmt, f flow) flow {
	if stmt == nil {
		return f
	}
	switch typed := stmt.(type) {
	case *ast.AssignStmt:
		return c.walkAssign(typed, f)
	case *ast.DeclStmt:
		return c.walkDeclStmt(typed, f)
	case *ast.ExprStmt:
		return c.walkExprStmt(typed, f)
	case *ast.ReturnStmt:
		for _, result := range typed.Results {
			c.checkExpr(result, f)
		}
		f.exits = true
		return f
	case *ast.BranchStmt:
		if typed != nil && typed.Tok != token.FALLTHROUGH {
			f.exits = true
		}
		return f
	case *ast.BlockStmt:
		return c.walkBlock(typed.List, f)
	case *ast.IfStmt:
		return c.walkIf(typed, f)
	case *ast.ForStmt:
		return c.walkFor(typed, f)
	case *ast.RangeStmt:
		return c.walkRange(typed, f)
	case *ast.SwitchStmt:
		return c.walkSwitch(typed, f)
	case *ast.TypeSwitchStmt:
		return c.walkTypeSwitch(typed, f)
	case *ast.SelectStmt:
		return c.walkSelect(typed, f)
	case *ast.DeferStmt, *ast.GoStmt, *ast.SendStmt, *ast.IncDecStmt:
		return c.walkSideEffectStmt(typed, f)
	case *ast.LabeledStmt:
		return c.walkStmt(typed.Stmt, f)
	default:
		return f
	}
}

func (c *checker) walkExprStmt(stmt *ast.ExprStmt, f flow) flow {
	c.checkExpr(stmt.X, f)
	if isBuiltinPanicCall(c.pass, stmt.X) {
		f.exits = true
	}
	return f
}

func (c *checker) walkSideEffectStmt(stmt ast.Stmt, f flow) flow {
	switch typed := stmt.(type) {
	case *ast.DeferStmt:
		c.checkDeferredCall(typed.Call, f)
	case *ast.GoStmt:
		c.checkDeferredCall(typed.Call, f)
	case *ast.SendStmt:
		c.checkExpr(typed.Chan, f)
		c.checkExpr(typed.Value, f)
	case *ast.IncDecStmt:
		c.checkExpr(typed.X, f)
		c.clearAssigned(typed.X, &f)
	}
	return f
}

func (c *checker) walkAssign(stmt *ast.AssignStmt, f flow) flow {
	if stmt == nil {
		return f
	}
	for _, lhs := range stmt.Lhs {
		c.checkExpr(lhs, f)
	}
	for _, rhs := range stmt.Rhs {
		c.checkExpr(rhs, f)
	}
	if stmt.Tok != token.ASSIGN && stmt.Tok != token.DEFINE {
		for _, lhs := range stmt.Lhs {
			c.clearAssigned(lhs, &f)
		}
		return f
	}
	taints := c.rhsTaints(stmt.Rhs, len(stmt.Lhs), f)
	guarded := c.rhsGuarded(stmt.Rhs, f)
	ascii := c.rhsASCII(stmt.Rhs)
	for index, lhs := range stmt.Lhs {
		c.clearAssigned(lhs, &f)
		info := newAssignedInfo(taints, guarded, ascii, index)
		if obj := c.varObject(lhs); obj != nil && info != nil {
			f.env[obj] = info
			if index < len(guarded) && guarded[index] {
				f.guards.add(f.varKey(obj))
			}
		}
	}
	return f
}

func (c *checker) walkDeclStmt(stmt *ast.DeclStmt, f flow) flow {
	if stmt == nil {
		return f
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return f
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		for _, value := range valueSpec.Values {
			c.checkExpr(value, f)
		}
		taints := c.rhsTaints(valueSpec.Values, len(valueSpec.Names), f)
		guarded := c.rhsGuarded(valueSpec.Values, f)
		ascii := c.rhsASCII(valueSpec.Values)
		for index, name := range valueSpec.Names {
			c.clearAssigned(name, &f)
			info := newAssignedInfo(taints, guarded, ascii, index)
			if obj := c.varObject(name); obj != nil && info != nil {
				f.env[obj] = info
				if index < len(guarded) && guarded[index] {
					f.guards.add(f.varKey(obj))
				}
			}
		}
	}
	return f
}

func (c *checker) walkIf(stmt *ast.IfStmt, f flow) flow {
	if stmt == nil {
		return f
	}
	if stmt.Init != nil {
		f = c.walkStmt(stmt.Init, f)
	}
	c.checkExpr(stmt.Cond, f)
	trueKeys, falseKeys := c.condASCII(stmt.Cond, f)

	base := f.clone()
	bodyFlow := base.clone()
	bodyFlow.guards.add(trueKeys...)
	bodyFlow = c.walkBlock(stmt.Body.List, bodyFlow)

	hasElse := stmt.Else != nil
	elseFlow := base.clone()
	elseFlow.guards.add(falseKeys...)
	if hasElse {
		elseFlow = c.walkStmt(stmt.Else, elseFlow)
	}

	switch {
	case bodyFlow.exits && elseFlow.exits:
		return flow{env: make(env), guards: make(guardSet), versions: make(map[types.Object]int), exits: true}
	case bodyFlow.exits:
		return elseFlow
	case hasElse && elseFlow.exits:
		return bodyFlow
	default:
		return flow{
			env:      mergeEnv(bodyFlow.env, elseFlow.env),
			guards:   intersectGuards(bodyFlow.guards, elseFlow.guards),
			versions: mergeVersions(bodyFlow.versions, elseFlow.versions),
			exits:    false,
		}
	}
}

func (c *checker) walkFor(stmt *ast.ForStmt, f flow) flow {
	if stmt == nil {
		return f
	}
	if stmt.Init != nil {
		f = c.walkStmt(stmt.Init, f)
	}
	modified := c.collectModifiedObjs(stmt.Body)
	if stmt.Post != nil {
		c.collectModifiedInto(stmt.Post, modified)
	}
	for obj := range modified {
		c.invalidateForLoop(obj, &f)
	}
	if stmt.Cond != nil {
		c.checkExpr(stmt.Cond, f)
	}
	trueKeys, _ := c.condASCII(stmt.Cond, f)
	bodyStart := f.clone()
	bodyStart.guards.add(trueKeys...)
	bodyFlow := c.walkBlock(stmt.Body.List, bodyStart)
	if stmt.Post != nil {
		bodyFlow = c.walkStmt(stmt.Post, bodyFlow)
	}
	secondBase := f.clone()
	for obj := range modified {
		secondBase.bump(obj)
	}
	secondBase.env = mergeEnv(f.env, bodyFlow.env)
	if stmt.Cond != nil {
		c.checkExpr(stmt.Cond, secondBase)
	}
	secondTrueKeys, _ := c.condASCII(stmt.Cond, secondBase)
	secondStart := secondBase.clone()
	secondStart.guards.add(secondTrueKeys...)
	secondFlow := c.walkBlock(stmt.Body.List, secondStart)
	if stmt.Post != nil {
		secondFlow = c.walkStmt(stmt.Post, secondFlow)
	}
	post := bodyFlow.clone()
	for obj := range modified {
		post.bump(obj)
	}
	post.env = mergeEnv(mergeEnv(f.env, bodyFlow.env), secondFlow.env)
	post.guards = f.guards.clone()
	post.exits = false
	return post
}

func (c *checker) walkRange(stmt *ast.RangeStmt, f flow) flow {
	if stmt == nil {
		return f
	}
	c.checkExpr(stmt.X, f)
	modified := c.collectModifiedObjs(stmt.Body)
	for _, expr := range []ast.Expr{stmt.Key, stmt.Value} {
		if obj := c.varObject(expr); obj != nil {
			modified[obj] = true
		}
	}
	bodyStart := f.clone()
	for obj := range modified {
		c.invalidateForLoop(obj, &bodyStart)
	}
	for _, expr := range []ast.Expr{stmt.Key, stmt.Value} {
		if expr != nil {
			c.clearAssigned(expr, &bodyStart)
		}
	}
	bodyFlow := c.walkBlock(stmt.Body.List, bodyStart)
	secondBase := f.clone()
	for obj := range modified {
		c.invalidateForLoop(obj, &secondBase)
	}
	secondBase.env = mergeEnv(f.env, bodyFlow.env)
	for _, expr := range []ast.Expr{stmt.Key, stmt.Value} {
		if expr != nil {
			c.clearAssigned(expr, &secondBase)
		}
	}
	secondFlow := c.walkBlock(stmt.Body.List, secondBase)
	post := bodyFlow.clone()
	for obj := range modified {
		post.bump(obj)
	}
	post.env = mergeEnv(mergeEnv(f.env, bodyFlow.env), secondFlow.env)
	post.guards = f.guards.clone()
	post.exits = false
	return post
}

func (c *checker) invalidateForLoop(obj types.Object, f *flow) {
	if obj == nil || f == nil {
		return
	}
	f.bump(obj)
	if info := f.env[obj]; info != nil {
		info.ascii = false
		info.definite = false
		info.taintedAlways = false
	}
}

func (c *checker) collectModifiedObjs(root ast.Node) map[types.Object]bool {
	modified := make(map[types.Object]bool)
	c.collectModifiedInto(root, modified)
	return modified
}

func (c *checker) collectModifiedInto(root ast.Node, modified map[types.Object]bool) {
	if root == nil {
		return
	}
	ast.Inspect(root, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.AssignStmt:
			for _, lhs := range typed.Lhs {
				if obj := c.assignedObject(lhs); obj != nil {
					modified[obj] = true
				}
			}
		case *ast.IncDecStmt:
			if obj := c.assignedObject(typed.X); obj != nil {
				modified[obj] = true
			}
		case *ast.RangeStmt:
			for _, expr := range []ast.Expr{typed.Key, typed.Value} {
				if obj := c.assignedObject(expr); obj != nil {
					modified[obj] = true
				}
			}
		case *ast.DeclStmt:
			c.collectDeclModified(typed, modified)
		}
		return true
	})
}

func (c *checker) collectDeclModified(stmt *ast.DeclStmt, modified map[types.Object]bool) {
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok || valueSpec == nil {
			continue
		}
		for _, name := range valueSpec.Names {
			if obj := c.varObject(name); obj != nil {
				modified[obj] = true
			}
		}
	}
}

func (c *checker) walkSwitch(stmt *ast.SwitchStmt, f flow) flow {
	if stmt == nil {
		return f
	}
	if stmt.Init != nil {
		f = c.walkStmt(stmt.Init, f)
	}
	if stmt.Tag != nil {
		c.checkExpr(stmt.Tag, f)
	}
	if stmt.Body == nil {
		return f
	}
	base := f.clone()
	clauses := switchClauses(stmt.Body.List)
	guardsEnabled := !hasFallthrough(clauses)
	defaultFalseKeys := c.switchTaglessGuards(clauses, base, stmt.Tag == nil && guardsEnabled)

	var branches []flow
	hasDefault := false
	for _, clause := range clauses {
		cf := base.clone()
		if clause.List == nil {
			hasDefault = true
			cf.guards.add(defaultFalseKeys...)
		} else {
			for _, expr := range clause.List {
				c.checkExpr(expr, base)
			}
			if guardsEnabled {
				if stmt.Tag == nil {
					cf.guards.add(c.clauseTrueKeys(clause, base)...)
				} else {
					cf.guards.add(c.taggedClauseTrueKeys(stmt.Tag, clause, base)...)
				}
			}
		}
		branches = append(branches, c.walkBlock(clause.Body, cf))
	}
	if !hasDefault {
		noMatch := base.clone()
		noMatch.guards.add(defaultFalseKeys...)
		branches = append(branches, noMatch)
	}
	return mergeBranchFlows(branches)
}

func switchClauses(list []ast.Stmt) []*ast.CaseClause {
	var clauses []*ast.CaseClause
	for _, item := range list {
		clause, ok := item.(*ast.CaseClause)
		if ok && clause != nil {
			clauses = append(clauses, clause)
		}
	}
	return clauses
}

func hasFallthrough(clauses []*ast.CaseClause) bool {
	for _, clause := range clauses {
		if clause == nil || len(clause.Body) == 0 {
			continue
		}
		last := clause.Body[len(clause.Body)-1]
		branch, ok := last.(*ast.BranchStmt)
		if ok && branch != nil && branch.Tok == token.FALLTHROUGH {
			return true
		}
	}
	return false
}

func (c *checker) switchTaglessGuards(clauses []*ast.CaseClause, f flow, enabled bool) []string {
	if !enabled {
		return nil
	}
	var falseKeys []string
	for _, clause := range clauses {
		if clause == nil || clause.List == nil {
			continue
		}
		for _, expr := range clause.List {
			_, keys := c.condASCII(expr, f)
			falseKeys = append(falseKeys, keys...)
		}
	}
	return falseKeys
}

func (c *checker) taggedClauseTrueKeys(tag ast.Expr, clause *ast.CaseClause, f flow) []string {
	if tag == nil || clause == nil || len(clause.List) == 0 {
		return nil
	}
	keys := c.subjectKeys(tag, f)
	if len(keys) == 0 {
		return nil
	}
	for _, expr := range clause.List {
		value, ok := c.constInt(expr)
		if !ok || value < 0 || value >= 128 {
			return nil
		}
	}
	return keys
}

func (c *checker) clauseTrueKeys(clause *ast.CaseClause, f flow) []string {
	if clause == nil || len(clause.List) == 0 {
		return nil
	}
	keys, _ := c.condASCII(clause.List[0], f)
	for _, expr := range clause.List[1:] {
		next, _ := c.condASCII(expr, f)
		keys = intersectKeyLists(keys, next)
	}
	return keys
}

func intersectKeyLists(a, b []string) []string {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	inB := make(map[string]bool, len(b))
	for _, key := range b {
		inB[key] = true
	}
	var out []string
	for _, key := range a {
		if inB[key] {
			out = append(out, key)
		}
	}
	return out
}

func (c *checker) walkTypeSwitch(stmt *ast.TypeSwitchStmt, f flow) flow {
	if stmt == nil {
		return f
	}
	if stmt.Init != nil {
		f = c.walkStmt(stmt.Init, f)
	}
	if stmt.Assign != nil {
		f = c.walkStmt(stmt.Assign, f)
	}
	if stmt.Body == nil {
		return f
	}
	base := f.clone()
	var branches []flow
	hasDefault := false
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CaseClause)
		if !ok || clause == nil {
			continue
		}
		if clause.List == nil {
			hasDefault = true
		}
		branches = append(branches, c.walkBlock(clause.Body, base.clone()))
	}
	if !hasDefault {
		branches = append(branches, base.clone())
	}
	return mergeBranchFlows(branches)
}

func (c *checker) walkSelect(stmt *ast.SelectStmt, f flow) flow {
	if stmt == nil || stmt.Body == nil {
		return f
	}
	base := f.clone()
	var branches []flow
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		cf := base.clone()
		if clause.Comm != nil {
			cf = c.walkStmt(clause.Comm, cf)
		}
		branches = append(branches, c.walkBlock(clause.Body, cf))
	}
	if len(branches) == 0 {
		return f
	}
	return mergeBranchFlows(branches)
}

func mergeBranchFlows(branches []flow) flow {
	var live []flow
	for _, branch := range branches {
		if !branch.exits {
			live = append(live, branch)
		}
	}
	if len(live) == 0 {
		return flow{env: make(env), guards: make(guardSet), versions: make(map[types.Object]int), exits: true}
	}
	out := live[0].clone()
	out.exits = false
	for _, branch := range live[1:] {
		out.env = mergeEnv(out.env, branch.env)
		out.guards = intersectGuards(out.guards, branch.guards)
		out.versions = mergeVersions(out.versions, branch.versions)
	}
	return out
}

func (c *checker) checkExpr(expr ast.Expr, f flow) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		switch typed := node.(type) {
		case *ast.FuncLit:
			c.walkFuncLit(typed, f, true)
			return false
		case *ast.BinaryExpr:
			if typed != nil && (typed.Op == token.LAND || typed.Op == token.LOR) {
				c.checkBinary(typed, f)
				return false
			}
		case *ast.CallExpr:
			c.checkRuneCall(typed, f)
			if lit, ok := unwrapParens(typed.Fun).(*ast.FuncLit); ok && lit != nil {
				c.checkImmediateCall(typed, lit, f)
				return false
			}
		}
		return true
	})
}

func (c *checker) checkBinary(bin *ast.BinaryExpr, f flow) {
	if bin == nil {
		return
	}
	c.checkExpr(bin.X, f)
	right := f.clone()
	if bin.Op == token.LAND {
		trueKeys, _ := c.condASCII(bin.X, f)
		right.guards.add(trueKeys...)
	} else {
		_, falseKeys := c.condASCII(bin.X, f)
		right.guards.add(falseKeys...)
	}
	c.checkExpr(bin.Y, right)
}

func (c *checker) checkImmediateCall(call *ast.CallExpr, lit *ast.FuncLit, f flow) {
	for _, arg := range call.Args {
		c.checkExpr(arg, f)
	}
	c.walkFuncLit(lit, f, false)
}

func (c *checker) checkDeferredCall(call *ast.CallExpr, f flow) {
	if call == nil {
		return
	}
	if lit, ok := unwrapParens(call.Fun).(*ast.FuncLit); ok && lit != nil {
		for _, arg := range call.Args {
			c.checkExpr(arg, f)
		}
		c.walkFuncLit(lit, f, true)
		return
	}
	c.checkExpr(call, f)
}

func (c *checker) walkFuncLit(lit *ast.FuncLit, f flow, escaping bool) {
	if lit == nil || lit.Body == nil {
		return
	}
	bodyFlow := f.clone()
	if escaping {
		bodyFlow.guards = make(guardSet)
		for _, info := range bodyFlow.env {
			info.definite = false
			info.taintedAlways = false
		}
	}
	c.walkBlock(lit.Body.List, bodyFlow)
}

func (c *checker) checkRuneCall(call *ast.CallExpr, f flow) {
	if call == nil || len(call.Args) != 1 || call.Ellipsis.IsValid() {
		return
	}
	ident, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || ident == nil || ident.Name != "rune" {
		return
	}
	if c.pass == nil || c.pass.TypesInfo == nil {
		return
	}
	if c.pass.TypesInfo.Uses[ident] != predeclaredRune {
		return
	}
	arg := unwrapParens(call.Args[0])
	if arg == nil || c.isConstantExpr(arg) {
		return
	}
	if !c.isTaintedArg(arg, f) || c.argGuarded(arg, f) {
		return
	}
	c.report(call, arg)
}

func (c *checker) isTaintedArg(arg ast.Expr, f flow) bool {
	arg = unwrapParens(arg)
	switch typed := arg.(type) {
	case *ast.IndexExpr:
		return typed != nil && typed.X != nil && c.isStringType(c.typeOf(typed.X))
	case *ast.Ident:
		obj := c.objectForIdent(typed)
		if obj == nil {
			return false
		}
		info := f.env[obj]
		return info != nil && len(info.origins) > 0
	default:
		return false
	}
}

func (c *checker) argGuarded(arg ast.Expr, f flow) bool {
	arg = unwrapParens(arg)
	switch typed := arg.(type) {
	case *ast.IndexExpr:
		if typed == nil || typed.X == nil || !c.isStringType(c.typeOf(typed.X)) {
			return false
		}
		return f.guards[c.indexKey(typed, f.versions)]
	case *ast.Ident:
		obj := c.objectForIdent(typed)
		if obj == nil {
			return false
		}
		info := f.env[obj]
		if info == nil {
			return false
		}
		if info.ascii {
			return true
		}
		if f.guards[f.varKey(obj)] {
			return true
		}
		if origin, ok := info.singleOrigin(); ok && f.guards[origin] {
			return true
		}
		return info.allOriginsGuarded(f.guards)
	default:
		return false
	}
}

func (c *checker) isConstantExpr(expr ast.Expr) bool {
	if expr == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	tv, ok := c.pass.TypesInfo.Types[expr]
	return ok && tv.Value != nil
}

func (c *checker) report(call *ast.CallExpr, arg ast.Expr) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	exprText := types.ExprString(arg)
	if exprText == "" {
		exprText = "..."
	}
	c.pass.Reportf(
		call.Pos(),
		"rune(%s) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8; use for _, r := range s, utf8.DecodeRuneInString(s[i:]), []rune(s), or an explicit < utf8.RuneSelf ASCII guard",
		exprText,
	)
}

func (c *checker) rhsGuarded(rhs []ast.Expr, f flow) []bool {
	out := make([]bool, len(rhs))
	for index, expr := range rhs {
		out[index] = c.argGuarded(expr, f)
	}
	return out
}

func (c *checker) rhsASCII(rhs []ast.Expr) []bool {
	out := make([]bool, len(rhs))
	for index, expr := range rhs {
		out[index] = c.isASCIIConstant(expr)
	}
	return out
}

func newAssignedInfo(taints []*taintInfo, guarded, ascii []bool, index int) *taintInfo {
	var info *taintInfo
	if index < len(taints) {
		info = taints[index]
	}
	provenASCII := (index < len(guarded) && guarded[index]) || (index < len(ascii) && ascii[index])
	if info == nil && !provenASCII {
		return nil
	}
	if info == nil {
		info = &taintInfo{}
	}
	if provenASCII {
		info.ascii = true
	}
	return info
}

func (c *checker) isASCIIConstant(expr ast.Expr) bool {
	expr = unwrapParens(expr)
	if expr == nil {
		return false
	}
	if value, ok := c.constInt(expr); ok {
		return value >= 0 && value < 128
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok || call == nil || len(call.Args) != 1 || call.Ellipsis.IsValid() {
		return false
	}
	if c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	tv, ok := c.pass.TypesInfo.Types[call.Fun]
	if !ok || !tv.IsType() {
		return false
	}
	return c.isASCIIConstant(call.Args[0])
}

func (c *checker) rhsTaints(rhs []ast.Expr, lhsCount int, f flow) []*taintInfo {
	if len(rhs) != lhsCount {
		return nil
	}
	out := make([]*taintInfo, len(rhs))
	for index, expr := range rhs {
		out[index] = c.exprTaint(expr, f)
	}
	return out
}

func (c *checker) exprTaint(expr ast.Expr, f flow) *taintInfo {
	expr = unwrapParens(expr)
	if expr == nil {
		return nil
	}
	if idx, ok := expr.(*ast.IndexExpr); ok && idx != nil {
		if c.isStringType(c.typeOf(idx.X)) {
			key := c.indexKey(idx, f.versions)
			if key == "" {
				return nil
			}
			return &taintInfo{
				origins:       map[string]bool{key: true},
				definite:      true,
				taintedAlways: true,
			}
		}
		return nil
	}
	if ident, ok := expr.(*ast.Ident); ok && ident != nil {
		obj := c.objectForIdent(ident)
		if obj == nil {
			return nil
		}
		return f.env[obj].clone()
	}
	return nil
}

func (c *checker) clearAssigned(expr ast.Expr, f *flow) {
	if f == nil {
		return
	}
	obj := c.assignedObject(expr)
	if obj == nil {
		return
	}
	delete(f.env, obj)
	f.bump(obj)
}

func (c *checker) assignedObject(expr ast.Expr) types.Object {
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed == nil {
			return nil
		}
		obj := c.objectForIdent(typed)
		v, ok := obj.(*types.Var)
		if !ok || v == nil || v.Name() == "_" {
			return nil
		}
		return v
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil || c.pass == nil || c.pass.TypesInfo == nil {
			return nil
		}
		obj := c.pass.TypesInfo.Uses[typed.Sel]
		v, ok := obj.(*types.Var)
		if !ok || v == nil {
			return nil
		}
		return v
	default:
		return nil
	}
}

func (c *checker) varObject(expr ast.Expr) *types.Var {
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil {
		return nil
	}
	obj := c.objectForIdent(ident)
	v, ok := obj.(*types.Var)
	if !ok || v == nil || v.Name() == "_" {
		return nil
	}
	return v
}

func (c *checker) objectForIdent(ident *ast.Ident) types.Object {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || ident == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Uses[ident]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Defs[ident]
}

func (c *checker) typeOf(expr ast.Expr) types.Type {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return nil
	}
	return c.pass.TypesInfo.TypeOf(expr)
}

func (c *checker) isStringType(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if t == nil {
		return false
	}
	if tp, ok := t.(*types.TypeParam); ok {
		return isStringOnlyConstraint(tp.Constraint())
	}
	return underlyingIsString(t)
}

func isStringOnlyConstraint(constraint types.Type) bool {
	if constraint == nil {
		return false
	}
	constraint = types.Unalias(constraint)
	if tp, ok := constraint.(*types.TypeParam); ok {
		return isStringOnlyConstraint(tp.Constraint())
	}
	iface, ok := constraint.Underlying().(*types.Interface)
	if !ok || iface == nil || iface.Empty() || iface.NumEmbeddeds() == 0 {
		return false
	}
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		if !embeddedTypeIsStringOnly(iface.EmbeddedType(i)) {
			return false
		}
	}
	return true
}

func embeddedTypeIsStringOnly(t types.Type) bool {
	t = types.Unalias(t)
	if t == nil {
		return false
	}
	switch typed := t.(type) {
	case *types.Union:
		if typed == nil || typed.Len() == 0 {
			return false
		}
		for i := 0; i < typed.Len(); i++ {
			term := typed.Term(i)
			if term == nil || !termTypeIsString(term.Type()) {
				return false
			}
		}
		return true
	case *types.TypeParam:
		return isStringOnlyConstraint(typed.Constraint())
	default:
		if _, ok := t.Underlying().(*types.Interface); ok {
			return isStringOnlyConstraint(t)
		}
		return underlyingIsString(t)
	}
}

func termTypeIsString(t types.Type) bool {
	t = types.Unalias(t)
	if t == nil {
		return false
	}
	if _, ok := t.Underlying().(*types.Interface); ok {
		return isStringOnlyConstraint(t)
	}
	return underlyingIsString(t)
}

func underlyingIsString(t types.Type) bool {
	if t == nil {
		return false
	}
	basic, ok := t.Underlying().(*types.Basic)
	return ok && basic != nil && (basic.Kind() == types.String || basic.Kind() == types.UntypedString)
}

func objKey(obj types.Object) string {
	if obj == nil {
		return ""
	}
	return fmt.Sprintf("obj:%p", obj)
}

func (c *checker) indexKey(idx *ast.IndexExpr, versions map[types.Object]int) string {
	if idx == nil {
		return ""
	}
	return c.exprKey(idx.X, versions) + "[" + c.exprKey(idx.Index, versions) + "]"
}

func (c *checker) exprKey(expr ast.Expr, versions map[types.Object]int) string {
	expr = unwrapParens(expr)
	if expr == nil {
		return ""
	}
	switch typed := expr.(type) {
	case *ast.Ident:
		if obj := c.objectForIdent(typed); obj != nil {
			return fmt.Sprintf("%s#%d", objKey(obj), versions[obj])
		}
		return "ident:" + typed.Name
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil {
			return ""
		}
		base := c.exprKey(typed.X, versions)
		if c.pass != nil && c.pass.TypesInfo != nil {
			if obj := c.pass.TypesInfo.Uses[typed.Sel]; obj != nil {
				return fmt.Sprintf("%s.%s#%d", base, objKey(obj), versions[obj])
			}
		}
		return base + "." + typed.Sel.Name
	case *ast.IndexExpr:
		return c.indexKey(typed, versions)
	case *ast.BasicLit:
		if typed == nil {
			return ""
		}
		return "lit:" + typed.Value
	default:
		return "expr:" + types.ExprString(expr)
	}
}

func (c *checker) subjectKeys(expr ast.Expr, f flow) []string {
	expr = unwrapParens(expr)
	if expr == nil {
		return nil
	}
	switch typed := expr.(type) {
	case *ast.Ident:
		obj := c.objectForIdent(typed)
		if obj == nil {
			return nil
		}
		keys := []string{f.varKey(obj)}
		if info := f.env[obj]; info != nil {
			if origin, ok := info.singleOrigin(); ok {
				keys = append(keys, origin)
			}
		}
		return keys
	case *ast.IndexExpr:
		if typed == nil || typed.X == nil || !c.isStringType(c.typeOf(typed.X)) {
			return nil
		}
		return []string{c.indexKey(typed, f.versions)}
	default:
		return nil
	}
}

func (c *checker) condASCII(cond ast.Expr, f flow) (trueKeys, falseKeys []string) {
	cond = unwrapParens(cond)
	if cond == nil {
		return nil, nil
	}
	switch typed := cond.(type) {
	case *ast.UnaryExpr:
		if typed != nil && typed.Op == token.NOT {
			t, fk := c.condASCII(typed.X, f)
			return fk, t
		}
	case *ast.BinaryExpr:
		if typed == nil {
			return nil, nil
		}
		switch typed.Op {
		case token.LAND:
			t1, f1 := c.condASCII(typed.X, f)
			t2, f2 := c.condASCII(typed.Y, f)
			return append(t1, t2...), intersectKeyLists(f1, f2)
		case token.LOR:
			t1, f1 := c.condASCII(typed.X, f)
			t2, f2 := c.condASCII(typed.Y, f)
			return intersectKeyLists(t1, t2), append(f1, f2...)
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			return c.compareASCII(typed, f)
		}
	}
	return nil, nil
}

func (c *checker) compareASCII(bin *ast.BinaryExpr, f flow) (trueKeys, falseKeys []string) {
	if bin == nil {
		return nil, nil
	}
	lhs := unwrapParens(bin.X)
	rhs := unwrapParens(bin.Y)
	if keys, tASCII, fASCII, ok := c.maskedComparison(lhs, rhs, bin.Op, f); ok {
		if tASCII {
			trueKeys = append(trueKeys, keys...)
		}
		if fASCII {
			falseKeys = append(falseKeys, keys...)
		}
		return trueKeys, falseKeys
	}
	var subject ast.Expr
	var value int64
	op := bin.Op
	if v, ok := c.constInt(rhs); ok {
		subject = lhs
		value = v
	} else if v, ok := c.constInt(lhs); ok {
		subject = rhs
		value = v
		op = flipCmp(op)
	} else {
		return nil, nil
	}
	keys := c.subjectKeys(subject, f)
	if len(keys) == 0 {
		return nil, nil
	}
	tASCII, fASCII := simpleCompareASCII(op, value)
	if tASCII {
		trueKeys = keys
	}
	if fASCII {
		falseKeys = keys
	}
	return trueKeys, falseKeys
}

func (c *checker) maskedComparison(lhs, rhs ast.Expr, op token.Token, f flow) ([]string, bool, bool, bool) {
	if subject, mask, ok := c.andMask(lhs); ok {
		if value, okConst := c.constInt(rhs); okConst {
			return c.finishMasked(subject, mask, op, value, f)
		}
	}
	if subject, mask, ok := c.andMask(rhs); ok {
		if value, okConst := c.constInt(lhs); okConst {
			return c.finishMasked(subject, mask, flipCmp(op), value, f)
		}
	}
	return nil, false, false, false
}

func (c *checker) finishMasked(subject ast.Expr, mask int64, op token.Token, value int64, f flow) ([]string, bool, bool, bool) {
	keys := c.subjectKeys(subject, f)
	if len(keys) == 0 {
		return nil, false, false, true
	}
	tASCII, fASCII := maskedCompareASCII(mask, op, value)
	return keys, tASCII, fASCII, true
}

func (c *checker) andMask(expr ast.Expr) (ast.Expr, int64, bool) {
	bin, ok := unwrapParens(expr).(*ast.BinaryExpr)
	if !ok || bin == nil || bin.Op != token.AND {
		return nil, 0, false
	}
	left := unwrapParens(bin.X)
	right := unwrapParens(bin.Y)
	if mask, ok := c.constInt(right); ok {
		return left, mask, true
	}
	if mask, ok := c.constInt(left); ok {
		return right, mask, true
	}
	return nil, 0, false
}

func maskedCompareASCII(mask int64, op token.Token, value int64) (bool, bool) {
	high := mask&0x80 != 0
	onlyHigh := mask == 0x80
	switch op {
	case token.EQL:
		return maskedEqualASCII(high, onlyHigh, value)
	case token.NEQ:
		t, f := maskedEqualASCII(high, onlyHigh, value)
		return f, t
	case token.LSS:
		return high && value > 0 && value <= 128, false
	case token.LEQ:
		return high && value >= 0 && value <= 127, false
	case token.GTR:
		return false, high && value >= 0 && value <= 127
	case token.GEQ:
		return false, high && value > 0 && value <= 128
	default:
		return false, false
	}
}

func maskedEqualASCII(high, onlyHigh bool, value int64) (bool, bool) {
	switch {
	case value == 0:
		return high, false
	case value == 128:
		return false, onlyHigh
	case value > 0 && value < 128:
		return high, false
	default:
		return false, false
	}
}

func (c *checker) constInt(expr ast.Expr) (int64, bool) {
	expr = unwrapParens(expr)
	if expr == nil {
		return 0, false
	}
	if c != nil && c.pass != nil && c.pass.TypesInfo != nil {
		if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil {
			if value, ok := constant.Int64Val(constant.ToInt(tv.Value)); ok {
				return value, true
			}
		}
	}
	if c != nil && isRuneSelfExpr(c.pass, expr) {
		return 128, true
	}
	return 0, false
}

func isRuneSelfExpr(pass *analysis.Pass, expr ast.Expr) bool {
	expr = unwrapParens(expr)
	if expr == nil || pass == nil || pass.TypesInfo == nil {
		return false
	}
	switch typed := expr.(type) {
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil || typed.Sel.Name != "RuneSelf" {
			return false
		}
		return isRuneSelfObject(pass.TypesInfo.Uses[typed.Sel])
	case *ast.Ident:
		if typed == nil || typed.Name != "RuneSelf" {
			return false
		}
		return isRuneSelfObject(pass.TypesInfo.Uses[typed])
	default:
		return false
	}
}

func isRuneSelfObject(obj types.Object) bool {
	c, ok := obj.(*types.Const)
	if !ok || c == nil || c.Pkg() == nil {
		return false
	}
	return c.Pkg().Path() == "unicode/utf8" && c.Name() == "RuneSelf"
}

func simpleCompareASCII(op token.Token, value int64) (bool, bool) {
	switch op {
	case token.LSS:
		return value > 0 && value <= 128, false
	case token.LEQ:
		return value >= 0 && value <= 127, false
	case token.GTR:
		return false, value >= 0 && value <= 127
	case token.GEQ:
		return false, value > 0 && value <= 128
	case token.EQL:
		return value >= 0 && value < 128, false
	case token.NEQ:
		return false, value >= 0 && value < 128
	default:
		return false, false
	}
}

func flipCmp(op token.Token) token.Token {
	switch op {
	case token.LSS:
		return token.GTR
	case token.GTR:
		return token.LSS
	case token.LEQ:
		return token.GEQ
	case token.GEQ:
		return token.LEQ
	default:
		return op
	}
}

func isBuiltinPanicCall(pass *analysis.Pass, expr ast.Expr) bool {
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil || pass == nil || pass.TypesInfo == nil {
		return false
	}
	ident, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || ident == nil || ident.Name != "panic" {
		return false
	}
	builtin, ok := pass.TypesInfo.Uses[ident].(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == "panic"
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
