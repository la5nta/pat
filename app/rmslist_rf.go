package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/la5nta/pat/internal/cmsapi"
	"github.com/la5nta/pat/internal/debug"
	"github.com/la5nta/pat/internal/directories"
	"github.com/la5nta/wl2k-go/fbb"
	"github.com/la5nta/wl2k-go/mailbox"
)

const inquirySubject = "CMSWEBSVC"

func (a *App) rmsListPath() string {
	name := "rmslist"
	if len(a.config.ServiceCodes) != 1 || a.config.ServiceCodes[0] != "PUBLIC" {
		name += "-" + strings.Join(a.config.ServiceCodes, "-")
	}
	return filepath.Join(directories.DataDir(), name+".json")
}

// RequestRMSListViaRF posts a CMS Inquiry request (the same mechanism as Winlink Express'
// "Update Via Radio") to the outbox. The reply arrives in a later session and is applied
// by applyRMSListReply.
//
// mode is an RMS list mode filter value (e.g. varahf) or anyall. It bounds the size of the reply,
// which matters over RF.
func (a *App) RequestRMSListViaRF(mode string) (mids []string, err error) {
	for _, mode := range withRobustPacket(mode) {
		mode, serviceCodes, err := a.inquiryParams(mode)
		if err != nil {
			return mids, err
		}
		// Same history as when downloading. The API's shorter default would drop working gateways.
		params := url.Values{"Mode": {mode}, "HistoryHours": {"48"}, "key": {cmsapi.AccessKey}, "ServiceCodes": serviceCodes}
		msg := fbb.NewMessage(fbb.Private, a.options.MyCall)
		msg.AddTo("INQUIRY")
		msg.SetSubject(inquirySubject)
		msg.SetBody(cmsapi.PathGatewayStatus + "?" + params.Encode())
		if err := a.Mailbox().AddOut(msg); err != nil {
			return mids, err
		}
		mids = append(mids, msg.MID())
	}
	return mids, nil
}

// withRobustPacket adds robustpacket to packet, as the packet filter lists both but the API's mode doesn't.
func withRobustPacket(mode string) []string {
	if mode == "packet" {
		return []string{mode, "robustpacket"}
	}
	return []string{mode}
}

// inquiryParams translates an RMS list mode filter to the gateway status API's Mode and ServiceCodes
// parameters.
func (a *App) inquiryParams(mode string) (apiMode string, serviceCodes []string, err error) {
	if mode == MethodVaraHF {
		return "vara", a.config.ServiceCodes, nil
	}
	// Experimental modes have their own service code, but may announce as several regular modes.
	if m, ok := experimentalModeMapping(mode); ok {
		return "anyall", []string{m.serviceCode}, nil
	}
	// allhf is left out on purpose, as the API omits VARA 500 and VARA 2750 from it.
	if modeMatcher(mode) != nil {
		return mode, a.config.ServiceCodes, nil
	}
	return "", nil, fmt.Errorf("unsupported mode %q (use ardop, packet, pactor, robustpacket, varafm, varahf, anyall or an experimental mode such as mercury)", mode)
}

// modeMatcher reports which SupportedModes the gateway status API includes for the given Mode
// parameter. It returns nil if the mode is unknown.
func modeMatcher(apiMode string) func(supportedModes string) bool {
	prefix := func(p string) func(string) bool {
		return func(s string) bool { return strings.HasPrefix(strings.ToLower(s), p) }
	}
	switch strings.ToLower(apiMode) {
	case "anyall":
		return func(string) bool { return true }
	case "ardop", "packet", "pactor":
		return prefix(strings.ToLower(apiMode))
	case "robustpacket":
		return prefix("robust packet")
	case "varafm":
		return prefix("vara fm")
	case "vara":
		return func(s string) bool { return prefix("vara")(s) && !prefix("vara fm")(s) }
	}
	return nil
}

// mergeGateways replaces the channels in old covered by the match function with those in fresh.
func mergeGateways(old, fresh []cmsapi.Gateway, match func(cmsapi.GatewayChannel) bool) []cmsapi.Gateway {
	var merged []cmsapi.Gateway
	for _, gw := range old {
		var keep []cmsapi.GatewayChannel
		for _, ch := range gw.Channels {
			if !match(ch) {
				keep = append(keep, ch)
			}
		}
		if len(keep) > 0 {
			gw.Channels = keep
			merged = append(merged, gw)
		}
	}
	merged = append(merged, fresh...)
	// The CLI groups consecutive entries by callsign.
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].Callsign < merged[j].Callsign })
	return merged
}

// rmsListRequest returns the parameters of the RMS list request with the given MID, if it was posted by us.
// The sender of a reply can be forged, so this keeps other stations from replacing the list.
func (a *App) rmsListRequest(mid string) (params url.Values, ok bool) {
	if mid == "" || filepath.Base(mid) != mid {
		return nil, false
	}
	for _, dir := range []string{mailbox.DIR_SENT, mailbox.DIR_OUTBOX, mailbox.DIR_ARCHIVE} {
		msg, err := mailbox.OpenMessage(filepath.Join(a.Mailbox().MBoxPath, dir, mid+mailbox.Ext))
		if err != nil || msg.Subject() != inquirySubject || !msg.From().EqualString(a.options.MyCall) {
			continue
		}
		body, _ := msg.Body()
		u, err := url.Parse(strings.TrimSpace(body))
		if err == nil && u.Path == cmsapi.PathGatewayStatus {
			return u.Query(), true
		}
	}
	return nil, false
}

// isArchivedRMSListReply reports whether mid is an Inquiry reply that is already received and archived.
func (a *App) isArchivedRMSListReply(mid string) bool {
	msg, err := mailbox.OpenMessage(filepath.Join(a.Mailbox().MBoxPath, mailbox.DIR_ARCHIVE, mid+mailbox.Ext))
	return err == nil && isServiceMessage(msg) && strings.HasPrefix(msg.Subject(), "INQUIRY: ")
}

// applyRMSListReply merges an Inquiry reply into the RMS list cache, replacing only the mode it
// covers. It returns true if msg was such a reply.
func (a *App) applyRMSListReply(msg *fbb.Message) bool {
	mid, ok := strings.CutPrefix(msg.Subject(), "INQUIRY: ")
	if !ok {
		return false
	}
	params, ok := a.rmsListRequest(strings.TrimSpace(mid))
	if !ok {
		return false
	}
	body, _ := msg.Body()
	var status cmsapi.GatewayStatus
	if err := json.Unmarshal([]byte(body), &status); err != nil || status.Gateways == nil {
		return false // Not an RMS list. Let it be handled as an ordinary service message.
	}
	if err := status.Err(); err != nil {
		log.Printf("RMS list request via radio failed: %v", err)
		return false
	}
	mode := params.Get("Mode")
	if len(status.Gateways) > 0 && !strings.EqualFold(status.Gateways[0].RequestedMode, mode) {
		log.Printf("Ignoring RMS list received via radio: got mode %q, requested %q", status.Gateways[0].RequestedMode, mode)
		return false
	}
	// The request may be written by hand. Interpret the service codes like the API does.
	serviceCodes := strings.FieldsFunc(strings.Join(params["ServiceCodes"], ","), func(r rune) bool { return r == ',' || r == ' ' })
	if len(serviceCodes) == 0 {
		serviceCodes = []string{"PUBLIC"}
	}
	switch err := a.updateRMSListCache(status.Gateways, mode, serviceCodes, msg.Date()); {
	case errors.Is(err, errOutdated):
		log.Printf("Ignoring RMS list received via radio: %v", err)
	case err != nil:
		log.Printf("Failed to store RMS list received via radio: %v", err)
		return false
	default:
		log.Printf("RMS list updated via radio (%d %s gateways)", len(status.Gateways), mode)
	}
	// File the reply away, as it has served its purpose. Failure only leaves it in the inbox.
	box := a.Mailbox().MBoxPath
	src := filepath.Join(box, mailbox.DIR_INBOX, msg.MID()+mailbox.Ext)
	if err := os.Rename(src, filepath.Join(box, mailbox.DIR_ARCHIVE, msg.MID()+mailbox.Ext)); err != nil {
		debug.Printf("Could not archive RMS list reply: %v", err)
	}
	return true
}

// writeRMSListCache must be called with rmsListMu held.
func (a *App) writeRMSListCache(status cmsapi.GatewayStatus) error {
	b, err := json.Marshal(status)
	if err != nil {
		return err
	}
	// Atomic replace, so neither a crash nor another Pat process can leave a damaged cache.
	path := a.rmsListPath()
	f, err := os.CreateTemp(filepath.Dir(path), ".rmslist-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err := errors.Join(err, f.Close(), os.Chmod(f.Name(), 0o644)); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (a *App) isConfigured(serviceCode string) bool {
	return containsFold(a.config.ServiceCodes, serviceCode)
}

func containsFold(list []string, str string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(s, str) })
}

var errOutdated = errors.New("the current list is newer")

// updateRMSListCache replaces the cached channels covered by a request for apiMode and serviceCodes.
//
// If asOf is set, errOutdated is returned if any of those channels was reported after that.
func (a *App) updateRMSListCache(fresh []cmsapi.Gateway, apiMode string, serviceCodes []string, asOf time.Time) error {
	matchMode := modeMatcher(apiMode)
	if matchMode == nil {
		return fmt.Errorf("unsupported mode %q", apiMode)
	}
	match := func(ch cmsapi.GatewayChannel) bool {
		return matchMode(ch.SupportedModes) && containsFold(serviceCodes, ch.ServiceCode)
	}
	a.rmsListMu.Lock()
	defer a.rmsListMu.Unlock()
	status, err := cmsapi.LocalGatewayStatus(a.rmsListPath(), a.isConfigured)
	if err != nil {
		return err
	}
	if !asOf.IsZero() && slices.ContainsFunc(status.Gateways, func(gw cmsapi.Gateway) bool {
		return gw.LastStatus.After(asOf) && slices.ContainsFunc(gw.Channels, match)
	}) {
		return errOutdated
	}
	status.Gateways = mergeGateways(status.Gateways, fresh, match)
	if strings.EqualFold(apiMode, "anyall") && !slices.ContainsFunc(a.config.ServiceCodes, func(c string) bool { return !containsFold(serviceCodes, c) }) {
		status.Embedded, status.Retried = false, time.Time{} // Everything was replaced
	}
	return a.writeRMSListCache(status)
}

// downloadModes returns the modes to download in order to update the given mode filter.
func (a *App) downloadModes(mode string) []string {
	// The vara filter also lists VARA FM, which the API's vara mode leaves out.
	if _, _, err := a.inquiryParams(mode); err != nil || mode == "vara" {
		return []string{"anyall"}
	}
	a.rmsListMu.Lock()
	b, err := os.ReadFile(a.rmsListPath())
	a.rmsListMu.Unlock()
	if err == nil && json.Unmarshal(b, new(cmsapi.GatewayStatus)) == nil {
		return withRobustPacket(mode)
	}
	// Without a readable cache there is nothing to merge with, so get all modes.
	if m, ok := experimentalModeMapping(mode); ok && !a.isConfigured(m.serviceCode) {
		return []string{"anyall", mode}
	}
	return []string{"anyall"}
}

// downloadRMSListMode updates a single mode (or anyall) in the RMS list cache from winlink.org.
func (a *App) downloadRMSListMode(ctx context.Context, mode string) error {
	apiMode, serviceCodes, err := a.inquiryParams(mode)
	if err != nil {
		return err
	}
	log.Printf("Downloading latest %s gateway status information...", mode)
	r, err := cmsapi.GetGatewayStatus(ctx, apiMode, 48, serviceCodes...)
	if err != nil {
		return err
	}
	defer r.Close()
	var status cmsapi.GatewayStatus
	if err := json.NewDecoder(r).Decode(&status); err != nil {
		return err
	}
	if status.Gateways == nil {
		return fmt.Errorf("no gateway list in reply from winlink.org")
	}
	return a.updateRMSListCache(status.Gateways, apiMode, serviceCodes, time.Time{})
}
