package positive

import . "os"

func dotImportViolations() {
	_ = WriteFile("a.txt", nil, 0o444)                     // want `read-only file mode 0o444 passed to os\.WriteFile`
	_ = Chmod("a.txt", 0o400)                              // want `read-only file mode 0o400 passed to os\.Chmod`
	_, _ = OpenFile("a.txt", O_CREATE|O_WRONLY, 0o555)    // want `read-only file mode 0o555 passed to os\.OpenFile`
}
