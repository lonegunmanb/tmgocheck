package positive

import "unicode/utf8"

type namedString string

type holder struct {
	name string
}

func get() string { return "abc" }

func direct(s string, i int) rune {
	return rune(s[i]) // want `rune\(s\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8; use for _, r := range s, utf8.DecodeRuneInString\(s\[i:\]\), \[\]rune\(s\), or an explicit < utf8.RuneSelf ASCII guard`
}

func literalBase(i int) rune {
	return rune("abc"[i]) // want `rune\("abc"\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func namedType(s namedString, i int) rune {
	return rune(s[i]) // want `rune\(s\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func selectorField(h holder, i int) rune {
	return rune(h.name[i]) // want `rune\(h\.name\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func callResult(i int) rune {
	return rune(get()[i]) // want `rune\(get\(\)\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func localAssigned(s string, i int) rune {
	b := s[i]
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func declaredVar(s string, i int) rune {
	var b byte = s[i]
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func reassigned(s string, i, j int) rune {
	b := s[i]
	b = s[j]
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func multiAssign(s string, i int) (rune, rune) {
	b, c := s[i], 0
	return rune(b), rune(c) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func copied(s string, i int) rune {
	b := s[i]
	c := b
	return rune(c) // want `rune\(c\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func parens(s string, i int) rune {
	b := s[i]
	return (rune)((b)) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func branchMerge(s string, i int, cond bool) rune {
	b := s[i]
	if cond {
		b = 'a'
	}
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func guardNotExiting(s string, i int) rune {
	b := s[i]
	if b >= utf8.RuneSelf {
		_ = b
	}
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func guardWrongBranch(s string, i int, cond bool) rune {
	b := s[i]
	if cond {
		if b < utf8.RuneSelf {
			return 0
		}
	} else {
		_ = b
	}
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func guardUnrelated(s string, i int, other byte) rune {
	b := s[i]
	if other < utf8.RuneSelf {
		return 0
	}
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func insufficientGuard(s string, i int) rune {
	b := s[i]
	if b <= 0x80 {
		return 0
	}
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func insufficientGuard2(s string, i int) rune {
	b := s[i]
	if b < 0x81 {
		return 0
	}
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func insufficientGuard3(s string, i int) rune {
	b := s[i]
	if b != 0x80 {
		return 0
	}
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func staleGuard(s string, i, j int) rune {
	b := s[i]
	if b >= 0x80 {
		return 0
	}
	b = s[j]
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func inCondition(s string, i int) bool {
	b := s[i]
	return rune(b) > 0 // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func inCallArg(s string, i int) {
	b := s[i]
	_ = []rune{rune(b)} // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func inDefer(s string, i int) {
	b := s[i]
	defer func() { _ = rune(b) }() // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func inGo(s string, i int) {
	b := s[i]
	go func() { _ = rune(b) }() // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func inClosure(s string, i int) rune {
	b := s[i]
	f := func() rune { return rune(b) } // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	return f()
}

func inSwitchCase(s string, i int, cond bool) rune {
	b := s[i]
	switch {
	case cond:
		return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	default:
		return 0
	}
}

func staleIndex(s string, i int) rune {
	if s[i] < utf8.RuneSelf {
		i++
		return rune(s[i]) // want `rune\(s\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

func staleSaved(s string, i int) rune {
	b := s[i]
	i++
	if b < utf8.RuneSelf {
		return rune(s[i]) // want `rune\(s\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

func branchSources(s string, i int, skip bool) rune {
	b := s[i]
	if skip {
		b = s[i+1]
	}
	if s[i] < utf8.RuneSelf {
		return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

func mergedGuardReverse(s string, i int, skip bool) rune {
	b := s[i]
	if skip {
		b = s[i+1]
	}
	if b < utf8.RuneSelf {
		return rune(s[i+1]) // want `rune\(s\[i \+ 1\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

func loopIndex(s string, i, skip int) rune {
	if s[i] < utf8.RuneSelf {
		for ; skip > 0; skip-- {
			i++
		}
		return rune(s[i]) // want `rune\(s\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

func loopByte(s string, i int) rune {
	b := s[i]
	if b < 0x80 {
		for j := 0; j < 1; j++ {
			b = s[i+1]
		}
		return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

func loopRepeated(s string, i int) rune {
	if s[i] < utf8.RuneSelf {
		for {
			_ = rune(s[i]) // want `rune\(s\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
			i++
		}
	}
	return 0
}

func closureSnapshot(s string, i int) func() rune {
	b := s[i]
	if b < utf8.RuneSelf {
		render := func() rune { return rune(b) } // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
		b = s[i+1]
		return render
	}
	return nil
}

func first[S ~string](s S, i int) rune {
	return rune(s[i]) // want `rune\(s\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func firstVar[S ~string](s S, i int) rune {
	b := s[i]
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func andFalse(s string, i int, other bool) rune {
	b := s[i]
	if b >= 0x80 && other {
		return 0
	}
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func orTrue(s string, i int, other bool) rune {
	b := s[i]
	if b < 0x80 || other {
		return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

type token struct {
	text string
}

func staleField(t *token, i int, replacement string) rune {
	if t.text[i] < utf8.RuneSelf {
		t.text = replacement
		return rune(t.text[i]) // want `rune\(t\.text\[i\]\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

func taggedMixedASCII(s string, i int) rune {
	b := s[i]
	switch b {
	case ' ', 0x80:
		return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

func taggedFallthrough(s string, i int) rune {
	b := s[i]
	switch b {
	case ' ':
		fallthrough
	case 'a':
		return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

func loopCarriedByte(s string, emit func(rune)) {
	var previous byte
	for i := 0; i < len(s); i++ {
		if i > 0 {
			emit(rune(previous)) // want `rune\(previous\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
		}
		previous = s[i]
	}
}

func rangeCarriedByte(s string, emit func(rune)) {
	var previous byte
	for i := range s {
		if i > 0 {
			emit(rune(previous)) // want `rune\(previous\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
		}
		previous = s[i]
	}
}

func unguardedLocalCopy(s string, i int, skipPrefix bool) rune {
	b := s[i]
	if skipPrefix {
		b = s[i+1]
	}
	code := b
	return rune(code) // want `rune\(code\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func copyAfterReassign(s string, i int, skipPrefix bool) rune {
	b := s[i]
	if b < utf8.RuneSelf {
		b = s[i+1]
		code := b
		return rune(code) // want `rune\(code\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
	}
	return 0
}

func unguardedMarker(s string) rune {
	b := byte('-')
	if len(s) > 0 {
		b = s[0]
	}
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}

func nonASCIIMarker(s string) rune {
	b := byte(0x80)
	if len(s) > 0 && s[0] < utf8.RuneSelf {
		b = s[0]
	}
	return rune(b) // want `rune\(b\) converts a raw string byte to a rune and misdecodes non-ASCII UTF-8`
}
