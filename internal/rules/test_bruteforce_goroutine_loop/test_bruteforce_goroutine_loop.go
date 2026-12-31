// Package test_bruteforce_goroutine_loop defines a go/analysis rule that flags
// Test functions whose loops spawn goroutines over many constant iterations.
package test_bruteforce_goroutine_loop

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// MinIterationBound is the smallest compile-time constant iteration count
// reported when the loop body contains a go statement.
const MinIterationBound int64 = 20

// Analyzer reports Test functions whose loops contain a go statement and whose
// statically determined iteration count is at least MinIterationBound.
var Analyzer = &analysis.Analyzer{
	Name:     "test_bruteforce_goroutine_loop",
	Doc:      "test_bruteforce_goroutine_loop reports Test functions that spawn goroutines from a loop with a compile-time constant iteration count of at least 20",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type checker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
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
		pass:     pass,
		reported: make(map[token.Pos]bool),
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
	return !c.isPhysicalTestFile(file.Pos())
}

func (c *checker) isPhysicalTestFile(pos token.Pos) bool {
	if c == nil || c.pass == nil || c.pass.Fset == nil {
		return false
	}
	return strings.HasSuffix(c.pass.Fset.PositionFor(pos, false).Filename, "_test.go")
}

func (c *checker) checkFile(file *ast.File) {
	if file == nil {
		return
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn == nil {
			continue
		}
		c.checkTestFunc(fn)
	}
}

func (c *checker) checkTestFunc(fn *ast.FuncDecl) {
	if !c.isTestFunc(fn) {
		return
	}
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		switch loop := node.(type) {
		case *ast.ForStmt:
			c.checkLoop(loop, loop.Body)
		case *ast.RangeStmt:
			c.checkLoop(loop, loop.Body)
		}
		return true
	})
}

func (c *checker) isTestFunc(fn *ast.FuncDecl) bool {
	if fn == nil || fn.Body == nil || fn.Recv != nil || fn.Name == nil {
		return false
	}
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	if !isGoTestName(fn.Name.Name) {
		return false
	}
	obj, ok := c.pass.TypesInfo.Defs[fn.Name].(*types.Func)
	if !ok || obj == nil {
		return false
	}
	sig, ok := obj.Type().(*types.Signature)
	if !ok || sig == nil {
		return false
	}
	return isTestFunctionSignature(sig)
}

func isTestFunctionSignature(sig *types.Signature) bool {
	if sig == nil || sig.Recv() != nil || sig.Variadic() {
		return false
	}
	if sig.TypeParams() != nil && sig.TypeParams().Len() > 0 {
		return false
	}
	if sig.Params().Len() != 1 || sig.Results().Len() != 0 {
		return false
	}
	return isTestingT(sig.Params().At(0).Type())
}

func isGoTestName(name string) bool {
	const prefix = "Test"
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	rest := name[len(prefix):]
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsLower(r)
}

func isTestingT(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	ptr, ok := typ.(*types.Pointer)
	if !ok || ptr == nil {
		return false
	}
	elem := types.Unalias(ptr.Elem())
	named, ok := elem.(*types.Named)
	if !ok || named == nil || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == "testing" && named.Obj().Name() == "T"
}

func (c *checker) checkLoop(loop ast.Node, body *ast.BlockStmt) {
	if loop == nil || body == nil || !containsGoStmt(body) {
		return
	}
	iterations, ok := c.iterationCount(loop)
	if !ok || !atLeastIterations(iterations, MinIterationBound) {
		return
	}
	c.report(loop, iterations)
}

func containsGoStmt(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		if found {
			return false
		}
		if _, ok := node.(*ast.GoStmt); ok {
			found = true
			return false
		}
		return true
	})
	return found
}

func (c *checker) iterationCount(loop ast.Node) (constant.Value, bool) {
	switch stmt := loop.(type) {
	case *ast.RangeStmt:
		return c.rangeIterationCount(stmt)
	case *ast.ForStmt:
		return c.forIterationCount(stmt)
	default:
		return nil, false
	}
}

func (c *checker) rangeIterationCount(stmt *ast.RangeStmt) (constant.Value, bool) {
	if stmt == nil || stmt.X == nil {
		return nil, false
	}
	iterations, ok := c.constantInt(stmt.X)
	if !ok {
		return nil, false
	}
	if constant.Sign(iterations) < 0 {
		return constant.MakeInt64(0), true
	}
	return iterations, true
}

func (c *checker) forIterationCount(stmt *ast.ForStmt) (constant.Value, bool) {
	if stmt == nil || stmt.Init == nil || stmt.Cond == nil || stmt.Post == nil {
		return nil, false
	}
	loopVar, start, ok := c.loopInit(stmt.Init)
	if !ok {
		return nil, false
	}
	op, bound, ok := c.loopCondition(stmt.Cond, loopVar)
	if !ok {
		return nil, false
	}
	step, ok := c.loopStep(stmt.Post, loopVar)
	if !ok {
		return nil, false
	}
	return countLoopIterations(start, op, bound, step)
}

func (c *checker) loopInit(init ast.Stmt) (*ast.Ident, constant.Value, bool) {
	if init == nil {
		return nil, nil, false
	}
	switch stmt := init.(type) {
	case *ast.AssignStmt:
		if stmt == nil || (stmt.Tok != token.DEFINE && stmt.Tok != token.ASSIGN) || len(stmt.Lhs) != 1 || len(stmt.Rhs) != 1 {
			return nil, nil, false
		}
		loopVar, ok := unparen(stmt.Lhs[0]).(*ast.Ident)
		if !ok || loopVar == nil || loopVar.Name == "" || loopVar.Name == "_" {
			return nil, nil, false
		}
		start, ok := c.constantInt(stmt.Rhs[0])
		if !ok {
			return nil, nil, false
		}
		return loopVar, start, true
	case *ast.DeclStmt:
		decl, ok := stmt.Decl.(*ast.GenDecl)
		if !ok || decl == nil || decl.Tok != token.VAR || len(decl.Specs) != 1 {
			return nil, nil, false
		}
		spec, ok := decl.Specs[0].(*ast.ValueSpec)
		if !ok || spec == nil || len(spec.Names) != 1 || len(spec.Values) != 1 {
			return nil, nil, false
		}
		loopVar := spec.Names[0]
		if loopVar == nil || loopVar.Name == "" || loopVar.Name == "_" {
			return nil, nil, false
		}
		start, ok := c.constantInt(spec.Values[0])
		if !ok {
			return nil, nil, false
		}
		return loopVar, start, true
	default:
		return nil, nil, false
	}
}

func (c *checker) loopCondition(cond ast.Expr, loopVar *ast.Ident) (token.Token, constant.Value, bool) {
	bin, ok := unparen(cond).(*ast.BinaryExpr)
	if !ok || bin == nil || !isComparisonOp(bin.Op) {
		return token.ILLEGAL, nil, false
	}
	if c.sameLoopVar(bin.X, loopVar) {
		bound, ok := c.constantInt(bin.Y)
		if !ok {
			return token.ILLEGAL, nil, false
		}
		return bin.Op, bound, true
	}
	if c.sameLoopVar(bin.Y, loopVar) {
		bound, ok := c.constantInt(bin.X)
		if !ok {
			return token.ILLEGAL, nil, false
		}
		return flipComparison(bin.Op), bound, true
	}
	return token.ILLEGAL, nil, false
}

func (c *checker) loopStep(post ast.Stmt, loopVar *ast.Ident) (constant.Value, bool) {
	switch stmt := post.(type) {
	case *ast.IncDecStmt:
		if stmt == nil || !c.sameLoopVar(stmt.X, loopVar) {
			return nil, false
		}
		switch stmt.Tok {
		case token.INC:
			return constant.MakeInt64(1), true
		case token.DEC:
			return constant.MakeInt64(-1), true
		default:
			return nil, false
		}
	case *ast.AssignStmt:
		if stmt == nil || len(stmt.Lhs) != 1 || len(stmt.Rhs) != 1 || !c.sameLoopVar(stmt.Lhs[0], loopVar) {
			return nil, false
		}
		switch stmt.Tok {
		case token.ADD_ASSIGN:
			return c.constantInt(stmt.Rhs[0])
		case token.SUB_ASSIGN:
			value, ok := c.constantInt(stmt.Rhs[0])
			if !ok {
				return nil, false
			}
			return constant.UnaryOp(token.SUB, value, 0), true
		case token.ASSIGN:
			return c.assignedStep(stmt.Rhs[0], loopVar)
		default:
			return nil, false
		}
	default:
		return nil, false
	}
}

func (c *checker) assignedStep(rhs ast.Expr, loopVar *ast.Ident) (constant.Value, bool) {
	bin, ok := unparen(rhs).(*ast.BinaryExpr)
	if !ok || bin == nil {
		return nil, false
	}
	switch {
	case c.sameLoopVar(bin.X, loopVar) && bin.Op == token.ADD:
		return c.constantInt(bin.Y)
	case c.sameLoopVar(bin.X, loopVar) && bin.Op == token.SUB:
		value, ok := c.constantInt(bin.Y)
		if !ok {
			return nil, false
		}
		return constant.UnaryOp(token.SUB, value, 0), true
	case c.sameLoopVar(bin.Y, loopVar) && bin.Op == token.ADD:
		return c.constantInt(bin.X)
	default:
		return nil, false
	}
}

func (c *checker) sameLoopVar(expr ast.Expr, loopVar *ast.Ident) bool {
	ident, ok := unparen(expr).(*ast.Ident)
	if !ok || ident == nil || loopVar == nil || ident.Name != loopVar.Name {
		return false
	}
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return true
	}
	targetObj := c.identObject(loopVar)
	exprObj := c.identObject(ident)
	if targetObj != nil && exprObj != nil {
		return targetObj == exprObj
	}
	return true
}

func (c *checker) identObject(ident *ast.Ident) types.Object {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || ident == nil {
		return nil
	}
	if obj := c.pass.TypesInfo.Defs[ident]; obj != nil {
		return obj
	}
	return c.pass.TypesInfo.Uses[ident]
}

func countLoopIterations(start constant.Value, op token.Token, bound, step constant.Value) (constant.Value, bool) {
	zero := constant.MakeInt64(0)
	one := constant.MakeInt64(1)
	stepSign := constant.Sign(step)

	switch op {
	case token.LSS, token.LEQ:
		if stepSign == 0 {
			if constant.Compare(start, op, bound) {
				return nil, false
			}
			return zero, true
		}
		if stepSign < 0 {
			if constant.Compare(start, op, bound) {
				return nil, false
			}
			return zero, true
		}
		if !constant.Compare(start, op, bound) {
			return zero, true
		}
		diff := constant.BinaryOp(bound, token.SUB, start)
		if op == token.LSS {
			diff = constant.BinaryOp(diff, token.SUB, one)
		}
		return constant.BinaryOp(integerQuotient(diff, step), token.ADD, one), true
	case token.GTR, token.GEQ:
		if stepSign == 0 {
			if constant.Compare(start, op, bound) {
				return nil, false
			}
			return zero, true
		}
		if stepSign > 0 {
			if constant.Compare(start, op, bound) {
				return nil, false
			}
			return zero, true
		}
		if !constant.Compare(start, op, bound) {
			return zero, true
		}
		magnitude := constant.UnaryOp(token.SUB, step, 0)
		diff := constant.BinaryOp(start, token.SUB, bound)
		if op == token.GTR {
			diff = constant.BinaryOp(diff, token.SUB, one)
		}
		return constant.BinaryOp(integerQuotient(diff, magnitude), token.ADD, one), true
	case token.NEQ:
		if stepSign == 0 {
			if constant.Compare(start, token.NEQ, bound) {
				return nil, false
			}
			return zero, true
		}
		if constant.Compare(start, token.EQL, bound) {
			return zero, true
		}
		var diff, magnitude constant.Value
		if stepSign > 0 && constant.Compare(start, token.LSS, bound) {
			diff = constant.BinaryOp(bound, token.SUB, start)
			magnitude = step
		} else if stepSign < 0 && constant.Compare(start, token.GTR, bound) {
			diff = constant.BinaryOp(start, token.SUB, bound)
			magnitude = constant.UnaryOp(token.SUB, step, 0)
		} else {
			return nil, false
		}
		quotient := integerQuotient(diff, magnitude)
		if !constant.Compare(constant.BinaryOp(quotient, token.MUL, magnitude), token.EQL, diff) {
			return nil, false
		}
		return quotient, true
	default:
		return nil, false
	}
}

func integerQuotient(dividend, divisor constant.Value) constant.Value {
	return constant.BinaryOp(dividend, token.QUO_ASSIGN, divisor)
}

func isComparisonOp(op token.Token) bool {
	switch op {
	case token.LSS, token.LEQ, token.GTR, token.GEQ, token.EQL, token.NEQ:
		return true
	default:
		return false
	}
}

func flipComparison(op token.Token) token.Token {
	switch op {
	case token.LSS:
		return token.GTR
	case token.LEQ:
		return token.GEQ
	case token.GTR:
		return token.LSS
	case token.GEQ:
		return token.LEQ
	default:
		return op
	}
}

func (c *checker) constantInt(expr ast.Expr) (constant.Value, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return nil, false
	}
	expr = unparen(expr)
	if tv, ok := c.pass.TypesInfo.Types[expr]; ok && tv.Value != nil {
		return integerConstant(tv.Value)
	}
	ident, ok := expr.(*ast.Ident)
	if !ok || ident == nil {
		return nil, false
	}
	var obj types.Object
	if c.pass.TypesInfo.Uses != nil {
		obj = c.pass.TypesInfo.Uses[ident]
	}
	if obj == nil && c.pass.TypesInfo.Defs != nil {
		obj = c.pass.TypesInfo.Defs[ident]
	}
	constantObj, ok := obj.(*types.Const)
	if !ok || constantObj == nil {
		return nil, false
	}
	return integerConstant(constantObj.Val())
}

func integerConstant(value constant.Value) (constant.Value, bool) {
	if value == nil {
		return nil, false
	}
	if value.Kind() == constant.Int {
		return value, true
	}
	converted := constant.ToInt(value)
	if converted == nil || converted.Kind() != constant.Int {
		return nil, false
	}
	return converted, true
}

func atLeastIterations(value constant.Value, threshold int64) bool {
	if value == nil {
		return false
	}
	return constant.Compare(value, token.GEQ, constant.MakeInt64(threshold))
}

func (c *checker) report(loop ast.Node, iterations constant.Value) {
	if c == nil || c.pass == nil || loop == nil || c.reported[loop.Pos()] {
		return
	}
	c.reported[loop.Pos()] = true
	c.pass.Reportf(
		loop.Pos(),
		"brute-force goroutine loop: loop spawns goroutines over compile-time constant %s iterations (>= %d); replace brute-force race loops with deterministic synchronization (close(start) barrier + channel/hook rendezvous, or testing/synctest with 2-4 goroutines x 1-5 rounds), or move stress tests into Benchmark*",
		iterations.String(),
		MinIterationBound,
	)
}

func unparen(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok || paren == nil {
			return expr
		}
		expr = paren.X
	}
}
