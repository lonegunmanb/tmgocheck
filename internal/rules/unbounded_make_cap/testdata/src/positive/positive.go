package positive

type Request struct {
	Limit   int
	Other   int
	Options Options
}

type Options struct {
	PageSize int
}

type MyInt int

type Bytes []byte

func directParam(n int) {
	_ = make([]byte, n) // want `unbounded length n`
}

func namedIntParam(n MyInt) {
	_ = make([]byte, n) // want `unbounded length n`
}

func int32Param(n int32) {
	_ = make([]byte, n) // want `unbounded length n`
}

func fieldSelector(req Request) {
	_ = make([]byte, req.Limit) // want `unbounded length req.Limit`
}

func pointerField(req *Request) {
	_ = make([]byte, req.Limit) // want `unbounded length req.Limit`
}

func nestedField(req Request) {
	_ = make([]byte, req.Options.PageSize) // want `unbounded length req.Options.PageSize`
}

func capacityOnly(req Request) {
	_ = make([]byte, 0, req.Limit) // want `unbounded capacity req.Limit`
}

func lengthAndCapacity(req Request) {
	_ = make([]byte, req.Limit, req.Limit) // want `unbounded length req.Limit and capacity req.Limit`
}

func namedSlice(n int) {
	_ = make(Bytes, n) // want `unbounded length n`
}

func localAlias(req Request) {
	n := req.Limit
	_ = make([]byte, n) // want `unbounded length n`
}

func arithmetic(req Request) {
	_ = make([]byte, req.Limit+1) // want `unbounded length`
	_ = make([]byte, req.Limit*2) // want `unbounded length`
}

func maxOfUnbounded(req Request) {
	_ = make([]byte, max(req.Limit, 1024)) // want `unbounded length`
}

func clampAfterMake(req Request) {
	_ = make([]byte, req.Limit) // want `unbounded length req.Limit`
	if req.Limit > 1024 {
		req.Limit = 1024
	}
}

func nonDominatingClamp(req Request, cond bool) {
	n := req.Limit
	if cond {
		n = 1024
	}
	_ = make([]byte, n) // want `unbounded length n`
}

func reassignAfterClamp(req Request) {
	n := min(req.Limit, 1024)
	n = req.Limit
	_ = make([]byte, n) // want `unbounded length n`
}

func fieldReassign(req Request) {
	req.Limit = 1024
	req.Limit = req.Other
	_ = make([]byte, req.Limit) // want `unbounded length req.Limit`
}

func conversion(req Request) {
	_ = make([]byte, int(req.Limit)) // want `unbounded length`
}

func loopCarried(req Request) {
	n := min(req.Limit, 1024)
	for i := 0; i < 2; i++ {
		_ = make([]byte, n) // want `unbounded length n`
		n = req.Limit
	}
}

func closureCapture(req Request) {
	f := func() {
		_ = make([]byte, req.Limit) // want `unbounded length req.Limit`
	}
	_ = f
}

func unclampedBranch(n int) {
	if n > 1024 {
		_ = make([]byte, n) // want `unbounded length n`
	}
}

func andFalsePath(n int, cond bool) {
	if n > 1024 && cond {
		return
	}
	_ = make([]byte, n) // want `unbounded length n`
}

func boundedLenUnboundedCap(n int) {
	_ = make([]byte, n%100, n) // want `unbounded capacity n`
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
func numericWidenedProduct(rows, cols uint16) []byte {
	return make([]byte, int(rows)*int(cols)) // want `unbounded length`
}

func numericShiftByParam(size, by uint) []byte {
	return make([]byte, size>>by) // want `unbounded length`
}

func numericNegateAfterUpperClamp(raw int) []byte {
	n := min(raw, 1024)
	if n < 0 {
		n = -n
	}
	return make([]byte, n) // want `unbounded length n`
}

func numericFloatScale(amount float64) []byte {
	return make([]byte, int(amount*0.5)) // want `unbounded length`
}

func numericShiftLeft(bits uint) []byte {
	return make([]byte, 0, 1<<bits) // want `unbounded capacity`
}

type Uint32Req struct {
	Size uint32
}

func numericUint32DivBy2(req Uint32Req) []byte {
	return make([]byte, 0, req.Size/2) // want `unbounded capacity`
}

func numericUint32ParamDivBy2(size uint32) []byte {
	return make([]byte, size/2) // want `unbounded length`
}

func numericInt64UnderflowSub(n int64) []byte {
	if n > 100 {
		return nil
	}
	return make([]byte, n-1) // want `unbounded length`
}

func numericInt64UnderflowNeg(n int64) []byte {
	if n > 100 {
		return nil
	}
	return make([]byte, -n) // want `unbounded length`
}

func numericInt64UnderflowMul(n int64) []byte {
	if n > 100 {
		return nil
	}
	return make([]byte, n*2) // want `unbounded length`
}

func numericUint64UnderflowSub(n uint64) []byte {
	if n > 100 {
		return nil
	}
	return make([]byte, n-1) // want `unbounded length`
}

// QC-002 loop flow.
func loopAfterCounted(n int, ready []bool) []byte {
	size := 0
	for i := 0; i < len(ready); i++ {
		if ready[i] {
			size = n
		}
	}
	return make([]byte, size) // want `unbounded length size`
}

func loopPipelineThirdIteration(n, rounds int) {
	next, size := 0, 0
	for i := 0; i < rounds; i++ {
		_ = make([]byte, size) // want `unbounded length size`
		size, next = next, n
	}
}

// QC-003 branch flow.
func switchFallthrough(raw int, mode string) []byte {
	n := 64
	switch mode {
	case "custom":
		n = raw
		fallthrough
	default:
		return make([]byte, n) // want `unbounded length n`
	}
}

func gotoSkipsClamp(n int, reuse bool) []byte {
	if reuse {
		goto allocate
	}
	n = min(n, 1024)
allocate:
	return make([]byte, n) // want `unbounded length n`
}

// QC-004 storage identity.
func storageAliasWrite(req *EmbReq, size int) []byte {
	req.Size = 64
	alias := req
	alias.Size = size
	return make([]byte, req.Size) // want `unbounded length`
}

func storagePointerWrite(req *EmbReq, size int) []byte {
	req.Size = 64
	ptr := &req.Size
	*ptr = size
	return make([]byte, req.Size) // want `unbounded length`
}

// QC-005 closure flow.
func closureEscapesRaw(raw int) func() []byte {
	n := 64
	allocate := func() []byte { return make([]byte, n) } // want `unbounded length n`
	n = raw
	return allocate
}

func closureImmediateWrite(raw int) []byte {
	n := 64
	func() { n = raw }()
	return make([]byte, n) // want `unbounded length n`
}

// QC-006 source transfers.
func sourceIndex(req NestedReq) []byte {
	if len(req.Batches) == 0 {
		return nil
	}
	return make([]byte, req.Batches[0].Size) // want `unbounded length`
}

func sourceMapCommaOK(req NestedReq) []byte {
	n, ok := req.Limits["pageSize"]
	if !ok {
		return nil
	}
	return make([]byte, 0, n) // want `unbounded capacity n`
}

func sourceRange(req NestedReq) {
	for _, batch := range req.Batches {
		_ = make([]byte, batch.Size) // want `unbounded length`
	}
}

func sourceTypeAssert(value any) []byte {
	n, ok := value.(int)
	if !ok {
		return nil
	}
	return make([]byte, n) // want `unbounded length n`
}

func sourceTypeSwitch(value any) []byte {
	switch size := value.(type) {
	case int:
		return make([]byte, size) // want `unbounded length size`
	default:
		return nil
	}
}

func sourceStructLiteral(n int) []byte {
	batch := Batch{Size: n}
	return make([]byte, batch.Size) // want `unbounded length`
}

// QC-007 generics.
func genericNamedSlice[S ~[]E, E any](n int) S {
	return make(S, 0, n) // want `unbounded capacity n`
}

func genericConverted[N ~int | ~int64](n N) []byte {
	return make([]byte, N(n)) // want `unbounded length`
}

// QC-008 expression guards.
func guardShortCircuitUnsafe(n int) bool {
	return n > 1024 && keepNonEmpty(make([]byte, n)) // want `unbounded length n`
}

func keepNonEmpty(b []byte) bool { return len(b) > 0 }

func guardReassignedAfter(n, raw int) []byte {
	if n > 1024 {
		return nil
	}
	n = raw
	return make([]byte, n) // want `unbounded length n`
}
