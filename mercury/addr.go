package mercury

// Addr implements net.Addr for a Mercury station, identified by callsign.
type Addr struct{ Call string }

func (a Addr) Network() string { return "mercury" }
func (a Addr) String() string  { return a.Call }
