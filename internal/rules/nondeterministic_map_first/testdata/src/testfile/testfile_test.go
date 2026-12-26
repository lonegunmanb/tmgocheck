package testfile

func firstInTestFile(m map[string]int) int {
	for _, v := range m {
		return v
	}
	return 0
}
