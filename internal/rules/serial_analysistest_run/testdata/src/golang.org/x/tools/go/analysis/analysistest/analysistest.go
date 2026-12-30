// Package analysistest is a minimal stand-in at the real import path for GOPATH fixtures.
package analysistest

type Testing interface {
	Errorf(format string, args ...any)
}

type Result struct{}

func TestData() string { return "testdata" }

func Run(t Testing, dir string, analyzer any, patterns ...string) []*Result { return nil }

func RunWithSuggestedFixes(t Testing, dir string, analyzer any, patterns ...string) []*Result {
	return nil
}
