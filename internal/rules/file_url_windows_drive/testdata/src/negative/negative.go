package negative

import (
	"fmt"
	"net/url"
	"path"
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

func rejectedDriveHost() {
	_, _ = url.Parse("file://C:/integration-fixtures")
}

func slashNormalize(p string) string {
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

func helperConcat(p string) string {
	return "file://" + slashNormalize(p)
}

func helperSprintf(p string) string {
	return fmt.Sprintf("file://%s", slashNormalize(p))
}

func nestedFormatRooted(p string) string {
	return "file://" + fmt.Sprintf("/%s", p)
}

func conditionalAnd(p string, allow func(string) bool) bool {
	return strings.HasPrefix(p, "/") && allow("file://"+p)
}

func conditionalOrNegated(p string, allow func(string) bool) bool {
	return !strings.HasPrefix(p, "/") || allow("file://"+p)
}

func expressionlessSwitch(p string) string {
	switch {
	case strings.HasPrefix(p, "/"):
		return "file://" + p
	}
	return ""
}

func switchWithDefault(p string, absolute bool) string {
	switch absolute {
	case true:
		p = "/" + p
	default:
		p = "/" + p
	}
	return "file://" + p
}

func loopGuarded(p string, emit func(string)) {
	for strings.HasPrefix(p, "/") {
		emit("file://" + p)
	}
}

func unmutatedLocalGuard(p string) string {
	if !strings.HasPrefix(p, "/") {
		return ""
	}
	q := p
	return "file://" + q
}

func joinRooted(p string) string {
	return "file://" + path.Join("/cache", p)
}

func joinAfterEmptyLeadingRooted() string {
	return "file://" + path.Join("", "/tmp/cache")
}

func stableClosureCapture(p string) func() string {
	if !strings.HasPrefix(p, "/") {
		return nil
	}
	return func() string { return "file://" + p }
}

type plainAlias string

const plainAliasSlash plainAlias = "/default"

func formattedPlainLiteral() string {
	return fmt.Sprintf("file://%s", "/literal/path")
}

func formattedAliasConstant() string {
	return fmt.Sprintf("file://%s", plainAliasSlash)
}

func switchTerminating(p string, enabled bool) string {
	switch enabled {
	case true:
		p = "/" + p
	default:
		return ""
	}
	return "file://" + p
}

func typeSwitchTerminating(p string, hint any) string {
	switch hint.(type) {
	case bool:
		p = "/" + p
	default:
		return ""
	}
	return "file://" + p
}

func selectTerminating(p string, enabled <-chan struct{}) string {
	select {
	case <-enabled:
		p = "/" + p
	default:
		return ""
	}
	return "file://" + p
}

func formattedKnownEllipsis() string {
	return fmt.Sprintf("file://%s", []any{"/default"}...)
}

func guardedSlice(p string, n int) string {
	if strings.HasPrefix(p[n:], "/") {
		return "file://" + p[n:]
	}
	return ""
}
