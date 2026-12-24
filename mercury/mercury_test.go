package mercury

import (
	"net"
	"strings"
	"testing"

	"github.com/la5nta/wl2k-go/transport"
)

// Compile-time interface assertions — see Pat's "Adding transports" wiki
// guide for the contract these satisfy.
var (
	_ transport.Dialer             = &Modem{}
	_ transport.ContextDialer      = &Modem{}
	_ transport.BusyChannelChecker = &Modem{}
	_ net.Conn                     = &conn{}
	_ transport.Flusher            = &conn{}
	_ transport.TxBuffer           = &conn{}
)

func TestNewModem_Handshake(t *testing.T) {
	_, f := newHandshakedModem(t, "N0CALL")

	got := f.Received()
	want := []string{"MYCALL N0CALL", "PUBLIC ON", "COMPRESSION ON", "LISTEN OFF"}
	if len(got) != len(want) {
		t.Fatalf("handshake commands = %v, want %v", got, want)
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("handshake command %d = %q, want %q", i, got[i], w)
		}
	}
}

func TestNewModem_NeverSendsCWID(t *testing.T) {
	_, f := newHandshakedModem(t, "N0CALL")
	for _, c := range f.Received() {
		if strings.Contains(c, "CWID") {
			t.Errorf("unexpected CWID command sent: %q", c)
		}
	}
}

func TestNewModem_MYCALLRejected(t *testing.T) {
	f := newFakeTNC(t)
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "MYCALL ") {
			f.Reply("WRONG")
			return
		}
		f.defaultHandle(cmd)
	}
	ready := make(chan struct{})
	go func() { f.accept(); close(ready) }()

	_, err := NewModem("N0CALL", f.config())
	if err == nil {
		t.Fatal("NewModem() error = nil, want non-nil when MYCALL is rejected")
	}
}

func TestNewModem_RegisteredCallsignNormalized(t *testing.T) {
	f := newFakeTNC(t)
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "MYCALL ") {
			f.Reply("OK")
			f.Reply("REGISTERED n0call") // echoed back in a different case
			return
		}
		f.defaultHandle(cmd)
	}
	ready := make(chan struct{})
	go func() { f.accept(); close(ready) }()

	m, err := NewModem("N0CALL", f.config())
	if err != nil {
		t.Fatalf("NewModem() error = %v; a normalized REGISTERED echo must not fail the handshake", err)
	}
	<-ready
	t.Cleanup(func() { m.Close() })
}

func TestPing(t *testing.T) {
	m, _ := newHandshakedModem(t, "N0CALL")
	if !m.Ping() {
		t.Error("Ping() = false, want true for a freshly handshaked modem")
	}
}

func TestPing_FalseAfterClose(t *testing.T) {
	m, _ := newHandshakedModem(t, "N0CALL")
	m.Close()
	if m.Ping() {
		t.Error("Ping() = true after Close(), want false")
	}
}
