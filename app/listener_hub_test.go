package app

import (
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type mockListener struct {
	closed chan struct{}
	close  func()
}

func newMockListener() *mockListener {
	m := &mockListener{
		closed: make(chan struct{}),
	}
	m.close = sync.OnceFunc(func() { close(m.closed) })
	return m
}

func (m *mockListener) Accept() (net.Conn, error) {
	<-m.closed
	return nil, net.ErrClosed
}

func (m *mockListener) Close() error {
	m.close()
	return nil
}
func (m *mockListener) Addr() net.Addr { return nil }

type mockTransportListener struct {
	name          string
	initErr       error
	initCallCount atomic.Int32
}

func (m *mockTransportListener) Init() (net.Listener, error) {
	m.initCallCount.Add(1)
	if m.initErr != nil {
		return nil, m.initErr
	}
	return newMockListener(), nil
}

func (m *mockTransportListener) Name() string                   { return m.name }
func (m *mockTransportListener) CurrentFreq() (Frequency, bool) { return 0, false }

func createTestApp() *App {
	return &App{
		websocketHub: noopWSSocket{},
		eventLog:     &EventLogger{},
	}
}

func TestListenerHub_EnableDisable(t *testing.T) {
	hub := NewListenerHub(createTestApp())
	defer hub.Close()

	t.Run("Enable", func(t *testing.T) {
		hub.Enable(&mockTransportListener{name: "test"})
		active := hub.Active()
		if len(active) != 1 {
			t.Errorf("Expected 1 active listener, got %d", len(active))
		}
	})
	t.Run("Disable", func(t *testing.T) {
		removed, err := hub.Disable("test")
		if err != nil {
			t.Fatalf("Disable should not return error: %v", err)
		}
		if !removed {
			t.Error("Disable should return true when listener was removed")
		}
		active := hub.Active()
		if len(active) != 0 {
			t.Errorf("Expected 0 active listeners after removal, got %d", len(active))
		}
	})
}

type blockingTransportListener struct {
	initStarted chan struct{}
	unblock     chan struct{}
	ln          *mockListener
}

func (m *blockingTransportListener) Init() (net.Listener, error) {
	close(m.initStarted)
	<-m.unblock
	return m.ln, nil
}

func (m *blockingTransportListener) Name() string                   { return "blocking" }
func (m *blockingTransportListener) CurrentFreq() (Frequency, bool) { return 0, false }

func TestListener_CloseDuringInitClosesListener(t *testing.T) {
	hub := NewListenerHub(createTestApp())
	tl := &blockingTransportListener{
		initStarted: make(chan struct{}),
		unblock:     make(chan struct{}),
		ln:          newMockListener(),
	}
	hub.Enable(tl)
	<-tl.initStarted
	hub.Disable("blocking")
	close(tl.unblock)

	select {
	case <-tl.ln.closed:
	case <-time.After(time.Second):
		t.Fatal("listener returned by Init after Close was never closed")
	}
}

func TestListener_RetriesOnFailure(t *testing.T) {
	hub := NewListenerHub(createTestApp())
	defer hub.Close()

	transport := &mockTransportListener{
		name:    "test",
		initErr: net.ErrClosed,
	}
	hub.Enable(transport)

	// Wait for multiple retry attempts
	time.Sleep(2500 * time.Millisecond)

	if transport.initCallCount.Load() < 2 {
		t.Errorf("Expected at least 2 Init calls due to retries, got %d", transport.initCallCount.Load())
	}
}

type failedAcceptListener struct{ closed chan struct{} }

func (l *failedAcceptListener) Accept() (net.Conn, error) { return nil, net.ErrClosed }
func (l *failedAcceptListener) Close() error {
	select {
	case <-l.closed:
	default:
		close(l.closed)
	}
	return nil
}
func (l *failedAcceptListener) Addr() net.Addr { return nil }

type failedAcceptTransport struct{ ln *failedAcceptListener }

func (m *failedAcceptTransport) Init() (net.Listener, error)    { return m.ln, nil }
func (m *failedAcceptTransport) Name() string                   { return "failed-accept" }
func (m *failedAcceptTransport) CurrentFreq() (Frequency, bool) { return 0, false }
func TestListenerClosesAfterAcceptError(t *testing.T) {
	ln := &failedAcceptListener{closed: make(chan struct{})}
	hub := NewListenerHub(createTestApp())
	hub.Enable(&failedAcceptTransport{ln})
	select {
	case <-ln.closed:
	case <-time.After(time.Second):
		t.Fatal("listener not closed after Accept failure")
	}
	hub.Disable("failed-accept")
}
