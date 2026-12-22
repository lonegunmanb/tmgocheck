package positive

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"hash"
	"hash/crc32"
	"hash/fnv"
	"io"
	"strings"
)

type entries map[string]string

type entriesAlias = entries

type signer struct {
	h hash.Hash
}

type embeddedSigner struct {
	hash.Hash
}

var packageHash = sha256.New()

var otherHash = md5.New()

func outerLocal(m map[string]string) {
	h := sha256.New()
	for k, v := range m {
		_, _ = h.Write([]byte(k + v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
	_ = h.Sum(nil)
}

func param(m map[string][]byte, h hash.Hash) {
	for _, v := range m {
		_, _ = h.Write(v) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func (s *signer) field(m map[string]string) {
	for k, v := range m {
		_, _ = s.h.Write([]byte(k + v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func (s *embeddedSigner) promoted(m map[string]string) {
	for _, v := range m {
		_, _ = s.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func packageLevel(m map[string]string) {
	for _, v := range m {
		_, _ = packageHash.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func closureCaptured(m map[string]string) {
	h := md5.New()
	for k, v := range m {
		func() {
			_, _ = h.Write([]byte(k + v)) // want `write to shared hash\.Hash .*sort map keys first`
		}()
	}
}

func closureAssigned(m map[string]string) {
	h := sha512.New()
	for k, v := range m {
		fn := func() {
			_, _ = h.Write([]byte(k + v)) // want `write to shared hash\.Hash .*sort map keys first`
		}
		fn()
	}
}

func allWriteForms(m map[string]string, h hash.Hash) {
	for k, v := range m {
		_, _ = h.Write([]byte(v))                                      // want `write to shared hash\.Hash .*sort map keys first`
		_, _ = io.WriteString(h, v)                                    // want `write to shared hash\.Hash .*sort map keys first`
		_, _ = fmt.Fprint(h, k)                                        // want `write to shared hash\.Hash .*sort map keys first`
		_, _ = fmt.Fprintf(h, "%s", k)                                 // want `write to shared hash\.Hash .*sort map keys first`
		_, _ = fmt.Fprintln(h, k)                                      // want `write to shared hash\.Hash .*sort map keys first`
		_, _ = io.Copy(h, strings.NewReader(v))                        // want `write to shared hash\.Hash .*sort map keys first`
		_, _ = io.CopyN(h, strings.NewReader(v), 1)                    // want `write to shared hash\.Hash .*sort map keys first`
		_, _ = io.CopyBuffer(h, strings.NewReader(v), make([]byte, 1)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func hmacHash(m map[string]string, key []byte) {
	h := hmac.New(sha256.New, key)
	for _, v := range m {
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func otherHashes(m map[string]string) {
	h1 := sha1.New()
	h2 := fnv.New32a()
	h3 := crc32.NewIEEE()
	for k, v := range m {
		_, _ = h1.Write([]byte(k + v)) // want `write to shared hash\.Hash .*sort map keys first`
		_, _ = h2.Write([]byte(k + v)) // want `write to shared hash\.Hash .*sort map keys first`
		_, _ = h3.Write([]byte(k + v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func bufferCopy(m map[string]string, h hash.Hash) {
	for _, v := range m {
		_, _ = io.CopyBuffer(h, bytes.NewReader([]byte(v)), make([]byte, 8)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func namedMap(l entries, h hash.Hash) {
	for _, v := range l {
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func namedAlias(l entriesAlias, h hash.Hash) {
	for k := range l {
		_, _ = io.WriteString(h, k) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func nested(m map[string]string, cond bool, h hash.Hash) {
	for k, v := range m {
		if cond {
			_, _ = h.Write([]byte(k)) // want `write to shared hash\.Hash .*sort map keys first`
		} else {
			_, _ = io.WriteString(h, v) // want `write to shared hash\.Hash .*sort map keys first`
		}
		switch k {
		case "a":
			_, _ = fmt.Fprint(h, v) // want `write to shared hash\.Hash .*sort map keys first`
		default:
			_, _ = fmt.Fprintln(h, v) // want `write to shared hash\.Hash .*sort map keys first`
		}
		for i := 0; i < 2; i++ {
			_, _ = h.Write([]byte{byte(i)}) // want `write to shared hash\.Hash .*sort map keys first`
		}
		for _, b := range []byte(v) {
			_, _ = h.Write([]byte{b}) // want `write to shared hash\.Hash .*sort map keys first`
		}
	}
}

func resetAfterWrite(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
		h.Reset()
	}
}

func conditionalReset(m map[string]string, cond bool) {
	h := sha256.New()
	for _, v := range m {
		if cond {
			h.Reset()
		}
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func resetInElse(m map[string]string, cond bool) {
	h := sha256.New()
	for _, v := range m {
		if cond {
			_ = v
		} else {
			h.Reset()
		}
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

type pair struct {
	h1 hash.Hash
	h2 hash.Hash
}

func resetOtherField(m map[string]string, p *pair) {
	for _, v := range m {
		p.h1.Reset()
		_, _ = p.h2.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func resetBeforeLoop(m map[string]string) {
	h := sha256.New()
	h.Reset()
	for _, v := range m {
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func resetThenReassignShared(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		h.Reset()
		h = otherHash
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func omittedVars(m map[string]string) {
	for range m {
		_, _ = packageHash.Write([]byte("x")) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

// QC-001: generic range over map-constrained type parameter.
func genericMapRange[M ~map[string]string](m M) {
	h := sha256.New()
	for _, v := range m {
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

// QC-002: writes through aliases of the shared hash.
func aliasWrite(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		dst := h
		_, _ = dst.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func aliasInterfaceWrite(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		var dst io.Writer = h
		_, _ = fmt.Fprint(dst, v) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func mapLiteralSharedValue(m map[string]string) {
	h := sha256.New()
	targets := map[string]io.Writer{"a": h, "b": h}
	for _, dst := range targets {
		_, _ = io.WriteString(dst, "x") // want `write to shared hash\.Hash .*sort map keys first`
	}
}

// QC-003: explicit method expressions.
func methodExprWrite(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		_, _ = hash.Hash.Write(h, []byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

// QC-004: short-circuit reset does not reset every path.
func shortCircuitReset(m map[string]string, cond bool) {
	h := sha256.New()
	reset := func() bool {
		h.Reset()
		return true
	}
	for _, v := range m {
		_ = cond && reset()
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

// QC-005: reset facts do not survive destination rebinding.
func multiResultRebind(m map[string]string, lookup func() (hash.Hash, error)) {
	h := sha256.New()
	for _, v := range m {
		h.Reset()
		h, _ = lookup()
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

type hashBox struct {
	h hash.Hash
}

func parentFieldRebind(m map[string]string, boxes []*hashBox) {
	b := boxes[0]
	for _, v := range m {
		b.h.Reset()
		b = boxes[1]
		_, _ = b.h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func nestedRangeRebind(m map[string]string, flags []bool, other hash.Hash) {
	h := sha256.New()
	for _, v := range m {
		h.Reset()
		for _, flag := range flags {
			if flag {
				h = other
			}
		}
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func indexRebind(m map[string]string, hashes map[string]hash.Hash) {
	key := "a"
	for _, v := range m {
		hashes[key].Reset()
		key = "b"
		_, _ = hashes[key].Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

// QC-006: overridden wrapper methods are distinct from the embedded hash.
type overridingHolder struct {
	hash.Hash
}

func (o *overridingHolder) Reset() {
	_ = o
}

func overriddenResetDoesNotResetEmbedded(m map[string]string, o *overridingHolder) {
	for _, v := range m {
		o.Reset()
		_, _ = o.Hash.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

// QC-007: fresh wrapper around a shared hash is still shared.
type recordingHolder struct {
	hash.Hash
}

func newRecordingHash(shared hash.Hash) hash.Hash {
	return &recordingHolder{Hash: shared}
}

func wrapperCompositeShared(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		h = &recordingHolder{Hash: h}
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func wrapperFactoryShared(m map[string]string, shared hash.Hash) {
	h := shared
	for _, v := range m {
		h = newRecordingHash(h)
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

// QC-008: deferred writes execute after reset registration.
func deferredWriteAfterReset(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		h.Reset()
		defer h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

// QC-009: pointer-only hash method with implicit addressing.
type mixedWriter struct {
	buf bytes.Buffer
}

func (m mixedWriter) Write(p []byte) (int, error) {
	return m.buf.Write(p)
}

func (m *mixedWriter) Sum(b []byte) []byte {
	return append(b, 0)
}

func (m *mixedWriter) Reset() {
	m.buf.Reset()
}

func (m *mixedWriter) Size() int {
	return 1
}

func (m *mixedWriter) BlockSize() int {
	return 1
}

type ptrOnlyWriter struct {
	buf bytes.Buffer
}

func (p *ptrOnlyWriter) Write(b []byte) (int, error) {
	return p.buf.Write(b)
}

func (p *ptrOnlyWriter) Sum(b []byte) []byte {
	return append(b, 0)
}

func (p *ptrOnlyWriter) Reset() {
	p.buf.Reset()
}

func (p *ptrOnlyWriter) Size() int {
	return 1
}

func (p *ptrOnlyWriter) BlockSize() int {
	return 1
}

func implicitAddressWrite(m map[string]string) {
	w := ptrOnlyWriter{}
	for _, v := range m {
		_, _ = w.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func pointerHashHelper(m map[string]string) {
	w := &mixedWriter{}
	for _, v := range m {
		_, _ = fmt.Fprint(w, v) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

type writeOverrideHolder struct {
	hash.Hash
}

func (w *writeOverrideHolder) Write(p []byte) (int, error) {
	return len(p), nil
}

func overriddenWriteDistinctFromEmbedded(m map[string]string) {
	w := &writeOverrideHolder{Hash: sha256.New()}
	for _, v := range m {
		w.Hash.Reset()
		_, _ = w.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func deferredHelperWriteAfterReset(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		h.Reset()
		defer fmt.Fprint(h, v) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func narrowedWriteNoReset(m map[string]string) {
	h := sha256.New()
	var dst io.Writer = h
	for _, v := range m {
		if hh, ok := dst.(hash.Hash); ok {
			_, _ = hh.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
		}
	}
}

func mapLiteralMixedDuplicate(m map[string]string) {
	h := sha256.New()
	targets := map[string]io.Writer{"a": h, "b": h, "c": bytes.NewBuffer(nil)}
	for _, dst := range targets {
		_, _ = io.WriteString(dst, "x") // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func methodExprOverriddenWrite(m map[string]string) {
	w := &writeOverrideHolder{Hash: sha256.New()}
	for _, v := range m {
		w.Hash.Reset()
		_, _ = (*writeOverrideHolder).Write(w, []byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

type countingHash struct {
	inner hash.Hash
	count int
}

func (c *countingHash) Write(p []byte) (int, error) {
	c.count++
	return c.inner.Write(p)
}

func (c *countingHash) Sum(b []byte) []byte {
	return c.inner.Sum(b)
}

func (c *countingHash) Reset() {
	c.inner.Reset()
}

func (c *countingHash) Size() int {
	return c.inner.Size()
}

func (c *countingHash) BlockSize() int {
	return c.inner.BlockSize()
}

func factoryCounting(shared hash.Hash) hash.Hash {
	return &countingHash{inner: shared}
}

func factoryCountingShared(m map[string]string, shared hash.Hash) {
	h := shared
	for _, v := range m {
		h = factoryCounting(h)
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func overriddenWriteHelperDistinct(m map[string]string, w *writeOverrideHolder) {
	for _, v := range m {
		w.Reset()
		_, _ = fmt.Fprint(w, v) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

func sharedFactoryWithLocal(shared hash.Hash) hash.Hash {
	h := shared
	return h
}

func sharedFactoryPerEntry(m map[string]string, shared hash.Hash) {
	for _, v := range m {
		h := sharedFactoryWithLocal(shared)
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}

type treeNode struct {
	value    string
	children []*treeNode
}

func recursiveVisitor(m map[string]*treeNode) {
	h := sha256.New()
	var visit func(*treeNode)
	visit = func(n *treeNode) {
		if n == nil {
			return
		}
		_, _ = h.Write([]byte(n.value)) // want `write to shared hash\.Hash .*sort map keys first`
		for _, child := range n.children {
			visit(child)
		}
	}
	for _, root := range m {
		visit(root)
	}
}

func sharedFactoryWithCallback(shared hash.Hash) hash.Hash {
	observe := func() hash.Hash {
		return shared
	}
	_ = observe()
	return shared
}

func sharedFactoryCallbackPerEntry(m map[string]string, shared hash.Hash) {
	for _, v := range m {
		h := sharedFactoryWithCallback(shared)
		_, _ = h.Write([]byte(v)) // want `write to shared hash\.Hash .*sort map keys first`
	}
}
