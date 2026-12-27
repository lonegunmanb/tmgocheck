//go:build !darwin

package positive

import "os"

func taggedNotDarwin() {
	_, _ = os.OpenFile("a.txt", os.O_CREATE|os.O_WRONLY, 0o555) // want `read-only file mode 0o555 passed to os\.OpenFile`
}
