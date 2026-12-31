package positive

import "testing"

const packageRounds = 100

func TestLiteralLessThan(t *testing.T) {
	for i := 0; i < 100; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 100 iterations`
		go work()
	}
}

func TestLiteralExactThreshold(t *testing.T) {
	for i := 0; i < 20; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 20 iterations`
		go work()
	}
}

func TestLessOrEqualThreshold(t *testing.T) {
	for i := 0; i <= 20; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 21 iterations`
		go work()
	}
}

func TestLessOrEqualIterationThreshold(t *testing.T) {
	for i := 0; i <= 19; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 20 iterations`
		go work()
	}
}

func TestOffsetLoopThreshold(t *testing.T) {
	for i := 10; i < 30; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 20 iterations`
		go work()
	}
}

func TestOffsetConstThreshold(t *testing.T) {
	const start, end = 10, 30
	for i := start; i < end; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 20 iterations`
		go work()
	}
}

func TestPositiveStepThreshold(t *testing.T) {
	for i := 0; i < 60; i += 2 { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 30 iterations`
		go work()
	}
}

func TestDescendingInclusiveStep(t *testing.T) {
	for i := 60; i >= 0; i -= 2 { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 31 iterations`
		go work()
	}
}

func TestNotEqualStepThreshold(t *testing.T) {
	for i := 0; i != 60; i += 2 { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 30 iterations`
		go work()
	}
}

func TestRangeLiteral(t *testing.T) {
	for range 50 { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 50 iterations`
		go work()
	}
}

func TestRangeExactThreshold(t *testing.T) {
	for range 20 { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 20 iterations`
		go work()
	}
}

func TestRangeConst(t *testing.T) {
	const rounds = 64
	for range rounds { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 64 iterations`
		go work()
	}
}

func TestRangeIdentWithVar(t *testing.T) {
	const rounds = 32
	for i := range rounds { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 32 iterations`
		go func() {
			_ = i
			work()
		}()
	}
}

func TestConstIdent(t *testing.T) {
	const rounds = 64
	for i := 0; i < rounds; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 64 iterations`
		go func() { work() }()
	}
}

func TestPackageConst(t *testing.T) {
	for i := 0; i < packageRounds; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 100 iterations`
		go work()
	}
}

func TestConstantExpression(t *testing.T) {
	for i := 0; i < 5*4; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 20 iterations`
		go work()
	}
}

func TestRangeConstantExpression(t *testing.T) {
	for range 5 * 8 { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 40 iterations`
		go work()
	}
}

func TestLenOfArray(t *testing.T) {
	var arr [32]int
	for i := 0; i < len(arr); i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 32 iterations`
		go work()
	}
}

func TestGoInsideIf(t *testing.T) {
	for i := 0; i < 30; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 30 iterations`
		if i%2 == 0 {
			go work()
		}
	}
}

func TestGoInClosure(t *testing.T) {
	run := func() {
		for i := 0; i < 30; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 30 iterations`
			go work()
		}
	}
	run()
}

func TestGoInSubtest(t *testing.T) {
	t.Run("sub", func(t *testing.T) {
		for i := 0; i < 30; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 30 iterations`
			go work()
		}
	})
}

func TestGoInNestedFunctionLiteral(t *testing.T) {
	for i := 0; i < 30; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 30 iterations`
		func() {
			go work()
		}()
	}
}

func TestGoInGoroutineClosure(t *testing.T) {
	for i := 0; i < 25; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 25 iterations`
		go func() {
			for j := 0; j < 3; j++ {
				work()
			}
		}()
	}
}

func TestGoInInnerSmallLoop(t *testing.T) {
	for i := 0; i < 30; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 30 iterations`
		for j := 0; j < 3; j++ {
			go work()
		}
	}
}

func TestReversedComparison(t *testing.T) {
	for i := 0; 100 > i; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 100 iterations`
		go work()
	}
}

func TestDescendingLoop(t *testing.T) {
	for i := 100; i > 0; i-- { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 100 iterations`
		go work()
	}
}

func TestDescendingLoopConst(t *testing.T) {
	const rounds = 64
	for i := rounds; i >= 0; i-- { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 65 iterations`
		go work()
	}
}

func TestNotEqualCondition(t *testing.T) {
	for i := 0; i != 50; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 50 iterations`
		go work()
	}
}

func TestDescendingNotEqualCondition(t *testing.T) {
	for i := 50; i != 0; i-- { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 50 iterations`
		go work()
	}
}

func TestParenthesizedBound(t *testing.T) {
	for i := 0; i < (100); i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 100 iterations`
		go work()
	}
}

func TestRenamedReceiver(tb *testing.T) {
	for i := 0; i < 30; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 30 iterations`
		go work()
	}
}

func Test(t *testing.T) {
	for i := 0; i < 20; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 20 iterations`
		go work()
	}
}
