package negative

import (
	"testing"

	"otherpkg"
)

type Suite struct{}

func (s *Suite) TestFoo(t *testing.T) {}

func TestFoo(t *testing.T) {}

func Testfoo(t *testing.T) {}

func testFoo(t *testing.T) {}

func runFoo(t *testing.T) {}

func TestMain(m *testing.M) {}

func BenchmarkFoo(b *testing.B) {}

func FuzzFoo(f *testing.F) {}

func ExampleFoo() {}

var packageLevelReference = TestFoo

func TestNegativeReferences(t *testing.T) {
	t.Run("unexported", testFoo)
	t.Run("helper", runFoo)
	testFoo(t)
	runFoo(t)
	t.Run("invalid-suffix", Testfoo)
	Testfoo(t)
	TestHelper(t, Builder{})
	_ = TestBuilder()
	TestContract(t)
	t.Run("ordinary-declaration", TestContract)
	TestMain(nil)
	_ = BenchmarkFoo
	_ = FuzzFoo
	ExampleFoo()
	t.Run("imported", otherpkg.TestFoo)
	otherpkg.TestFoo(t)
	(&Suite{}).TestFoo(t)
}

func TestNegativeShadowedLocal(t *testing.T) {
	TestFoo := func(t *testing.T) {}
	TestFoo(t)

	t.Run("shadowed", TestFoo)
}

func TestNegativeShadowedParameter(t *testing.T) {
	helper(t, func(t *testing.T) {})
}

func helper(t *testing.T, TestFoo func(*testing.T)) {
	TestFoo(t)
}
