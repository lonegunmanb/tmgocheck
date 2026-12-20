# Contributing

Rules are added through focused pull requests. English is the default
documentation language; keep the Chinese README synchronized with it.

## Proposal

Before implementing a rule, demonstrate the recurring review failure it prevents
and confirm that an existing golangci-lint rule does not already cover it. Explain
why the check is project-specific to sofa, r42, erya, or their shared software
factory.

## Rule layout

Create one package per rule:

```text
internal/rules/<rule>/
├── <rule>.go
├── <rule>_test.go
└── testdata/
    └── src/
        └── <fixture>/
            └── fixture.go
```

Use a lower-case, stable analyzer name. Export a single conventional analyzer:

```go
var Analyzer = &analysis.Analyzer{
    Name: "example",
    Doc:  "example detects ...",
    Run:  run,
}
```

The analyzer must:

- use the `go/analysis` API;
- report only actionable diagnostics;
- avoid panics, process exits, global side effects, and AST mutation;
- minimize false positives;
- include positive and negative `analysistest` cases;
- avoid duplicated functionality already provided by established linters.

If a rule requires a dependency, prefer existing standard library or `x/tools`
facilities and keep that dependency justified in the pull request.

## Registration and documentation

Register the analyzer in `internal/rules/registry.go` in alphabetical order.
Do not use package `init` functions for registration.

**Every rule PR must update both README rule inventories in
`README.md` and `README.zh-CN.md`.** The test suite checks that every registered
analyzer is named in both inventories between the `rules:start` and `rules:end`
markers. Preserve the table format:

```markdown
| `rule_name` | Short, concrete purpose | Stable |
```

Also update examples or configuration documentation when the rule introduces
settings.

## Tests

Run:

```bash
make verify
make lint
```

Expected diagnostics in test fixtures belong on the offending line with
`// want "message"`. Include nearby valid code to prove the rule is not
over-broad. Future bug fixes should add a regression fixture for the original
false positive or false negative.

## Pull requests

Keep one rule or one cohesive infrastructure change per pull request. Describe
the review failure, implementation boundary, false-positive considerations, and
tests. Do not recreate published tags; new rule releases should use new semver
tags once the change is merged.
