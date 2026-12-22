// Package rules owns the analyzer registry used by every tmgocheck entry point.
package rules

import (
	"fmt"
	"slices"

	"github.com/lonegunmanb/tmgocheck/internal/rules/defercancelctx"
	"github.com/lonegunmanb/tmgocheck/internal/rules/dtoomitempty"
	"github.com/lonegunmanb/tmgocheck/internal/rules/putvaluefield"
	"github.com/lonegunmanb/tmgocheck/internal/rules/testportability"
	"github.com/lonegunmanb/tmgocheck/internal/rules/urlqueryerr"
	"golang.org/x/tools/go/analysis"
)

// registered is deliberately explicit so each new rule is visible in review.
// Add analyzers from internal/rules/<rule> here in alphabetical order.
var registered = []*analysis.Analyzer{
	defercancelctx.Analyzer,
	dtoomitempty.Analyzer,
	putvaluefield.Analyzer,
	testportability.Analyzer,
	urlqueryerr.Analyzer,
}

// Analyzers validates and returns a copy of the registered analyzer list.
func Analyzers() ([]*analysis.Analyzer, error) {
	if err := analysis.Validate(registered); err != nil {
		return nil, fmt.Errorf("validate analyzer registry: %w", err)
	}

	return slices.Clone(registered), nil
}
