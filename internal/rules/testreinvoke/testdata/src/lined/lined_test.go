//line contracts.tmpl:1
package lined

import "testing"

func TestTemplate(t *testing.T) {}

func TestSetup(t *testing.T) {
	TestTemplate(t) // want `re-invoking top-level test function TestTemplate`
}
