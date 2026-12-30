// Package analysistest has the same package name and import path suffix as the real package.
package analysistest

type Testing interface {
	Errorf(format string, args ...any)
}

func Run(t Testing, dir string, analyzer any, patterns ...string) {}

func RunWithSuggestedFixes(t Testing, dir string, analyzer any, patterns ...string) {}
