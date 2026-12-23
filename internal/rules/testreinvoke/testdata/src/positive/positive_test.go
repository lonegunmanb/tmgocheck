package positive

import "testing"

func TestFoo(t *testing.T) {}

func Test(t *testing.T) {}

func Test_foo(t *testing.T) {}

func TestReinvokeDirect(t *testing.T) {
	TestFoo(t) // want `re-invoking top-level test function TestFoo; go test already runs it independently, so extract the shared test body into an unexported helper such as runFoo\(t \*testing\.T\)`
}

func TestReinvokeSubtest(t *testing.T) {
	t.Run("nested", TestFoo) // want `re-invoking top-level test function TestFoo`
}

func TestReinvokeTableDriven(t *testing.T) {
	cases := []struct {
		name string
		fn   func(*testing.T)
	}{
		{"foo", TestFoo}, // want `re-invoking top-level test function TestFoo`
	}
	for _, tc := range cases {
		t.Run(tc.name, tc.fn)
	}
}

func TestReinvokeValues(t *testing.T) {
	cases := map[string]func(*testing.T){
		"foo": TestFoo, // want `re-invoking top-level test function TestFoo`
	}
	for name, run := range cases {
		t.Run(name, run)
	}

	var run func(*testing.T) = TestFoo // want `re-invoking top-level test function TestFoo`
	run(t)

	slice := []func(*testing.T){TestFoo} // want `re-invoking top-level test function TestFoo`
	for _, fn := range slice {
		fn(t)
	}
}

func invokeSubtest(t *testing.T, fn func(*testing.T)) {
	t.Run("arg", fn)
}

func TestReinvokeArgument(t *testing.T) {
	invokeSubtest(t, TestFoo) // want `re-invoking top-level test function TestFoo`
}

func TestReinvokeBareName(t *testing.T) {
	Test(t) // want `re-invoking top-level test function Test; go test already runs it independently, so extract the shared test body into an unexported helper such as runTest\(t \*testing\.T\)`
}

func TestReinvokeUnderscoreName(t *testing.T) {
	Test_foo(t) // want `re-invoking top-level test function Test_foo; go test already runs it independently, so extract the shared test body into an unexported helper such as run_foo\(t \*testing\.T\)`
}

func invokeReinvokeHelper(t *testing.T) {
	TestFoo(t) // want `re-invoking top-level test function TestFoo`
}

func TestReinvokeFromClosure(t *testing.T) {
	fn := func(t *testing.T) {
		TestFoo(t) // want `re-invoking top-level test function TestFoo`
	}
	fn(t)
}

func TestReinvokeFromOtherTestFile(t *testing.T) {
	TestFromOtherTestFile(t) // want `re-invoking top-level test function TestFromOtherTestFile`
}
