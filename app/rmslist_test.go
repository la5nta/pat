package app

import (
	"context"
	"errors"
	"github.com/adrg/xdg"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/la5nta/pat/cfg"
	"github.com/la5nta/pat/internal/cmsapi"
	"github.com/la5nta/pat/internal/directories"
	"github.com/la5nta/wl2k-go/fbb"
	"github.com/la5nta/wl2k-go/mailbox"
)

// TestMain keeps the tests away from the user's real data dir, which is resolved only once per process.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "pat-app-test")
	if err != nil {
		panic(err)
	}
	xdg.DataHome = dir
	if err := os.MkdirAll(directories.DataDir(), 0o755); err != nil {
		panic(err)
	}
	// No test should depend on winlink.org.
	http.DefaultClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("offline")
	})
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func Test_toURL(t *testing.T) {
	type args struct {
		channel    cmsapi.GatewayChannel
		targetCall string
	}
	tests := []struct {
		name string
		args args
		want *url.URL
	}{
		{
			name: "ax25 1200",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      145050000,
					SupportedModes: "Packet 1200",
				},
				targetCall: "K0NTS-10",
			},
			want: parseURL("ax25:///K0NTS-10?freq=145050"),
		},
		{
			name: "ax25 9600",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      438075000,
					SupportedModes: "Packet 9600",
				},
				targetCall: "HB9AK-14",
			},
			want: parseURL("ax25:///HB9AK-14?freq=438075"),
		},
		{
			name: "adrop 2000",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      3586500,
					SupportedModes: "ARDOP 2000",
				},
				targetCall: "K0SI",
			},
			want: parseURL("ardop:///K0SI?bw=2000MAX&freq=3585"),
		},
		{
			name: "adrop 500",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      3584000,
					SupportedModes: "ARDOP 500",
				},
				targetCall: "F1ZWL",
			},
			want: parseURL("ardop:///F1ZWL?bw=500MAX&freq=3582.5"),
		},
		{
			// These are quite rare but are seen in the wild
			name: "adrop 1000",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      3588000,
					SupportedModes: "ARDOP 1000",
				},
				targetCall: "N3HYM-10",
			},
			want: parseURL("ardop:///N3HYM-10?bw=1000MAX&freq=3586.5"),
		},
		{
			// This is a notional ARDOP station that doesn't specify bandwidth in supportedModes.
			// None appear today in the RMS list, but maybe they could.
			name: "adrop unspec",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      7584000,
					SupportedModes: "ARDOP",
				},
				targetCall: "T3ST",
			},
			want: parseURL("ardop:///T3ST?freq=7582.5"),
		},
		{
			name: "pactor",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      1850000,
					SupportedModes: "Pactor 1,2",
				},
				targetCall: "K1EHZ",
			},
			want: parseURL("pactor:///K1EHZ?freq=1848.5"),
		},
		{
			name: "robust packet",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      7099400,
					SupportedModes: "Robust Packet",
				},
				targetCall: "N3HYM-10",
			},
			want: parseURL("ax25:///N3HYM-10?freq=7099.4"),
		},
		{
			name: "vara hf 500",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      7064000,
					SupportedModes: "VARA 500",
				},
				targetCall: "W0VG",
			},
			want: parseURL("varahf:///W0VG?bw=500&freq=7062.5"),
		},
		{
			name: "vara hf unspec",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      7103000,
					SupportedModes: "VARA",
				},
				targetCall: "W0VG",
			},
			want: parseURL("varahf:///W0VG?bw=2300&freq=7101.5"),
		},
		{
			name: "vara hf 2750",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      3597900,
					SupportedModes: "VARA 2750",
				},
				targetCall: "W1EO",
			},
			want: parseURL("varahf:///W1EO?bw=2750&freq=3596.4"),
		},
		{
			name: "vara fm narrow",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      145070000,
					SupportedModes: "VARA FM",
				},
				targetCall: "W0TQ",
			},
			// vara transport adapter will default to narrow
			want: parseURL("varafm:///W0TQ?freq=145070"),
		},
		{
			name: "vara fm wide",
			args: args{
				channel: cmsapi.GatewayChannel{
					Frequency:      145510000,
					SupportedModes: "VARA FM WIDE",
				},
				targetCall: "W1AW-10",
			},
			want: parseURL("varafm:///W1AW-10?freq=145510"),
		},
		{
			name: "vardefm announces vara",
			args: args{
				channel: cmsapi.GatewayChannel{
					ServiceCode:    "VARDEFM",
					Frequency:      145030000,
					SupportedModes: "VARA",
				},
				targetCall: "W0NE-10",
			},
			want: parseURL("varafm:///W0NE-10?freq=145030"),
		},
		{
			name: "vardefm announces vara fm wide",
			args: args{
				channel: cmsapi.GatewayChannel{
					ServiceCode:    "VARDEFM",
					Frequency:      145670000,
					SupportedModes: "VARA FM WIDE",
				},
				targetCall: "KU0HN-10",
			},
			want: parseURL("varafm:///KU0HN-10?freq=145670"),
		},
		{
			name: "mercury announces vara",
			args: args{
				channel: cmsapi.GatewayChannel{
					ServiceCode:    "MERCURY",
					Frequency:      7103000,
					SupportedModes: "VARA",
				},
				targetCall: "KO0OOO",
			},
			want: parseURL("mercury:///KO0OOO?bw=2300&freq=7101.5"),
		},
		{
			name: "mercury announces vara 500",
			args: args{
				channel: cmsapi.GatewayChannel{
					ServiceCode:    "MERCURY",
					Frequency:      7103000,
					SupportedModes: "VARA 500",
				},
				targetCall: "KO0OOO",
			},
			want: parseURL("mercury:///KO0OOO?bw=500&freq=7101.5"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := toURL(tt.args.channel, tt.args.targetCall); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("toURL() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_rewriteExperimentalMode(t *testing.T) {
	tests := []struct {
		name        string
		serviceCode string
		modes       string
		want        string
		wantOK      bool
	}{
		{"data2g vara", "DATA2G", "VARA 2750", "Data2G 2750", true},
		{"data2g ardop filtered", "DATA2G", "ARDOP 2000", "", false},
		{"data2g vara fm filtered", "DATA2G", "VARA FM WIDE", "", false},
		{"mercury vara", "MERCURY", "VARA", "Mercury", true},
		{"mercury ardop filtered", "MERCURY", "ARDOP 2000", "", false},
		{"modem73 packet", "MODEM73", "Packet 2400", "MODEM73 2400", true},
		{"modem73 ardop filtered", "MODEM73", "ARDOP 1000", "", false},
		{"aether vara", "AETHER", "VARA 500", "Aether HF 500", true},
		{"aether ardop filtered", "AETHER", "ARDOP 1000", "", false},
		{"ionhf vara", "IONHF", "VARA", "Ion HF", true},
		{"ionhf vara hf avoids stutter", "IONHF", "VARA HF", "Ion HF", true},
		{"ionhf ardop filtered", "IONHF", "ARDOP", "", false},
		{"vardefm vara", "VARDEFM", "VARA", "VardeFM", true},
		{"vardefm vara fm", "VARDEFM", "VARA FM", "VardeFM", true},
		{"vardefm vara fm wide", "VARDEFM", "VARA FM WIDE", "VardeFM WIDE", true},
		{"vardefm vara 500", "VARDEFM", "VARA 500", "VardeFM 500", true},
		{"vardefm ardop filtered", "VARDEFM", "ARDOP", "", false},
		{"public unchanged", "PUBLIC", "VARA 500", "VARA 500", true},
		{"unknown code unchanged", "MYCLUB", "ARDOP 2000", "ARDOP 2000", true},
		{"case insensitive code and mode", "mercury", "vara 500", "Mercury 500", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := rewriteExperimentalMode(tt.serviceCode, tt.modes)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("rewriteExperimentalMode(%q, %q) = (%q, %v), want (%q, %v)",
					tt.serviceCode, tt.modes, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func parseURL(str string) *url.URL {
	parse, _ := url.Parse(str)
	return parse
}

func Test_applyRMSListReply(t *testing.T) {
	a := &App{config: cfg.Config{ServiceCodes: []string{"PUBLIC"}}, mbox: mailbox.NewDirHandler(t.TempDir(), false)}
	if err := a.mbox.Prepare(); err != nil {
		t.Fatal(err)
	}
	mk := func(subject, body string) *fbb.Message {
		m := fbb.NewMessage(fbb.Private, "SERVICE")
		m.AddTo("N0CALL")
		m.SetSubject(subject)
		m.SetBody(body)
		return m
	}
	a.options.MyCall = "N0CALL"
	request1 := func(mode string) string {
		t.Helper()
		mids, err := a.RequestRMSListViaRF(mode)
		if err != nil || len(mids) != 1 {
			t.Fatal(mids, err)
		}
		return mids[0]
	}
	mid := request1("ardop")
	request, err := mailbox.OpenMessage(filepath.Join(a.mbox.MBoxPath, mailbox.DIR_OUTBOX, mid+mailbox.Ext))
	if err != nil {
		t.Fatal(err)
	}
	if body, _ := request.Body(); !strings.Contains(body, "HistoryHours=48") {
		t.Errorf("request does not ask for 48 hours of history: %s", body)
	}
	for _, unrequested := range []string{"ABC", "", "../out/" + mid} {
		if a.applyRMSListReply(mk("INQUIRY: "+unrequested, `{"Gateways":[{"RequestedMode":"AnyAll"}]}`)) {
			t.Errorf("applied unrequested reply %q", unrequested)
		}
	}
	if a.applyRMSListReply(mk("Hello", `{"Gateways":[{}]}`)) {
		t.Error("applied reply with wrong subject")
	}
	if a.applyRMSListReply(mk("INQUIRY: "+mid, `no json`)) {
		t.Error("applied non-JSON reply")
	}
	if a.applyRMSListReply(mk("INQUIRY: "+mid, `{"Gateways":[{"RequestedMode":"VARA"}]}`)) {
		t.Error("applied reply with another mode")
	}
	cached := `{"Gateways":[
		{"Callsign":"N0GW","LastStatus":"Sat, 21 Nov 2026 19:31:00 UTC","GatewayChannels":[{"SupportedModes":"ARDOP 2000","ServiceCode":"PUBLIC"},{"SupportedModes":"VARA","ServiceCode":"PUBLIC"}]},
		{"Callsign":"N0OLD","LastStatus":"Sat, 21 Nov 2026 19:31:00 UTC","GatewayChannels":[{"SupportedModes":"ARDOP 2000","ServiceCode":"PUBLIC"}]}]}`
	if err := os.WriteFile(a.rmsListPath(), []byte(cached), 0o644); err != nil {
		t.Fatal(err)
	}
	a.mbox.SetSent(mid, false)
	valid := mk("INQUIRY: "+mid, `{"Gateways":[{"Callsign":"N0GW","RequestedMode":"ARDOP","LastStatus":"Sat, 21 Nov 2026 19:31:00 UTC","GatewayChannels":[{"SupportedModes":"ARDOP 500","ServiceCode":"PUBLIC"}]}]}`)
	if err := a.mbox.ProcessInbound(valid); err != nil {
		t.Fatal(err)
	}
	if !a.applyRMSListReply(valid) {
		t.Fatal("did not apply valid reply")
	}
	if a.mbox.InboxCount() != 0 || a.mbox.ArchiveCount() != 1 {
		t.Errorf("reply not archived: inbox=%d archive=%d", a.mbox.InboxCount(), a.mbox.ArchiveCount())
	}

	// An archived reply must not be downloaded again, but other messages must.
	answer := func(m *fbb.Message) fbb.ProposalAnswer {
		p, err := m.Proposal(fbb.Wl2kProposal)
		if err != nil {
			t.Fatal(err)
		}
		return NotifyMBox{a.mbox, a}.GetInboundAnswer(*p)
	}
	other := mk("Hello", "Hi")
	if err := a.mbox.ProcessInbound(other); err != nil {
		t.Fatal(err)
	}
	inbox, archive := filepath.Join(a.mbox.MBoxPath, mailbox.DIR_INBOX), filepath.Join(a.mbox.MBoxPath, mailbox.DIR_ARCHIVE)
	if err := os.Rename(filepath.Join(inbox, other.MID()+mailbox.Ext), filepath.Join(archive, other.MID()+mailbox.Ext)); err != nil {
		t.Fatal(err)
	}
	if got := answer(valid); got != fbb.Reject {
		t.Errorf("archived reply offered again: got answer %c, want reject", got)
	}
	if got := answer(other); got != fbb.Accept {
		t.Errorf("other archived message: got answer %c, want accept", got)
	}

	list, err := a.ReadRMSList(context.Background(), false, "", func(RMS) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range list {
		got = append(got, r.Callsign+" "+r.Modes)
	}
	if want := []string{"N0GW VARA", "N0GW ARDOP 500"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	// A reply made before the newest report in the list is outdated, but has no further use.
	old := mk("INQUIRY: "+mid, `{"Gateways":[]}`)
	old.SetDate(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC))
	count := func(keep func(RMS) bool) int {
		t.Helper()
		list, err := a.ReadRMSList(context.Background(), false, "", keep)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	all := func(RMS) bool { return true }
	if !a.applyRMSListReply(old) || count(all) != 2 {
		t.Errorf("outdated reply: %d channels, want 2", count(all))
	}
	// An error is not an empty list.
	if a.applyRMSListReply(mk("INQUIRY: "+mid, `{"Gateways":[],"ResponseStatus":{"ErrorCode":"InvalidAccessKey","Message":"Invalid access key"}}`)) || count(all) != 2 {
		t.Errorf("error reply: %d channels, want 2", count(all))
	}
	// Requests written by hand may leave out the service codes, or separate them by comma.
	for _, query := range []string{"Mode=ardop", "Mode=ardop&ServiceCodes=EMCOMM,%20PUBLIC"} {
		m := mk("CMSWEBSVC", "/gateway/status.json?"+query)
		m.SetFrom("N0CALL")
		if err := a.mbox.AddOut(m); err != nil {
			t.Fatal(err)
		}
		body, _ := valid.Body()
		if !a.applyRMSListReply(mk("INQUIRY: "+m.MID(), body)) || count(all) != 2 {
			t.Errorf("%s: %d channels, want 2", query, count(all))
		}
	}
	// The request may have been archived, but must be our own.
	if err := os.Rename(filepath.Join(a.mbox.MBoxPath, mailbox.DIR_SENT, mid+mailbox.Ext), filepath.Join(archive, mid+mailbox.Ext)); err != nil {
		t.Fatal(err)
	}
	a.options.MyCall = "N0OTHER"
	if _, ok := a.rmsListRequest(mid); ok {
		t.Error("accepted a request from another station")
	}
	a.options.MyCall = "N0CALL"
	// An empty reply clears the mode.
	if !a.applyRMSListReply(mk("INQUIRY: "+mid, `{"Gateways":[]}`)) || count(all) != 1 {
		t.Errorf("empty reply: %d channels, want 1", count(all))
	}
	// All modes via radio replaces the embedded list, so there is nothing left to download.
	os.Remove(a.rmsListPath())
	if !a.applyRMSListReply(mk("INQUIRY: "+request1("anyall"), `{"Gateways":[]}`)) {
		t.Error("did not apply reply for all modes")
	}
	if status, err := a.loadRMSListCache(context.Background()); err != nil || status.Embedded || len(status.Gateways) != 0 {
		t.Errorf("all modes via radio: embedded=%v, %d gateways, err %v", status.Embedded, len(status.Gateways), err)
	}
	if mids, err := a.RequestRMSListViaRF("packet"); err != nil || len(mids) != 2 {
		t.Errorf("packet: got requests %q (err %v), want one for robustpacket too", mids, err)
	}

	// Without a cache, the other modes come from the embedded list.
	if err := os.Remove(a.rmsListPath()); err != nil {
		t.Fatal(err)
	}
	if !a.applyRMSListReply(valid) {
		t.Fatal("did not apply valid reply without cache")
	}
	list, err = a.ReadRMSList(context.Background(), false, "", func(r RMS) bool { return r.IsMode("pactor") })
	if err != nil || len(list) == 0 {
		t.Errorf("other modes missing without cache: %d channels, err %v", len(list), err)
	}

	// Once online, the embedded entries are replaced, and only once.
	var downloads int
	offline := http.DefaultClient.Transport
	defer func() { http.DefaultClient.Transport = offline }()
	http.DefaultClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		downloads++
		body := `{"Gateways":[{"Callsign":"N0NEW","RequestedMode":"AnyAll","LastStatus":"Sat, 21 Nov 2026 19:31:00 UTC","GatewayChannels":[{"SupportedModes":"Pactor 2","ServiceCode":"PUBLIC"}]}]}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if count(all); downloads != 0 {
		t.Error("download retried too soon")
	}
	if a := (&App{config: a.config}); a.retryDownload(false) {
		t.Error("download retried too soon by a new process")
	}
	status, err := a.loadRMSListCache(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	status.Retried = time.Now().Add(-time.Hour)
	if err := a.writeRMSListCache(status); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		list, err = a.ReadRMSList(context.Background(), false, "", func(RMS) bool { return true })
		if err != nil || len(list) != 1 || list[0].Callsign != "N0NEW" || downloads != 1 {
			t.Errorf("embedded list not replaced: %d channels, %d downloads, err %v", len(list), downloads, err)
		}
	}
}

func Test_modeMatcher(t *testing.T) {
	// Channel types returned by the live API for each mode.
	tests := map[string][]string{
		"ARDOP":        {"ARDOP 500", "ARDOP 2000", "ARDOP 2000 FM", "ARDOP FM Wide"},
		"Packet":       {"Packet 1200", "Packet 9600"},
		"Pactor":       {"Pactor 2", "Pactor 1,2,3,4"},
		"RobustPacket": {"Robust Packet"},
		"VARA":         {"VARA", "VARA 500", "VARA 2750"},
		"VARAFM":       {"VARA FM", "VARA FM WIDE"},
	}
	for mode := range tests {
		match := modeMatcher(mode)
		for other, channels := range tests {
			for _, ch := range channels {
				if got, want := match(ch), mode == other; got != want {
					t.Errorf("modeMatcher(%q)(%q) = %v, want %v", mode, ch, got, want)
				}
			}
		}
	}
}

func Test_inquiryParams(t *testing.T) {
	a := &App{config: cfg.Config{ServiceCodes: []string{"PUBLIC", "MERCURY"}}}
	for in, want := range map[string]string{
		"varahf": "vara PUBLIC,MERCURY", "varafm": "varafm PUBLIC,MERCURY", "ardop": "ardop PUBLIC,MERCURY",
		"anyall": "anyall PUBLIC,MERCURY", "mercury": "anyall MERCURY", "modem73": "anyall MODEM73", "vardefm": "anyall VARDEFM",
		"allhf": "", "": "", "bogus": "",
	} {
		mode, codes, err := a.inquiryParams(in)
		if got := strings.TrimSpace(mode + " " + strings.Join(codes, ",")); got != want || (err == nil) != (want != "") {
			t.Errorf("inquiryParams(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
}

func Test_updateRMSListCache_serviceCodes(t *testing.T) {
	a := &App{config: cfg.Config{ServiceCodes: []string{"PUBLIC", "VARDEFM"}}}
	const cached = `{"Gateways":[{"Callsign":"N0GW","LastStatus":"Sat, 21 Nov 2026 19:31:00 UTC","GatewayChannels":[
		{"SupportedModes":"VARA","ServiceCode":"PUBLIC"},{"SupportedModes":"ARDOP 500","ServiceCode":"PUBLIC"},
		{"SupportedModes":"VARA","ServiceCode":"MERCURY"},{"SupportedModes":"VARA FM WIDE","ServiceCode":"VARDEFM"}]}]}`
	for mode, want := range map[string]string{ // The channels left by an empty reply
		"varahf":  "ARDOP 500 PUBLIC,VARA MERCURY,VARA FM WIDE VARDEFM",
		"mercury": "VARA PUBLIC,ARDOP 500 PUBLIC,VARA FM WIDE VARDEFM",
		"vardefm": "VARA PUBLIC,ARDOP 500 PUBLIC,VARA MERCURY",
		"anyall":  "VARA MERCURY",
	} {
		if err := os.WriteFile(a.rmsListPath(), []byte(cached), 0o644); err != nil {
			t.Fatal(err)
		}
		apiMode, codes, err := a.inquiryParams(mode)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.updateRMSListCache(nil, apiMode, codes, time.Time{}); err != nil {
			t.Fatal(err)
		}
		status, err := a.loadRMSListCache(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var left []string
		for _, gw := range status.Gateways {
			for _, ch := range gw.Channels {
				left = append(left, ch.SupportedModes+" "+ch.ServiceCode)
			}
		}
		if got := strings.Join(left, ","); got != want {
			t.Errorf("%s: got %s, want %s", mode, got, want)
		}
	}
}

func Test_downloadModes(t *testing.T) {
	a := &App{config: cfg.Config{ServiceCodes: []string{"PUBLIC", "IONHF"}}}
	for cache, tests := range map[string]map[string]string{
		"":                         {"ardop": "anyall", "ionhf": "anyall", "mercury": "anyall,mercury"},
		`{"Gateways":[{"Callsign"`: {"ardop": "anyall", "mercury": "anyall,mercury"},
		`{"Gateways":[]}`: {"ardop": "ardop", "varahf": "varahf", "mercury": "mercury", "packet": "packet,robustpacket",
			"vara": "anyall", "": "anyall", "pactor 3": "anyall", "anyall": "anyall"},
	} {
		os.Remove(a.rmsListPath())
		if cache != "" {
			if err := os.WriteFile(a.rmsListPath(), []byte(cache), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for mode, want := range tests {
			if got := strings.Join(a.downloadModes(mode), ","); got != want {
				t.Errorf("cache %q: downloadModes(%q) = %s, want %s", cache, mode, got, want)
			}
		}
	}
}

func Test_GetInboundAnswers_rejectedOutsideLimit(t *testing.T) {
	a := &App{config: cfg.Config{AutoDownloadSizeLimit: 1}, mbox: mailbox.NewDirHandler(t.TempDir(), false)}
	if err := a.mbox.Prepare(); err != nil {
		t.Fatal(err)
	}
	m := fbb.NewMessage(fbb.Private, "N0CALL")
	m.AddTo("N0CALL")
	m.SetSubject("Duplicate")
	m.SetBody("Hi")
	if err := a.mbox.ProcessInbound(m); err != nil {
		t.Fatal(err)
	}
	p, err := m.Proposal(fbb.Wl2kProposal)
	if err != nil {
		t.Fatal(err)
	}
	// There is nothing to select, so this must not prompt (there's no prompt hub).
	if got := (NotifyMBox{a.mbox, a}).GetInboundAnswers([]fbb.Proposal{*p}); got[0] != fbb.Reject {
		t.Errorf("got %c, want reject", got[0])
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func Test_downloadRMSListMode_empty(t *testing.T) {
	oldTransport := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = oldTransport })
	var body string
	http.DefaultClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})

	a := &App{config: cfg.Config{ServiceCodes: []string{"PUBLIC", "IONHF"}}}
	cached := `{"Gateways":[{"Callsign":"N0GW","LastStatus":"Sat, 21 Nov 2026 19:31:00 UTC","GatewayChannels":[
		{"SupportedModes":"VARA","ServiceCode":"IONHF"},{"SupportedModes":"VARA","ServiceCode":"PUBLIC"}]}]}`
	if err := os.WriteFile(a.rmsListPath(), []byte(cached), 0o644); err != nil {
		t.Fatal(err)
	}
	modes := func() (got []string) {
		list, err := a.ReadRMSList(context.Background(), false, "", func(RMS) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range list {
			got = append(got, r.Modes)
		}
		return got
	}

	body = `{"ResponseStatus":{}}`
	if err := a.downloadRMSListMode(context.Background(), "ionhf"); err == nil || len(modes()) != 2 {
		t.Errorf("reply without a gateway list: err %v, modes %q", err, modes())
	}
	body = `{"Gateways":[],"ResponseStatus":{}}`
	if err := a.downloadRMSListMode(context.Background(), "ionhf"); err != nil {
		t.Fatal(err)
	}
	if got, want := modes(), []string{"VARA"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func Test_updateRMSListCache_concurrent(t *testing.T) {
	a := &App{config: cfg.Config{ServiceCodes: []string{"PUBLIC"}}}
	if err := os.WriteFile(a.rmsListPath(), []byte(`{"Gateways":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	modes := map[string]string{"ardop": "ARDOP 500", "packet": "Packet 1200", "pactor": "Pactor 2", "vara": "VARA", "varafm": "VARA FM", "robustpacket": "Robust Packet"}
	var wg sync.WaitGroup
	for apiMode, mode := range modes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fresh := []cmsapi.Gateway{{Callsign: "N0GW", Channels: []cmsapi.GatewayChannel{{SupportedModes: mode, ServiceCode: "PUBLIC"}}}}
			if err := a.updateRMSListCache(fresh, apiMode, a.config.ServiceCodes, time.Time{}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	list, err := a.ReadRMSList(context.Background(), false, "", func(RMS) bool { return true })
	if err != nil || len(list) != len(modes) {
		t.Errorf("got %d channels, want %d (err %v)", len(list), len(modes), err)
	}
}

func Test_updateRMSListCache_duringDownload(t *testing.T) {
	a := &App{config: cfg.Config{ServiceCodes: []string{"PUBLIC"}}}
	fresh := []cmsapi.Gateway{{Callsign: "N0RF", RequestedMode: "ARDOP", Channels: []cmsapi.GatewayChannel{{SupportedModes: "ARDOP 500", ServiceCode: "PUBLIC"}}}}
	oldTransport := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = oldTransport })
	http.DefaultClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		// A radio reply arrives while the download is stalled.
		done := make(chan error, 1)
		go func() { done <- a.updateRMSListCache(fresh, "ardop", a.config.ServiceCodes, time.Time{}) }()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("update blocked by download")
		}
		return nil, errors.New("offline")
	})

	// The failed download must neither block nor overwrite the reply.
	os.Remove(a.rmsListPath())
	status, err := a.loadRMSListCache(context.Background())
	if err != nil || !slices.ContainsFunc(status.Gateways, func(gw cmsapi.Gateway) bool { return gw.Callsign == "N0RF" }) {
		t.Errorf("radio reply lost (err %v)", err)
	}
	if _, err := a.ReadRMSList(context.Background(), true, "", func(RMS) bool { return true }); err == nil {
		t.Error("expected error from forced download")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(a.rmsListPath()), ".rmslist-*")); len(left) != 0 {
		t.Errorf("temporary files left behind: %q", left)
	}
}

func Test_fullDownload_keepsUnconfiguredModes(t *testing.T) {
	a := &App{config: cfg.Config{ServiceCodes: []string{"PUBLIC"}}}
	oldTransport := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = oldTransport })
	online := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		code := "PUBLIC"
		if b, _ := io.ReadAll(r.Body); strings.Contains(string(b), "ServiceCodes=MERCURY") {
			code = "MERCURY"
		}
		body := `{"Gateways":[{"Callsign":"N0` + code + `","RequestedMode":"AnyAll","LastStatus":"Sat, 21 Nov 2026 19:31:00 UTC","GatewayChannels":[{"SupportedModes":"VARA","ServiceCode":"` + code + `"}]}]}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	offline := http.DefaultClient.Transport
	read := func(force bool, mode string) string {
		t.Helper()
		list, err := a.ReadRMSList(context.Background(), force, mode, func(RMS) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		var calls []string
		for _, r := range list {
			calls = append(calls, r.Callsign)
		}
		return strings.Join(calls, ",")
	}
	const both = "N0MERCURY,N0PUBLIC"

	// No cache, or a damaged one.
	for _, cache := range []string{"", `{"Gateways":[{"Callsign"`} {
		os.Remove(a.rmsListPath())
		if cache != "" {
			os.WriteFile(a.rmsListPath(), []byte(cache), 0o644)
		}
		http.DefaultClient.Transport = online
		if got := read(true, "mercury"); got != both {
			t.Errorf("cache %q: got %s, want %s", cache, got, both)
		}
	}
	if got := read(true, ""); got != both {
		t.Errorf("after full download: got %s, want %s", got, both)
	}

	// Based on the embedded list, whose own unconfigured channels must not linger.
	os.Remove(a.rmsListPath())
	mercury := []cmsapi.Gateway{{Callsign: "N0MERCURY", RequestedMode: "AnyAll", Channels: []cmsapi.GatewayChannel{{SupportedModes: "VARA", ServiceCode: "MERCURY"}}}}
	if err := a.updateRMSListCache(mercury, "anyall", []string{"MERCURY"}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if got := read(false, ""); got != both {
		t.Errorf("after embedded list: got %s, want %s", got, both)
	}
	os.Remove(a.rmsListPath())
	http.DefaultClient.Transport = offline
	embedded := read(false, "")
	http.DefaultClient.Transport = online
	if got := read(false, ""); got != embedded {
		t.Error("download retried too soon after offline start")
	}
	if got, want := read(true, ""), "N0PUBLIC"; got != want {
		t.Errorf("after offline start: got %s, want %s", got, want)
	}
}
