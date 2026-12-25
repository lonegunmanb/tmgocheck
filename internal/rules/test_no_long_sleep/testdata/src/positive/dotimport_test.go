package positive

import (
	"testing"
	. "time"
)

func TestDotImportLongSleep(t *testing.T) {
	Sleep(500 * Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}
