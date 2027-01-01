package positive_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExternalTautology(t *testing.T) {
	assert.Equal(t, "same", "same") // want `tautological assertion: assert\.Equal compares identical compile-time constants`
}
