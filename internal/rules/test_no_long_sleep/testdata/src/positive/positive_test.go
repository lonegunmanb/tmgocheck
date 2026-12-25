package positive

import (
	"testing"
	"time"
)

type waitDuration = time.Duration

func TestLongMilliseconds(t *testing.T) {
	time.Sleep(500 * time.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestLongSeconds(t *testing.T) {
	time.Sleep(2 * time.Second) // want `time\.Sleep\(2s\) is a long sleep in a test \(>= 250ms\)`
}

func TestExactThreshold(t *testing.T) {
	time.Sleep(250 * time.Millisecond) // want `time\.Sleep\(250ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestNanosecondsExactThreshold(t *testing.T) {
	time.Sleep(250000000) // want `time\.Sleep\(250ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestTimeSecond(t *testing.T) {
	time.Sleep(time.Second) // want `time\.Sleep\(1s\) is a long sleep in a test \(>= 250ms\)`
}

func TestLocalConst(t *testing.T) {
	const wait = 300 * time.Millisecond
	time.Sleep(wait) // want `time\.Sleep\(300ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestPackageConst(t *testing.T) {
	time.Sleep(packageWait) // want `time\.Sleep\(750ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestConstantExpression(t *testing.T) {
	time.Sleep(1*time.Second + 500*time.Millisecond) // want `time\.Sleep\(1\.5s\) is a long sleep in a test \(>= 250ms\)`
}

func TestDurationConversion(t *testing.T) {
	time.Sleep(time.Duration(500) * time.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestFloatConversion(t *testing.T) {
	time.Sleep(time.Duration(0.5 * float64(time.Second))) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestAliasDurationConversion(t *testing.T) {
	time.Sleep(waitDuration(500 * time.Millisecond)) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestParenthesizedCall(t *testing.T) {
	(time.Sleep)(500 * time.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestUnaryPlus(t *testing.T) {
	time.Sleep(+500 * time.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestDivisionExpression(t *testing.T) {
	time.Sleep(time.Second / 4) // want `time\.Sleep\(250ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestMicrosecondProduct(t *testing.T) {
	time.Sleep(1000 * 250 * time.Microsecond) // want `time\.Sleep\(250ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestSubtest(t *testing.T) {
	t.Run("sub", func(t *testing.T) {
		time.Sleep(500 * time.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
	})
}

func TestGoroutine(t *testing.T) {
	go func() {
		time.Sleep(500 * time.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
	}()
}

func TestDeferred(t *testing.T) {
	defer time.Sleep(500 * time.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestLoop(t *testing.T) {
	for i := 0; i < 1; i++ {
		time.Sleep(500 * time.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
	}
}

func TestMultipleCalls(t *testing.T) {
	time.Sleep(300 * time.Millisecond) // want `time\.Sleep\(300ms\) is a long sleep in a test \(>= 250ms\)`
	time.Sleep(400 * time.Millisecond) // want `time\.Sleep\(400ms\) is a long sleep in a test \(>= 250ms\)`
}

func TestHelperFunction(t *testing.T) {
	doWork()
	waitLong()
}

func waitLong() {
	time.Sleep(500 * time.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}
