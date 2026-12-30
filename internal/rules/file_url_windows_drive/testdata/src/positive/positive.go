package positive

import (
	"fmt"
	"path/filepath"
	"strings"
)

func fromSlash(dir string) string {
	return "file://" + filepath.ToSlash(dir) // want "file URL"
}

func fromVariable(path string) string {
	return "file://" + path // want "file URL"
}

func fromConstantPrefix(dir string) string {
	const filePrefix = "file:" + "//"
	return filePrefix + dir // want "file URL"
}

func proxyEnvironment(dir string) string {
	return "GOPROXY=file://" + filepath.ToSlash(dir) // want "file URL"
}

func fromJoinedPath(dir, name string) string {
	path := filepath.Join(dir, name)
	return "file://" + path // want "file URL"
}

func slashGuardWithFallback(p string) string {
	if strings.HasPrefix(p, "/") {
		return "file://" + p
	}
	return "file://" + filepath.ToSlash(p) // want "file URL"
}

func formatted(path string) string {
	return fmt.Sprintf("file://%s", path) // want "file URL"
}

func formattedChildPath(dir, name string) string {
	return fmt.Sprintf("file://%s/%s", dir, name) // want "file URL"
}

func formattedFromSlash(dir string) string {
	return fmt.Sprintf("file://%s", filepath.ToSlash(dir)) // want "file URL"
}

func throughHelper(path string) string {
	return makeFileURL(path)
}

func makeFileURL(path string) string {
	return "file://" + path // want "file URL"
}
