package positive

import (
	"io/fs"
	"os"
)

const (
	readOnlyMode  = 0o444
	ownerReadOnly = fs.FileMode(0o400)
	groupReadOnly = os.FileMode(0o440)
	worldReadOnly = 0o444
)

func writeFileViolations(data []byte) {
	_ = os.WriteFile("a.txt", data, 0o444)                   // want `read-only file mode 0o444 passed to os\.WriteFile`
	_ = os.WriteFile("b.txt", data, 0o400)                   // want `read-only file mode 0o400 passed to os\.WriteFile`
	_ = os.WriteFile("c.txt", data, 0o555)                   // want `read-only file mode 0o555 passed to os\.WriteFile`
	_ = os.WriteFile("d.txt", data, 0o500)                   // want `read-only file mode 0o500 passed to os\.WriteFile`
	_ = os.WriteFile("e.txt", data, readOnlyMode)            // want `read-only file mode 0o444 passed to os\.WriteFile`
	_ = os.WriteFile("f.txt", data, ownerReadOnly)           // want `read-only file mode 0o400 passed to os\.WriteFile`
	_ = os.WriteFile("g.txt", data, groupReadOnly)           // want `read-only file mode 0o440 passed to os\.WriteFile`
	_ = os.WriteFile("h.txt", data, worldReadOnly)           // want `read-only file mode 0o444 passed to os\.WriteFile`
	_ = os.WriteFile("i.txt", data, fs.FileMode(0o444))      // want `read-only file mode 0o444 passed to os\.WriteFile`
	_ = os.WriteFile("j.txt", data, os.FileMode(0o400))      // want `read-only file mode 0o400 passed to os\.WriteFile`
	_ = os.WriteFile("k.txt", data, 0o444|0o000)             // want `read-only file mode 0o444 passed to os\.WriteFile`
	_ = os.WriteFile("l.txt", data, 0o666&^0o222)            // want `read-only file mode 0o444 passed to os\.WriteFile`
	_ = os.WriteFile("m.txt", data, 0o755&^0o200)            // want `read-only file mode 0o555 passed to os\.WriteFile`
	_ = os.WriteFile("n.txt", data, 0o700&^0o200)            // want `read-only file mode 0o500 passed to os\.WriteFile`
	_ = os.WriteFile("o.txt", data, 0o644&^0o200)            // want `read-only file mode 0o444 passed to os\.WriteFile`
	_ = os.WriteFile("p.txt", data, 0o600&^0o200)            // want `read-only file mode 0o400 passed to os\.WriteFile`
	_ = os.WriteFile("q.txt", data, fs.ModeDir|0o555)        // want `read-only file mode 0o555 passed to os\.WriteFile`
}

func chmodViolations() {
	_ = os.Chmod("a.txt", 0o444) // want `read-only file mode 0o444 passed to os\.Chmod`
	_ = os.Chmod("b.txt", 0o400) // want `read-only file mode 0o400 passed to os\.Chmod`
	_ = os.Chmod("c.txt", 0o555) // want `read-only file mode 0o555 passed to os\.Chmod`
	_ = os.Chmod("d.txt", 0o500) // want `read-only file mode 0o500 passed to os\.Chmod`
}

func openFileViolations() {
	_, _ = os.OpenFile("a.txt", os.O_CREATE|os.O_WRONLY, 0o444)             // want `read-only file mode 0o444 passed to os\.OpenFile`
	_, _ = os.OpenFile("b.txt", os.O_CREATE|os.O_RDWR, 0o400)              // want `read-only file mode 0o400 passed to os\.OpenFile`
	_, _ = os.OpenFile("c.txt", os.O_WRONLY, 0o555)                        // want `read-only file mode 0o555 passed to os\.OpenFile`
	_, _ = os.OpenFile("d.txt", os.O_RDONLY, 0o500)                        // want `read-only file mode 0o500 passed to os\.OpenFile`
	_, _ = os.OpenFile("e.txt", os.O_CREATE|os.O_WRONLY, readOnlyMode)     // want `read-only file mode 0o444 passed to os\.OpenFile`
	_, _ = os.OpenFile("f.txt", os.O_CREATE|os.O_WRONLY, fs.FileMode(0o400)) // want `read-only file mode 0o400 passed to os\.OpenFile`
}

func fileChmodViolations(f *os.File) {
	_ = f.Chmod(0o444)               // want `read-only file mode 0o444 passed to \(\*os\.File\)\.Chmod`
	_ = f.Chmod(0o400)               // want `read-only file mode 0o400 passed to \(\*os\.File\)\.Chmod`
	_ = f.Chmod(0o555)               // want `read-only file mode 0o555 passed to \(\*os\.File\)\.Chmod`
	_ = f.Chmod(0o500)               // want `read-only file mode 0o500 passed to \(\*os\.File\)\.Chmod`
	_ = (*os.File).Chmod(f, 0o444)   // want `read-only file mode 0o444 passed to \(\*os\.File\)\.Chmod`
}

type embeddedFile struct {
	*os.File
}

func embeddedChmodViolation(f *os.File) {
	w := embeddedFile{File: f}
	_ = w.Chmod(0o444) // want `read-only file mode 0o444 passed to \(\*os\.File\)\.Chmod`
}
