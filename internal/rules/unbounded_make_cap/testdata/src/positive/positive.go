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
