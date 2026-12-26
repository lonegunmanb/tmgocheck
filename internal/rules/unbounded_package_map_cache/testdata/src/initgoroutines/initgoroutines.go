package initgoroutines

type tally map[string]int

var counts = tally{} // want `unbounded package-level map cache counts`

var initOnly = tally{}

var argumentInit = tally{}

var updates = make(chan string)

func Record(key string) {
	updates <- key
}

func (t tally) consume() {
	for key := range updates {
		t[key]++
	}
}

func (t tally) add(key string) {
	t[key]++
}

func keyFor(t tally) string {
	t.add("argument")
	return "argument"
}

func launchWithKey(string) {}

func init() {
	consume := counts.consume
	go consume()

	register := initOnly.add
	register("https")

	go launchWithKey(keyFor(argumentInit))
}
