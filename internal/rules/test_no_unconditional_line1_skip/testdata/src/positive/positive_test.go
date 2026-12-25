package positive

import "testing"

func TestSkip(t *testing.T) {
	t.Skip("not implemented") // want `unconditional t\.Skip is the first substantive statement in test function TestSkip`
}

func TestSkipf(t *testing.T) {
	t.Skipf("not implemented: %s", "feature") // want `unconditional t\.Skipf is the first substantive statement in test function TestSkipf`
}

func TestSkipNow(t *testing.T) {
	t.SkipNow() // want `unconditional t\.SkipNow is the first substantive statement in test function TestSkipNow`
}

func TestRenamedReceiver(tb *testing.T) {
	tb.Skip("not implemented") // want `unconditional tb\.Skip is the first substantive statement in test function TestRenamedReceiver`
}

func TestCommentBeforeSkip(t *testing.T) {
	// TODO(github.com/lonegunmanb/tmgocheck#17): implement
	t.Skip("PENDING_IMPL") // want `unconditional t\.Skip is the first substantive statement in test function TestCommentBeforeSkip`
}

func TestLeadingParallelThenSkip(t *testing.T) {
	t.Parallel()
	t.Skip("blocked") // want `unconditional t\.Skip is the first substantive statement in test function TestLeadingParallelThenSkip`
}

func TestLeadingHelperThenSkipf(t *testing.T) {
	t.Helper()
	t.Skipf("blocked: %d", 1) // want `unconditional t\.Skipf is the first substantive statement in test function TestLeadingHelperThenSkipf`
}

func TestLeadingParallelAndHelperThenSkipNow(t *testing.T) {
	t.Parallel()
	t.Helper()
	t.SkipNow() // want `unconditional t\.SkipNow is the first substantive statement in test function TestLeadingParallelAndHelperThenSkipNow`
}

func TestParenthesizedSkip(t *testing.T) {
	(t.Skip)("blocked") // want `unconditional t\.Skip is the first substantive statement in test function TestParenthesizedSkip`
}

func TestSubtestSkip(t *testing.T) {
	doWork()
	t.Run("skip", func(t *testing.T) {
		t.Skip("subtest not implemented") // want `unconditional t\.Skip is the first substantive statement in t\.Run subtest`
	})
	t.Run("renamed", func(sub *testing.T) {
		sub.SkipNow() // want `unconditional sub\.SkipNow is the first substantive statement in t\.Run subtest`
	})
	t.Run("parallel-then-skip", func(sub *testing.T) {
		sub.Parallel()
		sub.Helper()
		sub.Skipf("blocked: %s", "x") // want `unconditional sub\.Skipf is the first substantive statement in t\.Run subtest`
	})
	t.Run("parenthesized", func(t *testing.T) {
		(t.SkipNow)() // want `unconditional t\.SkipNow is the first substantive statement in t\.Run subtest`
	})
}

func TestTableDrivenSubtestSkip(t *testing.T) {
	cases := []string{"a", "b"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			t.Skip("case pending") // want `unconditional t\.Skip is the first substantive statement in t\.Run subtest`
		})
	}
}

func TestNestedSubtestSkip(t *testing.T) {
	t.Run("outer", func(t *testing.T) {
		t.Run("inner", func(t *testing.T) {
			t.Skip("inner pending") // want `unconditional t\.Skip is the first substantive statement in t\.Run subtest`
		})
	})
}

func TestSubtestWithDifferentClosureReceiver(t *testing.T) {
	t.Run("outer", func(t *testing.T) {
		t.Helper()
		runSub(t)
	})
}

func runSub(t *testing.T) {
	t.Run("nested", func(tt *testing.T) {
		tt.Skipf("pending: %s", "nested") // want `unconditional tt\.Skipf is the first substantive statement in t\.Run subtest`
	})
}
