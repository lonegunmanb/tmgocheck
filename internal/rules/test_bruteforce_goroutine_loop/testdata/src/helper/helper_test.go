package helper

import "testing"

func bruteForceHelper() {
	for i := 0; i < 100; i++ {
		go work()
	}
}

func helperWithT(t *testing.T) {
	for range 100 {
		go work()
	}
}

func TestUsesHelper(t *testing.T) {
	bruteForceHelper()
	helperWithT(t)
	for i := 0; i < 10; i++ {
		go work()
	}
}
