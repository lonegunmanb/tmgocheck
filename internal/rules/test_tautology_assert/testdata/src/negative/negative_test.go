package negative

import (
	"testing"

	"customassert"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type tableCase struct {
	name string
	want string
	got  string
}

func TestDifferentConstants(t *testing.T) {
	assert.Equal(t, "left", "right")
	assert.Equal(t, 1, 2)
	assert.Equal(t, 1, int64(1))
	assert.NotEqual(t, "left", "right")
	assert.True(t, false)
	assert.False(t, true)
	require.Equal(t, "left", "right")
	require.True(t, false)
	require.False(t, true)
}

func TestTableDriven(t *testing.T) {
	cases := []tableCase{{name: "ok", want: "same", got: "same"}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.got)
			require.Equal(t, tc.want, tc.got)
			assertions := assert.New(t)
			assertions.Equal(tc.want, tc.got)
		})
	}
}

func TestFunctionCallsAndSelectors(t *testing.T) {
	assert.Equal(t, next(), next())
	assert.NotEqual(t, next(), next())
	assert.True(t, nextBool())
	assert.False(t, nextBool())
	assert.True(t, next() == next())
	require.Equal(t, next(), next())

	values := []string{"same", "same"}
	assert.Equal(t, values[0], values[1])
	item := struct{ want, got string }{"same", "same"}
	assert.Equal(t, item.want, item.got)
}

func TestDifferentIdentifiers(t *testing.T) {
	left, right := "same", "same"
	assert.Equal(t, left, right)
	assert.True(t, left == "same")
}

func TestNonTestifyPackages(t *testing.T) {
	customassert.Equal(t, "same", "same")
	customassert.NotEqual(t, "same", "same")
	customassert.True(t, true)
	customassert.False(t, false)
	assertions := customassert.New()
	assertions.Equal("same", "same")
	assertions.True(true)
}

type wrappedAssertions struct {
	*assert.Assertions
}

func TestEmbeddedAssertionsWrapper(t *testing.T) {
	wrapped := wrappedAssertions{Assertions: assert.New(t)}
	wrapped.Equal("same", "same")
	wrapped.True(true)
}
