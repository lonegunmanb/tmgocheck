package file_url_windows_drive

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	fmtModeFormat = "format"
	fmtModeSprint = "sprint"
)

type formatSegment struct {
	literal string
	verb    rune
	arg     int
	isVerb  bool
}

func (c *checker) fmtCallKind(call *ast.CallExpr) (string, int, bool) {
	fn := c.calledFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "fmt" {
		return "", 0, false
	}
	switch fn.Name() {
	case "Sprintf", "Errorf", "Printf":
		return fmtModeFormat, 0, true
	case "Fprintf":
		return fmtModeFormat, 1, true
	case "Sprint":
		return fmtModeSprint, 0, true
	default:
		return "", 0, false
	}
}

func (c *checker) checkFormatCall(call *ast.CallExpr, formatIndex int, state flowState) {
	if formatIndex < 0 || formatIndex >= len(call.Args) {
		return
	}
	format, ok := c.evalString(call.Args[formatIndex], state.facts)
	if !ok {
		return
	}
	parts := c.formatParts(format, call, formatIndex, state)
	if hasFileURLRisk(parts) {
		c.report(call.Pos(), diagnosticMessage)
	}
}

func (c *checker) checkSprintCall(call *ast.CallExpr, state flowState) {
	parts := c.sprintParts(call, state)
	if hasFileURLRisk(parts) {
		c.report(call.Pos(), diagnosticMessage)
	}
}

func (c *checker) formatParts(format string, call *ast.CallExpr, formatIndex int, state flowState) []part {
	segments := parseFormat(format)
	parts := make([]part, 0, len(segments))
	resolved := c.resolveFmtArgs(call, formatIndex+1, state)
	for _, segment := range segments {
		if !segment.isVerb {
			parts = append(parts, part{known: true, value: segment.literal})
			continue
		}
		if segment.arg >= 0 && segment.arg < len(resolved.args) {
			arg := resolved.args[segment.arg]
			if c.hasFormatterMethod(c.exprType(arg)) {
				parts = append(parts, part{safeFromDrive: false})
				continue
			}
		}
		if segment.verb != 's' && segment.verb != 'v' {
			parts = append(parts, part{safeFromDrive: true})
			continue
		}
		if segment.arg < 0 || (resolved.unknownEllipsis && segment.arg >= len(resolved.args)) {
			parts = append(parts, part{safeFromDrive: false})
			continue
		}
		if segment.arg >= len(resolved.args) {
			parts = append(parts, part{safeFromDrive: true})
			continue
		}
		arg := resolved.args[segment.arg]
		parts = append(parts, c.formatArgumentPart(segment.verb, arg, state))
	}
	return mergeKnownParts(parts)
}

func (c *checker) formatArgumentPart(verb rune, arg ast.Expr, state flowState) part {
	typ := c.exprType(arg)
	if c.hasFormatterMethod(typ) {
		return part{safeFromDrive: false}
	}
	if verb == 's' || verb == 'v' {
		if hasStringResultMethod(typ, "Error") || hasStringResultMethod(typ, "String") {
			return part{safeFromDrive: false}
		}
	}
	if verb != 's' && verb != 'v' {
		return part{safeFromDrive: true}
	}
	if value, ok := c.evalString(arg, state.facts); ok {
		return part{known: true, value: value}
	}
	if !c.isStringLikeTypeForVerb(verb, typ) {
		return part{safeFromDrive: true}
	}
	return part{safeFromDrive: c.driveSafeExpr(arg, state)}
}

func (c *checker) sprintParts(call *ast.CallExpr, state flowState) []part {
	resolved := c.resolveFmtArgs(call, 0, state)
	parts := make([]part, 0, len(resolved.args)+1)
	for _, arg := range resolved.args {
		parts = append(parts, c.formatArgumentPart('v', arg, state))
	}
	if resolved.unknownEllipsis {
		parts = append(parts, part{safeFromDrive: false})
	}
	return mergeKnownParts(parts)
}

type fmtArgList struct {
	args            []ast.Expr
	unknownEllipsis bool
}

func (c *checker) resolveFmtArgs(call *ast.CallExpr, start int, state flowState) fmtArgList {
	if call == nil || start < 0 || start > len(call.Args) {
		return fmtArgList{}
	}
	if call.Ellipsis == token.NoPos {
		return fmtArgList{args: call.Args[start:]}
	}
	if len(call.Args) <= start {
		return fmtArgList{unknownEllipsis: true}
	}
	prefix := call.Args[start : len(call.Args)-1]
	last, ok := unparen(call.Args[len(call.Args)-1]).(*ast.CompositeLit)
	if !ok || last == nil {
		return fmtArgList{args: prefix, unknownEllipsis: true}
	}
	args := make([]ast.Expr, 0, len(prefix)+len(last.Elts))
	args = append(args, prefix...)
	for _, elt := range last.Elts {
		if keyValue, ok := elt.(*ast.KeyValueExpr); ok && keyValue != nil {
			return fmtArgList{args: args, unknownEllipsis: true}
		}
		args = append(args, elt)
	}
	return fmtArgList{args: args}
}

func parseFormat(format string) []formatSegment {
	segments := make([]formatSegment, 0, 4)
	var literal strings.Builder
	flushLiteral := func() {
		if literal.Len() == 0 {
			return
		}
		segments = append(segments, formatSegment{literal: literal.String()})
		literal.Reset()
	}
	nextArg := 0
	for i := 0; i < len(format); {
		if format[i] != '%' {
			literal.WriteByte(format[i])
			i++
			continue
		}
		if i+1 < len(format) && format[i+1] == '%' {
			literal.WriteByte('%')
			i += 2
			continue
		}
		flushLiteral()
		start := i
		i++
		valid := false
	specLoop:
		for i < len(format) {
			ch := format[i]
			switch {
			case ch == '[':
				closeIdx := strings.IndexByte(format[i+1:], ']')
				if closeIdx < 0 {
					break specLoop
				}
				n, err := strconv.Atoi(format[i+1 : i+1+closeIdx])
				if err != nil || n <= 0 {
					break specLoop
				}
				nextArg = n - 1
				i += closeIdx + 2
				continue
			case ch == '*':
				nextArg++
				i++
				continue
			case ch == '.' || ch == '+' || ch == '-' || ch == '#' || ch == '0' || ch == ' ' || (ch >= '0' && ch <= '9'):
				i++
				continue
			}
			verb, size := utf8.DecodeRuneInString(format[i:])
			segments = append(segments, formatSegment{isVerb: true, verb: verb, arg: nextArg})
			nextArg++
			i += size
			valid = true
			break
		}
		if !valid {
			literal.WriteString(format[start:i])
		}
	}
	flushLiteral()
	return segments
}

func (c *checker) walkFmtArgs(call *ast.CallExpr, formatIndex int, state flowState) {
	for i, arg := range call.Args {
		if i == formatIndex {
			if _, ok := c.evalString(arg, state.facts); ok {
				continue
			}
		}
		c.walkExpr(arg, state)
	}
}

func (c *checker) walkSprintArgs(call *ast.CallExpr, state flowState) {
	for _, arg := range call.Args {
		if _, ok := c.evalString(arg, state.facts); ok {
			continue
		}
		c.walkExpr(arg, state)
	}
}
