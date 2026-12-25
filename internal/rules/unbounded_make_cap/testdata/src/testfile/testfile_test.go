package testfile

import "testing"

func TestUnbounded(t *testing.T) {
	_ = unbounded(10)
	t.Log("ok")
}

func unbounded(n int) []byte {
	return make([]byte, n)
}
