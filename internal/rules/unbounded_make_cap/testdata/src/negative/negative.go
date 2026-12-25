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
