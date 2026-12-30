package unbounded_make_cap_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const branchClosureDepth = 18

func lineContaining(t *testing.T, source, needle string) int {
	t.Helper()
	for i, line := range strings.Split(source, "\n") {
		if strings.Contains(line, needle) {
			return i + 1
		}
	}
	t.Fatalf("source does not contain %q", needle)
	return 0
}

func assertDiagnosticLine(t *testing.T, got []int, want int) {
	t.Helper()
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got diagnostics at lines %v, want exactly [%d]", got, want)
	}
}

func TestIndependentRangesPreserveBackedgeFlow(t *testing.T) {
	source := `package regression

func buffer(q1, q2, q3, q4, requests []int) []byte {
	count := 0
	for range q1 {
		count = count + 1
	}
	for range q2 {
		count = count + 1
	}
	for range q3 {
		count = count + 1
	}
	for range q4 {
		count = count + 1
	}
	_ = count
	previous, current := 0, 0
	for _, size := range requests {
		previous = current
		current = size
	}
	return make([]byte, previous)
}
`
	result := analyzeSourceDetails(t, source)
	assertDiagnosticLine(t, result.lines, lineContaining(t, source, "return make([]byte, previous)"))
	if result.elapsed >= 500*time.Millisecond {
		t.Fatalf("analysis took %v, want <500ms", result.elapsed)
	}
}

func TestInitializerCallbackGetsIndependentAnalysisContext(t *testing.T) {
	source := `package regression

var prepare = func() func([]int) []byte {
	return func(requests []int) []byte {
		previous, current := 0, 0
		for _, size := range requests {
			previous = current
			current = size
		}
		return make([]byte, previous)
	}
}()
`
	result := analyzeSourceDetails(t, source)
	assertDiagnosticLine(t, result.lines, lineContaining(t, source, "return make([]byte, previous)"))
}

func TestNestedRangeFlowAnalyzesUnderTimeBound(t *testing.T) {
	source := `package regression

func nestedRanges(q1, q2, requests []int) []byte {
	count := 0
	for range q1 {
		for range q2 {
			count = count + 1
		}
	}
	_ = count
	previous, current := 0, 0
	for _, size := range requests {
		previous = current
		current = size
	}
	return make([]byte, previous)
}
`
	result := analyzeSourceDetails(t, source)
	assertDiagnosticLine(t, result.lines, lineContaining(t, source, "return make([]byte, previous)"))
	if result.elapsed >= 500*time.Millisecond {
		t.Fatalf("analysis took %v, want <500ms", result.elapsed)
	}
}

func TestAllocationSitePreservesLiveAliases(t *testing.T) {
	source := `package regression

type box struct {
	size int
}

func unsafeSaved(n int) []byte {
	p := &box{}
	replace := func(size int) { p = &box{size: size} }
	replace(n)
	saved := p
	replace(8)
	return make([]byte, saved.size)
}

func safeSaved(n int) []byte {
	p := &box{}
	replace := func(size int) { p = &box{size: size} }
	replace(8)
	saved := p
	replace(n)
	return make([]byte, saved.size)
}
`
	unsafeSource := strings.Split(source, "func safeSaved")[0]
	result := analyzeSourceDetails(t, source)
	assertDiagnosticLine(t, result.lines, lineContaining(t, unsafeSource, "return make([]byte, saved.size)"))
}

func TestClosureReplacementInvalidatesStaleGuard(t *testing.T) {
	source := `package regression

type box struct {
	size int
}

func staleGuard(oldSize, newSize int) []byte {
	p := &box{}
	replace := func(size int) { p = &box{size: size} }
	replace(oldSize)
	if p.size+1 > 64 {
		return nil
	}
	replace(newSize)
	return make([]byte, p.size+1)
}

func freshGuard(oldSize, newSize int) []byte {
	p := &box{}
	replace := func(size int) { p = &box{size: size} }
	replace(oldSize)
	replace(newSize)
	if p.size+1 > 64 {
		return nil
	}
	return make([]byte, p.size+1)
}
`
	staleSource := strings.Split(source, "func freshGuard")[0]
	result := analyzeSourceDetails(t, source)
	assertDiagnosticLine(t, result.lines, lineContaining(t, staleSource, "return make([]byte, p.size+1)"))
}

func TestBranchingClosurePipelineAnalyzesUnderTimeBound(t *testing.T) {
	var source strings.Builder
	source.WriteString("package regression\n\n")
	source.WriteString("func buffers(flags []bool, size int, rows []int, audit func(int, bool)) {\n")
	source.WriteString("\tstep0 := func() {\n")
	source.WriteString("\t\ttotal := 0\n")
	source.WriteString("\t\tfor range rows {\n")
	source.WriteString("\t\t\ttotal = total + 1\n")
	source.WriteString("\t\t}\n")
	source.WriteString("\t\t_ = total\n")
	source.WriteString("\t\t_ = make([]byte, size)\n")
	source.WriteString("\t}\n")
	for i := 1; i <= branchClosureDepth; i++ {
		previous := i - 1
		fmt.Fprintf(&source, "\tstep%d := func() { if flags[%d] { audit(%d, true); step%d() } else { audit(%d, false); step%d() } }\n",
			i, previous, i, previous, i, previous)
	}
	fmt.Fprintf(&source, "\tstep%d()\n", branchClosureDepth)
	source.WriteString("}\n")

	sourceText := source.String()
	result := analyzeSourceDetails(t, sourceText)
	assertDiagnosticLine(t, result.lines, lineContaining(t, sourceText, "_ = make([]byte, size)"))
	if result.elapsed >= 500*time.Millisecond {
		t.Fatalf("analysis of %d-stage branching closure pipeline took %v, want <500ms", branchClosureDepth, result.elapsed)
	}
}
