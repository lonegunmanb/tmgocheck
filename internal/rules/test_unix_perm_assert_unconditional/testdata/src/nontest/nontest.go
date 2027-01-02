package nontest

import (
	"os"

	"github.com/stretchr/testify/assert"
)

func CheckMode() {
	info, err := os.Stat("data.txt")
	if err != nil {
		return
	}
	if info.Mode().Perm() != 0o600 {
		return
	}
	assert.Equal(nil, 0o700, info.Mode().Perm())
}
