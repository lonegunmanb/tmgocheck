package nontest

import "time"

func WaitLong() {
	time.Sleep(2 * time.Second)
}

func waitLongToo() {
	const wait = 500 * time.Millisecond
	time.Sleep(wait)
}
