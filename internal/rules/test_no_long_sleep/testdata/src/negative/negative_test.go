package negative

import (
	"os"
	"testing"
	"time"
)

func TestShortMilliseconds(t *testing.T) {
	time.Sleep(10 * time.Millisecond)
}

func TestShortFifty(t *testing.T) {
	time.Sleep(50 * time.Millisecond)
}

func TestJustUnderThreshold(t *testing.T) {
	time.Sleep(249 * time.Millisecond)
}

func TestNanosecondsJustUnderThreshold(t *testing.T) {
	time.Sleep(249999999)
}

func TestZero(t *testing.T) {
	time.Sleep(0)
}

func TestNegative(t *testing.T) {
	time.Sleep(-1 * time.Second)
}

func TestMicroseconds(t *testing.T) {
	time.Sleep(999 * time.Microsecond)
}

func TestMicrosecondProductUnderThreshold(t *testing.T) {
	time.Sleep(999 * 250 * time.Microsecond)
}

func TestUntypedNanoseconds(t *testing.T) {
	time.Sleep(500)
}

func TestShortConstantExpression(t *testing.T) {
	time.Sleep(100*time.Millisecond + 50*time.Millisecond)
}

func TestShortDivision(t *testing.T) {
	time.Sleep(time.Second / 5)
}

func TestShortConst(t *testing.T) {
	const wait = 100 * time.Millisecond
	time.Sleep(wait)
}

func TestShortFloatConversion(t *testing.T) {
	time.Sleep(time.Duration(0.1 * float64(time.Second)))
}

func TestNonConstantVariable(t *testing.T) {
	d := 500 * time.Millisecond
	time.Sleep(d)
}

func TestNonConstantPackageVariable(t *testing.T) {
	time.Sleep(packageSleep)
}

func TestNonConstantParameter(t *testing.T) {
	sleepFor(500 * time.Millisecond)
}

func sleepFor(d time.Duration) {
	time.Sleep(d)
}

func TestNonConstantComputed(t *testing.T) {
	time.Sleep(time.Duration(len(os.Args)) * time.Second)
}

func TestCustomSleepMethod(t *testing.T) {
	var clock fakeClock
	clock.Sleep(500 * time.Millisecond)
}

func TestShadowedTime(t *testing.T) {
	time := fakeClock{}
	time.Sleep(500000000)
}

func TestOtherFunction(t *testing.T) {
	mySleep(500 * time.Millisecond)
}

type fakeClock struct{}

func (fakeClock) Sleep(time.Duration) {}

func mySleep(time.Duration) {}

var packageSleep = 500 * time.Millisecond
