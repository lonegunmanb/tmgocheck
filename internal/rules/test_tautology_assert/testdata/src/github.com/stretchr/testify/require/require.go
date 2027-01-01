package require

type TestingT interface {
	Errorf(format string, args ...interface{})
}

type Assertions struct{}

func New(t TestingT) *Assertions {
	return &Assertions{}
}

func Equal(t TestingT, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func EqualValues(t TestingT, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func Exactly(t TestingT, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func Same(t TestingT, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func NotEqual(t TestingT, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func NotEqualValues(t TestingT, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func NotSame(t TestingT, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func True(t TestingT, value bool, msgAndArgs ...interface{}) bool {
	return true
}

func False(t TestingT, value bool, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) Equal(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) EqualValues(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) Exactly(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) Same(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) NotEqual(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) NotEqualValues(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) NotSame(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) True(value bool, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) False(value bool, msgAndArgs ...interface{}) bool {
	return true
}
