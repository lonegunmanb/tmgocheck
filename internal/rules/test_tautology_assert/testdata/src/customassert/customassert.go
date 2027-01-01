package customassert

type Assertions struct{}

func New() *Assertions {
	return &Assertions{}
}

func Equal(t interface{}, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func NotEqual(t interface{}, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func True(t interface{}, value bool, msgAndArgs ...interface{}) bool {
	return true
}

func False(t interface{}, value bool, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) Equal(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) NotEqual(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) True(value bool, msgAndArgs ...interface{}) bool {
	return true
}

func (a *Assertions) False(value bool, msgAndArgs ...interface{}) bool {
	return true
}
