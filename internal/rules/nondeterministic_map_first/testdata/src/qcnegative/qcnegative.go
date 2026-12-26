package qcnegative

import "errors"

type route struct {
	Name   string
	Status string
}

var errDenied = errors.New("denied")

func headerSingletonBreak(backends map[string]string) (chosen string) {
	if len(backends) == 1 {
		for _, chosen = range backends {
			break
		}
	}
	return
}

func headerSingletonNakedReturn(backends map[string]string) (chosen string) {
	if len(backends) == 1 {
		for _, chosen = range backends {
			if chosen != "" {
				return
			}
		}
	}
	return
}

func unchangedGuardedMap(m map[string]int) int {
	if len(m) == 1 {
		for _, v := range m {
			return v
		}
	}
	return 0
}

func singletonAfterSetup(m map[string]int) (int, bool) {
	if len(m) != 1 {
		return 0, false
	}
	present := true
	for _, v := range m {
		return v, present
	}
	return 0, false
}

func singletonInsideLoop(m map[string]int, enabled []bool) int {
	if len(m) == 1 {
		for _, active := range enabled {
			if !active {
				continue
			}
			for _, v := range m {
				return v
			}
		}
	}
	return 0
}

func singletonInsideSwitch(m map[string]int, active bool) int {
	if len(m) == 1 {
		switch active {
		case true:
			for _, v := range m {
				return v
			}
		}
	}
	return 0
}

func singletonBooleanAlias(m map[string]int) int {
	unique := len(m) == 1
	if unique {
		for _, v := range m {
			return v
		}
	}
	return 0
}

func sameSentinelBranches(states map[string]string) error {
	for _, state := range states {
		if state == "denied" {
			return errDenied
		}
		if state == "disabled" {
			return errDenied
		}
	}
	return nil
}

func singleMatchWithNilFallback(states map[string]string) error {
	for _, state := range states {
		if state == "denied" {
			return errDenied
		}
	}
	return nil
}

func invariantSingleKeyContinue(m map[string]int, wanted string) int {
	for key, v := range m {
		if key != wanted {
			continue
		}
		return v
	}
	return 0
}

func invariantSingleKeyAlias(m map[string]int, wanted string) int {
	for key, v := range m {
		id := key
		if id == wanted {
			return v
		}
	}
	return 0
}

func fullSum(m map[string]int) int {
	total := 0
	for _, v := range m {
		total += v
	}
	return total
}

func unsignedMinStoppedAtZero(m map[string]uint) uint {
	minimum := ^uint(0)
	for _, v := range m {
		minimum = min(minimum, v)
		if minimum == 0 {
			break
		}
	}
	return minimum
}

func parallelBoolAssignments(scores map[string]int) bool {
	for _, score := range scores {
		invalid, result := score < 0, true
		if invalid {
			return result
		}
	}
	return false
}

func namedMembershipBool(scores map[string]int) (found bool) {
	for _, score := range scores {
		found = score > 100
		if found {
			return
		}
	}
	return false
}

func membershipBoolReturn(states map[string]bool) bool {
	for _, invalid := range states {
		if invalid {
			return invalid
		}
	}
	return false
}

func namedResultOverwritten(scores map[string]int) (code int) {
	for _, score := range scores {
		if score < 0 {
			code = score
			code = -1
			return
		}
	}
	return 0
}

func unsignedZeroReturn(scores map[string]uint8) uint8 {
	minimum := uint8(255)
	for _, score := range scores {
		if score == 0 {
			return score
		}
		minimum = min(minimum, score)
	}
	return minimum
}

func normalizeInBlock(m map[string]int) bool {
	found := false
	for _, n := range m {
		if n != 0 {
			code := n * 2
			if code >= 0 {
				continue
			}
			found = true
			break
		}
	}
	return found
}

func resetBeforeBreak(m map[string]int) int {
	code := 0
	for _, n := range m {
		if n < 0 {
			code = n
			code = -1
			break
		}
	}
	return code
}

func returnOnlyLength(m map[string]int) int {
	for _, n := range m {
		if n < 0 {
			code := n + 1
			if code < 0 {
				break
			}
		}
	}
	return len(m)
}

func identicalReturnArms(m map[string]int) bool {
	for _, v := range m {
		if v < 0 {
			return true
		} else {
			return true
		}
	}
	return false
}

func discardedTemp(m map[string]int) bool {
	for _, v := range m {
		valid := v > 0
		_ = valid
		return true
	}
	return false
}

func collectAllEntries(m map[string]int) []int {
	var all []int
	for _, v := range m {
		all = append(all, v)
	}
	return all
}

func fullSetUnion(m map[string]bool) map[string]struct{} {
	out := make(map[string]struct{}, len(m))
	for key := range m {
		out[key] = struct{}{}
	}
	return out
}

func onlyBreakNestedSwitch(m map[string]int) int {
	count := 0
	for _, score := range m {
		switch {
		case score < 0:
			count++
			break
		}
	}
	return count
}

func clearWhenAnyReady(m map[string]bool) {
	for _, ready := range m {
		if ready {
			clear(m)
			break
		}
	}
}

func independentSiblingField(m map[string]string) string {
	out := struct {
		Name   string
		Status string
	}{Status: "known"}
	for _, v := range m {
		if v != "" {
			out.Name = v
			return out.Status
		}
	}
	return ""
}

func genericSliceRange[S ~[]int](s S) int {
	for _, score := range s {
		return score
	}
	return 0
}

func allWorkers(m map[string]bool) []string {
	var selected []string
	for worker, ready := range m {
		if ready {
			selected = append(selected, worker)
		}
	}
	return selected
}
