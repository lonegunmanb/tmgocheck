// Package test_no_long_sleep defines a go/analysis rule that flags long
// compile-time constant time.Sleep calls in test files.
package test_no_long_sleep

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
	"time"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer reports time.Sleep calls in test files whose compile-time constant
// duration is at least DefaultThreshold.
var Analyzer = NewAnalyzer(Config{})

// NewAnalyzer constructs a test_no_long_sleep analyzer configured with the
// given threshold. The threshold flag may still override the setting.
func NewAnalyzer(config Config) *analysis.Analyzer {
	threshold := config.effectiveThreshold()
	analyzer := &analysis.Analyzer{
		Name:     "test_no_long_sleep",
		Doc:      "test_no_long_sleep reports time.Sleep calls with a compile-time constant duration of at least the configured threshold in test files",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
	}
	analyzer.Flags.DurationVar(&threshold, "threshold", threshold, "minimum compile-time constant sleep duration reported in test files")
	analyzer.Run = func(pass *analysis.Pass) (any, error) {
		if threshold <= 0 {
			return nil, fmt.Errorf("test_no_long_sleep: threshold must be positive, got %s", threshold)
		}

		return run(pass, threshold)
	}

	return analyzer
}

type checker struct {
	pass      *analysis.Pass
	threshold time.Duration
	reported  map[token.Pos]bool
}

func run(pass *analysis.Pass, threshold time.Duration) (any, error) {
	if pass == nil || pass.TypesInfo == nil || pass.Fset == nil {
		return nil, nil
	}
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok || insp == nil {
		return nil, nil
	}

	c := &checker{
		pass:      pass,
		threshold: threshold,
		reported:  make(map[token.Pos]bool),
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
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || call == nil {
			return true
		}
		c.checkCall(call)
		return true
	})
}

func (c *checker) checkCall(call *ast.CallExpr) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	if len(call.Args) != 1 || call.Ellipsis != token.NoPos {
		return
	}
	if !c.isTimeSleep(call.Fun) {
		return
	}
	duration, ok := c.constantDuration(call.Args[0])
	if !ok || duration < c.threshold {
		return
	}
	c.report(call, duration)
}

func (c *checker) isTimeSleep(fun ast.Expr) bool {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil {
		return false
	}
	var obj types.Object
	switch expr := unparen(fun).(type) {
	case *ast.SelectorExpr:
		if expr == nil || expr.Sel == nil {
			return false
		}
		obj = c.pass.TypesInfo.Uses[expr.Sel]
	case *ast.Ident:
		if expr == nil {
			return false
		}
		obj = c.pass.TypesInfo.Uses[expr]
	default:
		return false
	}
	fn, ok := obj.(*types.Func)
	if !ok || fn == nil || fn.Pkg() == nil {
		return false
	}
	if fn.Pkg().Path() != "time" || fn.Name() != "Sleep" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil || sig.Recv() != nil || sig.Params().Len() != 1 || sig.Results().Len() != 0 {
		return false
	}

	return true
}

func (c *checker) constantDuration(expr ast.Expr) (time.Duration, bool) {
	if c == nil || c.pass == nil || c.pass.TypesInfo == nil || expr == nil {
		return 0, false
	}
	tv, ok := c.pass.TypesInfo.Types[unparen(expr)]
	if !ok || tv.Value == nil {
		return 0, false
	}
	value := tv.Value
	if value.Kind() != constant.Int {
		value = constant.ToInt(value)
		if value.Kind() != constant.Int {
			return 0, false
		}
	}
	nanos, ok := constant.Int64Val(value)
	if !ok {
		return 0, false
	}

	return time.Duration(nanos), true
}

func (c *checker) report(call *ast.CallExpr, duration time.Duration) {
	if c == nil || c.pass == nil || call == nil || c.reported[call.Pos()] {
		return
	}
	c.reported[call.Pos()] = true
	c.pass.Reportf(
		call.Pos(),
		"time.Sleep(%s) is a long sleep in a test (>= %s); synchronize with channels or polling instead of sleeping",
		duration,
		c.threshold,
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
