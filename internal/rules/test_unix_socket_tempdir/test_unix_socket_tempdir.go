// Package test_unix_socket_tempdir defines a go/analysis rule that flags Unix
// domain socket listeners in tests whose address is derived from testing's
// TempDir method.
//
// t.TempDir() incorporates the test name (or a prefix of it) into the
// directory path. sockaddr_un.sun_path is limited to 104 bytes on macOS and 108
// bytes on Linux and Windows, so long test names routinely exceed the limit and
// fail with "bind: invalid argument". Tests should create a short temporary
// directory with os.MkdirTemp("", "sock-*") and remove it via t.Cleanup.
package test_unix_socket_tempdir

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const diagnosticMessage = "Unix domain socket path is derived from TempDir(); " +
	"t.TempDir() incorporates the test name (or a prefix of it) and can exceed the 104/108-byte sun_path limit on " +
	"macOS/Linux/Windows; use os.MkdirTemp(\"\", \"sock-*\") with " +
	"t.Cleanup(func() { _ = os.RemoveAll(dir) }) to keep the socket path short"

// Analyzer reports Unix domain socket listeners in *_test.go files whose
// address is derived from t.TempDir(), b.TempDir(), or testing.TB.TempDir().
var Analyzer = &analysis.Analyzer{
	Name: "test_unix_socket_tempdir",
	Doc: "test_unix_socket_tempdir reports net.Listen with unix, unixgram, or unixpacket and " +
		"net.ListenUnix calls in *_test.go files whose address is derived from t.TempDir(), " +
		"b.TempDir(), or testing.TB.TempDir() via filepath.Join, path.Join, concatenation, " +
		"fmt.Sprintf, or a local variable; recommends a short os.MkdirTemp(\"\", \"sock-*\") " +
		"directory cleaned up with t.Cleanup",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type valueState struct {
	tempPath     bool
	tempUnixAddr bool

	strKnown  bool
	strValues []string

	sliceKnown     bool
	sliceTempPath  bool
	sliceStrKnown  bool
	sliceStrValues []string
}

func (s valueState) empty() bool {
	return !s.tempPath && !s.tempUnixAddr && !s.strKnown && !s.sliceKnown &&
		!s.sliceTempPath && !s.sliceStrKnown
}

type flowFrame struct {
	state map[types.Object]valueState
	seen  bool
}

type checker struct {
	pass      *analysis.Pass
	reported  map[token.Pos]bool
	breaks    []*flowFrame
	continues []*flowFrame
	addrAlias map[types.Object]types.Object
	funcs     map[types.Object]*ast.FuncLit
	activeFns map[*ast.FuncLit]bool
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
		pass:      pass,
		reported:  make(map[token.Pos]bool),
		addrAlias: make(map[types.Object]types.Object),
		funcs:     make(map[types.Object]*ast.FuncLit),
		activeFns: make(map[*ast.FuncLit]bool),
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

func (c *checker) skipFile(file *ast.File) bool {
	if file == nil || ast.IsGenerated(file) {
		return true
	}
	if c == nil || c.pass == nil || c.pass.Fset == nil {
		return true
	}
	filename := c.pass.Fset.PositionFor(file.Pos(), false).Filename
	return !strings.HasSuffix(filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			if typed != nil && typed.Body != nil {
				c.analyzeFuncBody(typed.Body, nil)
			}
		case *ast.GenDecl:
			c.checkTopLevelVarDecl(typed)
		}
	}
}

func (c *checker) checkTopLevelVarDecl(decl *ast.GenDecl) {
	if decl == nil || decl.Tok != token.VAR {
		return
	}
	for _, spec := range decl.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || vs == nil {
			continue
		}
		for _, value := range vs.Values {
			c.inspectExpr(value, nil)
		}
	}
}

func (c *checker) analyzeFuncBody(body *ast.BlockStmt, outer map[types.Object]valueState) {
	if body == nil {
		return
	}
	oldBreaks, oldContinues := c.breaks, c.continues
	c.breaks, c.continues = nil, nil
	defer func() {
		c.breaks, c.continues = oldBreaks, oldContinues
	}()
	c.walkBlock(body, cloneState(outer))
}

func (c *checker) analyzeImmediateFuncLit(lit *ast.FuncLit, state map[types.Object]valueState) {
	if lit == nil || lit.Body == nil {
		return
	}
	oldBreaks, oldContinues := c.breaks, c.continues
	c.breaks, c.continues = nil, nil
	defer func() {
		c.breaks, c.continues = oldBreaks, oldContinues
	}()
	c.walkBlock(lit.Body, state)
}

func (c *checker) analyzeLocalFuncLit(lit *ast.FuncLit, state map[types.Object]valueState) {
	if lit == nil || lit.Body == nil || c == nil {
		return
	}
	if c.activeFns == nil {
		c.activeFns = make(map[*ast.FuncLit]bool)
	}
	if c.activeFns[lit] {
		return
	}
	c.activeFns[lit] = true
	defer delete(c.activeFns, lit)
	c.analyzeImmediateFuncLit(lit, state)
}

func (c *checker) walkBlock(block *ast.BlockStmt, state map[types.Object]valueState) bool {
	if block == nil {
		return true
	}
	return c.walkStmtList(block.List, state)
}

func (c *checker) walkStmtList(stmts []ast.Stmt, state map[types.Object]valueState) bool {
	for _, stmt := range stmts {
		if !c.walkStmt(stmt, state) {
			return false
		}
	}
	return true
}

func (c *checker) walkStmt(stmt ast.Stmt, state map[types.Object]valueState) bool {
	if stmt == nil {
		return true
	}
	switch typed := stmt.(type) {
	case *ast.AssignStmt:
		c.walkAssign(typed, state)
	case *ast.DeclStmt:
		c.walkDeclStmt(typed, state)
	case *ast.ExprStmt:
		if call, ok := unwrapParens(typed.X).(*ast.CallExpr); ok && call != nil {
			if lit, ok := unwrapParens(call.Fun).(*ast.FuncLit); ok && lit != nil && lit.Body != nil {
				for _, arg := range call.Args {
					c.inspectExpr(arg, state)
				}
				c.analyzeImmediateFuncLit(lit, state)
				return true
			}
		}
		c.inspectExpr(typed.X, state)
	case *ast.DeferStmt:
		c.inspectExpr(typed.Call, state)
	case *ast.GoStmt:
		c.inspectExpr(typed.Call, state)
	case *ast.ReturnStmt:
		for _, result := range typed.Results {
			c.inspectExpr(result, state)
		}
		return false
	case *ast.BranchStmt:
		switch typed.Tok {
		case token.BREAK:
			if n := len(c.breaks); n > 0 {
				frame := c.breaks[n-1]
				mergeStates(frame.state, frame.state, state)
				frame.seen = true
			}
			return false
		case token.CONTINUE:
			if n := len(c.continues); n > 0 {
				frame := c.continues[n-1]
				mergeStates(frame.state, frame.state, state)
				frame.seen = true
			}
			return false
		case token.FALLTHROUGH:
			return true
		default:
			return false
		}
	case *ast.BlockStmt:
		return c.walkBlock(typed, state)
	case *ast.IfStmt:
		return c.walkIfStmt(typed, state)
	case *ast.ForStmt:
		return c.walkForStmt(typed, state)
	case *ast.RangeStmt:
		return c.walkRangeStmt(typed, state)
	case *ast.SwitchStmt:
		return c.walkSwitchStmt(typed, state)
	case *ast.TypeSwitchStmt:
		return c.walkTypeSwitchStmt(typed, state)
	case *ast.SelectStmt:
		return c.walkSelectStmt(typed, state)
	case *ast.LabeledStmt:
		return c.walkStmt(typed.Stmt, state)
	case *ast.SendStmt:
		c.inspectExpr(typed.Chan, state)
		c.inspectExpr(typed.Value, state)
	case *ast.IncDecStmt:
		c.inspectExpr(typed.X, state)
	}
	return true
}

func (c *checker) walkAssign(stmt *ast.AssignStmt, state map[types.Object]valueState) {
	if stmt == nil {
		return
	}
	skipInspect := make([]bool, len(stmt.Rhs))
	if len(stmt.Lhs) == len(stmt.Rhs) {
		for i, rhs := range stmt.Rhs {
			if lit, ok := unwrapParens(rhs).(*ast.FuncLit); ok && lit != nil {
				if ident, ok := unwrapParens(stmt.Lhs[i]).(*ast.Ident); ok && ident != nil && ident.Name != "_" {
					skipInspect[i] = true
				}
			}
		}
	}
	for i, rhs := range stmt.Rhs {
		if !skipInspect[i] {
			c.inspectExpr(rhs, state)
		}
	}
	for _, lhs := range stmt.Lhs {
		c.inspectLHSAddress(lhs, state)
	}
	if len(stmt.Lhs) != len(stmt.Rhs) {
		for _, lhs := range stmt.Lhs {
			c.assignAlias(lhs, nil, stmt.Tok)
			c.assignState(lhs, valueState{}, stmt.Tok, state)
		}
		return
	}
	rhsStates := make([]valueState, len(stmt.Rhs))
	for i, rhs := range stmt.Rhs {
		rhsStates[i] = c.exprState(rhs, state)
	}
	for i, lhs := range stmt.Lhs {
		c.bindFuncLit(lhs, stmt.Rhs[i], stmt.Tok)
		c.assignAlias(lhs, stmt.Rhs[i], stmt.Tok)
		c.assignState(lhs, rhsStates[i], stmt.Tok, state)
	}
}

func (c *checker) inspectLHSAddress(expr ast.Expr, state map[types.Object]valueState) {
	switch typed := unwrapParens(expr).(type) {
	case *ast.SelectorExpr:
		c.inspectExpr(typed.X, state)
	case *ast.IndexExpr:
		c.inspectExpr(typed.X, state)
		c.inspectExpr(typed.Index, state)
	}
}

func (c *checker) walkDeclStmt(stmt *ast.DeclStmt, state map[types.Object]valueState) {
	if stmt == nil {
		return
	}
	gen, ok := stmt.Decl.(*ast.GenDecl)
	if !ok || gen == nil || gen.Tok != token.VAR {
		return
	}
	for _, spec := range gen.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || vs == nil {
			continue
		}
		skipInspect := make([]bool, len(vs.Values))
		if len(vs.Names) == len(vs.Values) {
			for i, value := range vs.Values {
				if lit, ok := unwrapParens(value).(*ast.FuncLit); ok && lit != nil {
					if name := vs.Names[i]; name != nil && name.Name != "_" {
						skipInspect[i] = true
					}
				}
			}
		}
		for i, value := range vs.Values {
			if !skipInspect[i] {
				c.inspectExpr(value, state)
			}
		}
		if len(vs.Names) != len(vs.Values) {
			for _, name := range vs.Names {
				c.assignAlias(name, nil, token.ASSIGN)
				c.assignState(name, valueState{}, token.ASSIGN, state)
			}
			continue
		}
		rhsStates := make([]valueState, len(vs.Values))
		for i, value := range vs.Values {
			rhsStates[i] = c.exprState(value, state)
		}
		for i, name := range vs.Names {
			c.bindFuncLit(name, vs.Values[i], token.ASSIGN)
			c.assignAlias(name, vs.Values[i], token.ASSIGN)
			c.assignState(name, rhsStates[i], token.ASSIGN, state)
		}
	}
}

func (c *checker) bindFuncLit(target ast.Expr, rhs ast.Expr, tok token.Token) {
	if c == nil || c.funcs == nil {
		return
	}
	ident, ok := unwrapParens(target).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" {
		return
	}
	obj := c.objectForIdent(ident)
	if obj == nil {
		return
	}
	if tok == token.ASSIGN || tok == token.DEFINE {
		if lit, ok := unwrapParens(rhs).(*ast.FuncLit); ok && lit != nil {
			c.funcs[obj] = lit
			return
		}
	}
	delete(c.funcs, obj)
}

func (c *checker) localFuncLit(fun ast.Expr) *ast.FuncLit {
	if c == nil || c.funcs == nil {
		return nil
	}
	ident, ok := unwrapParens(fun).(*ast.Ident)
	if !ok || ident == nil {
		return nil
	}
	obj := c.objectForIdent(ident)
	if obj == nil {
		return nil
	}
	return c.funcs[obj]
}

func (c *checker) walkIfStmt(stmt *ast.IfStmt, state map[types.Object]valueState) bool {
	if stmt == nil {
		return true
	}
	if stmt.Init != nil {
		c.walkStmt(stmt.Init, state)
	}
	c.inspectExpr(stmt.Cond, state)
	thenState := cloneState(state)
	thenFalls := c.walkBlock(stmt.Body, thenState)
	elseState := cloneState(state)
	elseFalls := true
	if stmt.Else != nil {
		elseFalls = c.walkStmt(stmt.Else, elseState)
	}
	switch {
	case thenFalls && elseFalls:
		mergeStates(state, thenState, elseState)
	case thenFalls:
		replaceState(state, thenState)
	case elseFalls:
		replaceState(state, elseState)
	default:
		clear(state)
	}
	return thenFalls || elseFalls
}

func (c *checker) walkForStmt(stmt *ast.ForStmt, state map[types.Object]valueState) bool {
	if stmt == nil {
		return true
	}
	if stmt.Init != nil {
		c.walkStmt(stmt.Init, state)
	}
	c.inspectExpr(stmt.Cond, state)

	condAlwaysTrue := stmt.Cond == nil
	if known, value := c.constantBool(stmt.Cond); known {
		if !value {
			return true
		}
		condAlwaysTrue = true
	}
	bypass := cloneState(state)
	canSkip := !condAlwaysTrue

	breakFrame := &flowFrame{state: make(map[types.Object]valueState)}
	continueFrame := &flowFrame{state: make(map[types.Object]valueState)}
	c.breaks = append(c.breaks, breakFrame)
	c.continues = append(c.continues, continueFrame)
	defer func() {
		c.breaks = c.breaks[:len(c.breaks)-1]
		c.continues = c.continues[:len(c.continues)-1]
	}()

	entry := cloneState(state)
	var exitState map[types.Object]valueState
	exitReachable := false
	const maxIterations = 16
	for iter := 0; iter < maxIterations; iter++ {
		continueFrame.state = make(map[types.Object]valueState)
		continueFrame.seen = false

		bodyState := cloneState(entry)
		bodyFalls := c.walkBlock(stmt.Body, bodyState)
		nextEntry := cloneState(entry)

		if bodyFalls {
			postState := cloneState(bodyState)
			if stmt.Post != nil {
				c.walkStmt(stmt.Post, postState)
			}
			mergeStates(nextEntry, nextEntry, postState)
			if !condAlwaysTrue {
				if exitState == nil {
					exitState = make(map[types.Object]valueState)
				}
				mergeStates(exitState, exitState, postState)
				exitReachable = true
			}
		}
		if continueFrame.seen {
			contState := cloneState(continueFrame.state)
			if stmt.Post != nil {
				c.walkStmt(stmt.Post, contState)
			}
			mergeStates(nextEntry, nextEntry, contState)
			if !condAlwaysTrue && !c.provablyTrue(stmt.Cond, contState) {
				if exitState == nil {
					exitState = make(map[types.Object]valueState)
				}
				mergeStates(exitState, exitState, contState)
				exitReachable = true
			}
		}
		if statesEqual(entry, nextEntry) {
			break
		}
		entry = nextEntry
	}

	result := make(map[types.Object]valueState)
	if canSkip {
		mergeStates(result, result, bypass)
	}
	if exitReachable {
		mergeStates(result, result, exitState)
	}
	if breakFrame.seen {
		mergeStates(result, result, breakFrame.state)
	}
	replaceState(state, result)
	return canSkip || exitReachable || breakFrame.seen
}

func (c *checker) walkRangeStmt(stmt *ast.RangeStmt, state map[types.Object]valueState) bool {
	if stmt == nil {
		return true
	}
	c.inspectExpr(stmt.X, state)
	knownLen, length := c.rangeKnownLength(stmt.X)
	if knownLen && length == 0 {
		return true
	}
	bypass := cloneState(state)
	canSkip := !knownLen

	xState := c.exprState(stmt.X, state)
	elemState := c.rangeElementState(stmt.X, xState)
	entry := cloneState(state)
	if stmt.Key != nil {
		c.assignState(stmt.Key, valueState{}, stmt.Tok, entry)
	}
	if stmt.Value != nil {
		c.assignState(stmt.Value, elemState, stmt.Tok, entry)
	}

	breakFrame := &flowFrame{state: make(map[types.Object]valueState)}
	continueFrame := &flowFrame{state: make(map[types.Object]valueState)}
	c.breaks = append(c.breaks, breakFrame)
	c.continues = append(c.continues, continueFrame)
	defer func() {
		c.breaks = c.breaks[:len(c.breaks)-1]
		c.continues = c.continues[:len(c.continues)-1]
	}()

	var exitState map[types.Object]valueState
	exitReachable := false
	const maxIterations = 16
	for iter := 0; iter < maxIterations; iter++ {
		continueFrame.state = make(map[types.Object]valueState)
		continueFrame.seen = false

		bodyState := cloneState(entry)
		bodyFalls := c.walkBlock(stmt.Body, bodyState)
		nextEntry := cloneState(entry)
		if bodyFalls {
			mergeStates(nextEntry, nextEntry, bodyState)
			if exitState == nil {
				exitState = make(map[types.Object]valueState)
			}
			mergeStates(exitState, exitState, bodyState)
			exitReachable = true
		}
		if continueFrame.seen {
			mergeStates(nextEntry, nextEntry, continueFrame.state)
			if exitState == nil {
				exitState = make(map[types.Object]valueState)
			}
			mergeStates(exitState, exitState, continueFrame.state)
			exitReachable = true
		}
		if statesEqual(entry, nextEntry) {
			break
		}
		entry = nextEntry
	}

	result := make(map[types.Object]valueState)
	if canSkip {
		mergeStates(result, result, bypass)
	}
	if exitReachable {
		mergeStates(result, result, exitState)
	}
	if breakFrame.seen {
		mergeStates(result, result, breakFrame.state)
	}
	replaceState(state, result)
	return canSkip || exitReachable || breakFrame.seen
}

func (c *checker) walkSwitchStmt(stmt *ast.SwitchStmt, state map[types.Object]valueState) bool {
	if stmt == nil {
		return true
	}
	if stmt.Init != nil {
		c.walkStmt(stmt.Init, state)
	}
	c.inspectExpr(stmt.Tag, state)

	breakFrame := &flowFrame{state: make(map[types.Object]valueState)}
	c.breaks = append(c.breaks, breakFrame)
	defer func() {
		c.breaks = c.breaks[:len(c.breaks)-1]
	}()

	merged := make(map[types.Object]valueState)
	reachable := false
	hasDefault := false
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			clause, ok := item.(*ast.CaseClause)
			if !ok || clause == nil {
				continue
			}
			if len(clause.List) == 0 {
				hasDefault = true
			}
			for _, expr := range clause.List {
				c.inspectExpr(expr, state)
			}
			caseState := cloneState(state)
			falls := c.walkStmtList(clause.Body, caseState)
			if falls {
				mergeStates(merged, merged, caseState)
				reachable = true
			}
		}
	}
	if !hasDefault {
		mergeStates(merged, merged, state)
		reachable = true
	}
	if breakFrame.seen {
		mergeStates(merged, merged, breakFrame.state)
		reachable = true
	}
	replaceState(state, merged)
	return reachable
}

func (c *checker) walkTypeSwitchStmt(stmt *ast.TypeSwitchStmt, state map[types.Object]valueState) bool {
	if stmt == nil {
		return true
	}
	if stmt.Init != nil {
		c.walkStmt(stmt.Init, state)
	}
	if stmt.Assign != nil {
		c.walkStmt(stmt.Assign, state)
	}

	breakFrame := &flowFrame{state: make(map[types.Object]valueState)}
	c.breaks = append(c.breaks, breakFrame)
	defer func() {
		c.breaks = c.breaks[:len(c.breaks)-1]
	}()

	merged := make(map[types.Object]valueState)
	reachable := false
	hasDefault := false
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			clause, ok := item.(*ast.CaseClause)
			if !ok || clause == nil {
				continue
			}
			if len(clause.List) == 0 {
				hasDefault = true
			}
			caseState := cloneState(state)
			falls := c.walkStmtList(clause.Body, caseState)
			if falls {
				mergeStates(merged, merged, caseState)
				reachable = true
			}
		}
	}
	if !hasDefault {
		mergeStates(merged, merged, state)
		reachable = true
	}
	if breakFrame.seen {
		mergeStates(merged, merged, breakFrame.state)
		reachable = true
	}
	replaceState(state, merged)
	return reachable
}

func (c *checker) walkSelectStmt(stmt *ast.SelectStmt, state map[types.Object]valueState) bool {
	if stmt == nil {
		return true
	}
	breakFrame := &flowFrame{state: make(map[types.Object]valueState)}
	c.breaks = append(c.breaks, breakFrame)
	defer func() {
		c.breaks = c.breaks[:len(c.breaks)-1]
	}()

	merged := make(map[types.Object]valueState)
	reachable := false
	if stmt.Body != nil {
		for _, item := range stmt.Body.List {
			clause, ok := item.(*ast.CommClause)
			if !ok || clause == nil {
				continue
			}
			caseState := cloneState(state)
			if clause.Comm != nil {
				c.walkStmt(clause.Comm, caseState)
			}
			falls := c.walkStmtList(clause.Body, caseState)
			if falls {
				mergeStates(merged, merged, caseState)
				reachable = true
			}
		}
	}
	if breakFrame.seen {
		mergeStates(merged, merged, breakFrame.state)
		reachable = true
	}
	replaceState(state, merged)
	return reachable
}

func (c *checker) assignAlias(target ast.Expr, rhs ast.Expr, tok token.Token) {
	if c == nil || c.addrAlias == nil {
		return
	}
	ident, ok := unwrapParens(target).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" {
		return
	}
	obj := c.objectForIdent(ident)
	if obj == nil {
		return
	}
	if tok != token.ASSIGN && tok != token.DEFINE {
		delete(c.addrAlias, obj)
		return
	}
	if !isPointerToNetUnixAddrType(obj.Type()) {
		delete(c.addrAlias, obj)
		return
	}
	if rhsIdent, ok := unwrapParens(rhs).(*ast.Ident); ok && rhsIdent != nil {
		if src := c.objectForIdent(rhsIdent); src != nil && isPointerToNetUnixAddrType(src.Type()) {
			c.addrAlias[obj] = c.canonicalAddr(src)
			return
		}
	}
	delete(c.addrAlias, obj)
}

func (c *checker) assignState(target ast.Expr, rhs valueState, tok token.Token, state map[types.Object]valueState) {
	if target == nil || state == nil {
		return
	}
	switch typed := unwrapParens(target).(type) {
	case *ast.Ident:
		if typed == nil || typed.Name == "_" {
			return
		}
		obj := c.objectForIdent(typed)
		if obj == nil {
			return
		}
		canonical := c.canonicalAddr(obj)
		old := state[canonical]
		next := rhs
		switch tok {
		case token.ADD_ASSIGN:
			next.tempPath = old.tempPath || rhs.tempPath
			next.tempUnixAddr = false
			if old.strKnown && rhs.strKnown && len(old.strValues) == 1 && len(rhs.strValues) == 1 {
				next.strKnown = true
				next.strValues = []string{old.strValues[0] + rhs.strValues[0]}
			} else {
				next.strKnown = false
				next.strValues = nil
			}
			next.sliceKnown = false
			next.sliceTempPath = false
			next.sliceStrKnown = false
			next.sliceStrValues = nil
		case token.ASSIGN, token.DEFINE:
		default:
			next = valueState{}
		}
		if isPointerToNetUnixAddrType(obj.Type()) && canonical != obj {
			canonState := state[canonical]
			canonState.tempUnixAddr = next.tempUnixAddr
			if canonState.empty() {
				delete(state, canonical)
			} else {
				state[canonical] = canonState
			}
			next.tempUnixAddr = false
		}
		if next.empty() {
			delete(state, obj)
		} else {
			state[obj] = next
		}
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil || typed.Sel.Name != "Name" {
			return
		}
		base := c.identObj(typed.X)
		if base == nil || !isNetUnixAddrType(base.Type()) {
			return
		}
		canonical := c.canonicalAddr(base)
		old := state[canonical]
		nextTemp := rhs.tempPath
		switch tok {
		case token.ADD_ASSIGN:
			nextTemp = old.tempUnixAddr || nextTemp
		case token.ASSIGN, token.DEFINE:
		default:
			nextTemp = false
		}
		old.tempUnixAddr = nextTemp
		if old.empty() {
			delete(state, canonical)
		} else {
			state[canonical] = old
		}
	}
}

func (c *checker) inspectExpr(expr ast.Expr, state map[types.Object]valueState) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		switch typed := node.(type) {
		case *ast.FuncLit:
			if typed != nil && typed.Body != nil {
				c.analyzeFuncBody(typed.Body, state)
			}
			return false
		case *ast.CallExpr:
			if lit := c.localFuncLit(typed.Fun); lit != nil && lit.Body != nil {
				for _, arg := range typed.Args {
					c.inspectExpr(arg, state)
				}
				c.analyzeLocalFuncLit(lit, state)
				return false
			}
			c.checkCall(typed, state)
			return true
		default:
			return true
		}
	})
}

func (c *checker) checkCall(call *ast.CallExpr, state map[types.Object]valueState) {
	if call == nil || len(call.Args) != 2 {
		return
	}
	fn := c.calleeFunc(call.Fun)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "net" {
		return
	}
	switch fn.Name() {
	case "Listen":
		if c.isUnixListenNetwork(call.Args[0], state) && c.isTempPath(call.Args[1], state) {
			c.report(call)
		}
	case "ListenUnix":
		if c.isUnixOnlyNetwork(call.Args[0], state) && c.exprState(call.Args[1], state).tempUnixAddr {
			c.report(call)
		}
	}
}

func (c *checker) isUnixListenNetwork(expr ast.Expr, state map[types.Object]valueState) bool {
	if c == nil {
		return false
	}
	if value, ok := c.constantString(expr); ok {
		return isUnixNetworkName(value)
	}
	st := c.exprState(expr, state)
	if !st.strKnown {
		return false
	}
	for _, value := range st.strValues {
		if isUnixNetworkName(value) {
			return true
		}
	}
	return false
}

func (c *checker) isUnixOnlyNetwork(expr ast.Expr, state map[types.Object]valueState) bool {
	if c == nil {
		return false
	}
	if value, ok := c.constantString(expr); ok {
		return isUnixNetworkName(value)
	}
	st := c.exprState(expr, state)
	if !st.strKnown {
		return true
	}
	for _, value := range st.strValues {
		if isUnixNetworkName(value) {
			return true
		}
	}
	return false
}

func isUnixNetworkName(network string) bool {
	switch network {
	case "unix", "unixgram", "unixpacket":
		return true
	default:
		return false
	}
}

func (c *checker) exprState(expr ast.Expr, state map[types.Object]valueState) valueState {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return valueState{}
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.BasicLit:
		if typed.Kind == token.STRING {
			if value, ok := c.constantString(typed); ok {
				return valueState{strKnown: true, strValues: []string{value}}
			}
		}
		return valueState{}
	case *ast.Ident:
		obj := c.objectForIdent(typed)
		if obj == nil {
			return valueState{}
		}
		st := state[c.canonicalAddr(obj)]
		st.tempPath = st.tempPath || c.isTempPath(typed, state)
		return st
	case *ast.SelectorExpr:
		return valueState{tempPath: c.isTempPath(typed, state)}
	case *ast.UnaryExpr:
		result := valueState{tempPath: c.isTempPath(typed, state)}
		if typed.Op == token.AND {
			result.tempUnixAddr = c.addressState(typed.X, state).tempUnixAddr
		}
		return result
	case *ast.StarExpr:
		result := c.addressState(typed.X, state)
		result.tempPath = c.isTempPath(typed, state)
		return result
	case *ast.CompositeLit:
		result := valueState{tempPath: c.isTempPath(typed, state)}
		if addr := c.unixAddrCompositeState(typed, state); addr.tempUnixAddr {
			result.tempUnixAddr = true
		}
		slice := c.compositeSliceState(typed, state)
		result.sliceKnown = slice.sliceKnown
		result.sliceTempPath = slice.sliceTempPath
		result.sliceStrKnown = slice.sliceStrKnown
		result.sliceStrValues = slice.sliceStrValues
		return result
	case *ast.CallExpr:
		result := valueState{tempPath: c.isTempPath(typed, state)}
		if c.isTypeConversion(typed) && len(typed.Args) == 1 {
			converted := c.exprState(typed.Args[0], state)
			converted.tempPath = converted.tempPath || result.tempPath
			return converted
		}
		if c.isBuiltinCall(typed, "append") {
			appended := c.appendState(typed, state)
			result.sliceKnown = appended.sliceKnown
			result.sliceTempPath = appended.sliceTempPath
			result.sliceStrKnown = appended.sliceStrKnown
			result.sliceStrValues = appended.sliceStrValues
		}
		return result
	case *ast.BinaryExpr:
		result := valueState{tempPath: c.isTempPath(typed, state)}
		if typed.Op == token.ADD {
			left := c.exprState(typed.X, state)
			right := c.exprState(typed.Y, state)
			if left.strKnown && right.strKnown && len(left.strValues) == 1 && len(right.strValues) == 1 {
				result.strKnown = true
				result.strValues = []string{left.strValues[0] + right.strValues[0]}
			}
		}
		return result
	default:
		return valueState{tempPath: c.isTempPath(expr, state)}
	}
}

func (c *checker) addressState(expr ast.Expr, state map[types.Object]valueState) valueState {
	if expr == nil {
		return valueState{}
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		if obj := c.objectForIdent(typed); obj != nil {
			return state[c.canonicalAddr(obj)]
		}
	case *ast.CompositeLit:
		return c.unixAddrCompositeState(typed, state)
	case *ast.UnaryExpr:
		if typed.Op == token.AND {
			return c.addressState(typed.X, state)
		}
	case *ast.StarExpr:
		return c.addressState(typed.X, state)
	case *ast.CallExpr:
		if c.isTypeConversion(typed) && len(typed.Args) == 1 {
			return c.addressState(typed.Args[0], state)
		}
	}
	return valueState{}
}

func (c *checker) unixAddrCompositeState(lit *ast.CompositeLit, state map[types.Object]valueState) valueState {
	if lit == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return valueState{}
	}
	typ := c.pass.TypesInfo.TypeOf(lit)
	if !isNetUnixAddrType(typ) {
		return valueState{}
	}
	var nameExpr ast.Expr
	for i, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if key, ok := unwrapParens(kv.Key).(*ast.Ident); ok && key != nil && key.Name == "Name" {
				nameExpr = kv.Value
			}
			continue
		}
		if i == netUnixAddrNameFieldIndex(typ) {
			nameExpr = elt
		}
	}
	if nameExpr != nil && c.isTempPath(nameExpr, state) {
		return valueState{tempUnixAddr: true}
	}
	return valueState{}
}

func (c *checker) compositeSliceState(lit *ast.CompositeLit, state map[types.Object]valueState) valueState {
	if lit == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return valueState{}
	}
	elemType := sliceOrArrayElem(c.pass.TypesInfo.TypeOf(lit))
	if elemType == nil {
		return valueState{}
	}
	elemIsString := isStringType(elemType)
	result := valueState{sliceKnown: true, sliceStrKnown: elemIsString}
	var strs []string
	for _, elt := range lit.Elts {
		value := elt
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			value = kv.Value
		}
		if c.isTempPath(value, state) {
			result.sliceTempPath = true
		}
		if elemIsString && result.sliceStrKnown {
			st := c.exprState(value, state)
			if st.strKnown {
				strs = append(strs, st.strValues...)
			} else {
				result.sliceStrKnown = false
				result.sliceStrValues = nil
			}
		} else if !elemIsString {
			result.sliceStrKnown = false
		}
	}
	if result.sliceStrKnown {
		result.sliceStrValues = uniqueSortedStrings(strs)
	}
	return result
}

func (c *checker) appendState(call *ast.CallExpr, state map[types.Object]valueState) valueState {
	if call == nil || len(call.Args) == 0 || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return valueState{}
	}
	elemIsString := isStringType(sliceOrArrayElem(c.pass.TypesInfo.TypeOf(call)))
	result := valueState{sliceKnown: true}
	if c.isNilExpr(call.Args[0]) {
		result.sliceStrKnown = elemIsString
	} else {
		base := c.exprState(call.Args[0], state)
		result.sliceTempPath = base.sliceTempPath
		result.sliceStrKnown = base.sliceStrKnown && elemIsString
		result.sliceStrValues = append([]string(nil), base.sliceStrValues...)
	}
	for i, arg := range call.Args[1:] {
		isEllipsis := call.Ellipsis.IsValid() && i == len(call.Args[1:])-1
		if isEllipsis {
			if c.variadicTempPath(arg, state) {
				result.sliceTempPath = true
			}
			if elemIsString {
				argState := c.exprState(arg, state)
				if result.sliceStrKnown && argState.sliceStrKnown {
					result.sliceStrValues = unionStrings(result.sliceStrValues, argState.sliceStrValues)
				} else {
					result.sliceStrKnown = false
					result.sliceStrValues = nil
				}
			} else {
				result.sliceStrKnown = false
				result.sliceStrValues = nil
			}
			continue
		}
		if c.isTempPath(arg, state) {
			result.sliceTempPath = true
		}
		if elemIsString {
			argState := c.exprState(arg, state)
			if result.sliceStrKnown && argState.strKnown {
				result.sliceStrValues = unionStrings(result.sliceStrValues, argState.strValues)
			} else {
				result.sliceStrKnown = false
				result.sliceStrValues = nil
			}
		} else {
			result.sliceStrKnown = false
			result.sliceStrValues = nil
		}
	}
	return result
}

func (c *checker) rangeKnownLength(expr ast.Expr) (bool, int) {
	expr = unwrapParens(expr)
	if expr == nil {
		return false, 0
	}
	if id, ok := expr.(*ast.Ident); ok && id.Name == "nil" {
		return true, 0
	}
	if lit, ok := expr.(*ast.CompositeLit); ok && c != nil && c.pass != nil && c.pass.TypesInfo != nil {
		typ := c.pass.TypesInfo.TypeOf(lit)
		if sliceOrArrayElem(typ) != nil {
			maxIndex := -1
			for i, elt := range lit.Elts {
				idx := i
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					keyLit, ok := unwrapParens(kv.Key).(*ast.BasicLit)
					if !ok || keyLit.Kind != token.INT {
						return false, 0
					}
					n, err := strconv.Atoi(keyLit.Value)
					if err != nil || n < 0 {
						return false, 0
					}
					idx = n
				}
				if idx > maxIndex {
					maxIndex = idx
				}
			}
			return true, maxIndex + 1
		}
		if isMapType(typ) {
			return true, len(lit.Elts)
		}
	}
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false, 0
	}
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil {
		switch tv.Value.Kind() {
		case constant.Int:
			if v, ok := constant.Int64Val(tv.Value); ok {
				if v <= 0 {
					return true, 0
				}
				if v > 1<<20 {
					return true, 1 << 20
				}
				return true, int(v)
			}
		case constant.String:
			return true, len(constant.StringVal(tv.Value))
		}
	}
	return false, 0
}

func (c *checker) rangeElementState(x ast.Expr, xState valueState) valueState {
	if x == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return valueState{}
	}
	elemType := rangeElementType(c.pass.TypesInfo.TypeOf(unwrapParens(x)))
	if isStringType(elemType) {
		if xState.sliceStrKnown {
			return valueState{strKnown: true, strValues: append([]string(nil), xState.sliceStrValues...)}
		}
		if xState.sliceTempPath {
			return valueState{tempPath: true}
		}
		return valueState{}
	}
	if xState.sliceTempPath {
		return valueState{tempPath: true}
	}
	return valueState{}
}

func (c *checker) constantBool(expr ast.Expr) (bool, bool) {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false, false
	}
	tv, ok := c.pass.TypesInfo.Types[unwrapParens(expr)]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Bool {
		return false, false
	}
	return true, constant.BoolVal(tv.Value)
}

func (c *checker) provablyTrue(expr ast.Expr, state map[types.Object]valueState) bool {
	value, known := c.evalBool(expr, state)
	return known && value
}

func (c *checker) evalBool(expr ast.Expr, state map[types.Object]valueState) (bool, bool) {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false, false
	}
	expr = unwrapParens(expr)
	if known, value := c.constantBool(expr); known {
		return value, true
	}
	switch typed := expr.(type) {
	case *ast.UnaryExpr:
		if typed.Op == token.NOT {
			value, known := c.evalBool(typed.X, state)
			if !known {
				return false, false
			}
			return !value, true
		}
	case *ast.BinaryExpr:
		switch typed.Op {
		case token.LAND:
			left, leftKnown := c.evalBool(typed.X, state)
			if leftKnown && !left {
				return false, true
			}
			right, rightKnown := c.evalBool(typed.Y, state)
			if leftKnown && rightKnown {
				return left && right, true
			}
			if rightKnown && !right {
				return false, true
			}
		case token.LOR:
			left, leftKnown := c.evalBool(typed.X, state)
			if leftKnown && left {
				return true, true
			}
			right, rightKnown := c.evalBool(typed.Y, state)
			if leftKnown && rightKnown {
				return left || right, true
			}
			if rightKnown && right {
				return true, true
			}
		case token.EQL, token.NEQ:
			return c.evalStringComparison(typed, state)
		}
	}
	return false, false
}

func (c *checker) evalStringComparison(expr *ast.BinaryExpr, state map[types.Object]valueState) (bool, bool) {
	if expr == nil {
		return false, false
	}
	left := c.exprState(expr.X, state)
	right := c.exprState(expr.Y, state)
	if !left.strKnown || !right.strKnown || len(left.strValues) == 0 || len(right.strValues) == 0 {
		return false, false
	}
	allEqual := true
	allDifferent := true
	for _, l := range left.strValues {
		for _, r := range right.strValues {
			if l == r {
				allDifferent = false
			} else {
				allEqual = false
			}
		}
	}
	switch expr.Op {
	case token.EQL:
		if allEqual {
			return true, true
		}
		if allDifferent {
			return false, true
		}
	case token.NEQ:
		if allDifferent {
			return true, true
		}
		if allEqual {
			return false, true
		}
	}
	return false, false
}

func (c *checker) constantString(expr ast.Expr) (string, bool) {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return "", false
	}
	tv, ok := c.pass.TypesInfo.Types[unwrapParens(expr)]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

func (c *checker) isTempPath(expr ast.Expr, state map[types.Object]valueState) bool {
	if expr == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident:
		obj := c.objectForIdent(typed)
		return obj != nil && state[obj].tempPath
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil || typed.Sel.Name != "Name" {
			return false
		}
		base := c.identObj(typed.X)
		if base == nil || !isNetUnixAddrType(base.Type()) {
			return false
		}
		st := state[c.canonicalAddr(base)]
		return st.tempUnixAddr || st.tempPath
	case *ast.CallExpr:
		if c.isTestingTempDirCall(typed) {
			return true
		}
		if c.isTypeConversion(typed) && len(typed.Args) == 1 {
			return c.isTempPath(typed.Args[0], state)
		}
		fn := c.calleeFunc(typed.Fun)
		if fn == nil || fn.Pkg() == nil {
			return false
		}
		switch fn.Pkg().Path() {
		case "path", "path/filepath":
			if fn.Name() != "Join" {
				return false
			}
			return c.anyPathArgTemp(typed, state, 0)
		case "fmt":
			if fn.Name() != "Sprintf" {
				return false
			}
			return c.sprintfTempPath(typed, state)
		default:
			return false
		}
	case *ast.BinaryExpr:
		return typed.Op == token.ADD && (c.isTempPath(typed.X, state) || c.isTempPath(typed.Y, state))
	default:
		return false
	}
}

func (c *checker) anyPathArgTemp(call *ast.CallExpr, state map[types.Object]valueState, start int) bool {
	if call == nil {
		return false
	}
	for i := start; i < len(call.Args); i++ {
		arg := call.Args[i]
		if call.Ellipsis.IsValid() && i == len(call.Args)-1 {
			if c.variadicTempPath(arg, state) {
				return true
			}
			continue
		}
		if c.isTempPath(arg, state) {
			return true
		}
	}
	return false
}

func (c *checker) sprintfTempPath(call *ast.CallExpr, state map[types.Object]valueState) bool {
	if call == nil || len(call.Args) < 1 {
		return false
	}
	formatState := c.exprState(call.Args[0], state)
	if formatState.tempPath {
		return true
	}
	if formatState.strKnown && len(formatState.strValues) == 1 {
		if used, ok := fmtUsedOperandIndices(formatState.strValues[0]); ok {
			return c.sprintfUsedArgsTemp(call, state, used)
		}
	}
	return c.anyPathArgTemp(call, state, 1)
}

func (c *checker) sprintfUsedArgsTemp(call *ast.CallExpr, state map[types.Object]valueState, used map[int]struct{}) bool {
	if call == nil || len(used) == 0 {
		return false
	}
	if call.Ellipsis.IsValid() && len(call.Args) >= 2 {
		variadicArg := call.Args[len(call.Args)-1]
		fixedCount := len(call.Args) - 2
		for idx := range used {
			if idx < 1 {
				continue
			}
			if idx <= fixedCount {
				if c.isTempPath(call.Args[idx], state) {
					return true
				}
				continue
			}
			if c.variadicElementTemp(variadicArg, idx-fixedCount-1, state) {
				return true
			}
		}
		return false
	}
	for idx := range used {
		if idx >= 1 && idx < len(call.Args) && c.isTempPath(call.Args[idx], state) {
			return true
		}
	}
	return false
}

func (c *checker) variadicElementTemp(arg ast.Expr, elemIdx int, state map[types.Object]valueState) bool {
	if elemIdx < 0 {
		return false
	}
	if lit, ok := unwrapParens(arg).(*ast.CompositeLit); ok && lit != nil {
		var elements []ast.Expr
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				value := kv.Value
				keyLit, ok := unwrapParens(kv.Key).(*ast.BasicLit)
				if !ok || keyLit.Kind != token.INT {
					continue
				}
				idx, err := strconv.Atoi(keyLit.Value)
				if err != nil || idx < 0 {
					continue
				}
				for len(elements) <= idx {
					elements = append(elements, nil)
				}
				elements[idx] = value
				continue
			}
			elements = append(elements, elt)
		}
		if elemIdx < len(elements) && elements[elemIdx] != nil {
			return c.isTempPath(elements[elemIdx], state)
		}
		return false
	}
	return c.variadicTempPath(arg, state)
}

func (c *checker) variadicTempPath(expr ast.Expr, state map[types.Object]valueState) bool {
	if expr == nil {
		return false
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.CompositeLit:
		for _, elt := range typed.Elts {
			value := elt
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				value = kv.Value
			}
			if c.isTempPath(value, state) {
				return true
			}
		}
		return false
	case *ast.Ident:
		obj := c.objectForIdent(typed)
		return obj != nil && state[obj].sliceTempPath
	case *ast.CallExpr:
		if c.isTypeConversion(typed) && len(typed.Args) == 1 {
			return c.variadicTempPath(typed.Args[0], state)
		}
		return c.exprState(typed, state).sliceTempPath
	default:
		return c.exprState(expr, state).sliceTempPath
	}
}

func fmtUsedOperandIndices(format string) (map[int]struct{}, bool) {
	used := make(map[int]struct{})
	nextArg := 1
	for i := 0; i < len(format); {
		if format[i] != '%' {
			i++
			continue
		}
		i++
		if i >= len(format) {
			return nil, false
		}
		if format[i] == '%' {
			i++
			continue
		}
		for i < len(format) && strings.ContainsRune("#0+- ", rune(format[i])) {
			i++
		}
		if i < len(format) && format[i] == '[' {
			n, next, ok := parseFmtIndex(format, i)
			if !ok {
				return nil, false
			}
			nextArg = n
			i = next
		}
		if i < len(format) && format[i] == '*' {
			used[nextArg] = struct{}{}
			nextArg++
			i++
		} else {
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				i++
			}
		}
		if i < len(format) && format[i] == '.' {
			i++
			if i < len(format) && format[i] == '[' {
				n, next, ok := parseFmtIndex(format, i)
				if !ok {
					return nil, false
				}
				nextArg = n
				i = next
			}
			if i < len(format) && format[i] == '*' {
				used[nextArg] = struct{}{}
				nextArg++
				i++
			} else {
				for i < len(format) && format[i] >= '0' && format[i] <= '9' {
					i++
				}
			}
		}
		if i < len(format) && format[i] == '[' {
			n, next, ok := parseFmtIndex(format, i)
			if !ok {
				return nil, false
			}
			nextArg = n
			i = next
		}
		if i >= len(format) || format[i] == '[' {
			return nil, false
		}
		verb := format[i]
		i++
		if verb == '%' {
			continue
		}
		used[nextArg] = struct{}{}
		nextArg++
	}
	return used, true
}

func parseFmtIndex(format string, pos int) (int, int, bool) {
	if pos >= len(format) || format[pos] != '[' {
		return 0, pos, false
	}
	pos++
	start := pos
	for pos < len(format) && format[pos] >= '0' && format[pos] <= '9' {
		pos++
	}
	if start == pos || pos >= len(format) || format[pos] != ']' {
		return 0, pos, false
	}
	n, err := strconv.Atoi(format[start:pos])
	if err != nil || n < 1 {
		return 0, pos, false
	}
	return n, pos + 1, true
}

func netUnixAddrNameFieldIndex(typ types.Type) int {
	if typ == nil {
		return -1
	}
	typ = types.Unalias(typ)
	if ptr, ok := typ.(*types.Pointer); ok && ptr != nil {
		typ = types.Unalias(ptr.Elem())
	}
	named, ok := typ.(*types.Named)
	if !ok || named == nil {
		return -1
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok || st == nil {
		return -1
	}
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Name() == "Name" {
			return i
		}
	}
	return -1
}

func (c *checker) isTestingTempDirCall(call *ast.CallExpr) bool {
	if call == nil {
		return false
	}
	fn := c.calleeFunc(call.Fun)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "testing" || fn.Name() != "TempDir" {
		return false
	}
	if len(call.Args) == 0 {
		return true
	}
	if len(call.Args) != 1 || !c.isTestingMethodExpr(call.Fun) {
		return false
	}
	return isTestingTBType(c.pass.TypesInfo.TypeOf(call.Args[0]))
}

func (c *checker) isTestingMethodExpr(fun ast.Expr) bool {
	sel, ok := unwrapParens(fun).(*ast.SelectorExpr)
	if !ok || sel == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	selection := c.pass.TypesInfo.Selections[sel]
	return selection != nil && selection.Kind() == types.MethodExpr
}

func (c *checker) isTypeConversion(call *ast.CallExpr) bool {
	if call == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	tv, ok := c.pass.TypesInfo.Types[unwrapParens(call.Fun)]
	return ok && tv.IsType()
}

func (c *checker) isBuiltinCall(call *ast.CallExpr, name string) bool {
	if call == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	ident, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || ident == nil {
		return false
	}
	builtin, ok := c.pass.TypesInfo.Uses[ident].(*types.Builtin)
	return ok && builtin.Name() == name
}

func (c *checker) isNilExpr(expr ast.Expr) bool {
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil || ident.Name != "nil" || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	_, ok = c.pass.TypesInfo.Uses[ident].(*types.Nil)
	return ok
}

func (c *checker) calleeFunc(fun ast.Expr) *types.Func {
	if fun == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	switch typed := unwrapParens(fun).(type) {
	case *ast.Ident:
		fn, _ := c.pass.TypesInfo.Uses[typed].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if sel := c.pass.TypesInfo.Selections[typed]; sel != nil {
			fn, _ := sel.Obj().(*types.Func)
			return fn
		}
		if typed.Sel != nil {
			fn, _ := c.pass.TypesInfo.Uses[typed.Sel].(*types.Func)
			return fn
		}
	case *ast.IndexExpr:
		return c.calleeFunc(typed.X)
	case *ast.IndexListExpr:
		return c.calleeFunc(typed.X)
	}
	return nil
}

func (c *checker) objectForIdent(ident *ast.Ident) types.Object {
	if ident == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Uses[ident]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Defs[ident]
}

func (c *checker) identObj(expr ast.Expr) types.Object {
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil || ident.Name == "_" {
		return nil
	}
	return c.objectForIdent(ident)
}

func (c *checker) canonicalAddr(obj types.Object) types.Object {
	if obj == nil || c == nil || c.addrAlias == nil {
		return obj
	}
	seen := make(map[types.Object]bool)
	for {
		if seen[obj] {
			return obj
		}
		seen[obj] = true
		next, ok := c.addrAlias[obj]
		if !ok || next == nil {
			return obj
		}
		obj = next
	}
}

func (c *checker) report(call *ast.CallExpr) {
	if call == nil || c == nil || c.pass == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(call.Pos(), diagnosticMessage)
}

func isNetUnixAddrType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if ptr, ok := typ.(*types.Pointer); ok && ptr != nil {
		typ = types.Unalias(ptr.Elem())
	}
	named, ok := typ.(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == "net" && named.Obj().Name() == "UnixAddr"
}

func isPointerToNetUnixAddrType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	ptr, ok := typ.(*types.Pointer)
	if !ok || ptr == nil {
		return false
	}
	return isNetUnixAddrType(ptr.Elem())
}

func isTestingTBType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if ptr, ok := typ.(*types.Pointer); ok && ptr != nil {
		typ = types.Unalias(ptr.Elem())
	}
	named, ok := typ.(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	if named.Obj().Pkg().Path() != "testing" {
		return false
	}
	switch named.Obj().Name() {
	case "T", "B", "F", "TB":
		return true
	default:
		return false
	}
}

func sliceOrArrayElem(typ types.Type) types.Type {
	if typ == nil {
		return nil
	}
	switch underlying := types.Unalias(typ).Underlying().(type) {
	case *types.Slice:
		return underlying.Elem()
	case *types.Array:
		return underlying.Elem()
	default:
		return nil
	}
}

func rangeElementType(typ types.Type) types.Type {
	if typ == nil {
		return nil
	}
	typ = types.Unalias(typ)
	if ptr, ok := typ.Underlying().(*types.Pointer); ok && ptr != nil {
		typ = ptr.Elem()
	}
	switch underlying := typ.Underlying().(type) {
	case *types.Slice:
		return underlying.Elem()
	case *types.Array:
		return underlying.Elem()
	case *types.Map:
		return underlying.Elem()
	case *types.Chan:
		return underlying.Elem()
	default:
		return nil
	}
}

func isMapType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	_, ok := types.Unalias(typ).Underlying().(*types.Map)
	return ok
}

func isStringType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	basic, ok := types.Unalias(typ).Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsString != 0
}

func cloneState(state map[types.Object]valueState) map[types.Object]valueState {
	cloned := make(map[types.Object]valueState, len(state))
	for obj, st := range state {
		cloned[obj] = st
	}
	return cloned
}

func mergeStates(dst, left, right map[types.Object]valueState) {
	if dst == nil {
		return
	}
	keys := make(map[types.Object]struct{}, len(left)+len(right))
	for obj := range left {
		keys[obj] = struct{}{}
	}
	for obj := range right {
		keys[obj] = struct{}{}
	}
	merged := make(map[types.Object]valueState, len(keys))
	for obj := range keys {
		st := mergeValueState(left[obj], right[obj])
		if !st.empty() {
			merged[obj] = st
		}
	}
	clear(dst)
	for obj, st := range merged {
		dst[obj] = st
	}
}

func mergeValueState(a, b valueState) valueState {
	out := valueState{
		tempPath:      a.tempPath || b.tempPath,
		tempUnixAddr:  a.tempUnixAddr || b.tempUnixAddr,
		sliceKnown:    a.sliceKnown || b.sliceKnown,
		sliceTempPath: a.sliceTempPath || b.sliceTempPath,
	}
	if a.strKnown && b.strKnown {
		out.strKnown = true
		out.strValues = unionStrings(a.strValues, b.strValues)
	}
	if a.sliceStrKnown && b.sliceStrKnown {
		out.sliceStrKnown = true
		out.sliceStrValues = unionStrings(a.sliceStrValues, b.sliceStrValues)
	}
	return out
}

func statesEqual(a, b map[types.Object]valueState) bool {
	if len(a) != len(b) {
		return false
	}
	for obj, st := range a {
		other, ok := b[obj]
		if !ok || !valueStateEqual(st, other) {
			return false
		}
	}
	return true
}

func valueStateEqual(a, b valueState) bool {
	return a.tempPath == b.tempPath &&
		a.tempUnixAddr == b.tempUnixAddr &&
		a.strKnown == b.strKnown && slices.Equal(a.strValues, b.strValues) &&
		a.sliceKnown == b.sliceKnown && a.sliceTempPath == b.sliceTempPath &&
		a.sliceStrKnown == b.sliceStrKnown && slices.Equal(a.sliceStrValues, b.sliceStrValues)
}

func unionStrings(a, b []string) []string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := make([]string, 0, len(a)+len(b))
	out = append(out, a...)
	out = append(out, b...)
	return uniqueSortedStrings(out)
}

func uniqueSortedStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := append([]string(nil), values...)
	sort.Strings(out)
	return slices.Compact(out)
}

func replaceState(dst, src map[types.Object]valueState) {
	if dst == nil {
		return
	}
	clear(dst)
	for obj, st := range src {
		dst[obj] = st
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
