package unbounded_make_cap_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
	"time"

	"github.com/lonegunmanb/tmgocheck/internal/rules/unbounded_make_cap"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const sequentialBranchCount = 40

func sequentialBranchSource() string {
	var source strings.Builder
	source.WriteString("package regression\n\n")
	source.WriteString("type branchBox struct{ size int }\n\n")
	source.WriteString("func sequentialBranches(n int, conds []bool) []byte {\n")
	source.WriteString("\tsize := 64\n")
	source.WriteString("\tvar box *branchBox\n")
	source.WriteString("\tfor round := 0; round < 2; round++ {\n")
	for i := 0; i < sequentialBranchCount; i++ {
		fmt.Fprintf(&source, "\t\tif conds[%d] {\n", i)
		fmt.Fprintf(&source, "\t\t\tbox = &branchBox{size: %d}\n", i)
		fmt.Fprintf(&source, "\t\t\tsize = min(size, %d)\n", i)
		fmt.Fprintf(&source, "\t\t} else {\n")
		fmt.Fprintf(&source, "\t\t\tbox = &branchBox{size: %d}\n", i+1)
		fmt.Fprintf(&source, "\t\t\tsize = min(size, %d)\n", i+1)
		fmt.Fprintf(&source, "\t\t}\n")
	}
	source.WriteString("\t}\n")
	source.WriteString("\t_ = box\n")
	source.WriteString("\t_ = size\n")
	source.WriteString("\treturn make([]byte, n)\n")
	source.WriteString("}\n")
	return source.String()
}

func TestSequentialBranchesAnalyzeUnderTimeBound(t *testing.T) {
	source := sequentialBranchSource()
	elapsed, diagnostics := analyzeSource(t, source)
	if diagnostics != 1 {
		t.Fatalf("got %d diagnostics, want 1", diagnostics)
	}
	if elapsed >= 500*time.Millisecond {
		t.Fatalf("analysis of %d sequential if/else branches took %v, want <500ms", sequentialBranchCount, elapsed)
	}
	t.Logf("analysis of %d sequential if/else branches took %v", sequentialBranchCount, elapsed)
}

func analyzeSource(t *testing.T, source string) (time.Duration, int) {
	t.Helper()
	result := analyzeSourceDetails(t, source)
	return result.elapsed, len(result.lines)
}

type sourceAnalysis struct {
	elapsed time.Duration
	lines   []int
}

func analyzeSourceDetails(t *testing.T, source string) sourceAnalysis {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "regression.go", source, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse source: %v", err)
	}
	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Instances:  make(map[*ast.Ident]types.Instance),
		Uses:       make(map[*ast.Ident]types.Object),
		Defs:       make(map[*ast.Ident]types.Object),
		Implicits:  make(map[ast.Node]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	var cfg types.Config
	pkg, err := cfg.Check("regression", fset, []*ast.File{file}, info)
	if err != nil {
		t.Fatalf("type check source: %v", err)
	}
	var lines []int
	pass := &analysis.Pass{
		Fset:      fset,
		Files:     []*ast.File{file},
		Pkg:       pkg,
		TypesInfo: info,
		ResultOf: map[*analysis.Analyzer]any{
			inspect.Analyzer: inspector.New([]*ast.File{file}),
		},
		Report: func(d analysis.Diagnostic) {
			lines = append(lines, fset.Position(d.Pos).Line)
		},
	}
	start := time.Now()
	if _, err := unbounded_make_cap.Analyzer.Run(pass); err != nil {
		t.Fatalf("run analyzer: %v", err)
	}
	return sourceAnalysis{elapsed: time.Since(start), lines: lines}
}
