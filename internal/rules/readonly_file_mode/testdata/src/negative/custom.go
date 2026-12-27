package negative

import (
	"io/fs"
	"os"
)

type customFile struct{}

func (customFile) Chmod(mode fs.FileMode) error { return nil }

func customChmod() {
	_ = customFile{}.Chmod(0o444)
}

func WriteFile(name string, data []byte, perm fs.FileMode) error { return nil }

func localWriteFile() {
	_ = WriteFile("a.txt", nil, 0o444)
}

type wrapper struct {
	*os.File
}

func embeddedSafe(f *os.File) {
	w := wrapper{File: f}
	_ = w.Chmod(0o644)
}
