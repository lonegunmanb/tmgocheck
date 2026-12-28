//go:build (linux || integration) && (unix || !integration)
// +build linux integration
// +build unix !integration

package negative

import "testing"

func TestTaggedCorrelatedLegacy(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
