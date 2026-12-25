//line contracts.tmpl:1
package lined

import "testing"

func TestTemplateSkip(t *testing.T) {
	t.Skip("template skipped") // want `unconditional t\.Skip is the first substantive statement in test function TestTemplateSkip`
}
