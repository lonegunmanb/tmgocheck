package positive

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

type streamAlias = generatedStream

type concreteStream struct{}

func (*concreteStream) SetHeader(streamMetadata) error  { return nil }
func (*concreteStream) SendHeader(streamMetadata) error { return nil }
func (*concreteStream) SetTrailer(streamMetadata)       {}
func (*concreteStream) Context() context.Context        { return context.Background() }
func (*concreteStream) SendMsg(any) error               { return nil }
func (*concreteStream) RecvMsg(any) error               { return nil }
func (*concreteStream) Send(*response) error            { return nil }

type embeddedStream struct {
	serverStream
}

func (*embeddedStream) Send(*response) error { return nil }

type grpcGeneratedStream interface {
	grpc.ServerStream
	Send(*response) error
}

type grpcConcreteStream struct {
	grpc.ServerStream
}

func (*grpcConcreteStream) Send(*response) error { return nil }

type mutexHolder struct {
	mu sync.Mutex
}

type fakeMutex struct{}

func (*fakeMutex) Lock()   {}
func (*fakeMutex) Unlock() {}

func goClosureSend(stream generatedStream) {
	go func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func goClosureSendMsg(stream serverStream) {
	go func() {
		_ = stream.SendMsg(&response{}) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
	}()
}

func callbackSend(stream generatedStream, emit func(func(*response) error)) {
	emit(func(resp *response) error {
		return stream.Send(resp) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	})
}

func callbackSendMsg(stream serverStream, consume func(func(any) error)) {
	consume(func(msg any) error {
		return stream.SendMsg(msg) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
	})
}

func nestedCallback(stream generatedStream, emit func(func())) {
	go func() {
		emit(func() {
			_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
		})
	}()
}

func lockReleasedBeforeSend(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		mu.Unlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func conditionalLock(stream generatedStream, cond bool) {
	var mu sync.Mutex
	go func() {
		if cond {
			mu.Lock()
			defer mu.Unlock()
		}
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func conditionalUnlock(stream generatedStream, cond bool) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		if cond {
			mu.Unlock()
		}
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func readLockOnly(stream generatedStream) {
	var mu sync.RWMutex
	go func() {
		mu.RLock()
		defer mu.RUnlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func customMutex(stream generatedStream) {
	var mu fakeMutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func lockerInterface(stream generatedStream, locker sync.Locker) {
	go func() {
		locker.Lock()
		defer locker.Unlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func outerLockNotInClosure(stream generatedStream) {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	go func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func callbackLockReleased(stream generatedStream, emit func(func())) {
	var mu sync.Mutex
	emit(func() {
		mu.Lock()
		mu.Unlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	})
}

func callbackBranchUnlock(stream generatedStream, emit func(func()), cond bool) {
	var mu sync.Mutex
	emit(func() {
		mu.Lock()
		defer mu.Unlock()
		if cond {
			mu.Unlock()
		}
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	})
}

func switchMissingLock(stream generatedStream, mode int) {
	var mu sync.Mutex
	go func() {
		switch mode {
		case 1:
			mu.Lock()
			defer mu.Unlock()
		default:
		}
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func switchUnlock(stream generatedStream, mode int) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		switch mode {
		case 1:
			mu.Unlock()
		}
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func selectUnlock(stream generatedStream, ch <-chan struct{}) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		select {
		case <-ch:
			mu.Unlock()
		default:
		}
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func loopUnlock(stream generatedStream, n int) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		for i := 0; i < n; i++ {
			mu.Unlock()
			break
		}
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func rangeLockInsideLoop(stream generatedStream, items []int) {
	var mu sync.Mutex
	go func() {
		for range items {
			mu.Lock()
			defer mu.Unlock()
		}
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func rangeUnlock(stream generatedStream, items []int) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer mu.Unlock()
		for range items {
			mu.Unlock()
			break
		}
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func gotoUnlock(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		goto flush
	flush:
		mu.Unlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func nestedFuncLit(stream generatedStream) {
	go func() {
		func() {
			_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
		}()
	}()
}

func lockAfterSend(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
		mu.Lock()
		defer mu.Unlock()
	}()
}

func deferOrderUnlocksBeforeSend(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		mu.Lock()
		defer stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
		defer mu.Unlock()
	}()
}

func outerCallbackLocks(stream generatedStream, emit func(func())) {
	var mu sync.Mutex
	emit(func() {
		mu.Lock()
		defer mu.Unlock()
		emit(func() {
			_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
		})
	})
}

func embeddedStreamSend(stream *embeddedStream) {
	go func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func concreteStreamSend(stream *concreteStream) {
	go func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func aliasStreamSend(stream streamAlias) {
	go func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func genericStreamSend[S generatedStream](stream S) {
	go func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func grpcInterfaceSend(stream grpcGeneratedStream) {
	go func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func grpcServerStreamSendMsg(stream grpc.ServerStream) {
	go func() {
		_ = stream.SendMsg(&response{}) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
	}()
}

func grpcConcreteSend(stream *grpcConcreteStream) {
	go func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func goCallback(stream generatedStream, consume func(func())) {
	go consume(func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	})
}

func deferredCallback(stream generatedStream, emit func(func())) {
	defer emit(func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	})
}

func localCallbackVariable(stream generatedStream, register func(func())) {
	callback := func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}
	register(callback)
}

func goLocalCallback(stream generatedStream) {
	callback := func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}
	go callback()
}

func callbackCallsLocalSend(stream generatedStream, register func(func())) {
	send := func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}
	register(func() {
		send()
	})
}

func aliasUnlockBeforeSend(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		lock := mu
		lock.Lock()
		mu.Unlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func pointerAliasUnlockBeforeSend(stream generatedStream) {
	mu := &sync.Mutex{}
	go func() {
		lock := mu
		lock.Lock()
		mu.Unlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func fieldAliasUnlockBeforeSend(holder *mutexHolder, stream generatedStream) {
	go func() {
		lock := &holder.mu
		lock.Lock()
		holder.mu.Unlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func localCallbackUnlocksOuter(stream generatedStream) {
	var mu sync.Mutex
	unlock := func() { mu.Unlock() }
	go func() {
		mu.Lock()
		defer mu.Unlock()
		unlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func directGoSend(stream generatedStream) {
	go stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
}

func directGoSendMsg(stream serverStream) {
	go stream.SendMsg(&response{}) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
}

func assignedCallbackVariable(stream generatedStream, register func(func())) {
	var callback func()
	callback = func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}
	register(callback)
}

func aliasedCallbackVariable(stream generatedStream, register func(func())) {
	callback := func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}
	alias := callback
	register(alias)
}

func goClosureDeferredCallback(stream generatedStream) {
	callback := func() {
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}
	go func() {
		defer callback()
	}()
}

func goClosureDeferredSendLit(stream generatedStream) {
	go func() {
		defer func() {
			_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
		}()
	}()
}

func arrayLockReleased(stream generatedStream) {
	locks := [1]sync.Mutex{}
	go func() {
		locks[0].Lock()
		locks[0].Unlock()
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

func methodExpressionLockReleased(stream generatedStream) {
	var mu sync.Mutex
	go func() {
		(*sync.Mutex).Lock(&mu)
		(*sync.Mutex).Unlock(&mu)
		_ = stream.Send(&response{}) // want "unsynchronized concurrent call to stream\\.Send on a gRPC ServerStream"
	}()
}

type recursiveNode struct {
	name     string
	children []*recursiveNode
}

func recursiveTreeWalker(stream serverStream, root *recursiveNode) {
	go func() {
		var walk func(*recursiveNode)
		walk = func(node *recursiveNode) {
			if node == nil {
				return
			}
			_ = stream.SendMsg(node.name) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
			for _, child := range node.children {
				walk(child)
			}
		}
		walk(root)
	}()
}

func recursiveClosureCycle(stream serverStream, root *recursiveNode) {
	go func() {
		var even, odd func(*recursiveNode)
		even = func(node *recursiveNode) {
			if node == nil {
				return
			}
			_ = stream.SendMsg(node.name) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
			odd(node)
		}
		odd = func(node *recursiveNode) {
			if node == nil {
				return
			}
			even(node)
		}
		even(root)
	}()
}

type localMetadataMirror interface {
	SetHeader(streamMetadata) error
	SendHeader(streamMetadata) error
	SetTrailer(streamMetadata)
	Context() context.Context
	SendMsg(any) error
	RecvMsg(any) error
}

func localMetadataMirrorSend(stream localMetadataMirror) {
	go func() {
		_ = stream.SendMsg(nil) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
	}()
}

type anyAlias = any

type aliasAnyMirror interface {
	SetHeader(streamMetadata) error
	SendHeader(streamMetadata) error
	SetTrailer(streamMetadata)
	Context() context.Context
	SendMsg(anyAlias) error
	RecvMsg(anyAlias) error
}

func aliasAnyMirrorSend(stream aliasAnyMirror) {
	go func() {
		_ = stream.SendMsg(nil) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
	}()
}

type shadowingLoggerStream struct {
	grpc.ServerStream
}

func (*shadowingLoggerStream) SendMsg(string) error { return nil }

func embeddedServerStreamCall(stream *shadowingLoggerStream) {
	go func() {
		_ = stream.ServerStream.SendMsg(nil) // want "unsynchronized concurrent call to stream\\.ServerStream\\.SendMsg on a gRPC ServerStream"
	}()
}

func calleeDeferredUnlockBeforeSend(stream serverStream, mu *sync.Mutex) {
	go func() {
		mu.Lock()
		func() {
			defer mu.Unlock()
		}()
		_ = stream.SendMsg(nil) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
	}()
}

func fixedArrayRangeSend(stream serverStream) {
	go func() {
		for i := range [2]struct{}{} {
			_ = stream.SendMsg(i) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
		}
	}()
}

func rangeContinueUnlocksBeforeSend(stream serverStream, mu *sync.Mutex, batch []int) {
	go func() {
		mu.Lock()
		for i := range batch {
			if i == len(batch)-1 {
				mu.Unlock()
			}
			continue
		}
		_ = stream.SendMsg(nil) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
		if len(batch) == 0 {
			mu.Unlock()
		}
	}()
}

func positiveIntegerRangeUnlocks(stream serverStream, mu *sync.Mutex) {
	go func() {
		mu.Lock()
		for range 2 {
			mu.Unlock()
		}
		_ = stream.SendMsg(nil) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
	}()
}

func directGoInsideLockedGoroutine(stream serverStream, mu *sync.Mutex) {
	go func() {
		payload := "response"
		mu.Lock()
		go stream.SendMsg(payload) // want "unsynchronized concurrent call to stream\\.SendMsg on a gRPC ServerStream"
		_ = stream.SendMsg(payload)
		mu.Unlock()
	}()
}
