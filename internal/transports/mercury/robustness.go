package mercury

import (
	"context"
	"time"

	"github.com/la5nta/wl2k-go/transport"
)

// Abort immediately terminates any active session: no waiting for the TX
// buffer to drain, no waiting for a DISCONNECTED acknowledgment. For
// force-terminating a stuck session, matching VARA's ABORT behavior. Use
// (*conn).Close for a graceful disconnect instead.
func (m *Modem) Abort() error {
	err := m.writeCmd("ABORT")
	// Mercury, like VARA, does not reliably send a DISCONNECTED after ABORT
	// if a disconnect was already in progress, so the local state reset
	// happens here rather than being waited for.
	m.cmds.Publish("DISCONNECTED")
	m.handleDisconnected()
	return err
}

// SetPTT wires the modem's PTT ON/PTT OFF async lines to ptt, so PTT
// keys/unkeys in step with Mercury's actual transmit state.
//
// A nil ptt (the default) causes PTT lines to be silently ignored; VOX may
// still work.
func (m *Modem) SetPTT(ptt transport.PTTController) {
	m.pttMu.Lock()
	m.ptt = ptt
	m.pttMu.Unlock()
}

func (m *Modem) sendPTT(on bool) {
	// Held across SetPTT so a late PTT ON can't re-key after Close's release.
	m.pttMu.Lock()
	defer m.pttMu.Unlock()
	if m.ptt == nil || on && m.closed.Load() {
		return
	}
	_ = m.ptt.SetPTT(on)
}

// Busy reports the modem's last-known channel-busy state, as tracked from
// Mercury's BUSY ON/BUSY OFF async lines. Implements transport.BusyChannelChecker.
func (m *Modem) Busy() bool { return m.busy.Load() }

// BusyFunc is called by DialURLContext when the channel is busy at the
// start of a dial.
//
// The dialer blocks on this call until it returns. The passed context is
// canceled once the channel clears (or the Modem closes). The return value
// determines whether the dialer should abort (true) or proceed once the
// function returns.
type BusyFunc func(ctx context.Context) (abort bool)

// SetBusyFunc sets the function DialURLContext calls if the channel is busy
// when dialing. A nil fn (the default) means a dial proceeds regardless of
// busy state.
func (m *Modem) SetBusyFunc(fn BusyFunc) {
	m.busyFuncMu.Lock()
	m.busyFunc = fn
	m.busyFuncMu.Unlock()
}

// waitIfBusy calls the configured BusyFunc if the channel is currently
// busy, canceling the context it's given once the channel clears.
func (m *Modem) waitIfBusy(ctx context.Context) (abort bool) {
	m.busyFuncMu.Lock()
	fn := m.busyFunc
	m.busyFuncMu.Unlock()
	if fn == nil || !m.Busy() {
		return false
	}

	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		defer cancel()
		// Also bail out once the Modem closes: busy state only ever changes
		// on a BUSY ON/OFF line, so a modem that dies (or is closed) while
		// the channel happens to be busy would otherwise leave this loop —
		// and any BusyFunc blocked on <-ctx.Done(), per this type's own
		// doc — spinning/waiting forever.
		for m.Busy() && waitCtx.Err() == nil && !m.closed.Load() {
			time.Sleep(300 * time.Millisecond)
		}
	}()
	return fn(waitCtx)
}
