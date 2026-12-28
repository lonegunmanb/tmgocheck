// Package no_ctx_call_under_lock defines a go/analysis rule that flags
// context-aware interface methods and external I/O calls performed while
// holding a sync.Mutex or sync.RWMutex.
package no_ctx_call_under_lock

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports calls to interface methods or external functions whose
// first parameter is context.Context while holding a sync.Mutex or
// sync.RWMutex critical section.
var Analyzer = &analysis.Analyzer{
	Name: "no_ctx_call_under_lock",
	Doc: "no_ctx_call_under_lock reports calls to interface methods or external functions whose first parameter " +
		"is context.Context while holding a sync.Mutex or sync.RWMutex; pure context helpers, logging/telemetry calls, " +
		"tests, and generated files are ignored",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass          *analysis.Pass
	reported      map[token.Pos]bool
	lockerAliases map[types.Object]lockerOrigin
	valueAliases  map[types.Object]string
	methodValues  map[types.Object]methodValueInfo
	funcLits      map[types.Object]*ast.FuncLit
	activeFuncLit map[*ast.FuncLit]bool
}

type lockMode int

const (
	writeLock lockMode = iota
	readLock
)

type lockOp struct {
	key         string
	mode        lockMode
	acquire     bool
	conditional bool
	display     string
}

type lockerOrigin struct {
	key     string
	display string
}

type methodValueInfo struct {
	fn           *types.Func
	receiverExpr ast.Expr
	selection    *types.Selection
	recvType     types.Type
	isInterface  bool
}

type heldLock struct {
	write   int
	read    int
	display string
}

func (h *heldLock) held() bool {
	return h != nil && (h.write > 0 || h.read > 0)
}

type deferKind int

const (
	deferCall deferKind = iota
	deferClosure
	deferLock
)

type deferEntry struct {
	kind deferKind
	pos  token.Pos
	call *ast.CallExpr
	lit  *ast.FuncLit
	op   lockOp
}

func (d deferEntry) equal(other deferEntry) bool {
	return d.kind == other.kind &&
		d.pos == other.pos &&
		d.call == other.call &&
		d.lit == other.lit &&
		d.op == other.op
}

type lockPath struct {
	held        map[string]*heldLock
	defers      []deferEntry
	facts       map[*types.Var]bool
	opaqueHeld  bool
	opaqueNames []string
}

type lockState struct {
	paths []lockPath
}

type flowResult struct {
	normal           *lockState
	returns          []*lockState
	breaks           []*lockState
	continues        []*lockState
	labeledBreaks    map[string][]*lockState
	labeledContinues map[string][]*lockState
	gotos            map[string][]*lockState
}

func appendLabeledStates(dst *map[string][]*lockState, src map[string][]*lockState) {
	if len(src) == 0 {
		return
	}
	if *dst == nil {
		*dst = make(map[string][]*lockState)
	}
	for label, states := range src {
		(*dst)[label] = append((*dst)[label], states...)
	}
}

func (r *flowResult) absorb(other flowResult) {
	r.returns = append(r.returns, other.returns...)
	r.breaks = append(r.breaks, other.breaks...)
	r.continues = append(r.continues, other.continues...)
	appendLabeledStates(&r.labeledBreaks, other.labeledBreaks)
	appendLabeledStates(&r.labeledContinues, other.labeledContinues)
	appendLabeledStates(&r.gotos, other.gotos)
}

const maxLockPaths = 64
const maxLoopIterations = 4

func newLockPath() lockPath {
	return lockPath{held: make(map[string]*heldLock)}
}

func newLockState() *lockState {
	return &lockState{paths: []lockPath{newLockPath()}}
}

func cloneHeld(src map[string]*heldLock) map[string]*heldLock {
	out := make(map[string]*heldLock, len(src))
	for key, value := range src {
		if value == nil || !value.held() {
			continue
		}
		out[key] = &heldLock{
			write:   value.write,
			read:    value.read,
			display: value.display,
		}
	}
	return out
}

func cloneFacts(src map[*types.Var]bool) map[*types.Var]bool {
	if len(src) == 0 {
		return nil
	}
	out := make(map[*types.Var]bool, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}

func cloneDefers(src []deferEntry) []deferEntry {
	if len(src) == 0 {
		return nil
	}
	return append([]deferEntry(nil), src...)
}

func (p lockPath) clone() lockPath {
	return lockPath{
		held:        cloneHeld(p.held),
		defers:      cloneDefers(p.defers),
		facts:       cloneFacts(p.facts),
		opaqueHeld:  p.opaqueHeld,
		opaqueNames: append([]string(nil), p.opaqueNames...),
	}
}

func (p *lockPath) hasConcreteHeld() bool {
	if p == nil {
		return false
	}
	for _, value := range p.held {
		if value.held() {
			return true
		}
	}
	return false
}

func (p *lockPath) hasHeld() bool {
	return p != nil && (p.opaqueHeld || p.hasConcreteHeld())
}

func (s *lockState) clone() *lockState {
	if s == nil {
		return nil
	}
	out := &lockState{paths: make([]lockPath, len(s.paths))}
	for index := range s.paths {
		out.paths[index] = s.paths[index].clone()
	}
	return out
}

func (s *lockState) isHeld() bool {
	if s == nil {
		return false
	}
	for index := range s.paths {
		if s.paths[index].hasHeld() {
			return true
		}
	}
	return false
}

func (s *lockState) guaranteesHeld() bool {
	if s == nil || len(s.paths) == 0 {
		return false
	}
	for index := range s.paths {
		if !s.paths[index].hasHeld() {
			return false
		}
	}
	return true
}

func (p *lockPath) apply(op lockOp) {
	if p == nil || op.key == "" || op.conditional {
		return
	}
	if p.held == nil {
		p.held = make(map[string]*heldLock)
	}
	value := p.held[op.key]
	hadConcrete := value != nil && value.held()
	if op.acquire {
		if value == nil {
			value = &heldLock{}
			p.held[op.key] = value
		}
		if op.display != "" {
			value.display = op.display
		}
		if op.mode == readLock {
			value.read++
		} else {
			value.write++
		}
		return
	}
	if value != nil {
		if op.mode == readLock {
			if value.read > 0 {
				value.read--
			}
		} else if value.write > 0 {
			value.write--
		}
		if !value.held() {
			delete(p.held, op.key)
		}
	}
	if !hadConcrete && p.opaqueHeld {
		p.opaqueHeld = false
		p.opaqueNames = nil
	}
}

func (s *lockState) apply(op lockOp) {
	if s == nil {
		return
	}
	for index := range s.paths {
		s.paths[index].apply(op)
	}
}

func (s *lockState) appendDefer(entry deferEntry) {
	if s == nil {
		return
	}
	for index := range s.paths {
		s.paths[index].defers = append(s.paths[index].defers, entry)
	}
}

func (s *lockState) invalidateFact(variable *types.Var) {
	if s == nil || variable == nil {
		return
	}
	for index := range s.paths {
		if s.paths[index].facts != nil {
			delete(s.paths[index].facts, variable)
		}
	}
}

func (s *lockState) setFact(variable *types.Var, value bool) {
	if s == nil || variable == nil {
		return
	}
	for index := range s.paths {
		if s.paths[index].facts == nil {
			s.paths[index].facts = make(map[*types.Var]bool)
		}
		s.paths[index].facts[variable] = value
	}
}

func pathLockNames(p lockPath) []string {
	seen := make(map[string]bool)
	var names []string
	for key, value := range p.held {
		if !value.held() {
			continue
		}
		name := value.display
		if name == "" {
			name = key
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	for _, name := range p.opaqueNames {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *lockState) lockNames() []string {
	if s == nil {
		return nil
	}
	seen := make(map[string]bool)
	var names []string
	for index := range s.paths {
		for _, name := range pathLockNames(s.paths[index]) {
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	if len(names) == 0 && s.isHeld() {
		names = append(names, "lock")
	}
	sort.Strings(names)
	return names
}

func intersectHeld(left, right map[string]*heldLock) map[string]*heldLock {
	out := make(map[string]*heldLock)
	for key, lhs := range left {
		rhs, ok := right[key]
		if !ok || lhs == nil || rhs == nil {
			continue
		}
		write := min(lhs.write, rhs.write)
		read := min(lhs.read, rhs.read)
		if write == 0 && read == 0 {
			continue
		}
		display := lhs.display
		if display == "" {
			display = rhs.display
		}
		out[key] = &heldLock{write: write, read: read, display: display}
	}
	return out
}

func commonDeferPrefix(left, right []deferEntry) []deferEntry {
	limit := min(len(left), len(right))
	index := 0
	for index < limit && left[index].equal(right[index]) {
		index++
	}
	if index == 0 {
		return nil
	}
	return append([]deferEntry(nil), left[:index]...)
}

func intersectFacts(left, right map[*types.Var]bool) map[*types.Var]bool {
	if len(left) == 0 || len(right) == 0 {
		return nil
	}
	out := make(map[*types.Var]bool)
	for key, value := range left {
		other, ok := right[key]
		if ok && other == value {
			out[key] = value
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func intersectPaths(paths []lockPath) lockPath {
	if len(paths) == 0 {
		return newLockPath()
	}
	out := paths[0].clone()
	out.opaqueHeld = false
	out.opaqueNames = nil
	allHeld := paths[0].hasHeld()
	for _, path := range paths[1:] {
		if !path.hasHeld() {
			allHeld = false
		}
		out.held = intersectHeld(out.held, path.held)
		out.defers = commonDeferPrefix(out.defers, path.defers)
		out.facts = intersectFacts(out.facts, path.facts)
	}
	if allHeld && !out.hasConcreteHeld() {
		out.opaqueHeld = true
		names := make(map[string]bool)
		for _, path := range paths {
			for _, name := range pathLockNames(path) {
				names[name] = true
			}
		}
		for name := range names {
			out.opaqueNames = append(out.opaqueNames, name)
		}
		sort.Strings(out.opaqueNames)
		if len(out.opaqueNames) == 0 {
			out.opaqueNames = []string{"lock"}
		}
	}
	return out
}

func sameHeld(left, right map[string]*heldLock) bool {
	if len(left) != len(right) {
		return false
	}
	for key, lhs := range left {
		rhs, ok := right[key]
		if !ok || lhs == nil || rhs == nil || lhs.write != rhs.write || lhs.read != rhs.read || lhs.display != rhs.display {
			return false
		}
	}
	return true
}

func sameFacts(left, right map[*types.Var]bool) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		other, ok := right[key]
		if !ok || other != value {
			return false
		}
	}
	return true
}

func sameLockPath(left, right lockPath) bool {
	if !sameHeld(left.held, right.held) || left.opaqueHeld != right.opaqueHeld || !sameFacts(left.facts, right.facts) {
		return false
	}
	if len(left.opaqueNames) != len(right.opaqueNames) || len(left.defers) != len(right.defers) {
		return false
	}
	for index := range left.opaqueNames {
		if left.opaqueNames[index] != right.opaqueNames[index] {
			return false
		}
	}
	for index := range left.defers {
		if !left.defers[index].equal(right.defers[index]) {
			return false
		}
	}
	return true
}

func sameLockState(left, right *lockState) bool {
	if left == nil || right == nil {
		return left == right
	}
	if len(left.paths) != len(right.paths) {
		return false
	}
	for index := range left.paths {
		if !sameLockPath(left.paths[index], right.paths[index]) {
			return false
		}
	}
	return true
}

func compactLockState(state *lockState) *lockState {
	if state == nil || len(state.paths) == 0 {
		return nil
	}
	unique := make([]lockPath, 0, len(state.paths))
	for _, path := range state.paths {
		duplicate := false
		for index := range unique {
			if sameLockPath(unique[index], path) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			unique = append(unique, path.clone())
		}
	}
	if len(unique) > maxLockPaths {
		kept := append([]lockPath(nil), unique[:maxLockPaths-1]...)
		kept = append(kept, intersectPaths(unique[maxLockPaths-1:]))
		unique = kept
	}
	return &lockState{paths: unique}
}

func stateFromPath(path lockPath) *lockState {
	return &lockState{paths: []lockPath{path.clone()}}
}

func stateFromPaths(paths []lockPath) *lockState {
	if len(paths) == 0 {
		return nil
	}
	cloned := make([]lockPath, len(paths))
	for index := range paths {
		cloned[index] = paths[index].clone()
	}
	return compactLockState(&lockState{paths: cloned})
}

func mergeStateList(states []*lockState) *lockState {
	var paths []lockPath
	for _, state := range states {
		if state == nil {
			continue
		}
		for _, path := range state.paths {
			paths = append(paths, path.clone())
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return compactLockState(&lockState{paths: paths})
}

func mergeStates(states ...*lockState) *lockState {
	return mergeStateList(states)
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
		pass:          pass,
		reported:      make(map[token.Pos]bool),
		lockerAliases: make(map[types.Object]lockerOrigin),
		valueAliases:  make(map[types.Object]string),
		methodValues:  make(map[types.Object]methodValueInfo),
		funcLits:      make(map[types.Object]*ast.FuncLit),
		activeFuncLit: make(map[*ast.FuncLit]bool),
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
	return strings.HasSuffix(c.pass.Fset.PositionFor(file.Pos(), false).Filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	if file == nil {
		return
	}
	c.collectValueAliases(file)
	c.collectLockerAliases(file)
	c.collectMethodValueBindings(file)
	c.collectFuncLitBindings(file)
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			if typed != nil && typed.Body != nil {
				c.checkTopLevelBody(typed.Body)
			}
		case *ast.GenDecl:
			c.walkGenDecl(typed)
		}
	}
}

func (c *checker) checkTopLevelBody(body *ast.BlockStmt) {
	if body == nil {
		return
	}
	result := c.walkBlock(body.List, newLockState())
	if result.normal != nil {
		c.simulateDefers(result.normal)
	}
}

func (c *checker) walkGenDecl(decl *ast.GenDecl) {
	if decl == nil {
		return
	}
	state := newLockState()
	for _, spec := range decl.Specs {
		switch typed := spec.(type) {
		case *ast.ValueSpec:
			if typed == nil {
				continue
			}
			c.walkExpr(typed.Type, state)
			for _, value := range typed.Values {
				c.walkExpr(value, state)
			}
			c.recordValueSpecFacts(typed, state)
		case *ast.TypeSpec:
			if typed != nil {
				c.walkExpr(typed.Type, state)
			}
		}
	}
}

func (c *checker) walkDecl(decl ast.Decl, state *lockState) {
	if decl == nil {
		return
	}
	if genDecl, ok := decl.(*ast.GenDecl); ok {
		c.walkGenDeclWithState(genDecl, state)
	}
}

func (c *checker) walkGenDeclWithState(decl *ast.GenDecl, state *lockState) {
	if decl == nil {
		return
	}
	for _, spec := range decl.Specs {
		switch typed := spec.(type) {
		case *ast.ValueSpec:
			if typed == nil {
				continue
			}
			c.walkExpr(typed.Type, state)
			for _, value := range typed.Values {
				c.walkExpr(value, state)
			}
			c.recordValueSpecFacts(typed, state)
		case *ast.TypeSpec:
			if typed != nil {
				c.walkExpr(typed.Type, state)
			}
		}
	}
}

func (c *checker) walkBlock(stmts []ast.Stmt, state *lockState) flowResult {
	result := flowResult{normal: state}
	pendingGotos := make(map[string][]*lockState)
	for _, stmt := range stmts {
		if stmt == nil {
			continue
		}
		if labeled, ok := stmt.(*ast.LabeledStmt); ok && labeled != nil && labeled.Label != nil {
			label := labeled.Label.Name
			if states := pendingGotos[label]; len(states) > 0 {
				result.normal = mergeStateList(append([]*lockState{result.normal}, states...))
				delete(pendingGotos, label)
			}
		}
		if result.normal == nil {
			continue
		}
		sub := c.walkStmt(stmt, result.normal)
		result.returns = append(result.returns, sub.returns...)
		result.breaks = append(result.breaks, sub.breaks...)
		result.continues = append(result.continues, sub.continues...)
		appendLabeledStates(&result.labeledBreaks, sub.labeledBreaks)
		appendLabeledStates(&result.labeledContinues, sub.labeledContinues)
		for label, states := range sub.gotos {
			pendingGotos[label] = append(pendingGotos[label], states...)
		}
		result.normal = sub.normal
	}
	appendLabeledStates(&result.gotos, pendingGotos)
	return result
}

func (c *checker) walkStmt(stmt ast.Stmt, state *lockState) flowResult {
	if stmt == nil || state == nil {
		return flowResult{normal: state}
	}
	switch typed := stmt.(type) {
	case *ast.IfStmt:
		return c.walkIf(typed, state)
	case *ast.SwitchStmt:
		return c.walkSwitch(typed, state)
	case *ast.TypeSwitchStmt:
		return c.walkTypeSwitch(typed, state)
	case *ast.SelectStmt:
		return c.walkSelect(typed, state)
	case *ast.ForStmt:
		return c.walkFor(typed, state)
	case *ast.RangeStmt:
		return c.walkRange(typed, state)
	default:
		return c.walkSimpleStmt(stmt, state)
	}
}

func (c *checker) walkSimpleStmt(stmt ast.Stmt, state *lockState) flowResult {
	if stmt == nil || state == nil {
		return flowResult{normal: state}
	}
	switch typed := stmt.(type) {
	case *ast.BlockStmt:
		return c.walkBlockBody(typed, state)
	case *ast.ExprStmt:
		if typed != nil {
			if call, ok := unwrapParens(typed.X).(*ast.CallExpr); ok && c.isBuiltinPanicCall(call) {
				c.walkExpr(call.Fun, state)
				for _, arg := range call.Args {
					c.walkExpr(arg, state)
				}
				c.simulateDefers(state)
				return flowResult{}
			}
			c.walkExpr(typed.X, state)
			if call, ok := unwrapParens(typed.X).(*ast.CallExpr); ok {
				c.applyLockCall(call, state)
			}
		}
		return flowResult{normal: state}
	case *ast.AssignStmt:
		if typed != nil {
			for _, lhs := range typed.Lhs {
				c.walkExpr(lhs, state)
			}
			for _, rhs := range typed.Rhs {
				c.walkExpr(rhs, state)
			}
			c.recordAssignmentFacts(typed, state)
		}
		return flowResult{normal: state}
	case *ast.DeclStmt:
		if typed != nil {
			c.walkDecl(typed.Decl, state)
		}
		return flowResult{normal: state}
	case *ast.SendStmt:
		if typed != nil {
			c.walkExpr(typed.Chan, state)
			c.walkExpr(typed.Value, state)
		}
		return flowResult{normal: state}
	case *ast.IncDecStmt:
		if typed != nil {
			c.walkExpr(typed.X, state)
		}
		return flowResult{normal: state}
	case *ast.GoStmt:
		if typed != nil {
			c.walkGoStmt(typed, state)
		}
		return flowResult{normal: state}
	case *ast.DeferStmt:
		if typed != nil {
			c.walkDeferStmt(typed, state)
		}
		return flowResult{normal: state}
	case *ast.ReturnStmt:
		return c.walkReturnStmt(typed, state)
	case *ast.BranchStmt:
		return c.walkBranchStmt(typed, state)
	case *ast.LabeledStmt:
		if typed == nil {
			return flowResult{normal: state}
		}
		return c.walkLabeledStmt(typed, state)
	default:
		return flowResult{normal: state}
	}
}

func (c *checker) isBuiltinPanicCall(call *ast.CallExpr) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return false
	}
	ident, ok := unwrapParens(call.Fun).(*ast.Ident)
	if !ok || ident == nil {
		return false
	}
	builtin, ok := c.pass.TypesInfo.Uses[ident].(*types.Builtin)
	return ok && builtin != nil && builtin.Name() == "panic"
}

func (c *checker) walkReturnStmt(stmt *ast.ReturnStmt, state *lockState) flowResult {
	if stmt != nil {
		for _, result := range stmt.Results {
			c.walkExpr(result, state)
		}
	}
	exit := c.simulateDefers(state)
	return flowResult{returns: []*lockState{exit}}
}

func (c *checker) walkBranchStmt(stmt *ast.BranchStmt, state *lockState) flowResult {
	if stmt == nil {
		return flowResult{normal: state}
	}
	if stmt.Label != nil {
		label := stmt.Label.Name
		switch stmt.Tok {
		case token.BREAK:
			return flowResult{labeledBreaks: map[string][]*lockState{label: {state.clone()}}}
		case token.CONTINUE:
			return flowResult{labeledContinues: map[string][]*lockState{label: {state.clone()}}}
		case token.GOTO:
			return flowResult{gotos: map[string][]*lockState{label: {state.clone()}}}
		default:
			return flowResult{}
		}
	}
	switch stmt.Tok {
	case token.BREAK:
		return flowResult{breaks: []*lockState{state.clone()}}
	case token.CONTINUE:
		return flowResult{continues: []*lockState{state.clone()}}
	default:
		return flowResult{normal: state}
	}
}

func (c *checker) walkLabeledStmt(stmt *ast.LabeledStmt, state *lockState) flowResult {
	if stmt == nil || stmt.Stmt == nil {
		return flowResult{normal: state}
	}
	sub := c.walkStmt(stmt.Stmt, state)
	if stmt.Label == nil {
		return sub
	}
	label := stmt.Label.Name
	if states := sub.labeledBreaks[label]; len(states) > 0 {
		sub.normal = mergeStateList(append([]*lockState{sub.normal}, states...))
		delete(sub.labeledBreaks, label)
	}
	delete(sub.labeledContinues, label)
	return sub
}

func (c *checker) walkIf(stmt *ast.IfStmt, state *lockState) flowResult {
	if stmt == nil {
		return flowResult{normal: state}
	}
	current := state
	if stmt.Init != nil {
		initResult := c.walkStmt(stmt.Init, current)
		current = initResult.normal
		if current == nil {
			return initResult
		}
	}
	trueState, falseState := c.evalCondition(stmt.Cond, current)
	thenResult := c.walkBlockBody(stmt.Body, trueState)
	var elseResult flowResult
	if stmt.Else != nil {
		elseResult = c.walkStmt(stmt.Else, falseState)
	} else {
		elseResult = flowResult{normal: falseState}
	}

	out := flowResult{normal: mergeStates(thenResult.normal, elseResult.normal)}
	out.absorb(thenResult)
	out.absorb(elseResult)
	return out
}

func (c *checker) evalCondition(expr ast.Expr, state *lockState) (*lockState, *lockState) {
	if expr == nil || state == nil {
		return nil, nil
	}
	expr = unwrapParens(expr)
	if value, ok := c.boolLiteral(expr); ok {
		if value {
			return state.clone(), nil
		}
		return nil, state.clone()
	}
	switch typed := expr.(type) {
	case *ast.UnaryExpr:
		if typed != nil && typed.Op == token.NOT {
			trueState, falseState := c.evalCondition(typed.X, state)
			return falseState, trueState
		}
	case *ast.BinaryExpr:
		if typed == nil {
			break
		}
		switch typed.Op {
		case token.LAND:
			leftTrue, leftFalse := c.evalCondition(typed.X, state)
			rightTrue, rightFalse := c.evalCondition(typed.Y, leftTrue)
			return rightTrue, mergeStates(leftFalse, rightFalse)
		case token.LOR:
			leftTrue, leftFalse := c.evalCondition(typed.X, state)
			rightTrue, rightFalse := c.evalCondition(typed.Y, leftFalse)
			return mergeStates(leftTrue, rightTrue), rightFalse
		}
	}
	if call, ok := expr.(*ast.CallExpr); ok {
		if op, ok := c.conditionalLockOp(call); ok {
			c.walkExpr(call.Fun, state)
			for _, arg := range call.Args {
				c.walkExpr(arg, state)
			}
			c.checkCall(call, state)
			trueState := state.clone()
			acquired := op
			acquired.conditional = false
			trueState.apply(acquired)
			return trueState, state.clone()
		}
	}

	c.walkExpr(expr, state)
	if variable, negated, ok := c.boolConditionVar(expr); ok {
		return filterCondition(state, variable, !negated), filterCondition(state, variable, negated)
	}
	return state.clone(), state.clone()
}

func filterCondition(state *lockState, variable *types.Var, value bool) *lockState {
	if state == nil || variable == nil {
		return nil
	}
	out := &lockState{}
	for _, path := range state.paths {
		if known, ok := path.facts[variable]; ok && known != value {
			continue
		}
		next := path.clone()
		if next.facts == nil {
			next.facts = make(map[*types.Var]bool)
		}
		next.facts[variable] = value
		out.paths = append(out.paths, next)
	}
	if len(out.paths) == 0 {
		return nil
	}
	return compactLockState(out)
}

func (c *checker) boolConditionVar(expr ast.Expr) (*types.Var, bool, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return nil, false, false
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed == nil {
			return nil, false, false
		}
		if variable, ok := c.pass.TypesInfo.Uses[typed].(*types.Var); ok && variable != nil {
			return variable, false, true
		}
		if variable, ok := c.pass.TypesInfo.Defs[typed].(*types.Var); ok && variable != nil {
			return variable, false, true
		}
	case *ast.UnaryExpr:
		if typed != nil && typed.Op == token.NOT {
			variable, negated, ok := c.boolConditionVar(typed.X)
			return variable, !negated, ok
		}
	}
	return nil, false, false
}

func (c *checker) conditionalLockOp(call *ast.CallExpr) (lockOp, bool) {
	op, ok := c.lockOp(call)
	return op, ok && op.conditional
}

func (c *checker) assignedVar(expr ast.Expr) *types.Var {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return nil
	}
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil {
		return nil
	}
	if variable, ok := c.pass.TypesInfo.Defs[ident].(*types.Var); ok && variable != nil {
		return variable
	}
	if variable, ok := c.pass.TypesInfo.Uses[ident].(*types.Var); ok && variable != nil {
		return variable
	}
	return nil
}

func (c *checker) boolLiteral(expr ast.Expr) (bool, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return false, false
	}
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil || (ident.Name != "true" && ident.Name != "false") {
		return false, false
	}
	constant, ok := c.pass.TypesInfo.Uses[ident].(*types.Const)
	if !ok || constant == nil || constant.Pkg() != nil || constant.Name() != ident.Name {
		return false, false
	}
	return ident.Name == "true", true
}

func (c *checker) rangeArrayLength(expr ast.Expr) (int64, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return 0, false
	}
	typ := c.pass.TypesInfo.TypeOf(expr)
	if typ != nil {
		underlying := dereferenceType(typ).Underlying()
		if array, ok := underlying.(*types.Array); ok && array != nil {
			return array.Len(), true
		}
	}
	if literal, ok := unwrapParens(expr).(*ast.CompositeLit); ok && literal != nil && typ != nil {
		switch dereferenceType(typ).Underlying().(type) {
		case *types.Array, *types.Slice, *types.Map:
			return int64(len(literal.Elts)), true
		}
	}
	return 0, false
}

func (c *checker) recordAssignmentFacts(stmt *ast.AssignStmt, state *lockState) {
	if stmt == nil || state == nil {
		return
	}
	paired := len(stmt.Lhs) == len(stmt.Rhs)
	for index, lhs := range stmt.Lhs {
		variable := c.assignedVar(lhs)
		if variable == nil {
			continue
		}
		state.invalidateFact(variable)
		if !paired {
			continue
		}
		if value, ok := c.boolLiteral(stmt.Rhs[index]); ok {
			state.setFact(variable, value)
		}
	}
}

func (c *checker) recordValueSpecFacts(spec *ast.ValueSpec, state *lockState) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || spec == nil || state == nil {
		return
	}
	paired := len(spec.Names) == len(spec.Values)
	for index, name := range spec.Names {
		if name == nil {
			continue
		}
		variable, ok := c.pass.TypesInfo.Defs[name].(*types.Var)
		if !ok || variable == nil {
			continue
		}
		state.invalidateFact(variable)
		if !paired {
			continue
		}
		if value, ok := c.boolLiteral(spec.Values[index]); ok {
			state.setFact(variable, value)
		}
	}
}

func (c *checker) walkSwitch(stmt *ast.SwitchStmt, state *lockState) flowResult {
	if stmt == nil {
		return flowResult{normal: state}
	}
	current := state
	if stmt.Init != nil {
		initResult := c.walkStmt(stmt.Init, current)
		current = initResult.normal
		if current == nil {
			return initResult
		}
	}
	c.walkExpr(stmt.Tag, current)
	if stmt.Body == nil {
		return flowResult{normal: current}
	}
	clauses := caseClauses(stmt.Body)
	if len(clauses) == 0 {
		return flowResult{normal: current}
	}

	var result flowResult
	var exits []*lockState
	var fallthroughState *lockState
	hasDefault := false
	matchState := current.clone()
	for _, clause := range clauses {
		if clause == nil {
			continue
		}
		if len(clause.List) == 0 {
			hasDefault = true
			continue
		}
		for _, expr := range clause.List {
			c.walkExpr(expr, matchState)
		}
	}
	for _, clause := range clauses {
		if clause == nil {
			continue
		}
		entry := matchState.clone()
		if fallthroughState != nil {
			entry = mergeStates(entry, fallthroughState)
			fallthroughState = nil
		}
		body, hasFallthrough := splitFallthrough(clause.Body)
		clauseResult := c.walkBlock(body, entry)
		result.returns = append(result.returns, clauseResult.returns...)
		result.continues = append(result.continues, clauseResult.continues...)
		appendLabeledStates(&result.labeledBreaks, clauseResult.labeledBreaks)
		appendLabeledStates(&result.labeledContinues, clauseResult.labeledContinues)
		appendLabeledStates(&result.gotos, clauseResult.gotos)
		exits = append(exits, clauseResult.breaks...)
		if hasFallthrough {
			fallthroughState = clauseResult.normal
		} else {
			exits = append(exits, clauseResult.normal)
		}
	}
	if fallthroughState != nil {
		exits = append(exits, fallthroughState)
	}
	if !hasDefault {
		exits = append(exits, matchState.clone())
	}
	result.normal = mergeStateList(exits)
	return result
}

func (c *checker) walkTypeSwitch(stmt *ast.TypeSwitchStmt, state *lockState) flowResult {
	if stmt == nil {
		return flowResult{normal: state}
	}
	current := state
	if stmt.Init != nil {
		initResult := c.walkStmt(stmt.Init, current)
		current = initResult.normal
		if current == nil {
			return flowResult{
				returns:   initResult.returns,
				breaks:    initResult.breaks,
				continues: initResult.continues,
			}
		}
	}
	if stmt.Assign != nil {
		assignResult := c.walkStmt(stmt.Assign, current)
		current = assignResult.normal
		if current == nil {
			return assignResult
		}
	}
	if stmt.Body == nil {
		return flowResult{normal: current}
	}
	clauses := caseClauses(stmt.Body)
	if len(clauses) == 0 {
		return flowResult{normal: current}
	}

	var result flowResult
	var exits []*lockState
	hasDefault := false
	for _, clause := range clauses {
		if clause == nil {
			continue
		}
		if len(clause.List) == 0 {
			hasDefault = true
		}
		for _, expr := range clause.List {
			c.walkExpr(expr, current)
		}
		clauseResult := c.walkBlock(clause.Body, current.clone())
		result.returns = append(result.returns, clauseResult.returns...)
		result.continues = append(result.continues, clauseResult.continues...)
		appendLabeledStates(&result.labeledBreaks, clauseResult.labeledBreaks)
		appendLabeledStates(&result.labeledContinues, clauseResult.labeledContinues)
		appendLabeledStates(&result.gotos, clauseResult.gotos)
		exits = append(exits, clauseResult.breaks...)
		exits = append(exits, clauseResult.normal)
	}
	if !hasDefault {
		exits = append(exits, current.clone())
	}
	result.normal = mergeStateList(exits)
	return result
}

func (c *checker) walkSelect(stmt *ast.SelectStmt, state *lockState) flowResult {
	if stmt == nil {
		return flowResult{normal: state}
	}
	if stmt.Body == nil {
		return flowResult{normal: state}
	}
	var clauses []*ast.CommClause
	for _, item := range stmt.Body.List {
		clause, ok := item.(*ast.CommClause)
		if !ok || clause == nil {
			continue
		}
		clauses = append(clauses, clause)
	}
	if len(clauses) == 0 {
		return flowResult{}
	}
	operandState := state.clone()
	for _, clause := range clauses {
		c.walkSelectCommOperands(clause.Comm, operandState)
	}

	var result flowResult
	var exits []*lockState
	for _, clause := range clauses {
		entry := operandState.clone()
		c.walkSelectCommAssignment(clause.Comm, entry)
		bodyResult := c.walkBlock(clause.Body, entry)
		result.returns = append(result.returns, bodyResult.returns...)
		result.continues = append(result.continues, bodyResult.continues...)
		appendLabeledStates(&result.labeledBreaks, bodyResult.labeledBreaks)
		appendLabeledStates(&result.labeledContinues, bodyResult.labeledContinues)
		appendLabeledStates(&result.gotos, bodyResult.gotos)
		exits = append(exits, bodyResult.breaks...)
		exits = append(exits, bodyResult.normal)
	}
	result.normal = mergeStateList(exits)
	return result
}

func (c *checker) walkSelectCommOperands(comm ast.Stmt, state *lockState) {
	if comm == nil || state == nil {
		return
	}
	switch typed := comm.(type) {
	case *ast.SendStmt:
		if typed != nil {
			c.walkExpr(typed.Chan, state)
			c.walkExpr(typed.Value, state)
		}
	case *ast.ExprStmt:
		if typed != nil {
			c.walkExpr(typed.X, state)
		}
	case *ast.AssignStmt:
		if typed != nil {
			for _, rhs := range typed.Rhs {
				c.walkExpr(rhs, state)
			}
		}
	}
}

func (c *checker) walkSelectCommAssignment(comm ast.Stmt, state *lockState) {
	if state == nil {
		return
	}
	assign, ok := comm.(*ast.AssignStmt)
	if !ok || assign == nil {
		return
	}
	for _, lhs := range assign.Lhs {
		c.walkExpr(lhs, state)
		state.invalidateFact(c.assignedVar(lhs))
	}
}

func (c *checker) walkFor(stmt *ast.ForStmt, state *lockState) flowResult {
	if stmt == nil {
		return flowResult{normal: state}
	}
	current := state
	var result flowResult
	if stmt.Init != nil {
		initResult := c.walkStmt(stmt.Init, current)
		result.absorb(initResult)
		current = initResult.normal
		if current == nil {
			return result
		}
	}
	var exits []*lockState
	var breaks []*lockState
	entry := current.clone()
	for iteration := 0; iteration < maxLoopIterations && entry != nil; iteration++ {
		bodyEntry := entry
		if stmt.Cond != nil {
			trueState, falseState := c.evalCondition(stmt.Cond, entry)
			exits = append(exits, falseState)
			bodyEntry = trueState
		}
		if bodyEntry == nil {
			break
		}
		bodyResult := c.walkBlockBody(stmt.Body, bodyEntry)
		result.returns = append(result.returns, bodyResult.returns...)
		breaks = append(breaks, bodyResult.breaks...)
		appendLabeledStates(&result.labeledBreaks, bodyResult.labeledBreaks)
		appendLabeledStates(&result.labeledContinues, bodyResult.labeledContinues)
		appendLabeledStates(&result.gotos, bodyResult.gotos)
		afterIteration := mergeStateList(append([]*lockState{bodyResult.normal}, bodyResult.continues...))
		if afterIteration != nil && stmt.Post != nil {
			postResult := c.walkStmt(stmt.Post, afterIteration)
			result.returns = append(result.returns, postResult.returns...)
			breaks = append(breaks, postResult.breaks...)
			appendLabeledStates(&result.labeledBreaks, postResult.labeledBreaks)
			appendLabeledStates(&result.labeledContinues, postResult.labeledContinues)
			appendLabeledStates(&result.gotos, postResult.gotos)
			afterIteration = postResult.normal
		}
		if afterIteration == nil || sameLockState(entry, afterIteration) {
			break
		}
		entry = afterIteration
	}
	exits = append(exits, breaks...)
	result.normal = mergeStateList(exits)
	return result
}

func (c *checker) walkRange(stmt *ast.RangeStmt, state *lockState) flowResult {
	if stmt == nil {
		return flowResult{normal: state}
	}
	c.walkExpr(stmt.X, state)
	c.walkExpr(stmt.Key, state)
	c.walkExpr(stmt.Value, state)

	length, knownLength := c.rangeArrayLength(stmt.X)
	if knownLength && length == 0 {
		return flowResult{normal: state}
	}

	bodyEntry := state.clone()
	bodyEntry.invalidateFact(c.assignedVar(stmt.Key))
	bodyEntry.invalidateFact(c.assignedVar(stmt.Value))
	bodyResult := c.walkBlockBody(stmt.Body, bodyEntry)
	var exits []*lockState
	if !knownLength {
		exits = append(exits, state.clone())
	}
	if bodyResult.normal != nil {
		exits = append(exits, bodyResult.normal)
	}
	exits = append(exits, bodyResult.continues...)
	exits = append(exits, bodyResult.breaks...)

	return flowResult{
		normal:           mergeStateList(exits),
		returns:          bodyResult.returns,
		labeledBreaks:    bodyResult.labeledBreaks,
		labeledContinues: bodyResult.labeledContinues,
		gotos:            bodyResult.gotos,
	}
}

func (c *checker) walkBlockBody(body *ast.BlockStmt, state *lockState) flowResult {
	if body == nil {
		return flowResult{normal: state}
	}
	return c.walkBlock(body.List, state)
}

func caseClauses(body *ast.BlockStmt) []*ast.CaseClause {
	if body == nil {
		return nil
	}
	var clauses []*ast.CaseClause
	for _, stmt := range body.List {
		if clause, ok := stmt.(*ast.CaseClause); ok && clause != nil {
			clauses = append(clauses, clause)
		}
	}
	return clauses
}

func splitFallthrough(body []ast.Stmt) ([]ast.Stmt, bool) {
	end := len(body)
	for end > 0 {
		if _, ok := body[end-1].(*ast.EmptyStmt); !ok {
			break
		}
		end--
	}
	if end == 0 {
		return body, false
	}
	branch, ok := body[end-1].(*ast.BranchStmt)
	if !ok || branch == nil || branch.Tok != token.FALLTHROUGH {
		return body, false
	}
	return body[:end-1], true
}

func (c *checker) walkCallExpr(call *ast.CallExpr, state *lockState) {
	if call == nil || state == nil {
		return
	}
	if lit, ok := unwrapParens(call.Fun).(*ast.FuncLit); ok {
		c.walkInvokedFuncLit(call, lit, state)
		return
	}
	if lit := c.boundFuncLit(call.Fun); lit != nil {
		c.walkInvokedFuncLit(call, lit, state)
		return
	}
	c.walkExpr(call.Fun, state)
	for _, arg := range call.Args {
		c.walkExpr(arg, state)
	}
	c.checkCall(call, state)
}

func (c *checker) walkInvokedFuncLit(call *ast.CallExpr, lit *ast.FuncLit, state *lockState) {
	if call == nil || state == nil {
		return
	}
	for _, arg := range call.Args {
		c.walkExpr(arg, state)
	}
	if lit == nil || lit.Body == nil || c.activeFuncLit[lit] {
		return
	}
	c.activeFuncLit[lit] = true
	defer delete(c.activeFuncLit, lit)
	restoreAliases := c.pushClosureAliases(call, lit)
	var paths []lockPath
	for _, path := range state.paths {
		exits := c.analyzeNestedPaths(lit.Body, path)
		for _, exit := range exits {
			exit.defers = cloneDefers(path.defers)
			paths = append(paths, exit)
		}
	}
	restoreAliases()
	if next := stateFromPaths(paths); next != nil {
		*state = *next
	}
}

func (c *checker) walkExpr(expr ast.Expr, state *lockState) {
	if expr == nil || state == nil {
		return
	}
	switch typed := expr.(type) {
	case *ast.CallExpr:
		c.walkCallExpr(typed, state)
	case *ast.FuncLit:
		if typed != nil && typed.Body != nil {
			c.analyzeNestedScope(typed.Body, nil)
		}
	case *ast.ParenExpr:
		if typed != nil {
			c.walkExpr(typed.X, state)
		}
	case *ast.SelectorExpr:
		if typed != nil {
			c.walkExpr(typed.X, state)
		}
	case *ast.IndexExpr:
		if typed != nil {
			c.walkExpr(typed.X, state)
			c.walkExpr(typed.Index, state)
		}
	case *ast.IndexListExpr:
		if typed != nil {
			c.walkExpr(typed.X, state)
			for _, index := range typed.Indices {
				c.walkExpr(index, state)
			}
		}
	case *ast.SliceExpr:
		if typed != nil {
			c.walkExpr(typed.X, state)
			c.walkExpr(typed.Low, state)
			c.walkExpr(typed.High, state)
			c.walkExpr(typed.Max, state)
		}
	case *ast.TypeAssertExpr:
		if typed != nil {
			c.walkExpr(typed.X, state)
		}
	case *ast.StarExpr:
		if typed != nil {
			c.walkExpr(typed.X, state)
		}
	case *ast.UnaryExpr:
		if typed != nil {
			c.walkExpr(typed.X, state)
		}
	case *ast.BinaryExpr:
		if typed != nil {
			c.walkExpr(typed.X, state)
			c.walkExpr(typed.Y, state)
		}
	default:
		c.walkTypeExpr(expr, state)
	}
}

func (c *checker) walkTypeExpr(expr ast.Expr, state *lockState) {
	switch typed := expr.(type) {
	case *ast.CompositeLit:
		if typed != nil {
			c.walkExpr(typed.Type, state)
			for _, element := range typed.Elts {
				c.walkExpr(element, state)
			}
		}
	case *ast.KeyValueExpr:
		if typed != nil {
			c.walkExpr(typed.Key, state)
			c.walkExpr(typed.Value, state)
		}
	case *ast.ArrayType:
		if typed != nil {
			c.walkExpr(typed.Len, state)
			c.walkExpr(typed.Elt, state)
		}
	case *ast.StructType:
		if typed != nil {
			c.walkFieldList(typed.Fields, state)
		}
	case *ast.FuncType:
		if typed != nil {
			c.walkFieldList(typed.TypeParams, state)
			c.walkFieldList(typed.Params, state)
			c.walkFieldList(typed.Results, state)
		}
	case *ast.InterfaceType:
		if typed != nil {
			c.walkFieldList(typed.Methods, state)
		}
	case *ast.MapType:
		if typed != nil {
			c.walkExpr(typed.Key, state)
			c.walkExpr(typed.Value, state)
		}
	case *ast.ChanType:
		if typed != nil {
			c.walkExpr(typed.Value, state)
		}
	case *ast.Ellipsis:
		if typed != nil {
			c.walkExpr(typed.Elt, state)
		}
	}
}

func (c *checker) walkFieldList(list *ast.FieldList, state *lockState) {
	if list == nil {
		return
	}
	for _, field := range list.List {
		if field != nil {
			c.walkExpr(field.Type, state)
		}
	}
}

func (c *checker) walkDeferStmt(stmt *ast.DeferStmt, state *lockState) {
	if stmt == nil || stmt.Call == nil || state == nil {
		return
	}
	call := stmt.Call
	var lit *ast.FuncLit
	if fun := unwrapParens(call.Fun); fun != nil {
		if typed, ok := fun.(*ast.FuncLit); ok {
			lit = typed
		} else {
			c.walkExpr(call.Fun, state)
		}
	}
	for _, arg := range call.Args {
		c.walkExpr(arg, state)
	}

	op, isLock := c.lockOp(call)
	if isLock && op.conditional {
		return
	}
	switch {
	case isLock:
		state.appendDefer(deferEntry{
			kind: deferLock,
			pos:  call.Pos(),
			call: call,
			op:   op,
		})
	case lit != nil:
		state.appendDefer(deferEntry{
			kind: deferClosure,
			pos:  call.Pos(),
			call: call,
			lit:  lit,
		})
	default:
		state.appendDefer(deferEntry{
			kind: deferCall,
			pos:  call.Pos(),
			call: call,
		})
	}
}

func (c *checker) walkGoStmt(stmt *ast.GoStmt, state *lockState) {
	if stmt == nil || stmt.Call == nil || state == nil {
		return
	}
	call := stmt.Call
	if lit, ok := unwrapParens(call.Fun).(*ast.FuncLit); ok {
		for _, arg := range call.Args {
			c.walkExpr(arg, state)
		}
		if lit != nil && lit.Body != nil {
			c.analyzeNestedScope(lit.Body, nil)
		}
		return
	}
	c.walkExpr(call.Fun, state)
	for _, arg := range call.Args {
		c.walkExpr(arg, state)
	}
}

func (c *checker) analyzeNestedScope(body *ast.BlockStmt, initialHeld map[string]*heldLock) *lockState {
	initial := lockPath{held: cloneHeld(initialHeld)}
	paths := c.analyzeNestedPaths(body, initial)
	if exit := stateFromPaths(paths); exit != nil {
		return exit
	}
	return stateFromPath(initial)
}

func (c *checker) analyzeNestedPaths(body *ast.BlockStmt, initial lockPath) []lockPath {
	start := initial.clone()
	start.defers = nil
	if body == nil {
		return []lockPath{start}
	}
	result := c.walkBlock(body.List, stateFromPath(start))
	exits := append([]*lockState(nil), result.returns...)
	if result.normal != nil {
		exits = append(exits, c.simulateDefers(result.normal))
	}
	exit := mergeStateList(exits)
	if exit == nil {
		exit = stateFromPath(start)
	}
	paths := make([]lockPath, 0, len(exit.paths))
	for _, path := range exit.paths {
		path.defers = nil
		paths = append(paths, path.clone())
	}
	return paths
}

func (c *checker) simulateDefers(state *lockState) *lockState {
	if state == nil {
		return newLockState()
	}
	var paths []lockPath
	for _, path := range state.paths {
		paths = append(paths, c.simulateDeferStack(path.clone(), len(path.defers)-1)...)
	}
	if len(paths) == 0 {
		return newLockState()
	}
	return stateFromPaths(paths)
}

func (c *checker) simulateDeferStack(path lockPath, index int) []lockPath {
	if index < 0 {
		path.defers = nil
		return []lockPath{path}
	}
	entry := path.defers[index]
	switch entry.kind {
	case deferLock:
		path.apply(entry.op)
		return c.simulateDeferStack(path, index-1)
	case deferCall:
		c.checkCall(entry.call, stateFromPath(path))
		return c.simulateDeferStack(path, index-1)
	case deferClosure:
		if entry.lit == nil || entry.lit.Body == nil {
			return c.simulateDeferStack(path, index-1)
		}
		exits := c.analyzeNestedPaths(entry.lit.Body, path)
		var out []lockPath
		for _, exit := range exits {
			exit.defers = cloneDefers(path.defers)
			out = append(out, c.simulateDeferStack(exit, index-1)...)
		}
		return out
	default:
		return c.simulateDeferStack(path, index-1)
	}
}

func (c *checker) applyLockCall(call *ast.CallExpr, state *lockState) {
	if op, ok := c.lockOp(call); ok && !op.conditional {
		state.apply(op)
	}
}

func (c *checker) lockOp(call *ast.CallExpr) (lockOp, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return lockOp{}, false
	}
	var fn *types.Func
	var selection *types.Selection
	var receiverExpr ast.Expr
	switch fun := unwrapParens(call.Fun).(type) {
	case *ast.SelectorExpr:
		if fun == nil || fun.Sel == nil {
			return lockOp{}, false
		}
		selection = c.pass.TypesInfo.Selections[fun]
		if selection == nil || (selection.Kind() != types.MethodVal && selection.Kind() != types.MethodExpr) {
			return lockOp{}, false
		}
		var ok bool
		fn, ok = selection.Obj().(*types.Func)
		if !ok || fn == nil {
			return lockOp{}, false
		}
		if selection.Kind() == types.MethodVal {
			receiverExpr = fun.X
		} else {
			if len(call.Args) == 0 {
				return lockOp{}, false
			}
			receiverExpr = call.Args[0]
		}
	case *ast.Ident:
		if fun == nil {
			return lockOp{}, false
		}
		info, ok := c.methodValues[c.pass.TypesInfo.Uses[fun]]
		if !ok || info.fn == nil || info.selection == nil || info.receiverExpr == nil ||
			info.selection.Kind() != types.MethodVal {
			return lockOp{}, false
		}
		fn = info.fn
		selection = info.selection
		receiverExpr = info.receiverExpr
	default:
		return lockOp{}, false
	}
	display := types.ExprString(unwrapParens(receiverExpr))
	if acquire, ok := isSyncLockerMethod(fn); ok {
		if origin, ok := c.rlockerOrigin(receiverExpr); ok {
			if display == "" {
				display = origin.display
			}
			return lockOp{
				key:     origin.key,
				mode:    readLock,
				acquire: acquire,
				display: display,
			}, true
		}
	}
	method, ok := syncLockMethodFor(fn)
	if !ok {
		return lockOp{}, false
	}
	key := c.canonicalReceiver(receiverExpr, selection)
	if key == "" {
		return lockOp{}, false
	}
	if display == "" {
		display = key
	}
	return lockOp{
		key:         key,
		mode:        method.mode,
		acquire:     method.acquire,
		conditional: method.conditional,
		display:     display,
	}, true
}

type syncLockMethod struct {
	mode        lockMode
	acquire     bool
	conditional bool
}

func syncLockMethodFor(fn *types.Func) (syncLockMethod, bool) {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "sync" {
		return syncLockMethod{}, false
	}
	signature, ok := fn.Type().(*types.Signature)
	if !ok || signature == nil || signature.Recv() == nil {
		return syncLockMethod{}, false
	}
	receiverName := namedType(signature.Recv().Type())
	if receiverName == nil || receiverName.Obj() == nil || receiverName.Obj().Pkg() == nil ||
		receiverName.Obj().Pkg().Path() != "sync" {
		return syncLockMethod{}, false
	}

	switch receiverName.Obj().Name() {
	case "Mutex":
		switch fn.Name() {
		case "Lock":
			return syncLockMethod{mode: writeLock, acquire: true}, true
		case "TryLock":
			return syncLockMethod{mode: writeLock, acquire: true, conditional: true}, true
		case "Unlock":
			return syncLockMethod{mode: writeLock}, true
		}
	case "RWMutex":
		switch fn.Name() {
		case "Lock":
			return syncLockMethod{mode: writeLock, acquire: true}, true
		case "TryLock":
			return syncLockMethod{mode: writeLock, acquire: true, conditional: true}, true
		case "Unlock":
			return syncLockMethod{mode: writeLock}, true
		case "RLock":
			return syncLockMethod{mode: readLock, acquire: true}, true
		case "TryRLock":
			return syncLockMethod{mode: readLock, acquire: true, conditional: true}, true
		case "RUnlock":
			return syncLockMethod{mode: readLock}, true
		}
	}

	return syncLockMethod{}, false
}

func isSyncLockerMethod(fn *types.Func) (bool, bool) {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "sync" {
		return false, false
	}
	if fn.Name() != "Lock" && fn.Name() != "Unlock" {
		return false, false
	}
	signature, ok := fn.Type().(*types.Signature)
	if !ok || signature == nil || signature.Recv() == nil {
		return false, false
	}
	receiverName := namedType(signature.Recv().Type())
	if receiverName == nil || receiverName.Obj() == nil || receiverName.Obj().Pkg() == nil ||
		receiverName.Obj().Pkg().Path() != "sync" || receiverName.Obj().Name() != "Locker" {
		return false, false
	}
	return fn.Name() == "Lock", true
}

func (c *checker) collectLockerAliases(file *ast.File) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || file == nil {
		return
	}
	candidates := make(map[types.Object]lockerOrigin)
	mutated := make(map[types.Object]bool)
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.AssignStmt:
			if typed == nil {
				return true
			}
			if len(typed.Lhs) != len(typed.Rhs) {
				for _, lhs := range typed.Lhs {
					if object := c.assignedVar(lhs); object != nil {
						mutated[object] = true
					}
				}
				return true
			}
			for index, lhs := range typed.Lhs {
				object := c.assignedVar(lhs)
				if object == nil {
					continue
				}
				origin, ok := c.rlockerCallOrigin(typed.Rhs[index])
				if !ok {
					mutated[object] = true
					continue
				}
				if _, exists := candidates[object]; exists {
					mutated[object] = true
					continue
				}
				candidates[object] = origin
			}
		case *ast.ValueSpec:
			if typed == nil || len(typed.Names) != len(typed.Values) {
				return true
			}
			for index, name := range typed.Names {
				if name == nil {
					continue
				}
				object := c.pass.TypesInfo.Defs[name]
				if object == nil {
					continue
				}
				if origin, ok := c.rlockerCallOrigin(typed.Values[index]); ok {
					candidates[object] = origin
				}
			}
		case *ast.RangeStmt:
			if typed == nil {
				return true
			}
			for _, expr := range []ast.Expr{typed.Key, typed.Value} {
				if object := c.assignedVar(expr); object != nil {
					mutated[object] = true
				}
			}
		case *ast.IncDecStmt:
			if typed != nil {
				if object := c.assignedVar(typed.X); object != nil {
					mutated[object] = true
				}
			}
		}
		return true
	})
	for object, origin := range candidates {
		if !mutated[object] {
			c.lockerAliases[object] = origin
		}
	}
}

func (c *checker) rlockerOrigin(expr ast.Expr) (lockerOrigin, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return lockerOrigin{}, false
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed == nil {
			return lockerOrigin{}, false
		}
		object := c.pass.TypesInfo.Uses[typed]
		if object == nil {
			object = c.pass.TypesInfo.Defs[typed]
		}
		origin, ok := c.lockerAliases[object]
		return origin, ok
	case *ast.CallExpr:
		return c.rlockerCallOrigin(typed)
	default:
		return lockerOrigin{}, false
	}
}

func (c *checker) rlockerCallOrigin(expr ast.Expr) (lockerOrigin, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return lockerOrigin{}, false
	}
	call, ok := unwrapParens(expr).(*ast.CallExpr)
	if !ok || call == nil {
		return lockerOrigin{}, false
	}
	selector, ok := unwrapParens(call.Fun).(*ast.SelectorExpr)
	if !ok || selector == nil || selector.Sel == nil {
		return lockerOrigin{}, false
	}
	selection := c.pass.TypesInfo.Selections[selector]
	if selection == nil || (selection.Kind() != types.MethodVal && selection.Kind() != types.MethodExpr) {
		return lockerOrigin{}, false
	}
	fn, ok := selection.Obj().(*types.Func)
	if !ok || !isRWMutexRLocker(fn) {
		return lockerOrigin{}, false
	}
	receiverExpr := selector.X
	if selection.Kind() == types.MethodExpr {
		if len(call.Args) == 0 {
			return lockerOrigin{}, false
		}
		receiverExpr = call.Args[0]
	}
	key := c.canonicalReceiver(receiverExpr, selection)
	if key == "" {
		return lockerOrigin{}, false
	}
	return lockerOrigin{key: key, display: types.ExprString(unwrapParens(call))}, true
}

func isRWMutexRLocker(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "sync" || fn.Name() != "RLocker" {
		return false
	}
	signature, ok := fn.Type().(*types.Signature)
	if !ok || signature == nil || signature.Recv() == nil {
		return false
	}
	receiverName := namedType(signature.Recv().Type())
	return receiverName != nil && receiverName.Obj() != nil && receiverName.Obj().Pkg() != nil &&
		receiverName.Obj().Pkg().Path() == "sync" && receiverName.Obj().Name() == "RWMutex"
}

func (c *checker) collectValueAliases(file *ast.File) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || file == nil {
		return
	}
	candidates := make(map[types.Object]string)
	mutated := make(map[types.Object]bool)
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.AssignStmt:
			if typed == nil {
				return true
			}
			if len(typed.Lhs) != len(typed.Rhs) {
				for _, lhs := range typed.Lhs {
					if object := c.assignedVar(lhs); object != nil {
						mutated[object] = true
					}
				}
				return true
			}
			for index, lhs := range typed.Lhs {
				object := c.assignedVar(lhs)
				if object == nil {
					continue
				}
				key := c.aliasExprKey(typed.Rhs[index])
				if key == "" {
					mutated[object] = true
					continue
				}
				if _, exists := candidates[object]; exists {
					mutated[object] = true
					continue
				}
				candidates[object] = key
			}
		case *ast.ValueSpec:
			if typed == nil || len(typed.Names) != len(typed.Values) {
				return true
			}
			for index, name := range typed.Names {
				if name == nil {
					continue
				}
				object := c.pass.TypesInfo.Defs[name]
				if object == nil {
					continue
				}
				if key := c.aliasExprKey(typed.Values[index]); key != "" {
					candidates[object] = key
				}
			}
		case *ast.RangeStmt:
			if typed == nil {
				return true
			}
			for _, expr := range []ast.Expr{typed.Key, typed.Value} {
				if object := c.assignedVar(expr); object != nil {
					mutated[object] = true
				}
			}
		case *ast.IncDecStmt:
			if typed != nil {
				if object := c.assignedVar(typed.X); object != nil {
					mutated[object] = true
				}
			}
		}
		return true
	})
	objectsByAliasKey := make(map[string]types.Object, len(candidates))
	for object := range candidates {
		objectsByAliasKey[fmt.Sprintf("obj:%p", object)] = object
	}
	for pass := 0; pass < len(candidates); pass++ {
		changed := false
		for object, key := range candidates {
			other := objectsByAliasKey[key]
			otherKey := candidates[other]
			if other != nil && object != other && key != otherKey {
				candidates[object] = otherKey
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	for object, key := range candidates {
		if !mutated[object] {
			c.valueAliases[object] = key
		}
	}
}

func (c *checker) aliasExprKey(expr ast.Expr) string {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return ""
	}
	switch typed := unwrapParens(expr).(type) {
	case *ast.Ident, *ast.UnaryExpr, *ast.StarExpr:
		return c.canonicalExpr(expr)
	case *ast.SelectorExpr:
		if typed != nil {
			if selection := c.pass.TypesInfo.Selections[typed]; selection != nil &&
				(selection.Kind() == types.MethodVal || selection.Kind() == types.MethodExpr) {
				return ""
			}
		}
		return c.canonicalExpr(expr)
	default:
		return ""
	}
}

func (c *checker) collectMethodValueBindings(file *ast.File) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || file == nil {
		return
	}
	candidates := make(map[types.Object]methodValueInfo)
	mutated := make(map[types.Object]bool)
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.AssignStmt:
			if typed == nil {
				return true
			}
			if len(typed.Lhs) != len(typed.Rhs) {
				for _, lhs := range typed.Lhs {
					if object := c.assignedVar(lhs); object != nil {
						mutated[object] = true
					}
				}
				return true
			}
			for index, lhs := range typed.Lhs {
				object := c.assignedVar(lhs)
				if object == nil {
					continue
				}
				info, ok := c.methodValueFromExpr(typed.Rhs[index])
				if !ok {
					mutated[object] = true
					continue
				}
				if _, exists := candidates[object]; exists {
					mutated[object] = true
					continue
				}
				candidates[object] = info
			}
		case *ast.ValueSpec:
			if typed == nil || len(typed.Names) != len(typed.Values) {
				return true
			}
			for index, name := range typed.Names {
				if name == nil {
					continue
				}
				object := c.pass.TypesInfo.Defs[name]
				if object == nil {
					continue
				}
				if info, ok := c.methodValueFromExpr(typed.Values[index]); ok {
					candidates[object] = info
				}
			}
		case *ast.RangeStmt:
			if typed == nil {
				return true
			}
			for _, expr := range []ast.Expr{typed.Key, typed.Value} {
				if object := c.assignedVar(expr); object != nil {
					mutated[object] = true
				}
			}
		case *ast.IncDecStmt:
			if typed != nil {
				if object := c.assignedVar(typed.X); object != nil {
					mutated[object] = true
				}
			}
		}
		return true
	})
	for object, info := range candidates {
		if !mutated[object] {
			c.methodValues[object] = info
		}
	}
}

func (c *checker) methodValueFromExpr(expr ast.Expr) (methodValueInfo, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return methodValueInfo{}, false
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil {
			return methodValueInfo{}, false
		}
		if selection := c.pass.TypesInfo.Selections[typed]; selection != nil {
			if selection.Kind() != types.MethodVal {
				return methodValueInfo{}, false
			}
			fn, ok := selection.Obj().(*types.Func)
			if !ok || fn == nil {
				return methodValueInfo{}, false
			}
			return methodValueInfo{
				fn:           fn,
				receiverExpr: typed.X,
				selection:    selection,
				recvType:     selection.Recv(),
				isInterface:  isInterfaceMethod(fn, selection),
			}, true
		}
		fn, ok := c.pass.TypesInfo.Uses[typed.Sel].(*types.Func)
		if !ok || fn == nil {
			return methodValueInfo{}, false
		}
		return methodValueInfo{fn: fn}, true
	case *ast.Ident:
		if typed == nil {
			return methodValueInfo{}, false
		}
		fn, ok := c.pass.TypesInfo.Uses[typed].(*types.Func)
		if !ok || fn == nil {
			return methodValueInfo{}, false
		}
		return methodValueInfo{fn: fn}, true
	default:
		return methodValueInfo{}, false
	}
}

func (c *checker) collectFuncLitBindings(file *ast.File) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || file == nil {
		return
	}
	candidates := make(map[types.Object]*ast.FuncLit)
	mutated := make(map[types.Object]bool)
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.AssignStmt:
			if typed == nil {
				return true
			}
			if len(typed.Lhs) != len(typed.Rhs) {
				for _, lhs := range typed.Lhs {
					if object := c.assignedVar(lhs); object != nil {
						mutated[object] = true
					}
				}
				return true
			}
			for index, lhs := range typed.Lhs {
				object := c.assignedVar(lhs)
				if object == nil {
					continue
				}
				lit, ok := unwrapParens(typed.Rhs[index]).(*ast.FuncLit)
				if !ok || lit == nil {
					mutated[object] = true
					continue
				}
				if _, exists := candidates[object]; exists {
					mutated[object] = true
					continue
				}
				candidates[object] = lit
			}
		case *ast.ValueSpec:
			if typed == nil || len(typed.Names) != len(typed.Values) {
				return true
			}
			for index, name := range typed.Names {
				if name == nil {
					continue
				}
				object := c.pass.TypesInfo.Defs[name]
				if object == nil {
					continue
				}
				if lit, ok := unwrapParens(typed.Values[index]).(*ast.FuncLit); ok && lit != nil {
					candidates[object] = lit
				}
			}
		case *ast.RangeStmt:
			if typed == nil {
				return true
			}
			for _, expr := range []ast.Expr{typed.Key, typed.Value} {
				if object := c.assignedVar(expr); object != nil {
					mutated[object] = true
				}
			}
		case *ast.IncDecStmt:
			if typed != nil {
				if object := c.assignedVar(typed.X); object != nil {
					mutated[object] = true
				}
			}
		}
		return true
	})
	for object, lit := range candidates {
		if !mutated[object] {
			c.funcLits[object] = lit
		}
	}
}

func (c *checker) boundFuncLit(expr ast.Expr) *ast.FuncLit {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return nil
	}
	ident, ok := unwrapParens(expr).(*ast.Ident)
	if !ok || ident == nil {
		return nil
	}
	return c.funcLits[c.pass.TypesInfo.Uses[ident]]
}

func (c *checker) pushClosureAliases(call *ast.CallExpr, lit *ast.FuncLit) func() {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil || lit == nil ||
		lit.Type == nil || lit.Type.Params == nil {
		return func() {}
	}
	type savedAlias struct {
		key     string
		existed bool
	}
	saved := make(map[types.Object]savedAlias)
	argIndex := 0
	for _, field := range lit.Type.Params.List {
		if field == nil {
			continue
		}
		if _, variadic := field.Type.(*ast.Ellipsis); variadic {
			break
		}
		for _, name := range field.Names {
			if name == nil || argIndex >= len(call.Args) {
				argIndex++
				continue
			}
			object := c.pass.TypesInfo.Defs[name]
			if object != nil {
				if key := c.canonicalExpr(call.Args[argIndex]); key != "" {
					if old, ok := c.valueAliases[object]; ok {
						saved[object] = savedAlias{key: old, existed: true}
					} else {
						saved[object] = savedAlias{}
					}
					c.valueAliases[object] = key
				}
			}
			argIndex++
		}
	}
	return func() {
		for object, old := range saved {
			if old.existed {
				c.valueAliases[object] = old.key
			} else {
				delete(c.valueAliases, object)
			}
		}
	}
}

func (c *checker) canonicalReceiver(expr ast.Expr, selection *types.Selection) string {
	base := c.canonicalExpr(expr)
	if base == "" || selection == nil {
		return base
	}
	indices := selection.Index()
	if len(indices) <= 1 {
		return base
	}
	fields := c.embeddedFields(c.pass.TypesInfo.TypeOf(expr), indices[:len(indices)-1])
	if len(fields) == 0 {
		return base
	}
	for _, field := range fields {
		base += fmt.Sprintf(".obj:%p", field)
	}
	return base
}

func (c *checker) embeddedFields(typ types.Type, indices []int) []*types.Var {
	if typ == nil || len(indices) == 0 {
		return nil
	}
	fields := make([]*types.Var, 0, len(indices))
	for _, index := range indices {
		current := dereferenceType(typ)
		structType, ok := current.Underlying().(*types.Struct)
		if !ok || structType == nil || index < 0 || index >= structType.NumFields() {
			return nil
		}
		field := structType.Field(index)
		if field == nil {
			return nil
		}
		fields = append(fields, field)
		typ = field.Type()
	}
	return fields
}

func (c *checker) canonicalExpr(expr ast.Expr) string {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return ""
	}
	expr = unwrapParens(expr)
	switch typed := expr.(type) {
	case *ast.Ident:
		if typed == nil {
			return ""
		}
		if object := c.pass.TypesInfo.Uses[typed]; object != nil {
			if alias, ok := c.valueAliases[object]; ok {
				return alias
			}
			return fmt.Sprintf("obj:%p", object)
		}
		if object := c.pass.TypesInfo.Defs[typed]; object != nil {
			if alias, ok := c.valueAliases[object]; ok {
				return alias
			}
			return fmt.Sprintf("obj:%p", object)
		}
		return "ident:" + typed.Name
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil {
			return ""
		}
		base := c.canonicalExpr(typed.X)
		if base == "" {
			return ""
		}
		if selection := c.pass.TypesInfo.Selections[typed]; selection != nil && selection.Kind() == types.FieldVal {
			fields := c.embeddedFields(c.pass.TypesInfo.TypeOf(typed.X), selection.Index())
			if len(fields) > 0 {
				for _, field := range fields {
					base += fmt.Sprintf(".obj:%p", field)
				}
				return base
			}
		}
		field := ""
		if object := c.pass.TypesInfo.Uses[typed.Sel]; object != nil {
			field = fmt.Sprintf("obj:%p", object)
		} else {
			field = typed.Sel.Name
		}
		return base + "." + field
	case *ast.StarExpr:
		if typed == nil {
			return ""
		}
		return c.canonicalExpr(typed.X)
	case *ast.UnaryExpr:
		if typed == nil {
			return ""
		}
		if typed.Op == token.AND {
			return c.canonicalExpr(typed.X)
		}
		return "unary:" + typed.Op.String() + ":" + c.canonicalExpr(typed.X)
	case *ast.IndexExpr:
		if typed == nil {
			return ""
		}
		return c.canonicalExpr(typed.X) + "[" + c.canonicalExpr(typed.Index) + "]"
	default:
		return types.ExprString(expr)
	}
}

func (c *checker) checkCall(call *ast.CallExpr, state *lockState) {
	if c == nil || call == nil || state == nil || !state.guaranteesHeld() || c.reported[call.Pos()] {
		return
	}
	info := c.resolveCallee(call)
	if !info.ok || info.fn == nil {
		return
	}
	if !info.isInterface && !info.isExternal {
		return
	}
	signature, ok := info.fn.Type().(*types.Signature)
	if !ok || signature == nil || !firstParamIsContext(signature) {
		return
	}
	if isPureContextHelper(info.fn) {
		return
	}
	if isLoggingOrTelemetry(info.fn, info.recvType) {
		return
	}
	c.reportCall(call, state)
}

type calleeInfo struct {
	fn          *types.Func
	recvType    types.Type
	isInterface bool
	isExternal  bool
	ok          bool
}

func (c *checker) resolveCallee(call *ast.CallExpr) calleeInfo {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil {
		return calleeInfo{}
	}
	base := c.calleeBase(call.Fun)
	if base == nil {
		return calleeInfo{}
	}
	switch typed := base.(type) {
	case *ast.Ident:
		if typed == nil {
			return calleeInfo{}
		}
		object := c.pass.TypesInfo.Uses[typed]
		if info, ok := c.methodValues[object]; ok && info.fn != nil {
			return calleeInfo{
				fn:          info.fn,
				recvType:    info.recvType,
				isInterface: info.isInterface,
				isExternal:  c.isExternalFunc(info.fn),
				ok:          true,
			}
		}
		fn, ok := object.(*types.Func)
		if !ok || fn == nil {
			return calleeInfo{}
		}
		return calleeInfo{
			fn:         fn,
			isExternal: c.isExternalFunc(fn),
			ok:         true,
		}
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil {
			return calleeInfo{}
		}
		if selection := c.pass.TypesInfo.Selections[typed]; selection != nil {
			if selection.Kind() != types.MethodVal && selection.Kind() != types.MethodExpr {
				return calleeInfo{}
			}
			fn, ok := selection.Obj().(*types.Func)
			if !ok || fn == nil {
				return calleeInfo{}
			}
			return calleeInfo{
				fn:          fn,
				recvType:    selection.Recv(),
				isInterface: isInterfaceMethod(fn, selection),
				isExternal:  c.isExternalFunc(fn),
				ok:          true,
			}
		}
		fn, ok := c.pass.TypesInfo.Uses[typed.Sel].(*types.Func)
		if !ok || fn == nil {
			return calleeInfo{}
		}
		return calleeInfo{
			fn:         fn,
			isExternal: c.isExternalFunc(fn),
			ok:         true,
		}
	default:
		return calleeInfo{}
	}
}

func (c *checker) calleeBase(fun ast.Expr) ast.Expr {
	fun = unwrapParens(fun)
	for {
		switch typed := fun.(type) {
		case *ast.IndexExpr:
			if typed == nil || !c.isInstantiatingFunc(typed.X) {
				return fun
			}
			fun = unwrapParens(typed.X)
		case *ast.IndexListExpr:
			if typed == nil || !c.isInstantiatingFunc(typed.X) {
				return fun
			}
			fun = unwrapParens(typed.X)
		default:
			return fun
		}
	}
}

func (c *checker) isInstantiatingFunc(base ast.Expr) bool {
	if base == nil || c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	base = unwrapParens(base)
	var object types.Object
	switch typed := base.(type) {
	case *ast.Ident:
		object = c.pass.TypesInfo.Uses[typed]
	case *ast.SelectorExpr:
		if typed == nil || typed.Sel == nil {
			return false
		}
		if selection := c.pass.TypesInfo.Selections[typed]; selection != nil {
			object = selection.Obj()
		} else {
			object = c.pass.TypesInfo.Uses[typed.Sel]
		}
	default:
		return false
	}
	fn, ok := object.(*types.Func)
	if !ok || fn == nil {
		return false
	}
	signature, ok := fn.Type().(*types.Signature)
	return ok && signature != nil && signature.TypeParams() != nil && signature.TypeParams().Len() > 0
}

func (c *checker) isExternalFunc(fn *types.Func) bool {
	if c == nil || c.pass == nil || c.pass.Pkg == nil || fn == nil || fn.Pkg() == nil {
		return false
	}
	return fn.Pkg().Path() != c.pass.Pkg.Path()
}

func isInterfaceMethod(fn *types.Func, selection *types.Selection) bool {
	if fn != nil {
		if signature, ok := fn.Type().(*types.Signature); ok && signature != nil && signature.Recv() != nil {
			if isInterfaceType(signature.Recv().Type()) {
				return true
			}
		}
	}
	return selection != nil && isInterfaceType(selection.Recv())
}

func isInterfaceType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if pointer, ok := typ.(*types.Pointer); ok {
		typ = types.Unalias(pointer.Elem())
	}
	if typ == nil {
		return false
	}
	_, ok := typ.Underlying().(*types.Interface)
	return ok
}

func firstParamIsContext(signature *types.Signature) bool {
	if signature == nil || signature.Params() == nil || signature.Params().Len() == 0 {
		return false
	}
	return isContextType(signature.Params().At(0).Type())
}

func isContextType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	named, ok := typ.(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == "context" && named.Obj().Name() == "Context"
}

func isPureContextHelper(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "context" {
		return false
	}
	switch fn.Name() {
	case "Err", "Done", "Deadline", "Value", "WithoutCancel", "Cause", "AfterFunc", "Merge":
		return true
	}
	return strings.HasPrefix(fn.Name(), "With")
}

func isLoggingOrTelemetry(fn *types.Func, receiver types.Type) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	pkgPath := fn.Pkg().Path()
	pkgName := fn.Pkg().Name()
	name := fn.Name()

	if pkgPath == "log" || pkgPath == "log/slog" || pkgPath == "log/syslog" ||
		pkgPath == "expvar" || pkgPath == "runtime/metrics" ||
		strings.HasPrefix(pkgPath, "go.opentelemetry.io/") ||
		strings.HasPrefix(pkgPath, "github.com/prometheus/client_golang/") {
		return true
	}
	for _, prefix := range []string{
		"go.uber.org/zap",
		"github.com/sirupsen/logrus",
		"github.com/rs/zerolog",
		"github.com/go-kit/log",
		"github.com/go-kit/kit/log",
		"github.com/hashicorp/go-hclog",
		"github.com/go-logr/",
		"github.com/charmbracelet/log",
		"github.com/apex/log",
	} {
		if pkgPath == prefix || strings.HasPrefix(pkgPath, prefix+"/") {
			return true
		}
	}
	if isTelemetryPackage(pkgPath, pkgName) {
		return true
	}
	recognizedReceiver := false
	for _, recv := range []types.Type{receiver, funcReceiverType(fn)} {
		if isLoggingTelemetryReceiver(recv) {
			recognizedReceiver = true
			break
		}
	}
	switch name {
	case "DebugContext", "InfoContext", "WarnContext", "ErrorContext",
		"LogAttrs", "LogContext", "SpanFromContext", "ContextWithSpan",
		"StartSpan", "StartSpanFromContext":
		return recognizedReceiver
	}
	return recognizedReceiver
}

func isTelemetryPackage(pkgPath, pkgName string) bool {
	lowerName := strings.ToLower(pkgName)
	switch lowerName {
	case "log", "logs", "slog", "logger", "logging", "otel", "opentelemetry",
		"trace", "tracer", "tracing", "telemetry", "metric", "metrics":
		return true
	}
	for _, segment := range strings.Split(strings.ToLower(pkgPath), "/") {
		switch segment {
		case "log", "logs", "slog", "logger", "logging", "otel", "opentelemetry",
			"trace", "tracer", "tracing", "telemetry", "metric", "metrics":
			return true
		}
	}
	return false
}

func isLoggingTelemetryReceiver(typ types.Type) bool {
	name := receiverTypeName(typ)
	if name == "" {
		return false
	}
	lower := strings.ToLower(name)
	for _, suffix := range []string{
		"logger", "slog", "logrus", "zap", "tracer", "tracing",
		"telemetry", "metric", "metrics", "logging",
	} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

func funcReceiverType(fn *types.Func) types.Type {
	if fn == nil {
		return nil
	}
	signature, ok := fn.Type().(*types.Signature)
	if !ok || signature == nil || signature.Recv() == nil {
		return nil
	}
	return signature.Recv().Type()
}

func receiverTypeName(typ types.Type) string {
	if typ == nil {
		return ""
	}
	typ = dereferenceType(typ)
	if named, ok := typ.(*types.Named); ok && named != nil && named.Obj() != nil {
		return named.Obj().Name()
	}
	if alias, ok := typ.(*types.Alias); ok && alias != nil && alias.Obj() != nil {
		return alias.Obj().Name()
	}
	return ""
}

func namedType(typ types.Type) *types.Named {
	if typ == nil {
		return nil
	}
	typ = types.Unalias(typ)
	if pointer, ok := typ.(*types.Pointer); ok {
		typ = types.Unalias(pointer.Elem())
	}
	named, _ := typ.(*types.Named)
	return named
}

func dereferenceType(typ types.Type) types.Type {
	for {
		typ = types.Unalias(typ)
		pointer, ok := typ.(*types.Pointer)
		if !ok || pointer == nil {
			return typ
		}
		typ = pointer.Elem()
	}
}

func (c *checker) reportCall(call *ast.CallExpr, state *lockState) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	names := state.lockNames()
	if len(names) == 0 {
		return
	}
	c.reported[call.Pos()] = true
	callee := types.ExprString(call.Fun)
	if callee == "" {
		callee = "context-aware call"
	}
	lockLabel := "lock"
	pronoun := "it"
	if len(names) > 1 {
		lockLabel = "locks"
		pronoun = "them"
	}
	c.pass.Reportf(
		call.Pos(),
		"call to %s while holding %s %s; release %s before performing context-aware interface or external I/O calls to avoid blocking other goroutines",
		callee,
		lockLabel,
		strings.Join(names, ", "),
		pronoun,
	)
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
