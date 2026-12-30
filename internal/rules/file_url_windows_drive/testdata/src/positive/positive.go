package positive

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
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

func parsedURL(path string) (*url.URL, error) {
	return url.Parse("file://" + path) // want "file URL"
}

func maybeSlash(p string, ok bool) string {
	if ok {
		return "/" + p
	}
	return p
}

func fromUnnormalizedHelper(p string, ok bool) string {
	return "file://" + maybeSlash(p, ok) // want "file URL"
}

func unguardedOr(p string, allow func(string) bool) bool {
	return strings.HasPrefix(p, "/") || allow("file://"+p) // want "file URL"
}

func switchWithoutDefault(p string, absolute bool) string {
	switch absolute {
	case true:
		p = "/" + p
	}
	return "file://" + p // want "file URL"
}

func typeSwitchWithoutDefault(p string, hint any) string {
	switch hint.(type) {
	case bool:
		p = "/" + p
	}
	return "file://" + p // want "file URL"
}

func gotoMerge(p string, raw bool) string {
	if raw {
		goto build
	}
	p = "/" + p
build:
	return "file://" + p // want "file URL"
}

func gotoForward(p string) string {
	goto build
build:
	return "file://" + p // want "file URL"
}

func switchFallthrough(raw bool, next string) string {
	p := "/initial"
	switch raw {
	case true:
		p = next
		fallthrough
	default:
		return "file://" + p // want "file URL"
	}
}

func countedLoop(next string, emit func(string)) {
	p := "/initial"
	for i := 0; i < 2; i++ {
		emit("file://" + p) // want "file URL"
		p = next
	}
}

func rangeLoop(paths []string, emit func(string)) {
	p := "/initial"
	for _, next := range paths {
		emit("file://" + p) // want "file URL"
		p = next
	}
}

func loopExitGuard(p string) string {
	prefix := "/"
	for !strings.HasPrefix(p, prefix) {
		prefix = "C:"
	}
	return "file://" + p // want "file URL"
}

func overrideFromJSON(p string, override []byte) string {
	if !strings.HasPrefix(p, "/") {
		return ""
	}
	if err := json.Unmarshal(override, &p); err != nil {
		return ""
	}
	return "file://" + p // want "file URL"
}

func reevaluatedCall(next func() string) string {
	if !strings.HasPrefix(next(), "/") {
		return ""
	}
	return "file://" + next() // want "file URL"
}

func lazyClosure(p string, reload func(*string)) func() string {
	if !strings.HasPrefix(p, "/") {
		return nil
	}
	emit := func() string { return "file://" + p } // want "file URL"
	reload(&p)
	return emit
}

func joinAfterDotClean(p string) string {
	return "file://" + path.Join(".", p, "index.json") // want "file URL"
}

func joinAfterParentClean(p string) string {
	return "file://" + path.Join("cache", "..", p) // want "file URL"
}

func joinAfterEmptyLeadingDrive() string {
	return "file://" + path.Join("", "C:/cache") // want "file URL"
}

func reassignedClosureCapture(p, override string) func() string {
	if !strings.HasPrefix(p, "/") {
		return nil
	}
	build := func() string { return "file://" + p } // want "file URL"
	p = override
	return build
}

type cacheLocation int

var cacheLocations = [...]string{"/tmp/cache", "C:/cache"}

func (p cacheLocation) String() string { return cacheLocations[p] }

func formattedStringer(p cacheLocation) string {
	return fmt.Sprintf("file://%s", p) // want "file URL"
}

type cacheAlias string

func (cacheAlias) String() string { return "C:/cache" }

func formattedAliasStringer() string {
	return fmt.Sprintf("file://%s", cacheAlias("/default")) // want "file URL"
}

func formattedByteArray(path [8]byte) string {
	return fmt.Sprintf("file://%s", path) // want "file URL"
}

func formattedUnknownEllipsis(p string) string {
	return fmt.Sprintf("file://%s", []any{p}...) // want "file URL"
}

func shadowedSliceGuard(p, override string) string {
	if strings.HasPrefix(p[:], "/") {
		p := override
		return "file://" + p[:] // want "file URL"
	}
	return ""
}
