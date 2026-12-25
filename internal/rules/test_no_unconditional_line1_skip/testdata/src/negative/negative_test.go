package negative

import (
	"os"
	"runtime"
	"testing"
)

func TestShort(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping in short mode")
	}
}

func TestShortAfterParallel(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("skipping in short mode")
	}
}

func TestGOOS(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows is unsupported")
	}
}

func TestEnv(t *testing.T) {
	if os.Getenv("INTEGRATION") == "" {
		t.Skip("integration tests disabled")
	}
}

func TestPendingImplAfterSetup(t *testing.T) {
	cfg := setup()
	_ = cfg
	t.Skip("PENDING_IMPL: feature not implemented")
}

func TestPendingImplAfterFixture(t *testing.T) {
	trigger()
	t.Skip("PENDING_IMPL: trigger is not available")
}

func TestSkipAfterWork(t *testing.T) {
	doWork()
	t.Skip("only skip after work")
}

func TestSkipInGoroutine(t *testing.T) {
	go func() {
		t.Skip("inside goroutine")
	}()
}

func TestSkipDeferred(t *testing.T) {
	defer t.Skip("deferred")
	doWork()
}

func TestSkipInSwitch(t *testing.T) {
	switch {
	case os.Getenv("CI") == "":
		t.Skip("not in CI")
	}
}

func TestSkipInElse(t *testing.T) {
	if hasEnv() {
		doWork()
	} else {
		t.Skip("no env")
	}
}

func TestSubtestGated(t *testing.T) {
	t.Run("gated", func(t *testing.T) {
		if testing.Short() {
			t.Skip("short mode")
		}
	})
}

func TestSubtestPendingImplAfterSetup(t *testing.T) {
	t.Run("pending", func(t *testing.T) {
		setup()
		t.Skip("PENDING_IMPL: fixture not ready")
	})
}

func TestSubtestSkipInGoroutine(t *testing.T) {
	t.Run("goroutine", func(t *testing.T) {
		go func() {
			t.Skip("inside goroutine")
		}()
	})
}

func TestLeadingParallelOnly(t *testing.T) {
	t.Parallel()
	doWork()
}

func TestLeadingHelperOnly(t *testing.T) {
	t.Helper()
	doWork()
}

func TestLeadingParallelAndHelperOnly(t *testing.T) {
	t.Parallel()
	t.Helper()
	doWork()
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}

func helper(t *testing.T) {
	t.Skip("helper is not a test function")
}

func BenchmarkSkip(b *testing.B) {
	b.Skip("benchmarks are not inspected")
}

func FuzzSkip(f *testing.F) {
	f.Skip("fuzz tests are not inspected")
}

func TestHelperNotATest(t *testing.T) {
	// Every statement after the first substantive one is allowed.
	doWork()
	t.Skip("after work")
}

func TestCustomRunHelper(t *testing.T) {
	runner := customRunner{}
	runner.Run("custom", func(t *testing.T) {
		t.Skip("custom Run is not testing.T.Run")
	})
}

func TestNonTestingSkipReceiver(t *testing.T) {
	doWork()
	var custom customRunner
	custom.Skip("custom method")
}

type customRunner struct{}

func (customRunner) Run(string, func(*testing.T)) {}

func (customRunner) Skip(string) {}
