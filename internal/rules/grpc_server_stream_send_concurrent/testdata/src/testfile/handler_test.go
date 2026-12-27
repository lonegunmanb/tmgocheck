package testfile

import (
	"context"
	"testing"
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

type generatedStream interface {
	serverStream
	Send(any) error
}

func TestUnsafeConcurrentSend(t *testing.T) {
	var stream generatedStream
	go func() {
		_ = stream.Send(nil)
	}()
}
