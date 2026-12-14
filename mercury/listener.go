package mercury

import (
	"errors"
	"net"
	"sync"
)

// ErrListenerClosed is returned by Accept once its listener has been closed.
var ErrListenerClosed = errors.New("mercury: listener closed")

// listener implements net.Listener, accepting inbound Mercury connections
// handed off by Modem.handleConnected.
type listener struct {
	*Modem

	closeOnce sync.Once
	done      chan struct{}
}

// Listen sends LISTEN ON and returns a net.Listener that accepts inbound
// Mercury connections addressed to this Modem's callsign.
func (m *Modem) Listen() (net.Listener, error) {
	if m.closed.Load() {
		return nil, ErrModemClosed
	}
	if err := m.writeCmdExpectOK("LISTEN ON"); err != nil {
		return nil, err
	}
	return &listener{Modem: m, done: make(chan struct{})}, nil
}

// Accept waits for and returns the next inbound connection. It returns
// ErrListenerClosed once the listener is closed, or ErrModemClosed once the
// underlying Modem is closed.
func (ln *listener) Accept() (net.Conn, error) {
	select {
	case c, ok := <-ln.inboundConns:
		if !ok {
			return nil, ErrModemClosed
		}
		return c, nil
	case <-ln.done:
		return nil, ErrListenerClosed
	}
}

// Addr returns the listener's local callsign.
func (ln *listener) Addr() net.Addr { return Addr{ln.myCall} }

// Close sends LISTEN OFF and unblocks any call currently blocked in Accept.
func (ln *listener) Close() error {
	var err error
	ln.closeOnce.Do(func() {
		err = ln.writeCmdExpectOK("LISTEN OFF")
		close(ln.done)
	})
	return err
}
