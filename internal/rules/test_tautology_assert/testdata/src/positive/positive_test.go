package positive

import (
	"testing"

	"fixturevar"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const localConst = "same"

func TestPackageLevelConstants(t *testing.T) {
	assert.Equal(t, "same", "same")          // want `tautological assertion: assert\.Equal compares identical compile-time constants`
	assert.Equal(t, 42, 42)                  // want `tautological assertion: assert\.Equal compares identical compile-time constants`
	assert.Equal(t, true, true)              // want `tautological assertion: assert\.Equal compares identical compile-time constants`
	assert.EqualValues(t, "same", "same")    // want `tautological assertion: assert\.EqualValues compares identical compile-time constants`
	assert.Exactly(t, 42, 42)                // want `tautological assertion: assert\.Exactly compares identical compile-time constants`
	assert.Same(t, "same", "same")           // want `tautological assertion: assert\.Same compares identical compile-time constants`
	assert.NotEqual(t, 42, 42)               // want `tautological assertion: assert\.NotEqual compares identical compile-time constants`
	assert.NotEqualValues(t, "same", "same") // want `tautological assertion: assert\.NotEqualValues compares identical compile-time constants`
	assert.NotSame(t, 42, 42)                // want `tautological assertion: assert\.NotSame compares identical compile-time constants`
	assert.Equal(t, "sa"+"me", "same")       // want `tautological assertion: assert\.Equal compares identical compile-time constants`
	assert.Equal(t, int64(42), int64(42))    // want `tautological assertion: assert\.Equal compares identical compile-time constants`
	assert.Equal(t, 42, int(42))             // want `tautological assertion: assert\.Equal compares identical compile-time constants`
	assert.Equal(t, localConst, "same")      // want `tautological assertion: assert\.Equal compares identical compile-time constants`
}

func TestSameIdentifiers(t *testing.T) {
	value := "stable"
	assert.Equal(t, value, value)                       // want `tautological assertion: assert\.Equal compares the same identifier`
	assert.EqualValues(t, packageValue, packageValue)   // want `tautological assertion: assert\.EqualValues compares the same identifier`
	assert.NotEqual(t, packageValue, packageValue)      // want `tautological assertion: assert\.NotEqual compares the same identifier`
	assert.Equal(t, fixturevar.Value, fixturevar.Value) // want `tautological assertion: assert\.Equal compares the same identifier`
	const local = 42
	assert.Equal(t, local, local) // want `tautological assertion: assert\.Equal compares identical compile-time constants`
}

func TestBooleanConstants(t *testing.T) {
	assert.True(t, true)          // want `tautological assertion: assert\.True asserts a compile-time constant true`
	assert.True(t, 1 == 1)        // want `tautological assertion: assert\.True asserts a compile-time constant true`
	assert.True(t, packageBool)   // want `tautological assertion: assert\.True asserts a compile-time constant true`
	assert.False(t, false)        // want `tautological assertion: assert\.False asserts a compile-time constant false`
	assert.False(t, 1 == 2)       // want `tautological assertion: assert\.False asserts a compile-time constant false`
	assert.False(t, !packageBool) // want `tautological assertion: assert\.False asserts a compile-time constant false`
}

func TestRequirePackageLevel(t *testing.T) {
	require.Equal(t, "same", "same") // want `tautological assertion: require\.Equal compares identical compile-time constants`
	require.NotEqual(t, 42, 42)      // want `tautological assertion: require\.NotEqual compares identical compile-time constants`
	value := "stable"
	require.Equal(t, value, value) // want `tautological assertion: require\.Equal compares the same identifier`
	require.True(t, true)          // want `tautological assertion: require\.True asserts a compile-time constant true`
	require.False(t, false)        // want `tautological assertion: require\.False asserts a compile-time constant false`
}

func TestAssertionMethods(t *testing.T) {
	value := "stable"
	assertions := assert.New(t)
	assertions.Equal("same", "same")          // want `tautological assertion: assert\.Assertions\.Equal compares identical compile-time constants`
	assertions.EqualValues("same", "same")    // want `tautological assertion: assert\.Assertions\.EqualValues compares identical compile-time constants`
	assertions.Exactly(42, 42)                // want `tautological assertion: assert\.Assertions\.Exactly compares identical compile-time constants`
	assertions.Same("same", "same")           // want `tautological assertion: assert\.Assertions\.Same compares identical compile-time constants`
	assertions.NotEqual(42, 42)               // want `tautological assertion: assert\.Assertions\.NotEqual compares identical compile-time constants`
	assertions.NotEqualValues("same", "same") // want `tautological assertion: assert\.Assertions\.NotEqualValues compares identical compile-time constants`
	assertions.NotSame(42, 42)                // want `tautological assertion: assert\.Assertions\.NotSame compares identical compile-time constants`
	assertions.Equal(value, value)            // want `tautological assertion: assert\.Assertions\.Equal compares the same identifier`
	assertions.True(true)                     // want `tautological assertion: assert\.Assertions\.True asserts a compile-time constant true`
	assertions.False(false)                   // want `tautological assertion: assert\.Assertions\.False asserts a compile-time constant false`
	assert.New(t).Equal("same", "same")       // want `tautological assertion: assert\.Assertions\.Equal compares identical compile-time constants`

	var valueAssertions assert.Assertions
	valueAssertions.Equal("same", "same") // want `tautological assertion: assert\.Assertions\.Equal compares identical compile-time constants`

	required := require.New(t)
	required.Equal("same", "same") // want `tautological assertion: require\.Assertions\.Equal compares identical compile-time constants`
	required.NotEqual(42, 42)      // want `tautological assertion: require\.Assertions\.NotEqual compares identical compile-time constants`
	required.Equal(value, value)   // want `tautological assertion: require\.Assertions\.Equal compares the same identifier`
	required.True(true)            // want `tautological assertion: require\.Assertions\.True asserts a compile-time constant true`
	required.False(false)          // want `tautological assertion: require\.Assertions\.False asserts a compile-time constant false`
}
