//go:build windows || linux

package positive

import "os"

func taggedWindowsOrLinux() {
	_ = os.WriteFile("a.txt", nil, 0o444) // want `read-only file mode 0o444 passed to os\.WriteFile`
}
