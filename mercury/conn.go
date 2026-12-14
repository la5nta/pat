package mercury

import (
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// conn wraps a Mercury session's data port as a net.Conn.
type conn struct {
	*Modem
	localCall    string
	remoteCall   string
	negotiatedBW string

	closeOnce sync.Once
	closing   atomic.Bool
}

func (m *Modem) newConn(localCall, remoteCall, bw string) *conn {
	m.dataConn.SetDeadline(time.Time{})
	return &conn{
		Modem:        m,
		localCall:    localCall,
		remoteCall:   remoteCall,
		negotiatedBW: bw,
	}
}

// Bandwidth returns the ARQ bandwidth negotiated for this session (as
// reported by Mercury's CONNECTED line), e.g. "500", "2300" or "2750".
func (c *conn) Bandwidth() string { return c.negotiatedBW }

// Flush blocks until the modem reports its TX buffer empty.
func (c *conn) Flush() error {
	cmds, cancel := c.cmds.Subscribe("DISCONNECTED", "BUFFER")
	defer cancel()
	if c.closing.Load() {
		return nil
	}
	return c.waitBuffer(cmds, "flush", func(count int) bool { return count > 0 })
}

// waitBuffer blocks while wait(TX buffer count) stays true, tracking the
// count from "BUFFER <n>" lines on cmds (which must be subscribed to
// "DISCONNECTED" and "BUFFER"). Returns io.EOF if the session drops,
// ErrModemClosed if the modem does, or a "<label>: buffer timeout" error if
// no BUFFER line arrives for a minute.
func (c *conn) waitBuffer(cmds <-chan string, label string, wait func(count int) bool) error {
	timeout := time.NewTimer(time.Minute)
	defer timeout.Stop()
	for count := int(c.bufferCount.Load()); wait(count); {
		select {
		case cmd, ok := <-cmds:
			switch {
			case !ok:
				return ErrModemClosed
			case cmd == "DISCONNECTED":
				return io.EOF
			default:
				count = parseBuffer(cmd)
				if !timeout.Stop() {
					<-timeout.C
				}
				timeout.Reset(time.Minute)
			}
		case <-timeout.C:
			return fmt.Errorf("mercury: %s: buffer timeout", label)
		}
	}
	return nil
}

// TxBufferLen implements transport.TxBuffer.
func (c *conn) TxBufferLen() int { return int(c.bufferCount.Load()) }

func (c *conn) SetDeadline(t time.Time) error      { return c.dataConn.SetDeadline(t) }
func (c *conn) SetWriteDeadline(t time.Time) error { return c.dataConn.SetWriteDeadline(t) }
func (c *conn) SetReadDeadline(t time.Time) error  { return c.dataConn.SetReadDeadline(t) }
func (c *conn) LocalAddr() net.Addr                { return Addr{c.localCall} }
func (c *conn) RemoteAddr() net.Addr               { return Addr{c.remoteCall} }

// Close gracefully ends the session: it waits for the modem to report its TX
// buffer drained (bounded), sends DISCONNECT, and waits for DISCONNECTED.
// Mercury first delivers what is still queued, which can take minutes at the
// slowest modes, and always ends a session with one DISCONNECTED; a dead
// modem is caught by the control port's heartbeat.
func (c *conn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		if c.Modem.closed.Load() {
			err = ErrModemClosed
			return
		}
		defer func() {
			c.dataConn.SetReadDeadline(time.Now().Add(time.Second))
			io.Copy(io.Discard, c.dataConn)
		}()
		c.closing.Store(true)
		connectChange, cancel := c.cmds.Subscribe("DISCONNECTED")
		defer cancel()
		if c.state() == disconnected {
			return
		}

		// Data writes go out on the data socket, DISCONNECT on the control
		// socket, and the two aren't ordered — so wait for the modem to
		// report every write ingested (BUFFER count back to 0) before
		// disconnecting. Bounded: DISCONNECT itself flushes whatever's still
		// queued on-air, so this is a backstop, not the guarantee.
		for deadline := time.Now().Add(2 * time.Second); c.bufferCount.Load() > 0 && time.Now().Before(deadline); {
			time.Sleep(50 * time.Millisecond)
		}

		c.writeCmd("DISCONNECT")
		if _, ok := <-connectChange; !ok {
			err = ErrModemClosed
		}
	})
	return err
}

func (c *conn) Read(b []byte) (n int, err error) {
	connectChange, cancel := c.cmds.Subscribe("DISCONNECTED")
	defer cancel()
	if c.state() != connected {
		return 0, io.EOF
	}

	type res struct {
		n   int
		err error
	}
	ready := make(chan res, 1)
	go func() {
		c.dataConn.SetReadDeadline(time.Time{})
		n, err := c.dataConn.Read(b)
		ready <- res{n, err}
	}()
	select {
	case r := <-ready:
		return r.n, r.err
	case _, ok := <-connectChange:
		if !ok {
			return 0, ErrModemClosed
		}
		select {
		case r := <-ready:
			if r.err != nil {
				return r.n, io.EOF
			}
			return r.n, nil
		case <-time.After(2 * time.Second):
			c.dataConn.SetReadDeadline(time.Now())
			return 0, io.EOF
		}
	}
}

func (c *conn) Write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}

	cmds, cancel := c.cmds.Subscribe("DISCONNECTED", "BUFFER")
	defer cancel()
	if c.state() != connected {
		return 0, io.EOF
	}

	// Throttle writes to roughly match the on-air rate: block while the TX
	// buffer holds much more than the payload being written now. See vara's
	// identical mechanism (github.com/n8jja/Pat-Vara) for the rationale
	// behind this headroom factor — it isn't derived from any
	// Mercury-specific constant.
	const bufferHeadroomFactor = 7
	if err := c.waitBuffer(cmds, "write", func(count int) bool {
		return count >= bufferHeadroomFactor*len(b) && !c.closing.Load()
	}); err != nil {
		return 0, err
	}

	if c.closing.Load() && c.state() == connected {
		for cmd := range cmds {
			if cmd == "DISCONNECTED" {
				break
			}
		}
		return 0, io.EOF
	}

	c.bufferCount.Add(int64(len(b)))
	return c.dataConn.Write(b)
}
