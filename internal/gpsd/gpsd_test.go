package gpsd

import (
	"bufio"
	"context"
	"net"
	"testing"
	"time"
)

func TestCloseInterruptsNext(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	c := &Conn{tcpConn: a, rd: bufio.NewReader(a)}
	readDone := make(chan struct{})
	go func() { c.Next(); close(readDone) }()
	time.Sleep(30 * time.Millisecond)
	closeDone := make(chan struct{})
	go func() { c.Close(); close(closeDone) }()
	select {
	case <-closeDone:
	case <-time.After(time.Second):
		t.Fatal("Close blocked behind Next")
	}
	select {
	case <-readDone:
	case <-time.After(time.Second):
		t.Fatal("Next did not unblock")
	}
}

func TestDialContextCancelsHandshake(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	go func() { c, _ := ln.Accept(); accepted <- c }()
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { _, e := DialContext(ctx, ln.Addr().String()); result <- e }()
	peer := <-accepted
	defer peer.Close()
	cancel()
	select {
	case e := <-result:
		if e != context.Canceled {
			t.Fatalf("got %v, want canceled", e)
		}
	case <-time.After(time.Second):
		t.Fatal("handshake ignored cancellation")
	}
}
