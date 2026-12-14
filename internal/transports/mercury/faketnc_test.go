package mercury

import (
	"net"
	"strings"
	"sync"
	"testing"
)

// fakeTNC is a minimal stand-in for a running Mercury instance: two real
// loopback TCP listeners (control + data) that speak the documented
// command/response/async-line protocol. See mercury/docs (Mercury's TNC
// reference) for the protocol this scripts against.
type fakeTNC struct {
	t      *testing.T
	ctrlLn net.Listener
	dataLn net.Listener

	ctrl net.Conn
	data net.Conn

	mu       sync.Mutex
	received []string

	// OnCommand, if set, replaces the default auto-ack handling for every
	// control-port line received. It runs on the fake's read goroutine.
	OnCommand func(cmd string)
}

func newFakeTNC(t *testing.T) *fakeTNC {
	t.Helper()
	ctrlLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("fake tnc: listen control: %v", err)
	}
	dataLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("fake tnc: listen data: %v", err)
	}
	f := &fakeTNC{t: t, ctrlLn: ctrlLn, dataLn: dataLn}
	t.Cleanup(func() {
		ctrlLn.Close()
		dataLn.Close()
		if f.ctrl != nil {
			f.ctrl.Close()
		}
		if f.data != nil {
			f.data.Close()
		}
	})
	return f
}

func (f *fakeTNC) config() ModemConfig {
	return ModemConfig{
		Host:     "127.0.0.1",
		CmdPort:  f.ctrlLn.Addr().(*net.TCPAddr).Port,
		DataPort: f.dataLn.Addr().(*net.TCPAddr).Port,
	}
}

// accept blocks until both the control and data connections have been
// accepted, then starts serving the control port. Run this in its own
// goroutine before/while constructing a Modem against f.config().
func (f *fakeTNC) accept() {
	var err error
	f.ctrl, err = f.ctrlLn.Accept()
	if err != nil {
		return // listener closed during test cleanup
	}
	f.data, err = f.dataLn.Accept()
	if err != nil {
		return
	}
	go f.serveControl()
}

func (f *fakeTNC) serveControl() {
	buf := make([]byte, 1<<16)
	for {
		n, err := f.ctrl.Read(buf)
		if err != nil {
			return
		}
		for _, c := range strings.Split(string(buf[:n]), "\r") {
			if c == "" {
				continue
			}
			f.mu.Lock()
			f.received = append(f.received, c)
			f.mu.Unlock()
			if f.OnCommand != nil {
				f.OnCommand(c)
			} else {
				f.defaultHandle(c)
			}
		}
	}
}

// Received returns every control-port line received so far, in order.
func (f *fakeTNC) Received() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.received...)
}

// Reply writes a line to the control port (a command response or an
// unsolicited async line — the wire format is identical).
func (f *fakeTNC) Reply(line string) { f.ctrl.Write([]byte(line + "\r")) }

func (f *fakeTNC) defaultHandle(c string) {
	switch {
	case strings.HasPrefix(c, "MYCALL "):
		f.Reply("OK")
		for _, call := range strings.Fields(c)[1:] {
			f.Reply("REGISTERED " + call)
		}
	case c == "PUBLIC ON", c == "PUBLIC OFF":
		f.Reply("OK")
	case c == "COMPRESSION ON", c == "COMPRESSION OFF":
		f.Reply("OK")
	case c == "LISTEN ON", c == "LISTEN OFF":
		f.Reply("OK")
	case strings.HasPrefix(c, "BW"):
		f.Reply("OK")
	case strings.HasPrefix(c, "CONNECT "):
		f.Reply("OK")
	case c == "DISCONNECT":
		f.Reply("OK")
		f.Reply("DISCONNECTED")
	case c == "ABORT":
		f.Reply("OK")
	case c == "VERSION":
		f.Reply("VARA version 4.9.0 registered")
		f.Reply("VERSION MERCURY HF v4.9.0 (Mercury v1.9.28)")
	default:
		f.Reply("WRONG")
	}
}

// newHandshakedModem starts a fake TNC, constructs a Modem against it (which
// runs the real startup handshake against the fake's default handler), and
// returns both, ready for a test to drive further.
func newHandshakedModem(t *testing.T, myCall string) (*Modem, *fakeTNC) {
	t.Helper()
	f := newFakeTNC(t)
	ready := make(chan struct{})
	go func() { f.accept(); close(ready) }()

	m, err := NewModem(myCall, f.config())
	if err != nil {
		t.Fatalf("NewModem: %v", err)
	}
	<-ready
	t.Cleanup(func() { m.Close() })
	return m, f
}
