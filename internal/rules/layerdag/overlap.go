package layerdag

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"sort"
	"unicode"
)

type runeRange struct {
	lo rune
	hi rune
}

type nfaTransition struct {
	target int
	ranges []runeRange
}

type runeNFAState struct {
	epsilon     []int
	transitions []nfaTransition
}

type runeNFA struct {
	states   []runeNFAState
	start    int
	accept   int
	closures [][]int
}

type nfaBuilder struct {
	states []runeNFAState
}

type nfaFragment struct {
	start int
	end   int
}

func compileRuneNFA(expr string) (*runeNFA, error) {
	parsed, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return nil, err
	}
	builder := &nfaBuilder{}
	fragment, err := builder.build(parsed)
	if err != nil {
		return nil, err
	}
	nfa := &runeNFA{
		states: builder.states,
		start:  fragment.start,
		accept: fragment.end,
	}
	nfa.closures = make([][]int, len(nfa.states))
	for state := range nfa.states {
		nfa.closures[state] = nfa.epsilonClosure(state)
	}

	return nfa, nil
}

func (b *nfaBuilder) addState() int {
	b.states = append(b.states, runeNFAState{})
	return len(b.states) - 1
}

func (b *nfaBuilder) addEpsilon(from, to int) {
	b.states[from].epsilon = append(b.states[from].epsilon, to)
}

func (b *nfaBuilder) addTransition(from, to int, ranges []runeRange) {
	b.states[from].transitions = append(b.states[from].transitions, nfaTransition{
		target: to,
		ranges: normalizeRanges(ranges),
	})
}

func (b *nfaBuilder) epsilonFragment() nfaFragment {
	start := b.addState()
	end := b.addState()
	b.addEpsilon(start, end)

	return nfaFragment{start: start, end: end}
}

func (b *nfaBuilder) build(expr *syntax.Regexp) (nfaFragment, error) {
	if expr == nil {
		return nfaFragment{}, fmt.Errorf("nil regexp node")
	}

	switch expr.Op {
	case syntax.OpNoMatch:
		return nfaFragment{start: b.addState(), end: b.addState()}, nil
	case syntax.OpEmptyMatch, syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText:
		return b.epsilonFragment(), nil
	case syntax.OpLiteral:
		return b.buildLiteral(expr)
	case syntax.OpCharClass:
		return b.buildCharClass(expr)
	case syntax.OpAnyCharNotNL:
		return b.buildRanges([]runeRange{{lo: 0, hi: '\n' - 1}, {lo: '\n' + 1, hi: unicode.MaxRune}}), nil
	case syntax.OpAnyChar:
		return b.buildRanges([]runeRange{{lo: 0, hi: unicode.MaxRune}}), nil
	case syntax.OpCapture:
		if len(expr.Sub) == 0 {
			return b.epsilonFragment(), nil
		}
		return b.build(expr.Sub[0])
	case syntax.OpConcat:
		return b.buildConcat(expr.Sub)
	case syntax.OpAlternate:
		return b.buildAlternate(expr.Sub)
	case syntax.OpStar:
		return b.buildStar(expr.Sub)
	case syntax.OpPlus:
		return b.buildPlus(expr.Sub)
	case syntax.OpQuest:
		return b.buildQuest(expr.Sub)
	default:
		return nfaFragment{}, fmt.Errorf("unsupported regexp operation %v", expr.Op)
	}
}

func (b *nfaBuilder) buildLiteral(expr *syntax.Regexp) (nfaFragment, error) {
	if len(expr.Rune) == 0 {
		return b.epsilonFragment(), nil
	}
	start := b.addState()
	current := start
	for _, r := range expr.Rune {
		next := b.addState()
		b.addTransition(current, next, []runeRange{{lo: r, hi: r}})
		current = next
	}

	return nfaFragment{start: start, end: current}, nil
}

func (b *nfaBuilder) buildCharClass(expr *syntax.Regexp) (nfaFragment, error) {
	if len(expr.Rune)%2 != 0 {
		return nfaFragment{}, fmt.Errorf("malformed character class")
	}
	ranges := make([]runeRange, 0, len(expr.Rune)/2)
	for index := 0; index < len(expr.Rune); index += 2 {
		ranges = append(ranges, runeRange{lo: expr.Rune[index], hi: expr.Rune[index+1]})
	}

	return b.buildRanges(ranges), nil
}

func (b *nfaBuilder) buildRanges(ranges []runeRange) nfaFragment {
	start := b.addState()
	end := b.addState()
	b.addTransition(start, end, ranges)

	return nfaFragment{start: start, end: end}
}

func (b *nfaBuilder) buildConcat(parts []*syntax.Regexp) (nfaFragment, error) {
	if len(parts) == 0 {
		return b.epsilonFragment(), nil
	}
	result, err := b.build(parts[0])
	if err != nil {
		return nfaFragment{}, err
	}
	for _, part := range parts[1:] {
		next, err := b.build(part)
		if err != nil {
			return nfaFragment{}, err
		}
		b.addEpsilon(result.end, next.start)
		result.end = next.end
	}

	return result, nil
}

func (b *nfaBuilder) buildAlternate(parts []*syntax.Regexp) (nfaFragment, error) {
	start := b.addState()
	end := b.addState()
	for _, part := range parts {
		fragment, err := b.build(part)
		if err != nil {
			return nfaFragment{}, err
		}
		b.addEpsilon(start, fragment.start)
		b.addEpsilon(fragment.end, end)
	}

	return nfaFragment{start: start, end: end}, nil
}

func (b *nfaBuilder) buildSub(expr *syntax.Regexp) (nfaFragment, error) {
	if len(expr.Sub) == 0 {
		return b.epsilonFragment(), nil
	}
	return b.build(expr.Sub[0])
}

func (b *nfaBuilder) buildStar(sub []*syntax.Regexp) (nfaFragment, error) {
	expr := &syntax.Regexp{Op: syntax.OpStar, Sub: sub}
	fragment, err := b.buildSub(expr)
	if err != nil {
		return nfaFragment{}, err
	}
	start := b.addState()
	end := b.addState()
	b.addEpsilon(start, fragment.start)
	b.addEpsilon(start, end)
	b.addEpsilon(fragment.end, fragment.start)
	b.addEpsilon(fragment.end, end)

	return nfaFragment{start: start, end: end}, nil
}

func (b *nfaBuilder) buildPlus(sub []*syntax.Regexp) (nfaFragment, error) {
	expr := &syntax.Regexp{Op: syntax.OpPlus, Sub: sub}
	fragment, err := b.buildSub(expr)
	if err != nil {
		return nfaFragment{}, err
	}
	start := b.addState()
	end := b.addState()
	b.addEpsilon(start, fragment.start)
	b.addEpsilon(fragment.end, fragment.start)
	b.addEpsilon(fragment.end, end)

	return nfaFragment{start: start, end: end}, nil
}

func (b *nfaBuilder) buildQuest(sub []*syntax.Regexp) (nfaFragment, error) {
	expr := &syntax.Regexp{Op: syntax.OpQuest, Sub: sub}
	fragment, err := b.buildSub(expr)
	if err != nil {
		return nfaFragment{}, err
	}
	start := b.addState()
	end := b.addState()
	b.addEpsilon(start, fragment.start)
	b.addEpsilon(start, end)
	b.addEpsilon(fragment.end, end)

	return nfaFragment{start: start, end: end}, nil
}

func (n *runeNFA) epsilonClosure(state int) []int {
	seen := make([]bool, len(n.states))
	stack := []int{state}
	closure := make([]int, 0, 4)
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[current] {
			continue
		}
		seen[current] = true
		closure = append(closure, current)
		stack = append(stack, n.states[current].epsilon...)
	}

	return closure
}

func patternsOverlap(a, b *packagePattern) bool {
	if a == nil || b == nil || a.nfa == nil || b.nfa == nil {
		return a != nil && b != nil && a.normalized == b.normalized
	}

	return nfasIntersect(a.nfa, b.nfa)
}

func patternsOverlapWithModule(a, b *packagePattern, modulePath string) (bool, error) {
	if patternsOverlap(a, b) {
		return true, nil
	}
	if modulePath == "" || a == nil || b == nil {
		return false, nil
	}

	prefixedA, err := compileModuleRelativeNFA(a, modulePath)
	if err != nil {
		return false, err
	}
	if b.nfa != nil && nfasIntersect(prefixedA, b.nfa) {
		return true, nil
	}
	prefixedB, err := compileModuleRelativeNFA(b, modulePath)
	if err != nil {
		return false, err
	}
	if a.nfa != nil && nfasIntersect(prefixedB, a.nfa) {
		return true, nil
	}

	return false, nil
}

func compileModuleRelativeNFA(pattern *packagePattern, modulePath string) (*runeNFA, error) {
	expr := regexp.QuoteMeta(modulePath+"/") + pattern.body + "(?:/.*)?"
	nfa, err := compileRuneNFA(expr)
	if err != nil {
		return nil, fmt.Errorf("package pattern %q with module %q: %w", pattern.raw, modulePath, err)
	}

	return nfa, nil
}

type nfaStatePair struct {
	a int
	b int
}

func nfasIntersect(a, b *runeNFA) bool {
	seen := make(map[nfaStatePair]bool)
	queue := make([]nfaStatePair, 0, 16)
	if enqueueStartPairs(a, b, &queue, seen) {
		return true
	}
	for head := 0; head < len(queue); head++ {
		if enqueueNextPairs(a, b, queue[head], &queue, seen) {
			return true
		}
	}

	return false
}

func enqueueStartPairs(a, b *runeNFA, queue *[]nfaStatePair, seen map[nfaStatePair]bool) bool {
	for _, startA := range a.closures[a.start] {
		for _, startB := range b.closures[b.start] {
			if enqueuePair(a, b, nfaStatePair{a: startA, b: startB}, queue, seen) {
				return true
			}
		}
	}

	return false
}

func enqueueNextPairs(
	a, b *runeNFA,
	current nfaStatePair,
	queue *[]nfaStatePair,
	seen map[nfaStatePair]bool,
) bool {
	for _, transitionA := range a.states[current.a].transitions {
		for _, transitionB := range b.states[current.b].transitions {
			if !rangesIntersect(transitionA.ranges, transitionB.ranges) {
				continue
			}
			if enqueueTransitionTargets(a, b, transitionA.target, transitionB.target, queue, seen) {
				return true
			}
		}
	}

	return false
}

func enqueueTransitionTargets(
	a, b *runeNFA,
	targetA, targetB int,
	queue *[]nfaStatePair,
	seen map[nfaStatePair]bool,
) bool {
	for _, nextA := range a.closures[targetA] {
		for _, nextB := range b.closures[targetB] {
			if enqueuePair(a, b, nfaStatePair{a: nextA, b: nextB}, queue, seen) {
				return true
			}
		}
	}

	return false
}

func enqueuePair(
	a, b *runeNFA,
	pair nfaStatePair,
	queue *[]nfaStatePair,
	seen map[nfaStatePair]bool,
) bool {
	if pair.a == a.accept && pair.b == b.accept {
		return true
	}
	if !seen[pair] {
		seen[pair] = true
		*queue = append(*queue, pair)
	}

	return false
}

func normalizeRanges(ranges []runeRange) []runeRange {
	if len(ranges) == 0 {
		return nil
	}
	sorted := append([]runeRange(nil), ranges...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].lo == sorted[j].lo {
			return sorted[i].hi < sorted[j].hi
		}
		return sorted[i].lo < sorted[j].lo
	})
	merged := make([]runeRange, 0, len(sorted))
	for _, current := range sorted {
		if current.hi < current.lo {
			continue
		}
		if len(merged) == 0 {
			merged = append(merged, current)
			continue
		}
		last := &merged[len(merged)-1]
		if current.lo <= last.hi || (last.hi < unicode.MaxRune && current.lo == last.hi+1) {
			if current.hi > last.hi {
				last.hi = current.hi
			}
			continue
		}
		merged = append(merged, current)
	}

	return merged
}

func rangesIntersect(a, b []runeRange) bool {
	indexA, indexB := 0, 0
	for indexA < len(a) && indexB < len(b) {
		if a[indexA].hi < b[indexB].lo {
			indexA++
			continue
		}
		if b[indexB].hi < a[indexA].lo {
			indexB++
			continue
		}
		return true
	}

	return false
}
