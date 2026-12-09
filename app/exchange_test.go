package app

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestExchangeReturnsAfterShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	a := createTestApp()
	a.exchangeChan = a.exchangeLoop(ctx)
	a.exchangeDone = ctx.Done()
	cancel()
	aConn, bConn := net.Pipe()
	defer bConn.Close()
	done := make(chan error, 1)
	go func() { done <- a.exchange(aConn, "TEST", true) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("exchange blocked after shutdown")
	}
}
