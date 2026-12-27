package negative

import (
	"context"
	"sync"

	"google.golang.org/grpc"
)

type streamMetadata map[string][]string

type serverStream interface {
	SetHeader(streamMetadata) error
	SendHeader(streamMetadata) error
	SetTrailer(streamMetadata)
	Context() context.Context
	SendMsg(any) error
	RecvMsg(any) error
}

type response struct {
	Value string
}

type generatedStream interface {
	serverStream
	Send(*response) error
}

type sender struct {
	mu     sync.Mutex
	stream generatedStream
}

func (s *sender) guardedFieldSend() {
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		_ = s.stream.Send(&response{})
	}()
}

type embeddedMutex struct {
	sync.Mutex
	stream generatedStream
}

func (s *embeddedMutex) guardedEmbeddedSend() {
	go func() {
		s.Lock()
		defer s.Unlock()
		_ = s.stream.Send(&response{})
	}()
}

func directSequentialSend(stream generatedStream) error {
	return stream.Send(&response{})
}

func directSequentialSendMsg(stream serverStream) error {
	return stream.SendMsg(&response{})
}

func guardedGoClosure(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		_ = stream.Send(&response{})
	}()
}

func guardedGoClosureExplicitUnlock(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		_ = stream.Send(&response{})
		mu.Unlock()
	}()
}

func guardedCallback(stream generatedStream, emit func(func())) {
	var mu sync.Mutex
	emit(func() {
		mu.Lock()
		defer mu.Unlock()
		_ = stream.Send(&response{})
	})
}

func guardedRWMutex(stream generatedStream) {
	var mu sync.RWMutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		_ = stream.Send(&response{})
	}()
}

func guardedDeferredClosure(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer func() { mu.Unlock() }()
		_ = stream.Send(&response{})
	}()
}

func guardedDeferBeforeLock(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		defer mu.Unlock()
		mu.Lock()
		_ = stream.Send(&response{})
	}()
}

func guardedDeferSendBeforeUnlock(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		defer stream.Send(&response{})
	}()
}

func guardedBranchBoth(stream generatedStream, cond bool) {
	var mu sync.Mutex
	go func() {
		if cond {
			mu.Lock()
			defer mu.Unlock()
		} else {
			mu.Lock()
			defer mu.Unlock()
		}
		_ = stream.Send(&response{})
	}()
}

func guardedEarlyReturn(stream generatedStream, cond bool) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		if cond {
			return
		}
		_ = stream.Send(&response{})
	}()
}

func guardedLoop(stream generatedStream, n int) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		for i := 0; i < n; i++ {
			_ = stream.Send(&response{})
		}
	}()
}

func guardedLoopToggle(stream generatedStream, n int) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		for i := 0; i < n; i++ {
			mu.Unlock()
			mu.Lock()
		}
		_ = stream.Send(&response{})
	}()
}

func guardedSwitchAllCases(stream generatedStream, mode int) {
	var mu sync.Mutex
	go func() {
		switch mode {
		case 1:
			mu.Lock()
			defer mu.Unlock()
		default:
			mu.Lock()
			defer mu.Unlock()
		}
		_ = stream.Send(&response{})
	}()
}

func guardedSelectAllCases(stream generatedStream, ch <-chan struct{}) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		select {
		case <-ch:
		default:
		}
		_ = stream.Send(&response{})
	}()
}

func guardOtherMutexUnlock(stream generatedStream) {
	var sendMu, otherMu sync.Mutex
	go func() {
		sendMu.Lock()
		defer sendMu.Unlock()
		otherMu.Lock()
		otherMu.Unlock()
		_ = stream.Send(&response{})
	}()
}

func lockAndRelock(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		mu.Unlock()
		mu.Lock()
		defer mu.Unlock()
		_ = stream.Send(&response{})
	}()
}

func guardedCallbackExplicitUnlock(stream generatedStream, emit func(func())) {
	var mu sync.Mutex
	emit(func() {
		mu.Lock()
		_ = stream.Send(&response{})
		mu.Unlock()
	})
}

func guardedCallbackSendMsg(stream serverStream, emit func(func())) {
	var mu sync.Mutex
	emit(func() {
		mu.Lock()
		defer mu.Unlock()
		_ = stream.SendMsg(&response{})
	})
}

func guardedGoSendMsg(stream serverStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		_ = stream.SendMsg(&response{})
	}()
}

func directGRPCSend(stream grpc.ServerStream) error {
	return stream.SendMsg(&response{})
}

func guardedGRPCSend(stream grpc.ServerStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		_ = stream.SendMsg(&response{})
	}()
}

type channelStream struct {
	ch chan string
}

func (c *channelStream) Send(value string) error {
	c.ch <- value
	return nil
}

func (c *channelStream) SendMsg(value string) error {
	return c.Send(value)
}

func nonGRPCChannel(stream *channelStream) {
	go func() {
		_ = stream.Send("value")
		_ = stream.SendMsg("value")
	}()
}

type partialStream interface {
	SetHeader(streamMetadata) error
	SendHeader(streamMetadata) error
	SetTrailer(streamMetadata)
	Context() context.Context
	SendMsg(any) error
	Send(any) error
}

func partialServerStream(stream partialStream) {
	go func() {
		_ = stream.Send(any(nil))
		_ = stream.SendMsg(any(nil))
	}()
}

type mailer struct{}

func (*mailer) Send(string) error    { return nil }
func (*mailer) SendMsg(string) error { return nil }

func nonGRPCMailer(m *mailer) {
	go func() {
		_ = m.Send("hello")
		_ = m.SendMsg("hello")
	}()
}

func helperSend(stream generatedStream) error {
	return stream.Send(&response{})
}

func goroutineCallsHelper(stream generatedStream) {
	go helperSend(stream)
}

func callbackOnNonGRPC(m *mailer, emit func(func())) {
	emit(func() {
		_ = m.Send("hello")
	})
}

func guardedCallbackAfterUnlockAndRelock(stream generatedStream, emit func(func())) {
	var mu sync.Mutex
	emit(func() {
		mu.Lock()
		mu.Unlock()
		mu.Lock()
		defer mu.Unlock()
		_ = stream.Send(&response{})
	})
}

func guardedRangeWithLockBefore(stream generatedStream, items []int) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		for range items {
			_ = stream.Send(&response{})
		}
	}()
}

func guardedZeroLengthRange(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		for range [0]int{} {
			mu.Unlock()
		}
		_ = stream.Send(&response{})
	}()
}

func aliasLockGuards(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		lock := mu
		lock.Lock()
		defer mu.Unlock()
		_ = stream.Send(&response{})
	}()
}

func localCallbackNotPassed(stream generatedStream) {
	callback := func() {
		_ = stream.Send(&response{})
	}
	callback()
}

func localCallbackDeferred(stream generatedStream) {
	callback := func() {
		_ = stream.Send(&response{})
	}
	defer callback()
}

func localCallbackGuarded(stream generatedStream, register func(func())) {
	var mu sync.Mutex
	callback := func() {
		mu.Lock()
		defer mu.Unlock()
		_ = stream.Send(&response{})
	}
	register(callback)
}

func localCallbackCalledUnderLock(stream generatedStream) {
	var mu sync.Mutex
	callback := func() {
		_ = stream.Send(&response{})
	}
	go func() {
		mu.Lock()
		defer mu.Unlock()
		callback()
	}()
}

func assignedCallbackNotInvoked(stream generatedStream) {
	go func() {
		callback := func() {
			_ = stream.Send(&response{})
		}
		_ = callback
	}()
}

func returnedCallbackNotInvoked(stream generatedStream) {
	go func() func() {
		return func() {
			_ = stream.Send(&response{})
		}
	}()
}

type wrongSignatureStream struct{}

func (*wrongSignatureStream) SetHeader(string) error  { return nil }
func (*wrongSignatureStream) SendHeader(string) error { return nil }
func (*wrongSignatureStream) SetTrailer(string)       {}
func (*wrongSignatureStream) Context() string         { return "" }
func (*wrongSignatureStream) SendMsg(string) error    { return nil }
func (*wrongSignatureStream) RecvMsg(string) error    { return nil }
func (*wrongSignatureStream) Send(string) error       { return nil }

func wrongSignatureServerStream(stream *wrongSignatureStream) {
	go func() {
		_ = stream.Send("value")
		_ = stream.SendMsg("value")
	}()
}

type missingErrorStream struct{}

func (*missingErrorStream) SetHeader(any)            {}
func (*missingErrorStream) SendHeader(any)           {}
func (*missingErrorStream) SetTrailer(any)           {}
func (*missingErrorStream) Context() context.Context { return context.Background() }
func (*missingErrorStream) SendMsg(any)              {}
func (*missingErrorStream) RecvMsg(any)              {}
func (*missingErrorStream) Send(any) error           { return nil }

func missingErrorServerStream(stream *missingErrorStream) {
	go func() {
		_ = stream.Send(any(nil))
		stream.SendMsg(any(nil))
	}()
}

func arrayLockGuards(stream generatedStream) {
	locks := [1]sync.Mutex{}
	go func() {
		locks[0].Lock()
		defer locks[0].Unlock()
		_ = stream.Send(&response{})
	}()
}

func arrayLockAliasGuards(stream generatedStream) {
	locks := [1]sync.Mutex{}
	go func() {
		lock := &locks[0]
		lock.Lock()
		defer locks[0].Unlock()
		_ = stream.Send(&response{})
	}()
}

func methodExpressionLockGuards(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		(*sync.Mutex).Lock(&mu)
		defer (*sync.Mutex).Unlock(&mu)
		_ = stream.Send(&response{})
	}()
}

func zeroIntegerRange(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		for range 0 {
			mu.Unlock()
		}
		_ = stream.Send(&response{})
	}()
}

type guardedNode struct {
	name     string
	children []*guardedNode
}

func guardedRecursiveTreeWalker(stream serverStream, root *guardedNode) {
	var mu sync.Mutex
	go func() {
		var walk func(*guardedNode)
		walk = func(node *guardedNode) {
			if node == nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			_ = stream.SendMsg(node.name)
			for _, child := range node.children {
				walk(child)
			}
		}
		walk(root)
	}()
}

type typedMessageBus interface {
	SetHeader(streamMetadata) error
	SendHeader(streamMetadata) error
	SetTrailer(streamMetadata)
	Context() context.Context
	SendMsg(string) error
	RecvMsg(*string) error
	Send(string) error
}

func typedMessageBusSend(stream typedMessageBus) {
	go func() {
		_ = stream.SendMsg("mail")
		_ = stream.RecvMsg(new(string))
		_ = stream.Send("mail")
	}()
}

type stringHeaderBus interface {
	SetHeader(string) error
	SendHeader(string) error
	SetTrailer(string)
	Context() context.Context
	SendMsg(any) error
	RecvMsg(any) error
}

func stringHeaderBusSend(stream stringHeaderBus) {
	go func() {
		_ = stream.SendMsg("mail")
		_ = stream.RecvMsg("mail")
	}()
}

type shadowingLoggerStream struct {
	grpc.ServerStream
}

func (*shadowingLoggerStream) SendMsg(string) error { return nil }

func shadowedSendMsg(stream *shadowingLoggerStream) {
	go func() {
		_ = stream.SendMsg("log line")
	}()
}

func guardedSendAfterIIFE(stream serverStream, mu *sync.Mutex) {
	go func() {
		mu.Lock()
		defer mu.Unlock()
		snapshot := func() string { return "response" }()
		_ = stream.SendMsg(snapshot)
	}()
}

func positiveIntegerRangeLocks(stream serverStream, mu *sync.Mutex) {
	go func() {
		for range 1 {
			mu.Lock()
		}
		defer mu.Unlock()
		_ = stream.SendMsg(nil)
	}()
}

func guardedZeroStructArrayRange(stream serverStream, mu *sync.Mutex) {
	go func() {
		mu.Lock()
		defer mu.Unlock()
		for range [0]struct{}{} {
			mu.Unlock()
		}
		_ = stream.SendMsg(nil)
	}()
}

func plainSendInsideLockedGoroutine(stream serverStream, mu *sync.Mutex) {
	go func() {
		mu.Lock()
		_ = stream.SendMsg(nil)
		mu.Unlock()
	}()
}
