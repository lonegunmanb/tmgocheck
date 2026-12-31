package whole

import (
	"go/ast"
	"strings"
)

func hasNolint(groups ...*ast.CommentGroup) bool {
	for _, group := range groups {
		if group == nil {
			continue
		}
		for _, comment := range group.List {
			if commentHasNolint(comment) {
				return true
			}
		}
	}
	return false
}

func commentHasNolint(comment *ast.Comment) bool {
	if comment == nil {
		return false
	}
	for _, line := range strings.Split(normalizeCommentText(comment.Text), "\n") {
		if lineHasNolintDirective(strings.TrimSpace(line)) {
			return true
		}
	}
	return false
}

func normalizeCommentText(text string) string {
	switch {
	case strings.HasPrefix(text, "//"):
		return strings.TrimSpace(strings.TrimPrefix(text, "//"))
	case strings.HasPrefix(text, "/*"):
		return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "/*"), "*/"))
	default:
		return text
	}
}

func lineHasNolintDirective(line string) bool {
	if strings.HasPrefix(line, "nolint") {
		return nolintDirectiveMatches(strings.TrimPrefix(line, "nolint"))
	}
	if strings.HasPrefix(line, "lint:ignore") {
		fields := strings.Fields(strings.TrimPrefix(line, "lint:ignore"))
		return len(fields) > 0 && matchesRuleName(fields[0])
	}
	return false
}

func nolintDirectiveMatches(rest string) bool {
	if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
		return true
	}
	if !strings.HasPrefix(rest, ":") {
		return false
	}
	list := strings.TrimPrefix(rest, ":")
	for i := 0; i < len(list); {
		for i < len(list) && (list[i] == ' ' || list[i] == '\t') {
			i++
		}
		if i >= len(list) || list[i] == '/' {
			break
		}
		start := i
		for i < len(list) && list[i] != ',' && list[i] != ' ' && list[i] != '\t' && list[i] != '/' {
			i++
		}
		if i > start && matchesRuleName(list[start:i]) {
			return true
		}
		for i < len(list) && (list[i] == ' ' || list[i] == '\t') {
			i++
		}
		if i < len(list) && list[i] == ',' {
			i++
			continue
		}
		break
	}
	return false
}

func matchesRuleName(name string) bool {
	switch name {
	case "unwritten_prod_field", "tmgocheck", "all":
		return true
	default:
		return false
	}
}
