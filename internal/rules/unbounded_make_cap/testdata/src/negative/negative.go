package negative

type Request struct {
	Limit   int
	Narrow  uint8
	Options Options
}

type Options struct {
	PageSize int
}

type Bytes []byte

var globalReq Request

func unknown() int {
	return 1
}

func constants() {
	_ = make([]byte, 10)
	_ = make([]byte, 0, 1024)
	const max = 1024
	_ = make([]byte, max)
	_ = make([]byte, 1<<20)
	_ = make(Bytes, 10)
}

func lengthsAndCaps(s []byte, m map[string]int) {
	_ = make([]byte, len(s))
	_ = make([]byte, len(m))
	_ = make([]byte, 0, cap(s))
	_ = make([]byte, len(s), cap(s))
}

func minClamps(req Request) {
	_ = make([]byte, min(req.Limit, 1024))
	_ = make([]byte, 0, min(req.Limit, 1024))
	_ = make([]byte, min(len([]byte{}), req.Limit))
}

func earlyReturnClamp(req Request) {
	if req.Limit > 1024 {
		return
	}
	_ = make([]byte, req.Limit)
}

func panicClamp(req Request) {
	if req.Limit > 1024 {
		panic("too big")
	}
	_ = make([]byte, req.Limit)
}

func elseBranchClamp(req Request) {
	if req.Limit > 1024 {
		return
	} else {
		_ = make([]byte, req.Limit)
	}
}

func assignClamp(req Request) {
	if req.Limit > 1024 {
		req.Limit = 1024
	} else {
		req.Limit = 0
	}
	_ = make([]byte, req.Limit)
}

func upperBoundBranch(req Request) {
	if req.Limit < 1024 {
		_ = make([]byte, req.Limit)
	}
	if req.Limit <= 1024 {
		_ = make([]byte, req.Limit)
	}
}

func reversedComparison(req Request) {
	if 1024 < req.Limit {
		return
	}
	_ = make([]byte, req.Limit)
}

func nestedFieldClamp(req Request) {
	if req.Options.PageSize > 1024 {
		return
	}
	_ = make([]byte, req.Options.PageSize)
}

func fieldAssignClamp(req Request) {
	if req.Limit > 1024 {
		req.Limit = 1024
	}
	_ = make([]byte, req.Limit)
}

func fieldAssignMin(req Request) {
	req.Limit = min(req.Limit, 1024)
	_ = make([]byte, req.Limit)
}

func localClamps(req Request) {
	n := min(req.Limit, 1024)
	if n < 0 {
		n = 0
	}
	_ = make([]byte, n)

	m := req.Limit
	if m > 1024 {
		m = 1024
	}
	_ = make([]byte, m)

	p := req.Limit
	p = min(p, 1024)
	_ = make([]byte, p)
}

func branchLocalClamp(req Request) {
	n := req.Limit
	if n < 1024 {
		_ = make([]byte, n)
	}
}

func loopClamp(req Request) {
	n := req.Limit
	for n > 1024 {
		n = 1024
	}
	_ = make([]byte, n)
}

func orReturnClamp(req Request, cond bool) {
	n := req.Limit
	if n > 1024 || cond {
		return
	}
	_ = make([]byte, n)
}

func nonParameterFields() {
	var local Request
	_ = make([]byte, local.Limit)
	_ = make([]byte, globalReq.Limit)
}

func otherAllocationKinds(req Request) {
	_ = make(map[string]int, req.Limit)
	_ = make(chan int, req.Limit)
}

func boundedOperations(req Request) {
	_ = make([]byte, req.Limit%1024)
	_ = make([]byte, req.Limit&0xff)
	_ = make([]byte, uint8(req.Limit))
}

func unknownFunctionResult() {
	n := unknown()
	_ = make([]byte, n)
}

func localConstants(cond bool) {
	n := 0
	if cond {
		n = 1
	}
	_ = make([]byte, n)
}

func bothBounded(req Request) {
	n := min(req.Limit, 1024)
	_ = make([]byte, n, n)
}

func narrowIntegerParams(n uint8, m int16) {
	_ = make([]byte, n)
	_ = make([]byte, m)
}

func narrowIntegerField(req Request) {
	_ = make([]byte, req.Narrow)
}

type Batch struct {
	Size int
}

type NestedReq struct {
	Batches []Batch
	Limits  map[string]int
}

type EmbLimits struct {
	Size int
}

type EmbReq struct {
	EmbLimits
}

// QC-001 numeric transfers.
func smallMask(n int) []byte {
	mask := 255
	return make([]byte, n&mask)
}

type Uint32Req struct {
	Size uint32
}

func clampedUint32DivBy2(req Uint32Req) []byte {
	if req.Size > 1024 {
		return nil
	}
	return make([]byte, 0, req.Size/2)
}

func clampedInt64Sub(n int64) []byte {
	if n < 0 || n > 100 {
		return nil
	}
	return make([]byte, n-1)
}

func clampedUint64Sub(n uint64) []byte {
	if n == 0 || n > 100 {
		return nil
	}
	return make([]byte, n-1)
}

// QC-002 loop flow.
func loopRetryGuarded(n, next, attempts int) {
	for i := 0; i < attempts && n <= 1024; i++ {
		_ = make([]byte, n)
		n = next
	}
}

// QC-003 branch flow.
func switchGuardReturn(n int) []byte {
	switch {
	case n > 1024:
		return nil
	}
	return make([]byte, n)
}

func switchExhaustiveClamp(n, mode int) []byte {
	switch mode {
	case 1:
		n = min(n, 128)
	default:
		n = min(n, 256)
	}
	return make([]byte, n)
}

func selectDefaultSafe(override <-chan int) []byte {
	n := 64
	select {
	case n = <-override:
		return nil
	default:
		return make([]byte, n)
	}
}

// QC-004 storage identity.
func storagePointerGuard(n *int) []byte {
	if *n > 1024 {
		return nil
	}
	return make([]byte, *n)
}

func storagePromotedGuard(req EmbReq) []byte {
	if req.Size > 1024 {
		return nil
	}
	return make([]byte, req.EmbLimits.Size)
}

func storageCopyClamped(req EmbReq) []byte {
	req.Size = min(req.Size, 1024)
	cp := req
	return make([]byte, cp.Size)
}

func storageReplaced(req *EmbReq) []byte {
	req = &EmbReq{EmbLimits: EmbLimits{Size: 64}}
	return make([]byte, req.Size)
}

// QC-005 closure flow.
func closureCalledAfterClamp(n int) []byte {
	allocate := func() []byte { return make([]byte, n) }
	n = min(n, 1024)
	return allocate()
}

// QC-006 source transfers.
func rangeClamped(req NestedReq) {
	for _, batch := range req.Batches {
		if batch.Size > 1024 {
			continue
		}
		_ = make([]byte, batch.Size)
	}
}

// QC-007 generics.
func genericClamped[S ~[]E, E any](n int) S {
	return make(S, 0, min(n, 1024))
}

func genericMapAlloc[K comparable, V any](n int) map[K]V {
	return make(map[K]V, n)
}

func genericChanAlloc[T any](n int) chan T {
	return make(chan T, n)
}

// QC-008 expression guards.
func guardUnsignedConvert(n int) []byte {
	if uint(n) > 1024 {
		return nil
	}
	return make([]byte, n)
}

func guardComputedSize(n int) []byte {
	if n+32 > 1024 {
		return nil
	}
	return make([]byte, n+32)
}

func keepNonEmpty(b []byte) bool { return len(b) > 0 }

func guardShortCircuitSafe(n int) bool {
	return n <= 1024 && keepNonEmpty(make([]byte, n))
}
