package main

import (
	"fmt"
	"os"

	"github.com/lonegunmanb/tmgocheck/internal/rules"
	"golang.org/x/tools/go/analysis/multichecker"
)

func main() {
	if err := run(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	analyzers, err := rules.Analyzers()
	if err != nil {
		return err
	}

	multichecker.Main(analyzers...)

	return nil
}
