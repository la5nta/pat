package app

import (
	"slices"
	"testing"

	"github.com/la5nta/pat/cfg"
	"github.com/la5nta/pat/internal/transports/mercury"
)

func TestMercurySecondaries(t *testing.T) {
	var aux []cfg.AuxAddr
	for _, a := range []string{"la5nta-1", "tac@example.com", "", "EMCOMM", "N0CALL-2", "W1AW", "K1ABC"} {
		aux = append(aux, cfg.AuxAddr{Address: a})
	}
	// Email addresses can't be called; Mercury holds at most four secondaries.
	want := []string{"LA5NTA-1", "EMCOMM", "N0CALL-2", "W1AW"}
	if got := mercurySecondaries(aux); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMercuryModemConfig(t *testing.T) {
	got, err := mercuryModemConfig("radio.local:8400")
	if want := (mercury.ModemConfig{Host: "radio.local", CmdPort: 8400}); err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	for _, bad := range []string{"", "localhost", "localhost:x", "localhost:0"} {
		if _, err := mercuryModemConfig(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}
