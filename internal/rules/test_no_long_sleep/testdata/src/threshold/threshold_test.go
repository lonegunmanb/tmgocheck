package threshold

import (
	"testing"
	"time"
)

func TestUnderCustomThreshold(t *testing.T) {
	time.Sleep(99 * time.Millisecond)
}

func TestAtCustomThreshold(t *testing.T) {
	time.Sleep(100 * time.Millisecond) // want `time\.Sleep\(100ms\) is a long sleep in a test \(>= 100ms\)`
}

func TestAboveCustomThreshold(t *testing.T) {
	time.Sleep(250 * time.Millisecond) // want `time\.Sleep\(250ms\) is a long sleep in a test \(>= 100ms\)`
}

func TestSeconds(t *testing.T) {
	time.Sleep(time.Second) // want `time\.Sleep\(1s\) is a long sleep in a test \(>= 100ms\)`
}

func TestShort(t *testing.T) {
	time.Sleep(10 * time.Millisecond)
}

func TestNonConstant(t *testing.T) {
	d := 500 * time.Millisecond
	time.Sleep(d)
}

func TestHelper(t *testing.T) {
	doWork()
}
