package mercury

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"slices"
	"strings"

	"github.com/la5nta/wl2k-go/transport"
)

var bandwidths = []string{"500", "2300", "2750"}

// Bandwidths returns the ARQ bandwidth tokens Mercury accepts: "500" (narrow),
// "2300" (full) and "2750" (the 2300 ladder plus Mercury's 44-carrier wide
// modes). A session negotiates down to the narrower side's token.
func Bandwidths() []string { return bandwidths }

// DialURL implements transport.Dialer.
func (m *Modem) DialURL(url *transport.URL) (net.Conn, error) {
	return m.DialURLContext(context.Background(), url)
}

// DialURLContext implements transport.ContextDialer.
//
// Only one dial/connection may be in flight on a Modem at a time; a call
// made while another dial is connecting, or while a session is already
// connected, returns an error rather than queuing or corrupting state.
func (m *Modem) DialURLContext(ctx context.Context, url *transport.URL) (net.Conn, error) {
	if url.Scheme != Scheme {
		return nil, transport.ErrUnsupportedScheme
	}
	if len(url.Digis) > 0 {
		return nil, transport.ErrDigisUnsupported // Mercury has no relay.
	}
	if m.closed.Load() {
		return nil, ErrModemClosed
	}
	if m.state() != disconnected {
		return nil, errors.New("mercury: modem busy")
	}

	// Claim the single in-flight-dial slot immediately, before setBandwidth
	// and waitIfBusy — both can take a while (waitIfBusy potentially
	// indefinitely), and leaving state at "disconnected" for that whole
	// window would let a second concurrent DialURLContext call pass the
	// same guard above and race this one.
	m.setState(connecting)

	// Release the slot on every failure path below; only a returned conn
	// keeps it (handleConnected has moved us to "connected" by then).
	// Without this, a malformed or misaddressed CONNECTED line wedges the
	// modem at "connecting" and every later dial fails "modem busy".
	success := false
	defer func() {
		if !success {
			m.setState(disconnected)
		}
	}()

	// A "bw" URL param overrides the default for this dial only.
	defaultBW := m.defaultBandwidth()
	bw := url.Params.Get("bw")
	if bw == "" {
		bw = defaultBW
	}
	// The command round-trips below each block up to 10s without watching
	// ctx; check it at every step boundary so a cancellation isn't ignored
	// until after CONNECT.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.setBandwidth(bw); err != nil {
		return nil, err
	}
	if bw != defaultBW {
		// Restore for inbound calls. Mercury applies BW to the next session,
		// so this doesn't touch one just established.
		defer func() {
			if err := m.setBandwidth(defaultBW); err != nil {
				log.Printf("mercury: unable to restore bandwidth: %v", err)
			}
		}()
	}

	if abort := m.waitIfBusy(ctx); abort {
		return nil, errors.New("mercury: aborted while waiting for a clear channel")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cmds, cancel := m.cmds.Subscribe("CONNECTED", "DISCONNECTED")
	defer cancel()
	if err := m.writeCmdExpectOK(fmt.Sprintf("CONNECT %s %s", m.myCall, url.Target)); err != nil {
		return nil, err
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			m.writeCmd("DISCONNECT")
		case <-done:
		}
	}()

	switch cmd, ok := <-cmds; {
	case !ok:
		return nil, ErrModemClosed
	case strings.HasPrefix(cmd, "CONNECTED "):
		// handleConnected has already run synchronously; trust its state
		// decision over the raw line, or a malformed/misaddressed CONNECTED
		// hands the caller a net.Conn that's dead on arrival.
		if m.state() != connected {
			return nil, fmt.Errorf("mercury: unexpected connect response: %q", cmd)
		}
		success = true
		return m.newConn(m.myCall, url.Target, m.lastNegotiatedBandwidth()), nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	default:
		return nil, errors.New("mercury: connect timeout")
	}
}

// Disconnect gracefully ends any active session: it asks the modem to
// disconnect and blocks until it reports DISCONNECTED (see (*conn).Close for
// how long that can take). A no-op when no session is active.
//
// Unlike (*conn).Close it does not first wait for the TX buffer to drain;
// call Flush on the connection before Disconnect if that matters.
func (m *Modem) Disconnect() error {
	ack, cancel := m.cmds.Subscribe("DISCONNECTED")
	defer cancel()
	if m.state() == disconnected {
		return nil
	}
	if err := m.writeCmd("DISCONNECT"); err != nil {
		return err
	}
	if _, ok := <-ack; !ok {
		return ErrModemClosed
	}
	return nil
}

// SetBandwidth sets the default ARQ bandwidth ("500", "2300" or "2750")
// applied to every dial that doesn't specify its own "bw" URL parameter
// (e.g. an App-level integration applying its configured default once at
// modem init, matching vara's equivalent method).
func (m *Modem) SetBandwidth(bw string) error {
	if err := m.setBandwidth(bw); err != nil {
		return err
	}
	m.setDefaultBandwidth(bw)
	return nil
}

func (m *Modem) setBandwidth(bw string) error {
	if bw == "" {
		return nil
	}
	if !slices.Contains(bandwidths, bw) {
		return fmt.Errorf("mercury: bandwidth %q not supported", bw)
	}
	return m.writeCmdExpectOK("BW" + bw)
}
