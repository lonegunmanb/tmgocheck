package testfile

func clamped(n int) []byte {
	return make([]byte, min(n, 10))
}
