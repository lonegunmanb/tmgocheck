package positive

import (
	"testing"
	tm "time"
)

func TestAliasedImportLongSleep(t *testing.T) {
	tm.Sleep(500 * tm.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}
