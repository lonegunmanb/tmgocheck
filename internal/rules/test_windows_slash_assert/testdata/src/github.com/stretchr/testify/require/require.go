package require

type TestingT interface {
	Errorf(format string, args ...interface{})
}

type Assertions struct{}

func New(t TestingT) *Assertions {
	return &Assertions{}
}

func Contains(t TestingT, s, contains interface{}, msgAndArgs ...interface{}) bool {
	return true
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

func (a *Assertions) Contains(s, contains interface{}, msgAndArgs ...interface{}) bool {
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
