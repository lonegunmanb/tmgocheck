//go:build linux || windows

package positive

import "os"

func taggedLinuxOrWindows() {
	_ = os.Chmod("a.txt", 0o400) // want `read-only file mode 0o400 passed to os\.Chmod`
}
