package nontest

import "testing"

func work() {}

func TestBruteForce(t *testing.T) {
	for i := 0; i < 100; i++ {
		go work()
	}
}

func helper() {
	for range 100 {
		go work()
	}
}
