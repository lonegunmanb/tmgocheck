package negative

import (
	"io/fs"
	"testing"
)

func checkNarrowingPermissionConversion(t *testing.T, info fs.FileInfo) {
	if uint8(info.Mode().Perm()) != 0o100 {
		t.Fatal("low 8 bits")
	}
	if int8(info.Mode().Perm()) != 0o100 {
		t.Fatal("narrow signed")
	}
}
