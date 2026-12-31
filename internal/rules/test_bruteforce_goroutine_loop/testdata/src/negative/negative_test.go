package negative

import "testing"

func TestSmallLessThan(t *testing.T) {
	for i := 0; i < 19; i++ {
		go work()
	}
}

func TestSmallLessOrEqual(t *testing.T) {
	for i := 0; i <= 18; i++ {
		go work()
	}
}

func TestSmallOffsetLessThan(t *testing.T) {
	for i := 10; i < 29; i++ {
		go work()
	}
}

func TestSmallPositiveStep(t *testing.T) {
	for i := 0; i < 38; i += 2 {
		go work()
	}
}

func TestSmallConst(t *testing.T) {
	const rounds = 19
	for i := 0; i < rounds; i++ {
		go work()
	}
}

func TestSmallRange(t *testing.T) {
	for range 19 {
		go work()
	}
}

func TestSmallRangeConst(t *testing.T) {
	const rounds = 10
	for range rounds {
		go work()
	}
}

func TestSmallDescending(t *testing.T) {
	for i := 19; i > 0; i-- {
		go work()
	}
}

func TestSmallDescendingUnreachable(t *testing.T) {
	for i := 10; i > 20; i-- {
		go work()
	}
}

func TestNoGoLargeLoop(t *testing.T) {
	for i := 0; i < 1000; i++ {
		work()
	}
}

func TestNoGoLargeRange(t *testing.T) {
	for range 1000 {
		work()
	}
}

func TestGoroutineOutsideLoop(t *testing.T) {
	go work()
	for i := 0; i < 1000; i++ {
		work()
	}
	go work()
}

func TestGoroutineInSmallLoopOnly(t *testing.T) {
	for i := 0; i < 1000; i++ {
		work()
	}
	for j := 0; j < 3; j++ {
		go work()
	}
}

func TestDynamicBound(t *testing.T) {
	n := len(items)
	for i := 0; i < n; i++ {
		go work()
	}
}

func TestOutsideInitUnsupported(t *testing.T) {
	i := 10
	for ; i < 100; i++ {
		go work()
	}
}

func TestDynamicStepUnsupported(t *testing.T) {
	step := len(items)
	for i := 0; i < 100; i += step {
		go work()
	}
}

func TestDynamicRange(t *testing.T) {
	for range items {
		go work()
	}
}

func TestRangeString(t *testing.T) {
	for range "hello" {
		go work()
	}
}

func TestInfiniteLoop(t *testing.T) {
	for {
		go work()
		break
	}
}

func TestSmallNestedLoops(t *testing.T) {
	for i := 0; i < 10; i++ {
		for j := 0; j < 10; j++ {
			go work()
		}
	}
}

func TestClosureSmallLoop(t *testing.T) {
	run := func() {
		for i := 0; i < 10; i++ {
			go work()
		}
	}
	run()
}

func TestSubtestSmallLoop(t *testing.T) {
	t.Run("sub", func(t *testing.T) {
		for i := 0; i < 10; i++ {
			go work()
		}
	})
}

func Testlowercase(t *testing.T) {
	for i := 0; i < 100; i++ {
		go work()
	}
}

type suite struct{}

func (s *suite) TestMethod(t *testing.T) {
	for i := 0; i < 100; i++ {
		go work()
	}
}

func TestMain(m *testing.M) {
	for i := 0; i < 100; i++ {
		go work()
	}
}
