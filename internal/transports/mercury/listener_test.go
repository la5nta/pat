package mercury

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/la5nta/wl2k-go/transport"
)

// Compile-time interface assertion — see Pat's "Adding transports" wiki guide.
var _ net.Listener = &listener{}

func containsCmd(cmds []string, want string) bool {
	for _, c := range cmds {
		if c == want {
			return true
		}
	}
	return false
}

func TestListen_SendsListenOn(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	ln, err := m.Listen()
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer ln.Close()

	var sawListenOn bool
	for _, cmd := range f.Received() {
		if cmd == "LISTEN ON" {
			sawListenOn = true
		}
	}
	if !sawListenOn {
		t.Error("Listen() never sent LISTEN ON")
	}
}

func TestListener_Addr(t *testing.T) {
	m, _ := newHandshakedModem(t, "N0CALL")
	ln, err := m.Listen()
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer ln.Close()

	if got := ln.Addr().String(); got != "N0CALL" {
		t.Errorf("Addr() = %q, want %q", got, "N0CALL")
	}
}

func TestAccept_DeliversInboundConnection(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	ln, err := m.Listen()
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer ln.Close()

	type result struct {
		c   net.Conn
		err error
	}
	acceptDone := make(chan result, 1)
	go func() {
		c, err := ln.Accept()
		acceptDone <- result{c, err}
	}()

	// Give Accept a moment to start blocking before delivering the inbound
	// CONNECTED line — otherwise the fake TNC's Reply could race the fake's
	// own read goroutine ahead of ln.Accept() actually subscribing.
	time.Sleep(20 * time.Millisecond)
	f.Reply("CONNECTED W1AW N0CALL 2300")

	select {
	case res := <-acceptDone:
		if res.err != nil {
			t.Fatalf("Accept() error = %v", res.err)
		}
		mc, ok := res.c.(*conn)
		if !ok {
			t.Fatalf("Accept() returned %T, want *conn", res.c)
		}
		if got := mc.RemoteAddr().String(); got != "W1AW" {
			t.Errorf("RemoteAddr() = %q, want %q", got, "W1AW")
		}
		if got := mc.Bandwidth(); got != "2300" {
			t.Errorf("Bandwidth() = %q, want %q", got, "2300")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Accept() did not return after inbound CONNECTED")
	}
}

func TestAccept_NoPendingAccept_DroppedWithDisconnect(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	ln, err := m.Listen()
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer ln.Close()

	f.Reply("CONNECTED W1AW N0CALL 2300")

	time.Sleep(50 * time.Millisecond)
	if !m.Ping() {
		t.Fatal("Ping() = false after a dropped inbound CONNECTED, want the modem to still be alive")
	}
	var sawDisconnect bool
	for _, cmd := range f.Received() {
		if cmd == "DISCONNECT" {
			sawDisconnect = true
		}
	}
	if !sawDisconnect {
		t.Error("inbound CONNECTED with no pending Accept() was not rejected with DISCONNECT")
	}
}

func TestAccept_RejectedInboundDoesNotBlockSubsequentDial(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	ln, err := m.Listen()
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer ln.Close()

	// Set the handler for the follow-up dial up front — reassigning
	// f.OnCommand later, after the fake's dispatch goroutine is already
	// live processing the rejection below, would itself race that
	// goroutine's read of f.OnCommand.
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "CONNECT ") {
			f.Reply("OK")
			f.Reply("CONNECTED N0CALL W2AW 2300")
			return
		}
		f.defaultHandle(cmd)
	}

	// No one is calling Accept(): this must be dropped (defaultHandle above
	// answers the resulting DISCONNECT), and must not leave the modem
	// looking "connected" (and therefore busy) afterward. Wait for the
	// rejection to actually land — via f.Received(), not a sleep — before
	// dialing, so the assertion below can't race the modem's own handling
	// of the inbound line.
	f.Reply("CONNECTED W1AW N0CALL 2300")
	deadline := time.Now().Add(2 * time.Second)
	for !containsCmd(f.Received(), "DISCONNECT") {
		if time.Now().After(deadline) {
			t.Fatal("inbound CONNECTED with no pending Accept() was never rejected with DISCONNECT")
		}
		time.Sleep(time.Millisecond)
	}

	c, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W2AW"})
	if err != nil {
		t.Fatalf("DialURLContext() error = %v, want success — a rejected inbound call must not leave the modem busy", err)
	}
	c.Close()
}

func TestAccept_RejectedWhileDialInFlight(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	ln, err := m.Listen()
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer ln.Close()

	acceptDone := make(chan struct {
		c   net.Conn
		err error
	}, 1)
	go func() {
		c, err := ln.Accept()
		acceptDone <- struct {
			c   net.Conn
			err error
		}{c, err}
	}()
	time.Sleep(20 * time.Millisecond)

	connectSeen := make(chan struct{})
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "CONNECT ") {
			f.Reply("OK")
			close(connectSeen)
			return // Never reply CONNECTED - leaves the dial "connecting".
		}
		f.defaultHandle(cmd)
	}
	ctx, cancelDial := context.WithCancel(context.Background())
	defer cancelDial()
	dialDone := make(chan error, 1)
	go func() {
		_, err := m.DialURLContext(ctx, &transport.URL{Scheme: Scheme, Target: "W2AW"})
		dialDone <- err
	}()
	<-connectSeen

	// An unrelated inbound CONNECTED arrives while our own dial is still
	// "connecting". It must be rejected outright — even though Accept() is
	// actively waiting — rather than satisfy the in-flight dial with a
	// connection to the wrong remote.
	f.Reply("CONNECTED W1AW N0CALL 2300")

	select {
	case res := <-acceptDone:
		t.Fatalf("Accept() returned (conn=%v, err=%v), want it to keep blocking — the inbound call should have been rejected while a dial is in flight", res.c, res.err)
	case <-time.After(200 * time.Millisecond):
	}

	var sawDisconnect bool
	for _, cmd := range f.Received() {
		if cmd == "DISCONNECT" {
			sawDisconnect = true
		}
	}
	if !sawDisconnect {
		t.Error("inbound CONNECTED arriving mid-dial was not rejected with DISCONNECT")
	}

	// Cancel the in-flight dial so the test can clean up.
	cancelDial()
	select {
	case err := <-dialDone:
		if err == nil {
			t.Error("DialURLContext() error = nil, want non-nil (it never received its own CONNECTED)")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("DialURLContext() never returned after context cancellation")
	}
}

func TestListenerClose_SendsListenOffAndUnblocksAccept(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	ln, err := m.Listen()
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}

	acceptDone := make(chan error, 1)
	go func() {
		_, err := ln.Accept()
		acceptDone <- err
	}()

	time.Sleep(20 * time.Millisecond)
	if err := ln.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	select {
	case err := <-acceptDone:
		if err != ErrListenerClosed {
			t.Errorf("Accept() error = %v, want %v", err, ErrListenerClosed)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Accept() did not unblock after listener Close()")
	}

	var sawListenOff bool
	for _, cmd := range f.Received() {
		if cmd == "LISTEN OFF" {
			sawListenOff = true
		}
	}
	if !sawListenOff {
		t.Error("Close() never sent LISTEN OFF")
	}
}

func TestDeliverInbound_ConnectedOnHandoff(t *testing.T) {
	m, _ := newHandshakedModem(t, "N0CALL")
	go func() { <-m.inboundConns }()
	pollUntil(t, 2*time.Second, func() bool { return m.deliverInbound(m.newConn("N0CALL", "W1AW", "2300")) },
		"inbound connection never accepted")
	if m.state() != connected {
		t.Error("connection handed over before the modem was marked connected")
	}
}
