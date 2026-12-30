package negative

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

type localRunner struct{}

func (localRunner) Run(t *testing.T, dir string, analyzer any, patterns ...string) {}

func TestShadowedImportDoesNotCount(t *testing.T) {
	analysistest.Run(t, "testdata", nil, "one")
	analysistest.RunWithSuggestedFixes(t, "testdata", nil, "two")

	analysistest := localRunner{}
	analysistest.Run(t, "testdata", nil, "three")
	for _, pattern := range []string{"one", "two"} {
		analysistest.Run(t, "testdata", nil, pattern)
	}
}
