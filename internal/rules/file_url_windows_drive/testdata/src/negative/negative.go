package negative

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

func explicitSlashPrefix(path string) string {
	return "file:///" + path
}

func literalAbsolutePath() string {
	return "file://" + "/literal/path"
}

func constantShareURL() string {
	const share = "fileserver/share/report.txt"
	return "file://" + share
}

func formattedSlashPrefix(path string) string {
	return fmt.Sprintf("file:///%s", path)
}

func formattedLiteralAbsolutePath() string {
	return fmt.Sprintf("file://%s", "/literal/path")
}

func urlPathValue(path string) string {
	u := url.URL{Scheme: "file", Path: path}
	return u.String()
}

func urlPathLiteral(path string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}

func guardedByLeadingSlash(path string) string {
	if !strings.HasPrefix(path, "/") {
		return ""
	}
	return "file://" + path
}

func guardedByLeadingSlashInBranch(path string) string {
	if strings.HasPrefix(path, "/") {
		return fmt.Sprintf("file://%s", path)
	}
	return ""
}
