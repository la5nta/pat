package api

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/la5nta/pat/cfg"
	"github.com/la5nta/pat/internal/debug"
	"github.com/la5nta/pat/internal/gpsd"
	"github.com/pd0mz/go-maidenhead"
)

// positionResponse is the normalized position returned to the frontend.
type positionResponse struct {
	Lat     float64   `json:"lat"`
	Lon     float64   `json:"lon"`
	Source  string    `json:"source"`
	Time    time.Time `json:"time,omitzero"`
	Locator string    `json:"locator,omitempty"` // Maidenhead grid square of the position.
}

// positionHandler returns the best position the backend can provide: GPSd when
// it has a fix, otherwise the configured locator. The browser position
// is watched by the frontend and never sent here, so request query parameters
// are ignored.
func (h Handler) positionHandler(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	if resp, ok := h.gpsdPosition(req); ok {
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	if resp, ok := configuredPosition(h.Config().Locator); ok {
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	http.Error(w, "no position source available", http.StatusNotFound)
}

// configuredPosition resolves the configured Maidenhead locator. An unset or
// invalid locator is rejected: the parser accepts an empty locator and returns
// (-90, -180) with no error, which must not be mistaken for a position.
func configuredPosition(locator cfg.MaidenheadLocator) (positionResponse, bool) {
	if !locator.Valid() {
		return positionResponse{}, false
	}
	point, err := locator.Point()
	if err != nil {
		return positionResponse{}, false
	}
	return positionResponse{
		Lat:     point.Latitude,
		Lon:     point.Longitude,
		Source:  "config",
		Locator: locator.String(),
	}, true
}

// gpsdPosition samples the configured GPSd daemon once. It reports false when
// GPSd is unavailable or times out.
func (h Handler) gpsdPosition(req *http.Request) (positionResponse, bool) {
	cfg := h.Config().GPSd
	if !cfg.EnableHTTP || cfg.Addr == "" {
		return positionResponse{}, false
	}

	conn, err := gpsd.Dial(cfg.Addr)
	if err != nil {
		debug.Printf("GPSd: dial failed: %v", err)
		return positionResponse{}, false
	}
	defer conn.Close()

	if !conn.Watch(true) {
		debug.Printf("GPSd: failed to enable watch mode")
		return positionResponse{}, false
	}

	pos, err := conn.NextPosTimeout(5 * time.Second)
	if err != nil {
		debug.Printf("GPSd: no position: %v", err)
		return positionResponse{}, false
	}

	if cfg.UseServerTime {
		pos.Time = time.Now()
	}

	host, _, _ := net.SplitHostPort(req.RemoteAddr)
	log.Printf("Location data from GPSd served to %s", host)

	locator, _ := maidenhead.NewPoint(pos.Lat, pos.Lon).GridSquare()
	return positionResponse{
		Lat:     pos.Lat,
		Lon:     pos.Lon,
		Source:  "gpsd",
		Time:    pos.Time,
		Locator: locator,
	}, true
}
