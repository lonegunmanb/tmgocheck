package benchmark

import "testing"

func BenchmarkGoroutineLoop(b *testing.B) {
	for i := 0; i < 100; i++ {
		go work()
	}
}

func BenchmarkRangeLoop(b *testing.B) {
	for range 100 {
		go work()
	}
}

func BenchmarkConstLoop(b *testing.B) {
	const rounds = 100
	for i := 0; i < rounds; i++ {
		go work()
	}
}

func FuzzGoroutineLoop(f *testing.F) {
	f.Add(0)
	f.Fuzz(func(t *testing.T, n int) {
		for i := 0; i < 100; i++ {
			go work()
		}
	})
}

func FuzzDirectLoop(f *testing.F) {
	for i := 0; i < 100; i++ {
		go work()
	}
}

func ExampleGoroutineLoop() {
	for i := 0; i < 100; i++ {
		go work()
	}
}
