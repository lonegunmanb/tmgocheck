package positive_test

import (
	"testing"

	at "golang.org/x/tools/go/analysis/analysistest"
)

func TestAliasInExternalTest(t *testing.T) {
	for _, pattern := range []string{"one", "two"} {
		at.Run(t, "testdata", nil, pattern) // want `analysistest`
	}
}
