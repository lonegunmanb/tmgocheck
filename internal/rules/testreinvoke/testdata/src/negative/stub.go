package negative

import "testing"

type Builder struct{}

func TestHelper(t *testing.T, cfg Builder) {}

func TestBuilder() *Builder { return nil }

func TestContract(t *testing.T) {}
