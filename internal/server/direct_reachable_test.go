package server

import (
	"context"
	"errors"
	"net"
	"testing"
)

func TestWaitForDirectReachableAcceptsAListeningPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback listener available: %v", err)
	}
	defer listener.Close()

	address := listener.Addr().(*net.TCPAddr)
	if err := waitForDirectReachable(context.Background(), "127.0.0.1", address.Port); err != nil {
		t.Fatalf("a listening port was reported unreachable: %v", err)
	}
}

func TestWaitForDirectReachableStopsWhenTheContextEnds(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback listener available: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	// Close it so every dial is refused and the only way out is the context.
	if err := listener.Close(); err != nil {
		t.Fatalf("close the listener: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = waitForDirectReachable(ctx, "127.0.0.1", port)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
