// +build !windows
package positive

import "os"

func taggedAttachedLegacy() {
	_ = os.WriteFile("a.txt", nil, 0o444) // want `read-only file mode 0o444 passed to os\.WriteFile`
}
