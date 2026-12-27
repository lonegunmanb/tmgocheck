package negative

import (
	"io/fs"
	"os"
)

const (
	allowedMode = 0o644
	zeroMode    = 0
)

func safeModes(data []byte) {
	_ = os.WriteFile("a.txt", data, 0o600)
	_ = os.WriteFile("b.txt", data, 0o644)
	_ = os.WriteFile("c.txt", data, 0o700)
	_ = os.WriteFile("d.txt", data, 0o755)
	_ = os.WriteFile("e.txt", data, 0o666)
	_ = os.WriteFile("f.txt", data, 0o664)
	_ = os.WriteFile("g.txt", data, 0o775)
	_ = os.WriteFile("h.txt", data, 0o777)
	_ = os.WriteFile("i.txt", data, 0o200)
	_ = os.WriteFile("j.txt", data, 0o222)
	_ = os.WriteFile("k.txt", data, 0o444|0o200)
	_ = os.WriteFile("l.txt", data, 0o400|0o200)
	_ = os.WriteFile("m.txt", data, 0o555|0o200)
	_ = os.WriteFile("n.txt", data, 0o500|0o200)
	_ = os.WriteFile("o.txt", data, fs.ModePerm)
	_ = os.WriteFile("p.txt", data, fs.ModeDir|0o755)
	_ = os.WriteFile("q.txt", data, 0)
	_ = os.WriteFile("r.txt", data, allowedMode)
	_ = os.WriteFile("s.txt", data, zeroMode)

	_ = os.Chmod("a.txt", 0o600)
	_ = os.Chmod("b.txt", 0o644)
	_ = os.Chmod("c.txt", 0o700)
	_ = os.Chmod("d.txt", 0o755)
	_ = os.Chmod("e.txt", 0)

	_, _ = os.OpenFile("a.txt", os.O_CREATE|os.O_WRONLY, 0o600)
	_, _ = os.OpenFile("b.txt", os.O_CREATE|os.O_WRONLY, 0o644)
	_, _ = os.OpenFile("c.txt", os.O_CREATE|os.O_RDWR, 0o700)
	_, _ = os.OpenFile("d.txt", os.O_CREATE|os.O_WRONLY, 0o755)
	_, _ = os.OpenFile("e.txt", os.O_RDONLY, 0)
	_, _ = os.OpenFile("f.txt", os.O_RDONLY|os.O_SYNC, 0)
	_, _ = os.OpenFile("g.txt", os.O_RDONLY, os.FileMode(0))
	_, _ = os.OpenFile("h.txt", os.O_RDONLY, 0o600)
}

func dynamicModes(data []byte, mode fs.FileMode) {
	_ = os.WriteFile("a.txt", data, mode)
	_ = os.Chmod("a.txt", mode)
	_, _ = os.OpenFile("a.txt", os.O_CREATE|os.O_WRONLY, mode)
	var f *os.File
	if f != nil {
		_ = f.Chmod(mode)
	}
	m := fs.FileMode(0o444)
	_ = os.WriteFile("b.txt", data, m)
}

func fileChmodSafe(f *os.File) {
	_ = f.Chmod(0o600)
	_ = f.Chmod(0o644)
	_ = f.Chmod(0o700)
	_ = f.Chmod(0o755)
	_ = f.Chmod(0)
}

func unrelatedCalls(data []byte) {
	_ = os.Mkdir("dir", 0o555)
	_ = os.MkdirAll("dir/sub", 0o500)
	_, _ = os.CreateTemp("", "fixture-*")
	_ = os.Remove("a.txt")
}
