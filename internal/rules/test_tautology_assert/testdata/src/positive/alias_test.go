package positive

import (
	"testing"

	testifyassert "github.com/stretchr/testify/assert"
)

func TestAliasedAssertPackage(t *testing.T) {
	testifyassert.Equal(t, "same", "same") // want `tautological assertion: assert\.Equal compares identical compile-time constants`
}
