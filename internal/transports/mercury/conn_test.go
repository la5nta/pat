package mercury

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/la5nta/wl2k-go/transport"
)

// dialConnected drives m through a full outgoing connect against f and
// returns the resulting connection, ready for data-exchange/close tests.
func dialConnected(t *testing.T, m *Modem, f *fakeTNC, target string) *conn {
	t.Helper()
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "CONNECT ") {
			f.Reply("OK")
			f.Reply("CONNECTED " + m.myCall + " " + target + " 2300")
			return
		}
		f.defaultHandle(cmd)
	}
	c, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: target})
	if err != nil {
		t.Fatalf("DialURLContext() error = %v", err)
	}
	mc, ok := c.(*conn)
	if !ok {
		t.Fatalf("DialURLContext() returned %T, want *conn", c)
	}
	return mc
}

func TestConn_ReadWrite(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	c := dialConnected(t, m, f, "W1AW")
	defer c.Close()

	go func() {
		buf := make([]byte, 5)
		io.ReadFull(f.data, buf)
		f.data.Write(bytes.ToUpper(buf))
	}()

	if _, err := c.Write([]byte("hello")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	buf := make([]byte, 5)
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if string(buf) != "HELLO" {
		t.Errorf("Read() = %q, want %q", buf, "HELLO")
	}
}

func TestConn_Close_WaitsForDisconnected(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	c := dialConnected(t, m, f, "W1AW")

	disconnectSeen := make(chan struct{})
	f.OnCommand = func(cmd string) {
		if cmd == "DISCONNECT" {
			close(disconnectSeen)
			time.AfterFunc(20*time.Millisecond, func() {
				f.Reply("OK")
				f.Reply("DISCONNECTED")
			})
			return
		}
		f.defaultHandle(cmd)
	}

	done := make(chan error, 1)
	go func() { done <- c.Close() }()

	select {
	case <-disconnectSeen:
	case <-time.After(5 * time.Second):
		t.Fatal("Close() never sent DISCONNECT")
	}

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Close() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close() did not return after DISCONNECTED")
	}
}

func TestConn_Close_WaitsForBufferDrain(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	c := dialConnected(t, m, f, "W1AW")

	c.bufferCount.Store(100)

	disconnectSeen := make(chan struct{})
	f.OnCommand = func(cmd string) {
		if cmd == "DISCONNECT" {
			close(disconnectSeen)
			f.Reply("OK")
			f.Reply("DISCONNECTED")
			return
		}
		f.defaultHandle(cmd)
	}

	done := make(chan error, 1)
	go func() { done <- c.Close() }()

	select {
	case <-disconnectSeen:
		t.Fatal("Close() sent DISCONNECT before the TX buffer drained")
	case <-time.After(150 * time.Millisecond):
	}

	f.Reply("BUFFER 0")

	select {
	case <-disconnectSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("Close() never sent DISCONNECT after the buffer drained")
	}
	if err := <-done; err != nil {
		t.Errorf("Close() error = %v", err)
	}
}

func TestModem_Disconnect_GracefulAndNoOp(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")

	if err := m.Disconnect(); err != nil {
		t.Fatalf("Disconnect() with no active session error = %v, want nil", err)
	}

	dialConnected(t, m, f, "W1AW")

	disconnectSeen := make(chan struct{})
	f.OnCommand = func(cmd string) {
		if cmd == "DISCONNECT" {
			close(disconnectSeen)
			f.Reply("OK")
			f.Reply("DISCONNECTED")
			return
		}
		f.defaultHandle(cmd)
	}

	if err := m.Disconnect(); err != nil {
		t.Fatalf("Disconnect() error = %v", err)
	}
	select {
	case <-disconnectSeen:
	default:
		t.Fatal("Disconnect() did not send DISCONNECT")
	}
	if m.state() != disconnected {
		t.Errorf("state after Disconnect() = %v, want disconnected", m.state())
	}
}

func TestConn_Flush_WaitsForBufferDrain(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	c := dialConnected(t, m, f, "W1AW")
	defer c.Close()

	c.bufferCount.Store(100)

	done := make(chan error, 1)
	go func() { done <- c.Flush() }()

	select {
	case err := <-done:
		t.Fatalf("Flush() returned early (err=%v) before the buffer drained", err)
	case <-time.After(100 * time.Millisecond):
	}

	f.Reply("BUFFER 0")

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Flush() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Flush() did not return after the buffer drained")
	}
}

func TestConn_TxBufferLen(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	c := dialConnected(t, m, f, "W1AW")

	c.bufferCount.Store(42)
	if got := c.TxBufferLen(); got != 42 {
		t.Errorf("TxBufferLen() = %d, want 42", got)
	}
}

func TestConn_Write_Throttle(t *testing.T) {
	for _, tt := range []struct {
		name string
		size int
	}{
		{"block", 127},
		{"trailer", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, f := newHandshakedModem(t, "N0CALL")
			c := dialConnected(t, m, f, "W1AW")

			f.Reply("BUFFER 32768")
			pollUntil(t, 2*time.Second, func() bool { return c.TxBufferLen() > 0 }, "BUFFER never tracked")
			done := make(chan error, 1)
			go func() {
				_, err := c.Write(make([]byte, tt.size))
				done <- err
			}()
			select {
			case <-done:
				t.Fatalf("Write() did not block on a full queue")
			case <-time.After(50 * time.Millisecond):
			}

			f.Reply("BUFFER 32767")
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("Write() error = %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("Write() still blocked with room in the queue")
			}
		})
	}
}
