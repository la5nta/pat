package app

import (
	"context"
	"fmt"
	"log"
	"net"

	"github.com/jliphard/tincan"
	"github.com/la5nta/wl2k-go/transport"
)

// ratchetModem adapts the Ratchet modem to the Modem interface.
//
// Ratchet's host interface is Tincan: one connection carrying both commands
// and data, so there is no separate data port to keep in step.
type ratchetModem struct{ *tincan.Modem }

func (m ratchetModem) DialURLContext(ctx context.Context, url *transport.URL) (net.Conn, error) {
	if url.Scheme != MethodRatchet {
		return nil, transport.ErrUnsupportedScheme
	}
	return m.DialContext(ctx, url.Target)
}

func (a *App) openRatchet() (Modem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), modemOpenTimeout)
	defer cancel()
	m, err := tincan.Open(ctx, a.config.Ratchet.Addr, a.options.MyCall)
	if err != nil {
		return nil, fmt.Errorf("ratchet initialization failed: %w", err)
	}
	m.Network = MethodRatchet
	log.Printf("Ratchet modem (%s) initialized", m.Welcome().Modem)
	return ratchetModem{m}, nil
}
