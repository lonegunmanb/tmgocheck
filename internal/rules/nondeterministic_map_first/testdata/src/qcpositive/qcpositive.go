package qcpositive

import "errors"

type backendTarget struct {
	Backend string
}

type job struct {
	Active bool
	Ready  bool
}

type route struct {
	Name   string
	Status string
}

var (
	errDenied   = errors.New("denied")
	errDisabled = errors.New("disabled")
)

func headerNamedBreak(backends map[string]string) (chosen string) {
	for _, chosen = range backends { // want "map range "
		break
	}
	return
}

func headerNamedNakedReturn(backends map[string]string) (chosen string) {
	for _, chosen = range backends { // want "map range "
		if chosen != "" {
			return
		}
	}
	return
}

func headerFieldBreak(backends map[string]string, dst *backendTarget) {
	for _, dst.Backend = range backends { // want "map range "
		break
	}
}

func staleAfterInsertion(m map[string]int) int {
	if len(m) == 1 {
		m["fallback"] = 2
		for _, v := range m { // want "map range "
			return v
		}
	}
	return 0
}

func staleAfterCachedLength(m map[string]int, merge bool) int {
	n := len(m)
	if merge {
		m["fallback"] = 2
	}
	if n == 1 {
		for _, v := range m { // want "map range "
			return v
		}
	}
	return 0
}

func staleProviderCall(load func() map[string]int) int {
	if len(load()) == 1 {
		for _, v := range load() { // want "map range "
			return v
		}
	}
	return 0
}

func staleRebindInsideRange(m map[string]int) int {
	for _, v := range m { // want "map range "
		m = map[string]int{"fallback": 2}
		if len(m) == 1 {
			return v
		}
	}
	return 0
}

func twoEntryUnguarded(m map[string]int) int {
	for _, v := range m { // want "map range "
		return v
	}
	return 0
}

func competingErrors(states map[string]string) error {
	for _, state := range states { // want "map range "
		if state == "denied" {
			return errDenied
		}
		if state == "disabled" {
			return errDisabled
		}
	}
	return nil
}

func competingBooleans(states map[string]string) bool {
	for _, state := range states { // want "map range "
		if state == "blocked" {
			return false
		}
		if state == "allowed" {
			return true
		}
	}
	return false
}

func competingBreakValues(states map[string]string) bool {
	found := false
	for _, state := range states { // want "map range "
		if state == "blocked" {
			break
		}
		if state == "allowed" {
			found = true
			break
		}
	}
	return found
}

func twoKeySwitch(m map[string]int, primary, legacy string) int {
	for key, v := range m { // want "map range "
		switch key {
		case primary:
			return v
		case legacy:
			return v
		}
	}
	return 0
}

func twoKeyIfs(m map[string]int, primary, legacy string) int {
	for key, v := range m { // want "map range "
		if key == primary {
			return v
		}
		if key == legacy {
			return v
		}
	}
	return 0
}

func twoKeyFallthrough(m map[string]int, primary, legacy string) int {
	for key, v := range m { // want "map range "
		switch {
		case key == primary:
			fallthrough
		case key == legacy:
			return v
		}
	}
	return 0
}

func changingRankKey(m map[string]int, keys []string) int {
	i := 0
	for key, v := range m { // want "map range "
		if key == keys[i] {
			return v
		}
		i++
		if i == len(keys) {
			return 0
		}
	}
	return 0
}

func firstMatchSum(m map[string]int) int {
	total := 0
	for _, v := range m { // want "map range "
		if v >= 100 {
			total += v
			break
		}
	}
	return total
}

func firstMatchSumRewrite(m map[string]int) int {
	total := 0
	for _, v := range m { // want "map range "
		if v >= 100 {
			total = total + v
			break
		}
	}
	return total
}

func firstBelowCeiling(m map[string]int, ceiling int) int {
	for _, v := range m { // want "map range "
		if v < ceiling {
			ceiling = v
			break
		}
	}
	return ceiling
}

func firstMeasuredMax(m map[string]int, ceiling int) int {
	for _, v := range m { // want "map range "
		if v > 0 {
			ceiling = max(ceiling, v)
			break
		}
	}
	return ceiling
}

func signedMinStoppedAtZero(m map[string]int) int {
	minimum := 100
	found := false
	for _, v := range m { // want "map range "
		if !found || v < minimum {
			minimum = v
			found = true
		}
		if minimum == 0 {
			break
		}
	}
	return minimum
}

func firstBoolUnderExternalFlag(states map[string]bool, enabled bool) bool {
	for _, active := range states { // want "map range "
		if enabled {
			return active
		}
	}
	return false
}

func selectedScoreAfterBreak(m map[string]int) int {
	selected := 0
	for _, v := range m { // want "map range "
		if v > 0 {
			selected = v
			break
		}
	}
	return selected
}

func differingReturnArms(m map[string]int) bool {
	for _, v := range m { // want "map range "
		if v < 0 {
			return false
		}
		return true
	}
	return false
}

func directEntryDependentReturn(m map[string]int) bool {
	for _, v := range m { // want "map range "
		return v < 0
	}
	return false
}

func tupleThenBreak(m map[string]int) string {
	selected := ""
	for k, v := range m { // want "map range "
		if v > 0 {
			selected, _ = evaluate(k)
			break
		}
	}
	return selected
}

func evaluate(key string) (string, bool) { return key, true }

func ifInitThenBreak(m map[string]string) string {
	selected := ""
	for _, v := range m { // want "map range "
		if selected = v; selected != "" {
			break
		}
	}
	return selected
}

func typeSwitchReturn(m map[string]any) int {
	for _, v := range m { // want "map range "
		switch n := v.(type) {
		case int:
			return n
		}
	}
	return 0
}

func typeSwitchLabeledBreak(m map[string]any) int {
	selected := 0
choose:
	for _, v := range m { // want "map range "
		switch n := v.(type) {
		case int:
			selected = n
			break choose
		}
	}
	return selected
}

func firstNonemptyQueue(m map[string][]int) []int {
	var selected []int
	for _, v := range m { // want "map range "
		if len(v) > 0 {
			selected = v
			break
		}
	}
	return selected
}

func firstPositiveInArray(m map[string]int) [1]int {
	var selected [1]int
	for _, v := range m { // want "map range "
		if v > 0 {
			selected[0] = v
			break
		}
	}
	return selected
}

func chooseTierBackend(tiers []map[string]int) string {
	selected := ""
tiersLoop:
	for _, backends := range tiers {
		for name, health := range backends { // want "map range "
			if health > 0 {
				selected = name
				break tiersLoop
			}
		}
	}
	return selected
}

func chooseTierBackendExample() string {
	return chooseTierBackend([]map[string]int{{"a": 1, "b": 2}})
}

func deliverOne(m map[string]chan<- string, msg string) {
	for _, out := range m { // want "map range "
		if out != nil {
			out <- msg
			return
		}
	}
}

func expireOne(cache map[string]bool) {
	for k, expired := range cache { // want "map range "
		if expired {
			delete(cache, k)
			break
		}
	}
}

func saveOne(m map[string]string, history *[]string) {
	for _, name := range m { // want "map range "
		if name != "" {
			*history = append(*history, name)
			return
		}
	}
}

func activateOne(m map[string]*job) {
	for _, item := range m { // want "map range "
		if item.Ready {
			item.Active = true
			break
		}
	}
}

func selectedRoute(m map[string]string) route {
	var result route
	for _, v := range m { // want "map range "
		if v != "" {
			result.Name = v
			return result
		}
	}
	return result
}

func selectedRouteThroughPointer(m map[string]string) (result route) {
	out := &result
	for _, v := range m { // want "map range "
		if v != "" {
			out.Name = v
			return
		}
	}
	return
}

func selectedNameOfCopy(m map[string]string) string {
	var result route
	for _, v := range m { // want "map range "
		if v != "" {
			result.Name = v
			copied := result
			return copied.Name
		}
	}
	return ""
}

type keyValueStorage interface {
	~map[string]int | ~[]int
}

type keyedScores interface {
	keyValueStorage
	~map[string]int
}

func firstIntersectionScore[M keyedScores](m M) int {
	for _, score := range m { // want "map range "
		return score
	}
	return 0
}

func firstDirectConstraintScore[M ~map[string]int](m M) int {
	for _, score := range m { // want "map range "
		return score
	}
	return 0
}

func selectNestedGroup(groups map[string][]string) string {
	selected := ""
	for _, group := range groups { // want "map range "
		if len(group) != 0 {
			for _, backend := range group {
				if backend != "" {
					selected = backend
					break
				}
			}
			if selected != "" {
				break
			}
		}
	}
	return selected
}

func selectBeforeBoundary(statuses map[string]string) string {
	selected := ""
	for backend, status := range statuses { // want "map range "
		if status == "eligible" {
			selected = backend
			continue
		}
		if status == "boundary" {
			break
		}
	}
	return selected
}

func oneWorker(m map[string]bool) []string {
	var selected []string
	for worker, ready := range m { // want "map range "
		if ready {
			selected = append(selected, worker)
		}
		if len(selected) == 1 {
			break
		}
	}
	return selected
}
