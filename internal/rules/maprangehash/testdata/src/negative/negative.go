package negative

import (
	"bytes"
	"crypto/md5"
	"crypto/sha256"
	"fmt"
	"hash"
	"hash/fnv"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
)

func freshPerEntry(m map[string]string, out map[string][]byte) {
	for k, v := range m {
		h := sha256.New()
		_, _ = h.Write([]byte(v))
		out[k] = h.Sum(nil)
	}
}

func freshVarDeclPerEntry(m map[string]string, out map[string][]byte) {
	for k, v := range m {
		var h = md5.New()
		_, _ = h.Write([]byte(v))
		out[k] = h.Sum(nil)
	}
}

func freshInNestedBlock(m map[string]string, out map[string][]byte) {
	for k, v := range m {
		if v != "" {
			h := sha256.New()
			_, _ = io.WriteString(h, v)
			out[k] = h.Sum(nil)
		}
	}
}

func freshInClosure(m map[string]string, out map[string][]byte) {
	for k, v := range m {
		func() {
			h := md5.New()
			_, _ = h.Write([]byte(v))
			out[k] = h.Sum(nil)
		}()
	}
}

type holder struct {
	h hash.Hash
}

func freshStructFieldPerEntry(m map[string]string, out map[string][]byte) {
	for k, v := range m {
		item := &holder{h: sha256.New()}
		_, _ = item.h.Write([]byte(v))
		out[k] = item.h.Sum(nil)
	}
}

func resetBeforeWrite(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		h.Reset()
		_, _ = h.Write([]byte(v))
	}
}

func resetBeforeAllWriteForms(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		h.Reset()
		_, _ = h.Write([]byte(v))
		_, _ = io.WriteString(h, v)
		_, _ = fmt.Fprint(h, v)
		_, _ = io.Copy(h, strings.NewReader(v))
	}
}

func resetInSameBranch(m map[string]string, cond bool) {
	h := sha256.New()
	for _, v := range m {
		if cond {
			h.Reset()
			_, _ = h.Write([]byte(v))
		}
	}
}

func resetInEachSwitchBranch(m map[string]string) {
	h := sha256.New()
	for k, v := range m {
		switch k {
		case "a":
			h.Reset()
			_, _ = h.Write([]byte(v))
		default:
			h.Reset()
			_, _ = h.Write([]byte(v))
		}
	}
}

func resetBeforeNestedLoop(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		h.Reset()
		for _, b := range []byte(v) {
			_, _ = h.Write([]byte{b})
		}
	}
}

func resetInsideNestedLoop(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		for _, b := range []byte(v) {
			h.Reset()
			_, _ = h.Write([]byte{b})
		}
	}
}

func nonHashWriters(m map[string]string) {
	var buf bytes.Buffer
	var sb strings.Builder
	for k, v := range m {
		_, _ = buf.WriteString(v)
		_, _ = io.WriteString(&buf, k)
		_, _ = fmt.Fprintf(&buf, "%s=%s", k, v)
		_, _ = io.Copy(&buf, strings.NewReader(v))
		_, _ = sb.WriteString(v)
		_, _ = io.WriteString(&sb, k)
		_, _ = fmt.Fprint(&sb, v)
	}
}

func nonHashWriterInterface(dst io.Writer, m map[string]string) {
	for k, v := range m {
		_, _ = dst.Write([]byte(v))
		_, _ = io.WriteString(dst, k)
		_, _ = fmt.Fprintln(dst, v)
		_, _ = io.Copy(dst, strings.NewReader(v))
	}
}

func osFileWriter(f *os.File, m map[string]string) {
	for k := range m {
		_, _ = fmt.Fprintf(f, "%s", k)
		_, _ = io.WriteString(f, k)
	}
}

func responseWriter(w http.ResponseWriter, m map[string]string) {
	for k, v := range m {
		_, _ = fmt.Fprintf(w, "%s=%s", k, v)
		_, _ = w.Write([]byte(v))
	}
}

func sortedKeys(m map[string]string) {
	h := sha256.New()
	for _, k := range slices.Sorted(maps.Keys(m)) {
		_, _ = h.Write([]byte(k))
	}
}

func sortedWithSort(m map[string]string) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		_, _ = h.Write([]byte(k))
	}
}

func nonMapRanges() {
	h := sha256.New()
	slice := []string{"a", "b"}
	for _, k := range slice {
		_, _ = h.Write([]byte(k))
	}
	var fixed [2]string
	for _, k := range fixed {
		_, _ = io.WriteString(h, k)
	}
	for _, r := range "abc" {
		_, _ = fmt.Fprint(h, string(r))
	}
	for i := range 10 {
		_, _ = fmt.Fprint(h, i)
	}
}

func channelRange(ch chan string, h hash.Hash) {
	for s := range ch {
		_, _ = io.WriteString(h, s)
	}
}

func mapValueHash(hashes map[string]hash.Hash) {
	for _, h := range hashes {
		_, _ = h.Write([]byte("entry"))
	}
}

func writeOutsideRange(m map[string]string) {
	h := sha256.New()
	for range m {
	}
	_, _ = h.Write([]byte("after"))
}

func readOnlyHashMethods(m map[string]string) {
	h := sha256.New()
	for k := range m {
		_ = h.Size()
		_ = h.BlockSize()
		_ = h.Sum([]byte(k))
	}
}

func reassignFreshPerEntry(m map[string]string, out map[string][]byte) {
	var h hash.Hash = sha256.New()
	for k, v := range m {
		h = md5.New()
		_, _ = h.Write([]byte(v))
		out[k] = h.Sum(nil)
	}
	_ = h
}

type customHash struct {
	sum []byte
}

func (c *customHash) Write(p []byte) (int, error) {
	c.sum = append(c.sum, p...)
	return len(p), nil
}

func (c *customHash) Sum(b []byte) []byte {
	return append(b, c.sum...)
}

func (c *customHash) Reset() {
	c.sum = nil
}

func (c *customHash) Size() int {
	return 32
}

func (c *customHash) BlockSize() int {
	return 64
}

func reassignFreshStruct(m map[string]string, out map[string][]byte) {
	var h hash.Hash
	for k, v := range m {
		h = &customHash{}
		_, _ = h.Write([]byte(v))
		out[k] = h.Sum(nil)
	}
}

// QC-001: generic ranges that are not maps stay exempt.
func genericSliceRange[S ~[]string](s S, h hash.Hash) {
	for _, v := range s {
		_, _ = h.Write([]byte(v))
	}
}

func genericStringRange[S ~string](s S, h hash.Hash) {
	for _, r := range s {
		_, _ = fmt.Fprint(h, r)
	}
}

func genericInterfaceMapRange[M interface{ ~map[string]string }](m M, h hash.Hash) {
	h.Reset()
	for _, v := range m {
		h.Reset()
		_, _ = h.Write([]byte(v))
	}
}

// QC-002: resets through aliases and genuinely fresh loop-local aliases.
func resetThroughAlias(m map[string]string) {
	h := sha256.New()
	dst := h
	for _, v := range m {
		dst.Reset()
		_, _ = h.Write([]byte(v))
	}
}

func resetThroughInterfaceAlias(m map[string]string) {
	h := sha256.New()
	var dst hash.Hash = h
	for _, v := range m {
		dst.Reset()
		_, _ = h.Write([]byte(v))
	}
}

func freshAliasPerEntry(m map[string]string) {
	for _, v := range m {
		h := sha256.New()
		dst := h
		_, _ = dst.Write([]byte(v))
	}
}

func distinctMapLiteralHashes(m map[string]string) {
	targets := map[string]hash.Hash{"a": sha256.New(), "b": md5.New()}
	for _, h := range targets {
		_, _ = h.Write([]byte("x"))
	}
}

// QC-003: method-expression resets are honored; non-hash method expressions are exempt.
func methodExprReset(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		hash.Hash.Reset(h)
		_, _ = h.Write([]byte(v))
	}
}

func methodExprNonHash(m map[string]string) {
	buf := &bytes.Buffer{}
	for k := range m {
		_, _ = (*bytes.Buffer).Write(buf, []byte(k))
	}
}

// QC-004: resets on every path reaching the write.
func branchResetsBeforeWrite(m map[string]string, cond bool) {
	h := sha256.New()
	for _, v := range m {
		if cond {
			h.Reset()
		} else {
			h.Reset()
		}
		_, _ = h.Write([]byte(v))
		if cond {
			h.Reset()
			_, _ = h.Write([]byte(v))
		} else {
			h.Reset()
			_, _ = h.Write([]byte(v))
		}
	}
}

func continueExitsResetPath(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		if v == "" {
			h.Reset()
			continue
		}
		h.Reset()
		_, _ = h.Write([]byte(v))
	}
}

func switchFallthroughResets(m map[string]string, mode int) {
	h := sha256.New()
	for _, v := range m {
		switch mode {
		case 0:
			h.Reset()
			fallthrough
		case 1:
			h.Reset()
		default:
			h.Reset()
		}
		_, _ = h.Write([]byte(v))
	}
}

// QC-005: reset facts remain valid when the binding is unchanged.
func unchangedBindingKeepsReset(m map[string]string, hashes map[string]hash.Hash) {
	key := "a"
	for _, v := range m {
		hashes[key].Reset()
		other := v
		_ = other
		_, _ = hashes[key].Write([]byte(v))
	}
}

func nestedRangeNoRebind(m map[string]string, flags []bool) {
	h := sha256.New()
	for _, v := range m {
		h.Reset()
		for _, flag := range flags {
			_ = flag
		}
		_, _ = h.Write([]byte(v))
	}
}

// QC-006: promoted Reset and explicit embedded write share reset state.
type promotedHolder struct {
	hash.Hash
}

func promotedResetExplicitWrite(m map[string]string) {
	h := &promotedHolder{Hash: sha256.New()}
	for _, v := range m {
		h.Reset()
		_, _ = h.Hash.Write([]byte(v))
	}
}

func explicitResetPromotedWrite(m map[string]string) {
	h := &promotedHolder{Hash: sha256.New()}
	for _, v := range m {
		h.Hash.Reset()
		_, _ = h.Write([]byte(v))
	}
}

type recordingHolder struct {
	hash.Hash
}

func newRecordingHash(shared hash.Hash) hash.Hash {
	return &recordingHolder{Hash: shared}
}

// QC-007: genuinely fresh wrappers stay exempt.
func freshWrapperPerEntry(m map[string]string) {
	var h hash.Hash = sha256.New()
	for _, v := range m {
		h = &recordingHolder{Hash: sha256.New()}
		_, _ = h.Write([]byte(v))
	}
}

func freshFactoryWrapperPerEntry(m map[string]string) {
	var h hash.Hash = sha256.New()
	for _, v := range m {
		h = newRecordingHash(sha256.New())
		_, _ = h.Write([]byte(v))
	}
}

// QC-008: synchronous local callback uses invocation-time reset state.
func localCallbackAfterReset(m map[string]string) {
	h := sha256.New()
	for _, v := range m {
		fn := func() {
			_, _ = h.Write([]byte(v))
		}
		h.Reset()
		fn()
	}
}

func deferredFreshPerEntry(m map[string]string, out *[]hash.Hash) {
	for _, v := range m {
		h := sha256.New()
		*out = append(*out, h)
		defer h.Write([]byte(v))
	}
}

// QC-009: non-hash value writer passed to helper is exempt.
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

func valueWriterHelper(m map[string]string) {
	w := mixedWriter{}
	for _, v := range m {
		_, _ = fmt.Fprint(w, v)
	}
}

func shortCircuitResetInCondition(m map[string]string, cond bool) {
	h := sha256.New()
	reset := func() bool {
		h.Reset()
		return true
	}
	for _, v := range m {
		if cond && reset() {
			_, _ = h.Write([]byte(v))
		}
	}
}

func methodExprPromotedReset(m map[string]string) {
	h := &promotedHolder{Hash: sha256.New()}
	for _, v := range m {
		(*promotedHolder).Reset(h)
		_, _ = h.Hash.Write([]byte(v))
	}
}

func methodExprPromotedWriteAfterPromotedReset(m map[string]string) {
	h := &promotedHolder{Hash: sha256.New()}
	for _, v := range m {
		h.Reset()
		_, _ = (*promotedHolder).Write(h, []byte(v))
	}
}

func narrowedResetSafely(m map[string]string) {
	h := sha256.New()
	var dst io.Writer = h
	for _, v := range m {
		if hh, ok := dst.(hash.Hash); ok {
			hh.Reset()
			_, _ = h.Write([]byte(v))
		}
	}
}

func forShortCircuitResetInCondition(m map[string]string, cond bool) {
	h := sha256.New()
	reset := func() bool {
		h.Reset()
		return true
	}
	for _, v := range m {
		for cond && reset() {
			_, _ = h.Write([]byte(v))
			break
		}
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

func namedWrapperResetDelegates(m map[string]string) {
	h := &countingHash{inner: sha256.New()}
	for _, v := range m {
		h.Reset()
		_, _ = h.Write([]byte(v))
	}
}

func promotedResetHelperWrite(m map[string]string, h *promotedHolder) {
	for _, v := range m {
		h.Reset()
		_, _ = fmt.Fprint(h, v)
	}
}

func freshFactory() hash.Hash {
	h := fnv.New64a()
	return h
}

func freshFactoryPerEntry(m map[string]string) {
	for _, v := range m {
		h := freshFactory()
		_, _ = h.Write([]byte(v))
	}
}

func pointerDerefValueHelper(m map[string]string) {
	w := &mixedWriter{}
	for _, v := range m {
		_, _ = fmt.Fprint(*w, v)
	}
}

type treeNode struct {
	value    string
	children []*treeNode
}

func recursiveVisitorReset(m map[string]*treeNode) {
	h := sha256.New()
	var visit func(*treeNode)
	visit = func(n *treeNode) {
		if n == nil {
			return
		}
		h.Reset()
		_, _ = h.Write([]byte(n.value))
		for _, child := range n.children {
			visit(child)
		}
	}
	for _, root := range m {
		visit(root)
	}
}

func newDigestWithCallback(shared hash.Hash) hash.Hash {
	observe := func() hash.Hash {
		return shared
	}
	_ = observe()
	h := fnv.New64a()
	return h
}

func freshFactoryCallbackPerEntry(m map[string]string, shared hash.Hash) {
	for _, v := range m {
		h := newDigestWithCallback(shared)
		_, _ = h.Write([]byte(v))
	}
}
