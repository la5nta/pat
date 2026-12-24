// Package mercury implements a TNC client for Rhizomatica's Mercury OFDM
// modem (https://github.com/Rhizomatica/mercury).
//
// Mercury exposes a VARA-compatible two-port TCP TNC interface (control +
// data), but it is a separate protocol implementation, not VARA itself: this
// package talks to Mercury directly rather than reusing a VARA client, and
// omits VARA-only commands Mercury does not implement (CWID, P2P SESSION,
// WINLINK SESSION).
//
// This package has no dependency on la5nta/pat's App/cfg/cli packages. It
// implements the interfaces described in Pat's "Adding transports" guide
// (net.Conn, transport.Dialer/ContextDialer, net.Listener,
// transport.BusyChannelChecker, plus the optional TxBuffer/Flusher).
//
// Derived from the vara package of Pat-Vara
// (https://github.com/n8jja/Pat-Vara), Copyright (c) 2021 Jeremy Bush,
// licensed under the MIT License. See LICENSE for the full license text.
package mercury

import (
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/la5nta/wl2k-go/transport"
)

// Scheme is the transport.URL scheme this driver handles.
const Scheme = "mercury"

// ErrModemClosed is returned by operations attempted on a closed Modem.
var ErrModemClosed = errors.New("mercury: modem closed")

// ModemConfig defines the network location of a running Mercury instance.
type ModemConfig struct {
	// Host is the network host Mercury is listening on. Defaults to "localhost".
	Host string
	// CmdPort is the TCP port of Mercury's control port. Defaults to 8300.
	CmdPort int
	// DataPort is the TCP port of Mercury's data port. Defaults to CmdPort+1.
	DataPort int
}

// heartbeatTimeout is how long the control port may go without receiving
// anything from Mercury (an IAMALIVE or otherwise) before the modem treats
// the connection as dead and closes itself. Matches vara's fixed read
// deadline; Mercury's TNC docs describe IAMALIVE as a periodic idle
// heartbeat but don't state a period. A var so tests can shorten it.
var heartbeatTimeout = 2 * time.Minute

var defaultConfig = ModemConfig{
	Host:     "localhost",
	CmdPort:  8300,
	DataPort: 8301,
}

func mergeDefaults(c ModemConfig) ModemConfig {
	if c.Host == "" {
		c.Host = defaultConfig.Host
	}
	if c.CmdPort == 0 {
		c.CmdPort = defaultConfig.CmdPort
	}
	if c.DataPort == 0 {
		c.DataPort = c.CmdPort + 1
	}
	return c
}

type connectedState int

const (
	disconnected connectedState = iota
	connecting
	connected
)

// Modem is a client for a running Mercury instance's TNC interface.
//
// A Modem must not be used concurrently for more than one dial/accept at a
// time; see DialURLContext.
type Modem struct {
	myCall      string
	secondaries []string
	config      ModemConfig

	cmdConn  *net.TCPConn
	dataConn *net.TCPConn

	cmds pubSub
	// bufferCount tracks the modem's reported TX buffer level (bytes queued
	// but not yet acknowledged), from "BUFFER <n>" lines.
	bufferCount  atomic.Int64
	inboundConns chan *conn

	// stateMu guards the fields below: cmdListen's goroutine writes them via
	// handleConnected/handleDisconnected while a caller's goroutine touches
	// them in DialURLContext/SetBandwidth/Close. inboundConnsClosed is here
	// too, so a delivery send can't race Close closing inboundConns.
	stateMu            sync.Mutex
	connectedState     connectedState
	negotiatedBW       string
	defaultBW          string
	inboundConnsClosed bool

	// busy is written from cmdListen's goroutine (via handleCmd's BUSY
	// ON/OFF cases) and read from Busy(), possibly by a different goroutine.
	busy atomic.Bool

	// pttMu guards ptt: SetPTT is called from whichever goroutine owns the
	// Modem, while cmdListen's goroutine reads it on every PTT ON/OFF line.
	pttMu sync.Mutex
	ptt   transport.PTTController

	// busyFuncMu guards busyFunc for the same reason: SetBusyFunc and
	// DialURLContext (via waitIfBusy) may run on different goroutines.
	busyFuncMu sync.Mutex
	busyFunc   BusyFunc

	closeOnce sync.Once
	closed    atomic.Bool
}

func (m *Modem) state() connectedState {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	return m.connectedState
}

// Idle reports whether no connection is being dialed or established.
func (m *Modem) Idle() bool { return m.state() == disconnected }

func (m *Modem) setState(s connectedState) {
	m.stateMu.Lock()
	m.connectedState = s
	m.stateMu.Unlock()
}

// setConnected atomically records the connected state together with the
// bandwidth negotiated for this session, so a concurrent reader can never
// observe "connected" with a stale/blank negotiated bandwidth.
func (m *Modem) setConnected(bw string) {
	m.stateMu.Lock()
	m.connectedState = connected
	m.negotiatedBW = bw
	m.stateMu.Unlock()
}

func (m *Modem) lastNegotiatedBandwidth() string {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	return m.negotiatedBW
}

func (m *Modem) defaultBandwidth() string {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	return m.defaultBW
}

func (m *Modem) setDefaultBandwidth(bw string) {
	m.stateMu.Lock()
	m.defaultBW = bw
	m.stateMu.Unlock()
}

// deliverInbound hands c to a waiting Accept() call, reporting whether one
// was waiting. It is a no-op reporting false once the Modem has closed,
// rather than racing Close's close(m.inboundConns) with a send on it.
func (m *Modem) deliverInbound(c *conn) bool {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	if m.inboundConnsClosed {
		return false
	}
	select {
	case m.inboundConns <- c:
		return true
	default:
		return false
	}
}

// closeInbound closes inboundConns exactly once, under the same lock
// deliverInbound checks, so a send can never race a close of the channel.
func (m *Modem) closeInbound() {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	if m.inboundConnsClosed {
		return
	}
	m.inboundConnsClosed = true
	close(m.inboundConns)
}

// NewModem connects to a running Mercury instance and performs the startup
// handshake (MYCALL, PUBLIC ON, COMPRESSION ON, LISTEN OFF). Mercury also
// answers calls to the secondary callsigns; it holds at most four.
func NewModem(myCall string, config ModemConfig, secondaries ...string) (*Modem, error) {
	m := &Modem{
		myCall:         myCall,
		secondaries:    secondaries,
		config:         mergeDefaults(config),
		cmds:           newPubSub(),
		connectedState: disconnected,
		inboundConns:   make(chan *conn),
	}
	if err := m.start(); err != nil {
		m.Close()
		return nil, err
	}
	return m, nil
}

func (m *Modem) start() error {
	var err error
	m.cmdConn, err = m.connectTCP("control", m.config.CmdPort)
	if err != nil {
		return err
	}
	m.dataConn, err = m.connectTCP("data", m.config.DataPort)
	if err != nil {
		return err
	}

	go m.cmdListen()

	registered, cancel := m.cmds.Subscribe("REGISTERED")
	defer cancel()
	mycall := strings.Join(append([]string{m.myCall}, m.secondaries...), " ")
	if err := m.writeCmdExpectOK("MYCALL " + mycall); err != nil {
		if m.closed.Load() {
			// Mercury serves one client at a time and closes any other at once.
			return fmt.Errorf("mercury: connection closed by Mercury (is another program connected to it?): %w", err)
		}
		return fmt.Errorf("mercury: MYCALL failed: %w", err)
	}
	select {
	case line, ok := <-registered:
		if !ok {
			return ErrModemClosed
		}
		// Match on the bare "REGISTERED" prefix, not "REGISTERED <mycall>":
		// the OK above already confirmed MYCALL was accepted, and Mercury
		// may echo the callsign back normalized (case/SSID). Log a mismatch,
		// don't fail on it.
		if got := strings.TrimPrefix(line, "REGISTERED "); !strings.EqualFold(got, m.myCall) {
			log.Printf("mercury: registered as %q (requested %q)", got, m.myCall)
		}
	case <-time.After(10 * time.Second):
		return errors.New("mercury: timed out waiting for REGISTERED")
	}
	cancel() // Each secondary gets its own REGISTERED; unread ones would stall the reader.

	if err := m.writeCmdExpectOK("PUBLIC ON"); err != nil {
		return fmt.Errorf("mercury: PUBLIC ON failed: %w", err)
	}
	if err := m.writeCmdExpectOK("COMPRESSION ON"); err != nil {
		return fmt.Errorf("mercury: COMPRESSION ON failed: %w", err)
	}
	if err := m.writeCmdExpectOK("LISTEN OFF"); err != nil {
		return fmt.Errorf("mercury: LISTEN OFF failed: %w", err)
	}
	return nil
}

func (m *Modem) connectTCP(name string, port int) (*net.TCPConn, error) {
	addr, err := net.ResolveTCPAddr("tcp", fmt.Sprintf("%s:%d", m.config.Host, port))
	if err != nil {
		return nil, fmt.Errorf("mercury: couldn't resolve %s address: %w", name, err)
	}
	conn, err := net.DialTCP("tcp", nil, addr)
	if err != nil {
		return nil, fmt.Errorf("mercury: couldn't connect to %s port: %w", name, err)
	}
	return conn, nil
}

// writeCmd writes a single command line to the control port.
func (m *Modem) writeCmd(cmd string) error {
	if m.closed.Load() {
		return ErrModemClosed
	}
	m.cmdConn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := m.cmdConn.Write([]byte(cmd + "\r"))
	if err != nil {
		m.closed.Store(true)
	}
	return err
}

// writeCmdExpectOK writes cmd and waits for the modem's OK/WRONG reply.
func (m *Modem) writeCmdExpectOK(cmd string) error {
	resp, cancel := m.cmds.Subscribe("OK", "WRONG")
	defer cancel()
	if err := m.writeCmd(cmd); err != nil {
		return err
	}
	select {
	case str, ok := <-resp:
		if !ok {
			return ErrModemClosed
		}
		if str == "WRONG" {
			return fmt.Errorf("mercury: command %q rejected", cmd)
		}
		return nil
	case <-time.After(10 * time.Second):
		return fmt.Errorf("mercury: timed out waiting for response to %q", cmd)
	}
}

// cmdListen reads and dispatches lines from the control port until it closes.
func (m *Modem) cmdListen() {
	defer m.Close()
	buf := make([]byte, 1<<16)
	for !m.closed.Load() {
		// Mercury sends IAMALIVE periodically; if nothing at all arrives
		// within heartbeatTimeout, treat the connection as dead rather than
		// hanging on it forever.
		m.cmdConn.SetReadDeadline(time.Now().Add(heartbeatTimeout))
		l, err := m.cmdConn.Read(buf)
		if err != nil {
			m.cmdConn.Close()
			return
		}
		for _, c := range strings.Split(string(buf[:l]), "\r") {
			if c == "" {
				continue
			}
			m.handleCmd(c)
			m.cmds.Publish(c)
		}
	}
}

func (m *Modem) handleCmd(c string) {
	switch {
	case c == "DISCONNECTED":
		m.handleDisconnected()
	case strings.HasPrefix(c, "CONNECTED "):
		m.handleConnected(c)
	case strings.HasPrefix(c, "BUFFER "):
		m.bufferCount.Store(int64(parseBuffer(c)))
	case c == "PTT ON":
		m.sendPTT(true)
	case c == "PTT OFF":
		m.sendPTT(false)
	case c == "BUSY ON":
		m.busy.Store(true)
	case c == "BUSY OFF":
		m.busy.Store(false)
	}
}

// parseBuffer parses a "BUFFER <n>" line into its byte count.
func parseBuffer(cmd string) int {
	parts := strings.Fields(cmd)
	if len(parts) != 2 {
		return 0
	}
	n, _ := strconv.Atoi(parts[1])
	return n
}

// handleDisconnected runs on cmdListen's goroutine (via handleCmd), so it must
// not block on a control-port response — that would deadlock. Restoring the
// default bandwidth after a per-dial override is deferred to the next
// DialURLContext (see dial.go) instead of done eagerly here.
func (m *Modem) handleDisconnected() {
	m.setState(disconnected)
	m.bufferCount.Store(0)
}

// handleConnected updates state for a CONNECTED line and, for an inbound
// connection, hands it off to a waiting Accept() call. Since this method
// runs on cmdListen's goroutine and is driven directly by whatever the
// remote end sends over the air, an inbound CONNECTED this Modem can't
// place (nothing addressed by it, or nothing calling Accept()) is rejected
// rather than treated as a program bug: crashing the whole process on
// network input would be far worse than dropping the call.
func (m *Modem) handleConnected(cmd string) {
	parts := strings.Fields(cmd)
	if len(parts) < 4 {
		return
	}
	src, dst, bw := parts[1], parts[2], parts[3]
	switch {
	case strings.EqualFold(src, m.myCall):
		// Outbound: DialURLContext is waiting on this via the cmds pubsub.
		m.setConnected(bw)
	case m.isLocalCall(dst):
		// Refuse any inbound connection unless we're idle: DialURLContext waits
		// on CONNECTED/DISCONNECTED unfiltered by callsign, so an inbound accept
		// mid-dial would be mistaken for its own and hand the caller the wrong
		// *conn.
		if m.state() != disconnected {
			log.Printf("mercury: rejecting inbound connection from %s: a dial or session is already in progress", src)
			m.writeCmd("DISCONNECT")
			return
		}
		// Hand off to a waiting Accept(), or reject if nothing is calling it
		// (matching vara). setConnected runs only on success, so a rejected
		// call never leaves state at "connected" with nothing behind it.
		if !m.deliverInbound(m.newConn(dst, src, bw)) {
			log.Printf("mercury: no one calling Accept(); rejecting inbound connection from %s", src)
			m.writeCmd("DISCONNECT")
			return
		}
		m.setConnected(bw)
	default:
		log.Printf("mercury: unexpected CONNECTED line (neither side is %s): %q", m.myCall, cmd)
	}
}

// isLocalCall reports whether call is one this station answers. Mercury may
// echo a callsign in its own case.
func (m *Modem) isLocalCall(call string) bool {
	if strings.EqualFold(call, m.myCall) {
		return true
	}
	for _, s := range m.secondaries {
		if strings.EqualFold(call, s) {
			return true
		}
	}
	return false
}

// Ping reports whether the modem's control connection is still open.
func (m *Modem) Ping() bool { return !m.closed.Load() }

// Version returns Mercury's own version, from the second line of its VERSION
// reply: "VERSION MERCURY HF v4.9.0 (Mercury v1.9.28)". The first line,
// "VARA version 4.9.0 registered", is for VARA clients and names no Mercury
// release.
func (m *Modem) Version() (string, error) {
	resp, cancel := m.cmds.Subscribe("VERSION", "WRONG")
	defer cancel()
	if err := m.writeCmd("VERSION"); err != nil {
		return "", err
	}
	select {
	case str, ok := <-resp:
		if !ok {
			return "", ErrModemClosed
		}
		if str == "WRONG" {
			return "", errors.New("mercury: VERSION not implemented")
		}
		return parseVersion(str), nil
	case <-time.After(10 * time.Second):
		return "", errors.New("mercury: timed out waiting for VERSION")
	}
}

// parseVersion returns the release from a "VERSION ... (Mercury <release>)"
// line, or the rest of the line if it has no such suffix.
func parseVersion(line string) string {
	v := strings.TrimSpace(strings.TrimPrefix(line, "VERSION "))
	if _, after, ok := strings.Cut(v, "(Mercury "); ok {
		return strings.TrimSuffix(after, ")")
	}
	return v
}

// Close closes the modem's TCP connections. It does not attempt a graceful
// on-air disconnect of any active session — see (*conn).Close for that.
func (m *Modem) Close() error {
	m.closeOnce.Do(func() {
		m.closed.Store(true)
		m.cmds.Close()
		m.closeInbound()
		if m.dataConn != nil {
			m.dataConn.Close()
		}
		if m.cmdConn != nil {
			m.cmdConn.Close()
		}
	})
	return nil
}
