## Summary

Describe the rule or infrastructure change and the review failure it prevents.

## Rule checklist

- [ ] The rule is implemented with `go/analysis` under `internal/rules/<rule>`.
- [ ] Positive and negative cases are covered with `analysistest`.
- [ ] The analyzer is registered in `internal/rules/registry.go` in alphabetical order.
- [ ] `README.md` and `README.zh-CN.md` document the rule in their rule inventories.
- [ ] The diagnostic is actionable and the rule does not modify the AST.
- [ ] CI passes for all supported Go versions.

## Testing

Describe the commands and representative cases used to verify the change.
