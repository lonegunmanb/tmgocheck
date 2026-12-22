package negative

import (
	"unicode"
	"unicode/utf8"
)

func literals() rune {
	return rune('a') + rune(0x41)
}

func runeSlice(rs []rune, i int) rune {
	return rune(rs[i])
}

func byteSlice(bs []byte, i int) rune {
	return rune(bs[i])
}

func paramByte(b byte) rune {
	return rune(b)
}

func conversionFromString(s string, i int) rune {
	return rune([]byte(s)[i])
}

func guardLessRuneSelf(s string, i int) rune {
	b := s[i]
	if b < utf8.RuneSelf {
		return rune(b)
	}
	return 0
}

func guardLess0x80(s string, i int) rune {
	b := s[i]
	if b < 0x80 {
		return rune(b)
	}
	return 0
}

func guardLess128(s string, i int) rune {
	b := s[i]
	if b < 128 {
		return rune(b)
	}
	return 0
}

func guardLessEq0x7f(s string, i int) rune {
	b := s[i]
	if b <= 0x7f {
		return rune(b)
	}
	return 0
}

func guardLessEq127(s string, i int) rune {
	b := s[i]
	if b <= 127 {
		return rune(b)
	}
	return 0
}

func guardMaskEqZero(s string, i int) rune {
	b := s[i]
	if b&0x80 == 0 {
		return rune(b)
	}
	return 0
}

func guardParenMaskEqZero(s string, i int) rune {
	b := s[i]
	if (b & 0x80) == 0 {
		return rune(b)
	}
	return 0
}

func guardReversedMaskEqZero(s string, i int) rune {
	b := s[i]
	if 0 == b&0x80 {
		return rune(b)
	}
	return 0
}

func guardDirectIndex(s string, i int) rune {
	if s[i] < utf8.RuneSelf {
		return rune(s[i])
	}
	return 0
}

func guardAndCond(s string, i int, cond bool) rune {
	b := s[i]
	if b < utf8.RuneSelf && cond {
		return rune(b)
	}
	return 0
}

func guardOnSourceForVariable(s string, i int) rune {
	b := s[i]
	if s[i] < utf8.RuneSelf {
		return rune(b)
	}
	return 0
}

func guardOnVariableForSource(s string, i int) rune {
	if s[i] < utf8.RuneSelf {
		b := s[i]
		return rune(b)
	}
	return 0
}

func guardInIfInit(s string, i int) rune {
	if b := s[i]; b < 0x80 {
		return rune(b)
	}
	return 0
}

func earlyReturn(s string, i int) rune {
	b := s[i]
	if b >= 0x80 {
		return 0
	}
	return rune(b)
}

func earlyContinue(s string, i int) rune {
	b := s[i]
	for {
		if b >= utf8.RuneSelf {
			continue
		}
		return rune(b)
	}
}

func earlyBreak(s string, i int) rune {
	b := s[i]
	for {
		if b >= 128 {
			break
		}
		return rune(b)
	}
	return 0
}

func earlyNegated(s string, i int) rune {
	b := s[i]
	if !(b < utf8.RuneSelf) {
		return 0
	}
	return rune(b)
}

func earlyGreater(s string, i int) rune {
	b := s[i]
	if b > 0x7f {
		return 0
	}
	return rune(b)
}

func earlyMaskNeq(s string, i int) rune {
	b := s[i]
	if b&0x80 != 0 {
		return 0
	}
	return rune(b)
}

func earlyMaskGt(s string, i int) rune {
	b := s[i]
	if b&0x80 > 0 {
		return 0
	}
	return rune(b)
}

func earlyOr(s string, i int, other bool) rune {
	b := s[i]
	if b >= 0x80 || other {
		return 0
	}
	return rune(b)
}

func earlyPanic(s string, i int) rune {
	b := s[i]
	if b >= 0x80 {
		panic("non-ascii")
	}
	return rune(b)
}

func loopCondition(s string) rune {
	for i := 0; i < len(s) && s[i] < utf8.RuneSelf; i++ {
		return rune(s[i])
	}
	return 0
}

func loopVariableCondition(s string) rune {
	b := s[0]
	for b < 0x80 {
		return rune(b)
	}
	return 0
}

func reversedConstants(s string, i int) rune {
	b := s[i]
	if 0x80 <= b {
		return 0
	}
	return rune(b)
}

func reversedConstants2(s string, i int) rune {
	b := s[i]
	if 0x7f >= b {
		return rune(b)
	}
	return 0
}

func taglessSwitchGuard(s string, i int) rune {
	b := s[i]
	switch {
	case b < 0x80:
		return rune(b)
	default:
		return 0
	}
}

func taglessSwitchDefaultGuard(s string, i int) rune {
	b := s[i]
	switch {
	case b >= 0x80:
		return 0
	default:
		return rune(b)
	}
}

func savedByteAfterIndexChange(s string, i int) rune {
	b := s[i]
	i++
	if b < utf8.RuneSelf {
		return rune(b)
	}
	return 0
}

func bothBranchOriginsGuarded(s string, i int, skip bool) rune {
	b := s[i]
	if skip {
		b = s[i+1]
	}
	if s[i] < 0x80 && s[i+1] < 0x80 {
		return rune(b)
	}
	return 0
}

func loopUnmodifiedGuard(s string, i int) rune {
	b := s[i]
	if b < 0x80 {
		for j := 0; j < 1; j++ {
			_ = j
		}
		return rune(b)
	}
	return 0
}

func closureOwnGuard(s string, i int) func() rune {
	b := s[i]
	return func() rune {
		if b < utf8.RuneSelf {
			return rune(b)
		}
		return 0
	}
}

func immediateClosure(s string, i int) rune {
	b := s[i]
	if b < utf8.RuneSelf {
		return func() rune { return rune(b) }()
	}
	return 0
}

func mixedConstraint[S interface{ ~string | ~[]byte }](s S, i int) rune {
	return rune(s[i])
}

func shortCircuit(s string, i int) bool {
	b := s[i]
	return b < utf8.RuneSelf && unicode.IsLetter(rune(b))
}

func whitespace(s string, i int) rune {
	b := s[i]
	if b == ' ' || b == '\t' {
		return rune(b)
	}
	return 0
}

func orShortCircuit(s string, i int) bool {
	b := s[i]
	return b >= 0x80 || rune(b) == 0
}

type token struct {
	text string
}

func fieldRechecked(t *token, i int, replacement string) rune {
	if t.text[i] < utf8.RuneSelf {
		t.text = replacement
		if t.text[i] < utf8.RuneSelf {
			return rune(t.text[i])
		}
	}
	return 0
}

func taggedASCIIWhitespace(s string, i int) rune {
	b := s[i]
	switch b {
	case ' ', '\t':
		return rune(b)
	}
	return 0
}

func taggedDirectASCII(s string, i int) rune {
	switch s[i] {
	case ' ', '\t':
		return rune(s[i])
	}
	return 0
}

func loopCarriedGuarded(s string, emit func(rune)) {
	var previous byte
	for i := 0; i < len(s); i++ {
		if i > 0 && previous < utf8.RuneSelf {
			emit(rune(previous))
		}
		previous = s[i]
	}
}

func guardedLocalCopy(s string, i int, skipPrefix bool) rune {
	b := s[i]
	if skipPrefix {
		b = s[i+1]
	}
	if b < utf8.RuneSelf {
		code := b
		return rune(code)
	}
	return 0
}

func guardedVarCopy(s string, i int, skipPrefix bool) rune {
	b := s[i]
	if skipPrefix {
		b = s[i+1]
	}
	if b < utf8.RuneSelf {
		var code = b
		return rune(code)
	}
	return 0
}

func guardedCopyStableAfterReassign(s string, i int, skipPrefix bool) rune {
	b := s[i]
	if skipPrefix {
		b = s[i+1]
	}
	if b < utf8.RuneSelf {
		code := b
		b = s[i+1]
		return rune(code)
	}
	return 0
}

func guardedAssignCopy(s string, i int, skipPrefix bool) rune {
	b := s[i]
	if skipPrefix {
		b = s[i+1]
	}
	var code byte
	if b < utf8.RuneSelf {
		code = b
		return rune(code)
	}
	return 0
}

func asciiMarker(s string) rune {
	b := byte('-')
	if len(s) > 0 && s[0] < utf8.RuneSelf {
		b = s[0]
	}
	return rune(b)
}
