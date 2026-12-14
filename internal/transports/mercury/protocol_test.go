package mercury

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/la5nta/wl2k-go/transport"
)

// acceptInbound starts Accept on a fresh listener, delivers line as an
// inbound CONNECTED, and returns the accepted conn.
func acceptInbound(t *testing.T, m *Modem, f *fakeTNC, line string) *conn {
	t.Helper()
	ln, err := m.Listen()
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	done := make(chan net.Conn, 1)
	go func() {
		c, _ := ln.Accept()
		done <- c
	}()
	time.Sleep(20 * time.Millisecond)
	f.Reply(line)
	select {
	case c := <-done:
		if c == nil {
			t.Fatal("Accept() returned no connection")
		}
		return c.(*conn)
	case <-time.After(2 * time.Second):
		t.Fatalf("inbound %q was not accepted", line)
		return nil
	}
}

func TestVersion_PrefersMercuryLine(t *testing.T) {
	m, _ := newHandshakedModem(t, "N0CALL")
	v, err := m.Version()
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}
	if want := "v1.9.28"; v != want {
		t.Errorf("Version() = %q, want %q", v, want)
	}
}

func TestDialURLContext_RejectsDigipeaters(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	u := &transport.URL{Scheme: Scheme, Target: "W1AW", Digis: []string{"LA1B"}}
	if _, err := m.DialURLContext(context.Background(), u); !errors.Is(err, transport.ErrDigisUnsupported) {
		t.Fatalf("error = %v, want %v", err, transport.ErrDigisUnsupported)
	}
	for _, cmd := range f.Received() {
		if strings.HasPrefix(cmd, "CONNECT ") {
			t.Errorf("sent %q for a digipeated URL", cmd)
		}
	}
}

func TestAccept_DestinationCaseInsensitive(t *testing.T) {
	m, f := newHandshakedModem(t, "n0call")
	c := acceptInbound(t, m, f, "CONNECTED W1AW N0CALL 2300")
	if got := c.RemoteAddr().String(); got != "W1AW" {
		t.Errorf("RemoteAddr() = %q, want W1AW", got)
	}
}

func TestSecondaryCallsigns(t *testing.T) {
	f := newFakeTNC(t)
	ready := make(chan struct{})
	go func() { f.accept(); close(ready) }()
	m, err := NewModem("N0CALL", f.config(), "N0CALL-1", "TAC1")
	if err != nil {
		t.Fatalf("NewModem: %v", err)
	}
	<-ready
	t.Cleanup(func() { m.Close() })

	if !containsCmd(f.Received(), "MYCALL N0CALL N0CALL-1 TAC1") {
		t.Errorf("MYCALL did not register the secondaries: %q", f.Received())
	}
	c := acceptInbound(t, m, f, "CONNECTED W1AW TAC1 2300")
	if got := c.LocalAddr().String(); got != "TAC1" {
		t.Errorf("LocalAddr() = %q, want TAC1 (the callsign that was called)", got)
	}
}

func TestNewModem_RefusedWhileAnotherClientConnected(t *testing.T) {
	f := newFakeTNC(t)
	go func() {
		// Mercury closes a second client's connection at once.
		if c, err := f.ctrlLn.Accept(); err == nil {
			f.dataLn.Accept()
			c.Close()
		}
	}()
	_, err := NewModem("N0CALL", f.config())
	if err == nil || !strings.Contains(err.Error(), "another program") {
		t.Fatalf("error = %v, want one naming another connected program", err)
	}
}

func TestConn_Close_WaitsForLateDisconnected(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	c := dialConnected(t, m, f, "W1AW")

	abortSeen := make(chan struct{}, 1)
	f.OnCommand = func(cmd string) {
		switch cmd {
		case "DISCONNECT":
			// Mercury delivers what is still queued before DISCONNECTED.
			f.Reply("OK")
			go func() { time.Sleep(300 * time.Millisecond); f.Reply("DISCONNECTED") }()
		case "ABORT":
			abortSeen <- struct{}{}
			f.Reply("OK")
		default:
			f.defaultHandle(cmd)
		}
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	select {
	case <-abortSeen:
		t.Error("Close() sent ABORT instead of waiting for DISCONNECTED")
	default:
	}
}

func TestConn_Close_ReturnsWhenModemConnectionDrops(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	c := dialConnected(t, m, f, "W1AW")
	f.OnCommand = func(cmd string) {
		if cmd == "DISCONNECT" {
			f.ctrl.Close() // never confirms, and the control connection dies
			return
		}
		f.defaultHandle(cmd)
	}
	done := make(chan error, 1)
	go func() { done <- c.Close() }()
	select {
	case err := <-done:
		if !errors.Is(err, ErrModemClosed) {
			t.Errorf("Close() error = %v, want %v", err, ErrModemClosed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close() hung after the control connection dropped")
	}
}
