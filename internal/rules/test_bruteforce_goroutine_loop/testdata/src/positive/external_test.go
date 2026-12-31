package positive_test

import "testing"

func TestExternalBruteForce(t *testing.T) {
	for i := 0; i < 30; i++ { // want `brute-force goroutine loop: loop spawns goroutines over compile-time constant 30 iterations`
		go func() {}()
	}
}
