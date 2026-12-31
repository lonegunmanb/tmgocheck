// Command tmgocheck-whole checks a Go module for unwritten production fields.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/lonegunmanb/tmgocheck/internal/whole"
)

func main() {
	os.Exit(RunCLI(os.Args[1:], os.Stdout, os.Stderr))
}

// RunCLI runs the command without exiting the process. It returns 0 for a clean
// module or help request, 1 when findings are reported or the module cannot be
// checked, and 2 for command usage errors.
func RunCLI(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tmgocheck-whole", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var excludes stringList
	fs.Var(&excludes, "exclude", "package path, module-relative path ('.', './...'), or glob to exclude (repeatable)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 {
		_, _ = fmt.Fprintln(stderr, "usage: tmgocheck-whole [-exclude package] [module-dir]")
		return 2
	}
	dir := "."
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	findings, err := whole.Check(context.Background(), dir, excludes)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	for _, finding := range findings {
		_, _ = fmt.Fprintf(stdout, "%s: %s.%s (read at %s)\n", finding.Decl, finding.Type, finding.Field, finding.SampleRead)
	}
	if len(findings) > 0 {
		return 1
	}
	return 0
}

type stringList []string

func (s *stringList) String() string { return fmt.Sprint([]string(*s)) }
func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}
