package negative

import (
	"errors"
	"maps"
	"slices"
)

type Item struct {
	ID     string
	Group  string
	Active bool
	Score  int
}

var errInvalid = errors.New("invalid")

func containsActive(m map[string]Item) bool {
	for _, v := range m {
		if v.Active {
			return true
		}
	}
	return false
}

func hasInvalid(m map[string]Item) error {
	for _, v := range m {
		if v.ID == "" {
			return errInvalid
		}
	}
	return nil
}

func hasInvalidNewError(m map[string]Item) error {
	for _, v := range m {
		if v.ID == "" {
			return errors.New("invalid item")
		}
	}
	return nil
}

func validate(m map[string]Item) (bool, error) {
	for _, v := range m {
		if !v.Active {
			return false, errInvalid
		}
	}
	return true, nil
}

func constantOutcome(m map[string]Item) bool {
	for _, v := range m {
		_ = v
		return true
	}
	return false
}

func discardedDerivedValue(m map[string]Item) {
	for _, v := range m {
		_ = len(v.ID)
		return
	}
}

func lookupByKey(m map[string]Item, key string) (Item, bool) {
	for k, v := range m {
		if k == key {
			return v, true
		}
	}
	return Item{}, false
}

func lookupReversedKey(m map[string]Item, key string) (string, Item, bool) {
	for k, v := range m {
		if key == k {
			return k, v, true
		}
	}
	return "", Item{}, false
}

func lookupWithBreak(m map[string]int, key string) int {
	result := 0
	for k, v := range m {
		if k == key {
			result = v
			break
		}
	}
	return result
}

func lookupWithValueFilter(m map[string]Item, key string) (Item, bool) {
	for k, v := range m {
		if k == key && v.Active {
			return v, true
		}
	}
	return Item{}, false
}

func lookupBySingleKeySwitch(m map[string]Item, key string) (Item, bool) {
	for k, v := range m {
		switch k {
		case key:
			return v, true
		}
	}
	return Item{}, false
}

func lookupByTaglessSwitch(m map[string]Item, key string) (Item, bool) {
	for k, v := range m {
		switch {
		case k == key:
			return v, true
		}
	}
	return Item{}, false
}

func guardedExactlyOne(m map[string]Item) (string, Item, bool) {
	if len(m) == 1 {
		for k, v := range m {
			return k, v, true
		}
	}
	return "", Item{}, false
}

func guardedAtMostOne(m map[string]int) int {
	if len(m) <= 1 {
		for _, v := range m {
			return v
		}
	}
	return 0
}

func guardedLessThanTwo(m map[string]int) int {
	if len(m) < 2 {
		for _, v := range m {
			return v
		}
	}
	return 0
}

func guardedWithLengthAlias(m map[string]int) int {
	if n := len(m); n == 1 {
		for _, v := range m {
			return v
		}
	}
	return 0
}

func guardedMapAlias(m map[string]int) int {
	current := m
	if len(m) == 1 {
		for _, v := range current {
			return v
		}
	}
	return 0
}

func guardedByInvertedReturn(m map[string]int) int {
	if len(m) != 1 {
		return 0
	}
	for _, v := range m {
		return v
	}
	return 0
}

func guardedByInvertedBreak(m map[string]int) int {
	if len(m) > 1 {
		panic("expected exactly one map entry")
	}
	for _, v := range m {
		return v
	}
	return 0
}

func guardedInElse(m map[string]int) int {
	if len(m) > 1 {
		return 0
	} else {
		for _, v := range m {
			return v
		}
	}
	return 0
}

func guardedInsideLoop(m map[string]int) int {
	for _, v := range m {
		if len(m) == 1 {
			return v
		}
	}
	return 0
}

func guardedInsideLoopByContinue(m map[string]int) int {
	for _, v := range m {
		if len(m) != 1 {
			continue
		}
		return v
	}
	return 0
}

func collectActiveKeys(m map[string]Item) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if v.Active {
			out = append(out, k)
		}
	}
	return out
}

func collectSortedKeys(m map[string]Item) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func collectReadyWithoutBreak(m map[string]bool) []string {
	var out []string
	for worker, ready := range m {
		if ready {
			out = append(out, worker)
		}
	}
	return out
}

func aggregate(m map[string]Item) (sum, count, min, max int) {
	min = 100
	for _, v := range m {
		sum += v.Score
		if v.Active {
			count++
		}
		if v.Score < min {
			min = v.Score
		}
		if v.Score > max {
			max = v.Score
		}
	}
	return sum, count, min, max
}

func minWithEarlyZeroReturn(m map[string]uint) uint {
	minimum := ^uint(0)
	for _, v := range m {
		minimum = min(minimum, v)
		if minimum == 0 {
			break
		}
	}
	return minimum
}

func setUnion(m map[string]Item) map[string]struct{} {
	set := make(map[string]struct{}, len(m))
	for k := range m {
		set[k] = struct{}{}
	}
	return set
}

func membershipWithBreak(m map[string]Item) bool {
	found := false
	for _, v := range m {
		if v.Active {
			found = true
			break
		}
	}
	return found
}

func countUntilLimit(m map[string]Item, limit int) int {
	count := 0
	for _, v := range m {
		if v.Active {
			count++
		}
		if count == limit {
			break
		}
	}
	return count
}

func deterministicBest(m map[string]Item) string {
	bestKey := ""
	bestScore := -1
	for k, v := range m {
		if v.Score > bestScore || (v.Score == bestScore && k < bestKey) {
			bestKey = k
			bestScore = v.Score
		}
	}
	return bestKey
}

func sortedSelection(m map[string]Item) (string, bool) {
	keys := slices.Sorted(maps.Keys(m))
	for _, k := range keys {
		if m[k].Active {
			return k, true
		}
	}
	return "", false
}

func nonMapRanges(items []Item, fixed [2]Item, text string, ch chan Item, n int) bool {
	for _, v := range items {
		if v.Active {
			return true
		}
	}
	for _, v := range fixed {
		if v.Active {
			return true
		}
	}
	for _, r := range text {
		if r == 'x' {
			return true
		}
	}
	for v := range ch {
		if v.Active {
			return true
		}
	}
	for i := range n {
		if i > 1 {
			return true
		}
	}
	return false
}
