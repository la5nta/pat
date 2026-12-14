package mercury

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/la5nta/wl2k-go/transport"
)

func TestDialURLContext_WrongScheme(t *testing.T) {
	m, _ := newHandshakedModem(t, "N0CALL")
	_, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: "varahf", Target: "W1AW"})
	if err != transport.ErrUnsupportedScheme {
		t.Errorf("error = %v, want %v", err, transport.ErrUnsupportedScheme)
	}
}

func TestDialURLContext_Success_NegotiatedBandwidthReturned(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	f.OnCommand = func(cmd string) {
		switch {
		case strings.HasPrefix(cmd, "CONNECT "):
			f.Reply("OK")
			// Requested 2750; Mercury negotiates down to 2300 (its current
			// ceiling for that token) — the caller should see the
			// negotiated value, not the requested one.
			f.Reply("CONNECTED N0CALL W1AW 2300")
		default:
			f.defaultHandle(cmd)
		}
	}

	u := &transport.URL{Scheme: Scheme, Target: "W1AW", Params: url.Values{"bw": {"2750"}}}
	c, err := m.DialURLContext(context.Background(), u)
	if err != nil {
		t.Fatalf("DialURLContext() error = %v", err)
	}
	defer c.Close()

	mc, ok := c.(*conn)
	if !ok {
		t.Fatalf("DialURLContext() returned %T, want *conn", c)
	}
	if got := mc.Bandwidth(); got != "2300" {
		t.Errorf("Bandwidth() = %q, want %q (negotiated, not requested)", got, "2300")
	}

	var sawBW, sawConnect bool
	for _, cmd := range f.Received() {
		if cmd == "BW2750" {
			sawBW = true
		}
		if cmd == "CONNECT N0CALL W1AW" {
			sawConnect = true
		}
	}
	if !sawBW {
		t.Error("BW2750 was never sent")
	}
	if !sawConnect {
		t.Error("CONNECT N0CALL W1AW was never sent")
	}
}

func TestDialURLContext_BandwidthUnsupported(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	var sawConnect bool
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "CONNECT ") {
			sawConnect = true
		}
		f.defaultHandle(cmd)
	}

	u := &transport.URL{Scheme: Scheme, Target: "W1AW", Params: url.Values{"bw": {"999"}}}
	if _, err := m.DialURLContext(context.Background(), u); err == nil {
		t.Fatal("DialURLContext() error = nil, want non-nil for unsupported bandwidth")
	}
	if sawConnect {
		t.Error("CONNECT was sent despite an unsupported bandwidth")
	}
}

func TestDialURLContext_ConcurrentRejected(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	connectSeen := make(chan struct{})
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "CONNECT ") {
			f.Reply("OK")
			close(connectSeen)
			return // Never send CONNECTED - leaves the first dial "connecting" forever.
		}
		f.defaultHandle(cmd)
	}

	go m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W1AW"})
	<-connectSeen

	_, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W2AW"})
	if err == nil {
		t.Fatal("DialURLContext() error = nil, want non-nil while another dial is in flight")
	}
}

func TestDialURLContext_MisaddressedConnectedDoesNotWedgeModem(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	var replyGood bool
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "CONNECT ") {
			f.Reply("OK")
			if replyGood {
				f.Reply("CONNECTED N0CALL W1AW 2300")
			} else {
				// CONNECTED for a session this modem never dialed:
				// handleConnected returns without moving to "connected".
				f.Reply("CONNECTED K1XYZ K2ABC 2300")
			}
			return
		}
		f.defaultHandle(cmd)
	}

	if _, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W1AW"}); err == nil {
		t.Fatal("DialURLContext() error = nil, want non-nil for a misaddressed CONNECTED")
	}

	// The failed dial must have released the connecting slot; a second dial
	// should reach CONNECT, not bounce off the "modem busy" guard.
	replyGood = true
	c, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W1AW"})
	if err != nil {
		t.Fatalf("second DialURLContext() error = %v; modem wedged after a misaddressed CONNECTED", err)
	}
	c.Close()
}

func TestSetBandwidth_PersistsAsDefault(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")

	if err := m.SetBandwidth("500"); err != nil {
		t.Fatalf("SetBandwidth() error = %v", err)
	}
	var sawDefaultBW bool
	for _, cmd := range f.Received() {
		if cmd == "BW500" {
			sawDefaultBW = true
		}
	}
	if !sawDefaultBW {
		t.Fatal("SetBandwidth(\"500\") never sent BW500")
	}

	// A dial with no "bw" param should fall back to the persisted default.
	f.OnCommand = func(cmd string) {
		switch {
		case strings.HasPrefix(cmd, "CONNECT "):
			f.Reply("OK")
			f.Reply("CONNECTED N0CALL W1AW 500")
		default:
			f.defaultHandle(cmd)
		}
	}
	before := len(f.Received())
	c, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W1AW"})
	if err != nil {
		t.Fatalf("DialURLContext() error = %v", err)
	}
	defer c.Close()

	var sawBWDuringDial bool
	for _, cmd := range f.Received()[before:] {
		if cmd == "BW500" {
			sawBWDuringDial = true
		}
	}
	if !sawBWDuringDial {
		t.Error("DialURLContext() without a \"bw\" param never applied the persisted default (BW500)")
	}
}

func TestDialURLContext_InboundConnection_RejectedNotPanic(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")

	// Simulate Mercury reporting an inbound CONNECTED addressed to us while
	// nothing is calling Accept(). It must not crash the process.
	f.Reply("CONNECTED W1AW N0CALL 2300")

	// Give cmdListen a moment to process it, then confirm the modem is
	// still alive and rejected the call with a DISCONNECT.
	time.Sleep(50 * time.Millisecond)
	if !m.Ping() {
		t.Fatal("Ping() = false after an unsolicited inbound CONNECTED, want the modem to still be alive")
	}
	var sawDisconnect bool
	for _, cmd := range f.Received() {
		if cmd == "DISCONNECT" {
			sawDisconnect = true
		}
	}
	if !sawDisconnect {
		t.Error("unsolicited inbound CONNECTED was not rejected with a DISCONNECT")
	}
}

func TestDialURLContext_ContextCanceledBeforeConnect(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	var sawConnect bool
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "CONNECT ") {
			sawConnect = true
		}
		f.defaultHandle(cmd)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := m.DialURLContext(ctx, &transport.URL{Scheme: Scheme, Target: "W1AW"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("DialURLContext() error = %v, want context.Canceled", err)
	}
	if sawConnect {
		t.Error("CONNECT was sent despite an already-canceled context")
	}
	// The failed dial must have released the connecting slot.
	if m.state() != disconnected {
		t.Errorf("state after canceled dial = %v, want disconnected", m.state())
	}
}

func TestDialURLContext_ContextCancel(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	connectSeen := make(chan struct{})
	f.OnCommand = func(cmd string) {
		switch {
		case strings.HasPrefix(cmd, "CONNECT "):
			f.Reply("OK")
			close(connectSeen)
			// Never send CONNECTED - the cancellation must be what unblocks the dial.
		case cmd == "DISCONNECT":
			f.Reply("OK")
			f.Reply("DISCONNECTED")
		default:
			f.defaultHandle(cmd)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := m.DialURLContext(ctx, &transport.URL{Scheme: Scheme, Target: "W1AW"})
		done <- err
	}()

	<-connectSeen
	cancel()

	select {
	case err := <-done:
		if err == nil {
			t.Error("DialURLContext() error = nil, want non-nil after context cancellation")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("DialURLContext() did not return after context cancellation")
	}
}

func TestIdle(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	if !m.Idle() {
		t.Fatal("new modem not idle")
	}
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "CONNECT ") {
			f.Reply("OK")
			f.Reply("CONNECTED N0CALL W1AW 2300")
			return
		}
		f.defaultHandle(cmd)
	}
	c, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W1AW"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if m.Idle() {
		t.Error("connected modem reports idle")
	}
}

func TestDialURLContext_RestoresDefaultBandwidth(t *testing.T) {
	for _, tt := range []struct {
		name, configured, want, response string
	}{
		{"connected", "2750", "BW2750", "CONNECTED N0CALL W1AW 500"},
		{"unanswered", "2750", "BW2750", "DISCONNECTED"},
		{"unconfigured", "", "BW2300", "CONNECTED N0CALL W1AW 500"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, f := newHandshakedModem(t, "N0CALL")
			if tt.configured != "" {
				if err := m.SetBandwidth(tt.configured); err != nil {
					t.Fatal(err)
				}
			}
			f.OnCommand = func(cmd string) {
				f.defaultHandle(cmd)
				if strings.HasPrefix(cmd, "CONNECT ") {
					f.Reply(tt.response)
				}
			}
			before := len(f.Received())
			m.DialURLContext(context.Background(), &transport.URL{
				Scheme: Scheme, Target: "W1AW", Params: url.Values{"bw": {"500"}},
			})
			want := []string{"BW500", "CONNECT N0CALL W1AW", tt.want}
			if got := f.Received()[before:]; !slices.Equal(got, want) {
				t.Errorf("sent %q, want %q", got, want)
			}
		})
	}
}
