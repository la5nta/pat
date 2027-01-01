// Copyright 2016 Martin Hebnes Pedersen (LA5NTA). All rights reserved.
// Use of this source code is governed by the MIT-license that can be
// found in the LICENSE file.

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/la5nta/pat/cfg"
	"github.com/la5nta/pat/internal/cmsapi"
	"github.com/la5nta/pat/internal/debug"
	"github.com/la5nta/pat/internal/directories"
	"github.com/la5nta/pat/internal/propagation"
	"github.com/la5nta/pat/internal/propagation/silso"
)

type JSONURL struct{ url.URL }

func (url JSONURL) MarshalJSON() ([]byte, error) { return json.Marshal(url.String()) }

// JSONFloat64 is a float64 which serializes NaN and Inf(+-) as JSON value null
type JSONFloat64 float64

func (f JSONFloat64) MarshalJSON() ([]byte, error) {
	if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
		return json.Marshal(nil)
	}
	return json.Marshal(float64(f))
}

type Prediction struct {
	LinkQuality int `json:"link_quality"`

	OutputRaw    string `json:"output_raw"`
	OutputValues any    `json:"output_values"`
}

type RMS struct {
	Callsign   string      `json:"callsign"`
	Gridsquare string      `json:"gridsquare"`
	Lat        JSONFloat64 `json:"lat"`
	Lon        JSONFloat64 `json:"lon"`
	Band       string      `json:"band"`
	Distance   JSONFloat64 `json:"distance"`
	Azimuth    JSONFloat64 `json:"azimuth"`
	Modes      string      `json:"modes"`
	Freq       Frequency   `json:"freq"`
	Dial       Frequency   `json:"dial"`
	URL        *JSONURL    `json:"url"`
	Prediction *Prediction `json:"prediction"`
}

func (r RMS) IsMode(mode string) bool {
	switch mode {
	case MethodVaraFM:
		return strings.HasPrefix(r.Modes, "VARA FM")
	case MethodVaraHF:
		return strings.HasPrefix(r.Modes, "VARA") && !strings.HasPrefix(r.Modes, "VARA FM")
	}
	return strings.Contains(strings.ToLower(strings.ReplaceAll(r.Modes, " ", "")), strings.ReplaceAll(mode, " ", ""))
}

func (r RMS) IsBand(band string) bool {
	return bands[band].Contains(r.Freq)
}

type ByLinkQuality []RMS

func (r ByLinkQuality) Len() int      { return len(r) }
func (r ByLinkQuality) Swap(i, j int) { r[i], r[j] = r[j], r[i] }
func (r ByLinkQuality) Less(i, j int) bool {
	quality := func(idx int) int {
		if r[idx].Prediction == nil {
			return -1
		}
		return r[idx].Prediction.LinkQuality
	}
	if iq, jq := quality(i), quality(j); iq != jq {
		return iq < jq
	}
	// Fallback to distance sort (reversed since smaller value is better, as oppose to link quality)
	return sort.Reverse(ByDist(r)).Less(i, j)
}

type ByDist []RMS

func (r ByDist) Len() int      { return len(r) }
func (r ByDist) Swap(i, j int) { r[i], r[j] = r[j], r[i] }
func (r ByDist) Less(i, j int) bool {
	if r[i].Distance != r[j].Distance {
		return r[i].Distance < r[j].Distance
	}
	if r[i].Callsign != r[j].Callsign {
		return r[i].Callsign < r[j].Callsign
	}
	return r[i].Freq < r[j].Freq
}

// ReadRMSList returns the cached RMS list entries accepted by filterFn.
//
// If forceDownload is set, the given mode (or all modes if empty) is first updated from winlink.org.
func (a *App) ReadRMSList(ctx context.Context, forceDownload bool, mode string, filterFn func(rms RMS) (keep bool)) ([]RMS, error) {
	hasLocator := a.config.Locator.Valid()
	me, _ := a.config.Locator.Point()
	if !hasLocator {
		log.Print("Missing or Invalid Locator, will not compute distance and Azimuth")
	}

	// setPosition resolves the channel's Maidenhead gridsquare into coordinates
	// and, when the operator has a locator, distance and azimuth. An unusable
	// gridsquare leaves the position as NaN, which JSONFloat64 marshals as null.
	setPosition := func(rms *RMS, gridsquare string) {
		locator := cfg.MaidenheadLocator(gridsquare)
		if !locator.Valid() {
			return
		}
		point, err := locator.Point()
		if err != nil {
			return
		}
		rms.Lat = JSONFloat64(point.Latitude)
		rms.Lon = JSONFloat64(point.Longitude)
		if hasLocator {
			rms.Distance = JSONFloat64(me.Distance(point))
			rms.Azimuth = JSONFloat64(me.Bearing(point))
		}
	}

	debug.Printf("RMS list file is %s", a.rmsListPath())

	if forceDownload {
		for _, m := range a.downloadModes(mode) {
			if err := a.downloadRMSListMode(ctx, m); err != nil {
				return nil, err
			}
		}
	}

	status, err := a.loadRMSListCache(ctx)
	if err != nil {
		return nil, err
	}
	if status.Embedded && a.retryDownload(forceDownload) {
		// A radio reply was merged with the embedded list. Get the real one as soon as we're online.
		dlCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := a.downloadRMSListMode(dlCtx, "anyall"); err != nil {
			log.Printf("Download failed: %v. Some modes are from the embedded list.", err)
		} else if status, err = a.loadRMSListCache(ctx); err != nil {
			return nil, err
		}
	}

	slice := []RMS{}
	for _, gw := range status.Gateways {
		for _, channel := range gw.Channels {
			modes, ok := rewriteExperimentalMode(channel.ServiceCode, channel.SupportedModes)
			if !ok {
				debug.Printf("Skipping %s on %s: mode %q is incompatible with service code %s",
					gw.Callsign, Frequency(channel.Frequency), channel.SupportedModes, channel.ServiceCode)
				continue
			}
			r := RMS{
				Callsign:   gw.Callsign,
				Gridsquare: channel.Gridsquare,
				Lat:        JSONFloat64(math.NaN()),
				Lon:        JSONFloat64(math.NaN()),
				Band:       Frequency(channel.Frequency).Band(),
				Modes:      modes,
				Freq:       Frequency(channel.Frequency),
				Dial:       dialFrequency(channel),
			}
			if chURL := toURL(channel, gw.Callsign); chURL != nil {
				r.URL = &JSONURL{*chURL}
			}
			setPosition(&r, channel.Gridsquare)
			if keep := filterFn(r); !keep {
				continue
			}
			slice = append(slice, r)
		}
	}

	if a.predictor == nil {
		return slice, nil
	}

	// Grab the forecasted SSN for today
	ssn, err := getSSN(ctx, time.Now())
	if err != nil {
		log.Println(err)
	}

	// In case this takes a while, add a log statement if it's not within 5 seconds
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-time.After(5 * time.Second):
			log.Println("Hang tight - calculating propagation predictions...")
		case <-ctx.Done():
		}
	}()

	// Run prediction (in parallel)
	params := make([]propagation.PredictionParams, len(slice))
	for i, r := range slice {
		params[i] = propagation.PredictionParams{
			From:          propagation.Maidenhead(a.Config().Locator.String()),
			To:            propagation.Maidenhead(r.Gridsquare),
			Frequency:     int(r.Freq),
			SSN:           ssn,
			TransmitPower: 50, // TODO: Consider making this configurable
			Time:          time.Now(),
		}
	}
	propagation.PredictParallel(ctx, a.predictor, params, func(i int, p *propagation.Prediction, err error) {
		switch {
		case errors.Is(err, propagation.ErrFrequencyOutOfBounds), ctx.Err() != nil:
		case err != nil:
			debug.Printf("Could not predict propagation for %s: %s", slice[i].Callsign, err)
		default:
			slice[i].Prediction = &Prediction{LinkQuality: p.LinkQuality, OutputRaw: p.OutputRaw, OutputValues: p.OutputValues}
		}
	})

	return slice, nil
}

// retryDownload limits how often an offline user has to wait for a download to fail.
func (a *App) retryDownload(force bool) bool {
	a.rmsListMu.Lock()
	defer a.rmsListMu.Unlock()
	status, err := cmsapi.LocalGatewayStatus(a.rmsListPath(), a.isConfigured)
	if err != nil {
		return true
	}
	// The time may be in the future if the clock was wrong.
	if since := time.Since(status.Retried); !force && since >= 0 && since < 5*time.Minute {
		return false
	}
	status.Retried = time.Now()
	if err := a.writeRMSListCache(status); err != nil {
		debug.Printf("Could not store time of download attempt: %v", err)
	}
	return true
}

// loadRMSListCache returns the cached list. If there is none, it is downloaded or based on the embedded list.
func (a *App) loadRMSListCache(ctx context.Context) (status cmsapi.GatewayStatus, err error) {
	a.rmsListMu.Lock()
	b, err := os.ReadFile(a.rmsListPath())
	a.rmsListMu.Unlock()
	if err == nil {
		err = json.Unmarshal(b, &status)
		return status, err
	}

	err = a.downloadRMSListMode(ctx, "anyall")
	if err != nil {
		log.Printf("Download failed: %v. Using the embedded list.", err)
	}
	a.rmsListMu.Lock()
	defer a.rmsListMu.Unlock()
	status, readErr := cmsapi.LocalGatewayStatus(a.rmsListPath(), a.isConfigured)
	if err == nil || readErr != nil {
		return status, readErr
	}
	status.Retried = time.Now()
	err = a.writeRMSListCache(status)
	return status, err
}

func getSSN(ctx context.Context, now time.Time) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	debug.Printf("Fetching SIDC SSN prediction...")

	// In case this takes a while, add a log statement if it's not ready after one second
	go func() {
		select {
		case <-time.After(time.Second):
			log.Println("Updating SIDC SSN prediction...")
		case <-ctx.Done():
		}
	}()

	cachePath := filepath.Join(directories.DataDir(), ".predicted-ssn-silso.json")
	predictions, err := silso.GetPredictedSSNCached(ctx, cachePath)
	if err != nil || len(predictions) == 0 {
		return 50, fmt.Errorf("failed to get SSN prediction data: %v", err)
	}
	targetMonth := now.Format("2006-01")
	for _, p := range predictions {
		if p.TimeTag == targetMonth {
			debug.Printf("SSN: %v", p.PredictedSSN)
			return int(p.PredictedSSN), nil
		}
	}
	p := predictions[len(predictions)-1]
	return int(p.PredictedSSN), fmt.Errorf("failed to find SSN prediction for current month. Using %.0f (%s)", p.PredictedSSN, p.TimeTag)
}

// dialFrequency returns the RF dial frequency. VARA FM (including VARDEFM)
// transmits at the channel frequency; HF modes are offset by the audio center.
func dialFrequency(gc cmsapi.GatewayChannel) Frequency {
	if toTransport(gc) == MethodVaraFM {
		return Frequency(gc.Frequency)
	}
	return Frequency(gc.Frequency).Dial(gc.SupportedModes)
}

func toURL(gc cmsapi.GatewayChannel, targetCall string) *url.URL {
	freq := dialFrequency(gc)
	chURL, _ := url.Parse(fmt.Sprintf("%s:///%s?freq=%v", toTransport(gc), targetCall, freq.KHz()))
	addBandwidth(gc, chURL)
	return chURL
}

func addBandwidth(gc cmsapi.GatewayChannel, chURL *url.URL) {
	// VARA FM and VARDEFM set the bandwidth in the modem setup, not in the URL.
	if toTransport(gc) == MethodVaraFM {
		return
	}
	bw := ""
	modeF := strings.Fields(strings.ToUpper(gc.SupportedModes))
	if len(modeF) == 0 {
		return
	}
	switch modeF[0] {
	case "ARDOP":
		if len(modeF) > 1 {
			bw = modeF[1] + "MAX"
		}
	case "VARA":
		// VARA HF may be 500, 2750, or none which is implicitly 2300
		if len(modeF) > 1 {
			bw = modeF[1]
		} else {
			bw = "2300"
		}
	}
	if bw != "" {
		v := chURL.Query()
		v.Set("bw", bw)
		chURL.RawQuery = v.Encode()
	}
}

var transports = []string{MethodAX25, MethodPactor, MethodArdop, MethodVaraFM, MethodVaraHF}

func toTransport(gc cmsapi.GatewayChannel) string {
	if m, ok := experimentalModeMapping(gc.ServiceCode); ok && m.urlTransport != "" {
		return m.urlTransport
	}
	modes := strings.ToLower(gc.SupportedModes)
	for _, transport := range transports {
		if strings.Contains(modes, "packet") {
			// bug(maritnhpedersen): We really don't know which transport to use here. It could be serial-tnc or ax25, but ax25 is most likely.
			return MethodAX25
		}
		if strings.HasPrefix(modes, "vara fm") {
			return MethodVaraFM
		}
		if strings.HasPrefix(modes, "vara") {
			return MethodVaraHF
		}
		if strings.Contains(modes, transport) {
			return transport
		}
	}
	return ""
}

// Experimental service codes use the same underlying transports as PUBLIC,
// but need distinct labels in the RMS list so they can be told apart.
//
// A mapping's transport is both the translation rule and the compatibility
// filter: a channel announcing a different transport is not reachable through
// that service code, so it is omitted from the list. Service codes not listed
// here are passed through unchanged.
type serviceModeMapping struct {
	serviceCode   string
	displayName   string
	modesPrefix   string // expected prefix of SupportedModes, e.g. "VARA", "ARDOP", "PACKET"
	excludePrefix string // reject modes starting with this prefix (e.g. "VARA FM")
	urlTransport  string // actual transport scheme when the announcement is misleading (e.g. MethodVaraFM)
}

var experimentalModeMappings = []serviceModeMapping{
	{"AETHER", "Aether HF", "VARA", "VARA FM", ""},
	{"DATA2G", "Data2G", "VARA", "VARA FM", ""},
	{"IONHF", "Ion HF", "VARA", "VARA FM", ""},
	{"MERCURY", "Mercury", "VARA", "VARA FM", MethodMercury}, // Mercury announces as VARA HF.
	{"MODEM73", "MODEM73", "PACKET", "", ""},
	{"VARDEFM", "VardeFM", "VARA", "", MethodVaraFM}, // VardeFM is an FM modem that announces as plain VARA.
}

func experimentalModeMapping(serviceCode string) (serviceModeMapping, bool) {
	for _, m := range experimentalModeMappings {
		if strings.EqualFold(serviceCode, m.serviceCode) {
			return m, true
		}
	}
	return serviceModeMapping{}, false
}

// rewriteExperimentalMode translates the mode label of an experimental service
// code to its display name. The second return value is false when the channel
// announces a transport that is incompatible with the service code, in which
// case the channel should be omitted.
func rewriteExperimentalMode(serviceCode, modes string) (string, bool) {
	m, ok := experimentalModeMapping(serviceCode)
	if !ok {
		return modes, true
	}
	upper := strings.ToUpper(modes)
	if !strings.HasPrefix(upper, m.modesPrefix) {
		return "", false
	}
	if m.excludePrefix != "" && strings.HasPrefix(upper, m.excludePrefix) {
		return "", false
	}
	label := m.displayName
	if fields := strings.Fields(upper[len(m.modesPrefix):]); len(fields) > 0 {
		// Keep only the last field (usually the bandwidth), unless it would
		// stutter with the display name (e.g. "VardeFM FM").
		if last := fields[len(fields)-1]; !strings.HasSuffix(strings.ToUpper(label), last) {
			label += " " + last
		}
	}
	return label, true
}
