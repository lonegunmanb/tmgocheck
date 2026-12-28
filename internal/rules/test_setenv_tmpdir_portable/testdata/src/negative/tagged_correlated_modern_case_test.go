//go:build (linux || integration) && (unix || !integration)

package negative

import "testing"

func TestTaggedCorrelatedModern(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
}
