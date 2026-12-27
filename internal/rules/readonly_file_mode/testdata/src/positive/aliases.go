package positive

import o "os"

func aliasedViolations() {
	_ = o.WriteFile("a.txt", nil, 0o444)                        // want `read-only file mode 0o444 passed to os\.WriteFile`
	_ = o.Chmod("a.txt", 0o400)                                 // want `read-only file mode 0o400 passed to os\.Chmod`
	_, _ = o.OpenFile("a.txt", o.O_CREATE|o.O_WRONLY, 0o555)    // want `read-only file mode 0o555 passed to os\.OpenFile`
}
