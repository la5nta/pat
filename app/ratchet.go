package app

import (
	"context"
	"fmt"
	"log"
	"net"

	"github.com/la5nta/wl2k-go/transport"

	ratchet "github.com/jliphard/ratchet-hf/host-go"
)

// ratchetModem adapts the Ratchet modem's host client to the Modem interface.
//
// The client holds the one connection the modem's host interface uses, so
// there is no separate data port to keep in step with the commands.
type ratchetModem struct{ *ratchet.Modem }

func (m ratchetModem) DialURLContext(ctx context.Context, url *transport.URL) (net.Conn, error) {
	if url.Scheme != MethodRatchet {
		return nil, transport.ErrUnsupportedScheme
	}
	return m.DialContext(ctx, url.Target)
}

func (a *App) openRatchet() (Modem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), modemOpenTimeout)
	defer cancel()
	m, err := ratchet.Open(ctx, a.config.Ratchet.Addr, a.options.MyCall)
	if err != nil {
		return nil, fmt.Errorf("ratchet initialization failed: %w", err)
	}
	log.Printf("Ratchet modem (%s) initialized", m.Welcome().Modem)
	return ratchetModem{m}, nil
}
