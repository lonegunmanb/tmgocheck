package nontest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIgnoredOutsideTestFile(t *testing.T) {
	assert.Equal(t, "same", "same")
	assert.True(t, true)
	require.Equal(t, 42, 42)
	require.False(t, false)
}
