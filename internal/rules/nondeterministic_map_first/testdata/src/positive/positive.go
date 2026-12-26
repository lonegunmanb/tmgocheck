package positive

import "errors"

type Item struct {
	ID     string
	Group  string
	Active bool
	Score  int
}

type IntMap map[string]int

type AliasMap = map[string]Item

type genericMap[K comparable, V any] map[K]V

var errMissing = errors.New("missing")

func arbitraryPair(m map[string]Item) (string, Item) {
	for k, v := range m { // want "map range returns or breaks on the first iteration"
		return k, v
	}
	return "", Item{}
}

func arbitraryValue(m map[string]int) int {
	for _, v := range m { // want "map range returns or breaks on the first iteration"
		return v
	}
	return 0
}

func arbitraryKey(m map[string]int) string {
	for k := range m { // want "map range returns or breaks on the first iteration"
		return k
	}
	return ""
}

func namedMap(m IntMap) int {
	for _, v := range m { // want "map range returns or breaks on the first iteration"
		return v
	}
	return 0
}

func aliasMap(m AliasMap) Item {
	for _, v := range m { // want "map range returns or breaks on the first iteration"
		return v
	}
	return Item{}
}

func genericMapRange[M ~map[string]int](m M) int {
	for _, v := range m { // want "map range returns or breaks on the first iteration"
		return v
	}
	return 0
}

func genericConstraints[K comparable, V any, M ~map[K]V](m M) V {
	var zero V
	for _, v := range m { // want "map range returns or breaks on the first iteration"
		return v
	}
	return zero
}

func assignmentThenReturn(m map[string]int) int {
	result := 0
	for _, v := range m { // want "map range returns or breaks on the first iteration"
		result = v
		return result
	}
	return result
}

func assignmentThenBreak(m map[string]int) int {
	result := 0
	for _, v := range m { // want "map range returns or breaks on the first iteration"
		result = v
		break
	}
	return result
}

func callThenReturn(m map[string]Item) {
	for _, v := range m { // want "map range returns or breaks on the first iteration"
		consume(v)
		return
	}
}

func bothBranchesReturn(m map[string]Item) bool {
	for _, v := range m { // want "map range returns or breaks on the first iteration"
		if v.Active {
			return true
		} else {
			return false
		}
	}
	return false
}

func derivedBooleanReturn(m map[string]int, want string) bool {
	for k := range m { // want "map range returns or breaks on the first iteration"
		return k == want
	}
	return false
}

func firstActive(m map[string]Item) (string, Item, bool) {
	for k, v := range m { // want "map range conditionally selects"
		if v.Active {
			return k, v, true
		}
	}
	return "", Item{}, false
}

func firstByGroup(m map[string]Item, group string) string {
	result := ""
	for k, v := range m { // want "map range conditionally selects"
		if v.Group == group {
			result = v.ID
			_ = k
			break
		}
	}
	return result
}

func derivedScalarReturn(m map[string]Item, group string) int {
	for _, v := range m { // want "map range conditionally selects"
		if v.Group == group {
			return len(v.ID)
		}
	}
	return 0
}

func firstErrorValue(m map[string]error) error {
	for _, v := range m { // want "map range conditionally selects"
		if v != nil {
			return v
		}
	}
	return nil
}

func keyOneOf(m map[string]int, first, second string) int {
	for k, v := range m { // want "map range conditionally selects"
		if k == first || k == second {
			return v
		}
	}
	return 0
}

func namedResultReturn(m map[string]int, minimum int) (selected int) {
	for _, v := range m { // want "map range conditionally selects"
		if v > minimum {
			selected = v
			return
		}
	}
	return selected
}

func pointerValue(m map[string]*Item) *Item {
	for _, v := range m { // want "map range conditionally selects"
		if v != nil {
			return v
		}
	}
	return nil
}

func nestedSwitch(m map[string]Item) string {
	for k, v := range m { // want "map range conditionally selects"
		switch {
		case v.Active:
			return k
		}
	}
	return ""
}

func labeledBreak(m map[string]int) int {
	result := 0
outer:
	for k, v := range m { // want "map range conditionally selects"
		_ = k
		if v > 0 {
			result = v
			break outer
		}
	}
	return result
}

func excludeOneKey(m map[string]int, skipped string) int {
	for k, v := range m { // want "map range conditionally selects"
		if k != skipped {
			return v
		}
	}
	return 0
}

func singletonKeyDoesNotCoverElse(m map[string]Item, key string) (Item, bool) {
	for k, v := range m { // want "map range returns or breaks on the first iteration"
		if k == key {
			return v, true
		} else {
			return v, true
		}
	}
	return Item{}, false
}

func singletonKeyElseConditional(m map[string]Item, key string) (Item, bool) {
	for k, v := range m { // want "map range conditionally selects"
		if k == key {
			continue
		} else if v.Active {
			return v, true
		}
	}
	return Item{}, false
}

func transformThenBreak(m map[string]int) string {
	selected := ""
	for k, v := range m { // want "map range conditionally selects"
		if v%2 == 0 {
			selected = format(k, v)
			break
		}
	}
	return selected
}

func assignmentBeforeConditionalBreak(m map[string]int) int {
	selected := 0
	for _, v := range m { // want "map range conditionally selects"
		selected = v
		if v > 10 {
			break
		}
	}
	return selected
}

type selection struct {
	Value int
}

func fieldSelection(m map[string]int) int {
	state := selection{}
	for _, v := range m { // want "map range conditionally selects"
		if v > 0 {
			state.Value = v
			return state.Value
		}
	}
	return 0
}

func mutateValueThenReturn(m map[string]*Item) {
	for _, v := range m { // want "map range returns or breaks on the first iteration"
		v.Active = false
		return
	}
}

func wrongLengthGuard(m map[string]int, other map[string]int) int {
	if len(other) == 1 {
		for _, v := range m { // want "map range returns or breaks on the first iteration"
			return v
		}
	}
	return 0
}

func consume(Item)              {}
func format(string, int) string { return "" }
