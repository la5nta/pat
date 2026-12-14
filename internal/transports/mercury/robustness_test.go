package mercury

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/la5nta/wl2k-go/transport"
)

// pollUntil polls cond every millisecond until it returns true, failing the
// test if timeout elapses first.
func pollUntil(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal(msg)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestAbort_ImmediateNoWaitAndResetsState(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	// Establish a session and leave it up; Abort() tears down at the Modem
	// level, so this deliberately never calls (*conn).Close() (whose own
	// drain step would add unrelated delay to a test about immediacy).
	c := dialConnected(t, m, f, "W1AW")
	c.bufferCount.Store(1000) // A normal Close/Flush would have to wait for this.

	// Set the full handler up front — reassigning f.OnCommand a second time
	// later, once the fake's dispatch goroutine is already live, would
	// itself race that goroutine's read of f.OnCommand.
	f.OnCommand = func(cmd string) {
		switch {
		case cmd == "ABORT":
			f.Reply("OK") // No DISCONNECTED - Abort must not wait for one.
		case strings.HasPrefix(cmd, "CONNECT "):
			f.Reply("OK")
			f.Reply("CONNECTED N0CALL W2AW 2300")
		default:
			f.defaultHandle(cmd)
		}
	}

	done := make(chan error, 1)
	go func() { done <- m.Abort() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Abort() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Abort() did not return immediately")
	}

	// A subsequent dial succeeding proves Abort() actually reset state to
	// disconnected rather than leaving the modem looking busy.
	if _, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W2AW"}); err != nil {
		t.Fatalf("DialURLContext() after Abort() error = %v, want success", err)
	}
}

type fakePTT struct {
	mu    sync.Mutex
	calls []bool
}

func (f *fakePTT) SetPTT(on bool) error {
	f.mu.Lock()
	f.calls = append(f.calls, on)
	f.mu.Unlock()
	return nil
}

func (f *fakePTT) Calls() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.calls...)
}

func TestSetPTT_TracksAsyncLines(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	ptt := &fakePTT{}
	m.SetPTT(ptt)

	f.Reply("PTT ON")
	f.Reply("PTT OFF")

	pollUntil(t, 2*time.Second, func() bool { return len(ptt.Calls()) >= 2 },
		"SetPTT controller never received both PTT ON and PTT OFF")

	got := ptt.Calls()
	want := []bool{true, false}
	if got[0] != want[0] || got[1] != want[1] {
		t.Errorf("SetPTT controller calls = %v, want %v", got, want)
	}
}

func TestSetPTT_NilIgnoresPTTLines(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	f.Reply("PTT ON")
	f.Reply("PTT OFF")
	time.Sleep(50 * time.Millisecond)
	if !m.Ping() {
		t.Fatal("Ping() = false after PTT lines with no controller set, want the modem to still be alive")
	}
}

func TestBusy_TracksAsyncLines(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	if m.Busy() {
		t.Fatal("Busy() = true before any BUSY line, want false")
	}

	f.Reply("BUSY ON")
	pollUntil(t, 2*time.Second, m.Busy, "Busy() never became true after BUSY ON")

	f.Reply("BUSY OFF")
	pollUntil(t, 2*time.Second, func() bool { return !m.Busy() }, "Busy() never became false after BUSY OFF")
}

func TestBusyFunc_BlocksDialUntilClear(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	f.Reply("BUSY ON")
	pollUntil(t, 2*time.Second, m.Busy, "Busy() never became true after BUSY ON")

	var hookCalled atomic.Bool
	m.SetBusyFunc(func(ctx context.Context) (abort bool) {
		hookCalled.Store(true)
		<-ctx.Done() // Blocks until the caller reports the channel has cleared.
		return false
	})

	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "CONNECT ") {
			f.Reply("OK")
			f.Reply("CONNECTED N0CALL W1AW 2300")
			return
		}
		f.defaultHandle(cmd)
	}

	dialDone := make(chan error, 1)
	go func() {
		c, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W1AW"})
		if err == nil {
			c.Close()
		}
		dialDone <- err
	}()

	pollUntil(t, 2*time.Second, hookCalled.Load, "busy-wait hook was never called")

	select {
	case err := <-dialDone:
		t.Fatalf("DialURLContext() returned (err=%v) while the channel was still busy", err)
	case <-time.After(100 * time.Millisecond):
	}

	f.Reply("BUSY OFF")

	select {
	case err := <-dialDone:
		if err != nil {
			t.Fatalf("DialURLContext() error = %v after the channel cleared", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("DialURLContext() never returned after the channel cleared")
	}
}

func TestBusyFunc_AbortSkipsConnect(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	f.Reply("BUSY ON")
	pollUntil(t, 2*time.Second, m.Busy, "Busy() never became true after BUSY ON")

	m.SetBusyFunc(func(ctx context.Context) (abort bool) { return true })

	var sawConnect bool
	f.OnCommand = func(cmd string) {
		if strings.HasPrefix(cmd, "CONNECT ") {
			sawConnect = true
		}
		f.defaultHandle(cmd)
	}

	_, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W1AW"})
	if err == nil {
		t.Fatal("DialURLContext() error = nil, want non-nil when the busy-wait hook aborts")
	}
	if sawConnect {
		t.Error("CONNECT was sent despite the busy-wait hook aborting")
	}
}

func TestDialURLContext_ConcurrentRejectedDuringBusyWait(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	f.Reply("BUSY ON")
	pollUntil(t, 2*time.Second, m.Busy, "Busy() never became true after BUSY ON")

	hookCalled := make(chan struct{})
	m.SetBusyFunc(func(ctx context.Context) (abort bool) {
		close(hookCalled)
		<-ctx.Done()
		return false
	})

	go m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W1AW"})
	<-hookCalled

	// The first dial is stuck waiting out the busy channel — with the
	// modem's state left at "disconnected" for that whole wait, a second
	// dial must still be rejected rather than sailing past the same guard.
	if _, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W2AW"}); err == nil {
		t.Fatal("DialURLContext() error = nil, want non-nil for a second dial while the first is waiting out a busy channel")
	}

	f.Reply("BUSY OFF") // Let the first dial's wait resolve so the test can clean up.
}

func TestBusyFunc_ContextCanceledOnModemClose(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	f.Reply("BUSY ON")
	pollUntil(t, 2*time.Second, m.Busy, "Busy() never became true after BUSY ON")

	hookDone := make(chan struct{})
	m.SetBusyFunc(func(ctx context.Context) (abort bool) {
		<-ctx.Done()
		close(hookDone)
		return true
	})

	dialDone := make(chan error, 1)
	go func() {
		_, err := m.DialURLContext(context.Background(), &transport.URL{Scheme: Scheme, Target: "W1AW"})
		dialDone <- err
	}()

	// Give the dial a moment to enter the busy-wait, then close the modem
	// out from under it. The channel never clears (no BUSY OFF is ever
	// sent) — the busy-wait hook's context must still be canceled rather
	// than left blocked forever.
	time.Sleep(50 * time.Millisecond)
	m.Close()

	select {
	case <-hookDone:
	case <-time.After(2 * time.Second):
		t.Fatal("busy-wait hook's context was never canceled after Modem.Close()")
	}

	select {
	case <-dialDone:
	case <-time.After(2 * time.Second):
		t.Fatal("DialURLContext() never returned after Modem.Close()")
	}
}

func TestDeadConnection_ClosesAfterHeartbeatTimeout(t *testing.T) {
	defer func(d time.Duration) { heartbeatTimeout = d }(heartbeatTimeout)
	heartbeatTimeout = 150 * time.Millisecond

	f := newFakeTNC(t)
	ready := make(chan struct{})
	go func() { f.accept(); close(ready) }()

	m, err := NewModem("N0CALL", f.config())
	if err != nil {
		t.Fatalf("NewModem() error = %v", err)
	}
	defer m.Close()
	<-ready

	if !m.Ping() {
		t.Fatal("Ping() = false immediately after handshake, want true")
	}

	// Stay silent well past the heartbeat timeout: nothing, not even
	// IAMALIVE, arrives.
	pollUntil(t, 2*time.Second, func() bool { return !m.Ping() },
		"modem did not close itself after the heartbeat timeout elapsed with no control-port traffic")
}

func TestDeadConnection_TrafficKeepsAlive(t *testing.T) {
	defer func(d time.Duration) { heartbeatTimeout = d }(heartbeatTimeout)
	heartbeatTimeout = 200 * time.Millisecond

	f := newFakeTNC(t)
	ready := make(chan struct{})
	go func() { f.accept(); close(ready) }()

	m, err := NewModem("N0CALL", f.config())
	if err != nil {
		t.Fatalf("NewModem() error = %v", err)
	}
	defer m.Close()
	<-ready

	for i := 0; i < 5; i++ {
		time.Sleep(60 * time.Millisecond)
		f.Reply("IAMALIVE")
	}
	if !m.Ping() {
		t.Error("Ping() = false despite periodic IAMALIVE traffic within the heartbeat timeout, want the modem to still be alive")
	}
}

func TestModemDies_WhileKeyed_ReleasesPTTAndState(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	ptt := &fakePTT{}
	m.SetPTT(ptt)
	dialConnected(t, m, f, "W1AW")

	f.Reply("PTT ON")
	pollUntil(t, 2*time.Second, func() bool { return len(ptt.Calls()) == 1 }, "PTT ON never reached the controller")
	f.ctrl.Close()

	pollUntil(t, 2*time.Second, func() bool { return len(ptt.Calls()) == 2 }, "PTT not released after the modem died")
	if ptt.Calls()[1] {
		t.Error("last SetPTT call = true, want false")
	}
	if !m.Idle() {
		t.Error("Idle() = false after the modem died, want true")
	}

	m.sendPTT(true) // A PTT ON still in the read buffer.
	if n := len(ptt.Calls()); n != 2 {
		t.Error("PTT re-keyed after Close")
	}
}

func TestCmdListen_LineSplitAcrossReads(t *testing.T) {
	m, f := newHandshakedModem(t, "N0CALL")
	dialConnected(t, m, f, "W1AW")
	f.ctrl.Write([]byte("DISCONN"))
	time.Sleep(20 * time.Millisecond)
	f.ctrl.Write([]byte("ECTED\r"))
	pollUntil(t, 2*time.Second, m.Idle, "DISCONNECTED split across two reads was lost")
}
