// +build !windows

package negative

import "os"

func taggedLegacyNotWindows() {
	_ = os.WriteFile("a.txt", nil, 0o444)
	_ = os.Chmod("a.txt", 0o400)
	_, _ = os.OpenFile("a.txt", os.O_CREATE|os.O_WRONLY, 0o555)
}
