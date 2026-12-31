// Package net mimics the standard library package under a different import path.
package net

import stdnet "net"

// Use the real address type so only the listener function identity differs.
type UnixAddr = stdnet.UnixAddr

func Listen(network, address string) (stdnet.Listener, error) { return nil, nil }

func ListenUnix(network string, address *UnixAddr) (*stdnet.UnixListener, error) {
	return nil, nil
}
