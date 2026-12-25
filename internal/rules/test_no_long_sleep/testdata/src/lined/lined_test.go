//line contracts.tmpl:1
package lined

import (
	"testing"
	"time"
)

func TestTemplateSleep(t *testing.T) {
	time.Sleep(500 * time.Millisecond) // want `time\.Sleep\(500ms\) is a long sleep in a test \(>= 250ms\)`
}
