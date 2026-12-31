// Package whole provides the whole-module unwritten production field checker.
package whole

import "context"

// Finding describes a production struct field that is read but never written.
type Finding struct {
	Rule       string
	Type       string
	Field      string
	Decl       string
	SampleRead string
}

// Check inspects a module rooted at dir and returns unwritten production fields.
// The implementation is intentionally a stub until the checker is implemented.
func Check(ctx context.Context, dir string, excludes []string) ([]Finding, error) {
	return nil, nil
}
