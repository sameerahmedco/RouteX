package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const rssJournal = "rss-recovery.json"

type rssAdapter struct {
	GUID      string `json:"guid"`
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	Supported bool   `json:"supported"`
}
type rssRecord struct {
	GUID    string `json:"guid"`
	Version int    `json:"version"`
}
type rssReply struct {
	rssAdapter
	Managed bool   `json:"managed"`
	Admin   bool   `json:"admin"`
	Message string `json:"message"`
}

var rssQuery = readRSSAdapter
var rssSet = writeRSSAdapter
var rssAdmin = dnsAdministrator

func loadRSS() (rssRecord, bool, error) {
	var r rssRecord
	ok, e := readState(rssJournal, &r)
	if e == nil && ok && (!validGUID(r.GUID) || r.Version != 1) {
		e = errors.New("Invalid adapter recovery record; back up RouteX settings before repairing")
	}
	return r, ok, e
}
func rssStatus() (rssReply, error) {
	r, ok, e := loadRSS()
	if e != nil {
		return rssReply{}, e
	}
	v := rssReply{Managed: ok, Admin: rssAdmin()}
	if ok {
		v.GUID = r.GUID
	}
	a, e := rssQuery(v.GUID)
	// A missing/unsupported adapter is a local capability limitation, not a global engine fault.
	if e != nil {
		v.Message = e.Error()
		return v, nil
	}
	if !validGUID(a.GUID) || ok && !strings.EqualFold(r.GUID, a.GUID) {
		v.Message = "Adapter identity could not be verified"
		return v, nil
	}
	v.rssAdapter = a
	switch {
	case ok:
		v.Message = "Original RSS setting saved. Restore it when needed; a driver restart may be required."
	case !a.Supported:
		v.Message = "This network adapter does not report supported RSS settings."
	case a.Enabled:
		v.Message = "RSS is already enabled. No change recommended."
	case !v.Admin:
		v.Message = "RSS is disabled. Restart RouteX as administrator to make a reversible change."
	default:
		v.Message = "RSS is disabled on a compatible adapter. Consider enabling for receive-heavy traffic; no FPS or ping gain is guaranteed."
	}
	return v, nil
}
func applyRSS(expected string) error {
	if !validGUID(expected) {
		return errors.New("Refresh adapter status before applying")
	}
	if _, ok, e := loadRSS(); e != nil {
		return e
	} else if ok {
		return errors.New("Restore the previous adapter setting first")
	}
	if !rssAdmin() {
		return errors.New("Adapter tuning requires administrator permission")
	}
	a, e := rssQuery("")
	if e != nil {
		return e
	}
	if !a.Supported || !strings.EqualFold(a.GUID, expected) || a.Enabled {
		return errors.New("Adapter or RSS status changed; refresh before applying")
	}
	if e = writeState(rssJournal, rssRecord{a.GUID, 1}); e != nil {
		return e
	}
	if e = rssSet(a.GUID, true); e != nil {
		return fmt.Errorf("RSS change not confirmed; original setting saved. Refresh and restore if needed: %w", e)
	}
	b, e := rssQuery(a.GUID)
	if e != nil || !b.Supported || !strings.EqualFold(b.GUID, a.GUID) || !b.Enabled {
		return errors.New("RSS configuration not verified; recovery record retained")
	}
	return nil
}
func restoreRSS() error {
	r, ok, e := loadRSS()
	if e != nil || !ok {
		return e
	}
	a, e := rssQuery(r.GUID)
	if e != nil {
		return e
	}
	if !a.Supported || !strings.EqualFold(a.GUID, r.GUID) {
		return errors.New("Original adapter unavailable; recovery record retained")
	}
	if !a.Enabled {
		return removeState(rssJournal)
	}
	if !rssAdmin() {
		return errors.New("RSS restoration requires administrator permission")
	}
	if e = rssSet(r.GUID, false); e != nil {
		return fmt.Errorf("RSS restoration not confirmed; record retained: %w", e)
	}
	a, e = rssQuery(r.GUID)
	if e != nil || !a.Supported || !strings.EqualFold(a.GUID, r.GUID) || a.Enabled {
		return errors.New("RSS restoration not verified; recovery record retained")
	}
	return removeState(rssJournal)
}
func (n *nativeEngine) rssDispatch(op string, data json.RawMessage) (int, json.RawMessage) {
	if !n.route.TryLock() {
		return 429, json.RawMessage(`{"error":"Another network operation is running; retry when it finishes"}`)
	}
	defer n.route.Unlock()
	if op == "adapter/rss-status" {
		v, e := rssStatus()
		if e != nil {
			return nativeError(e)
		}
		return jsonReply(v)
	}
	if op != "adapter/rss-enable" && op != "adapter/rss-restore" {
		return nativeError(errors.New("Unknown adapter operation"))
	}
	if owned, e := managedWarp(); e != nil || owned {
		return nativeError(errors.New("Restore RouteX WARP before adapter tuning"))
	}
	var relay Relay
	if e := n.req("relay/active", Request{}, &relay); e != nil || relay.Name != "" {
		return nativeError(errors.New("Disconnect RouteX VPN and resolve tunnel recovery before tuning"))
	}
	games, e := detectGames()
	if e != nil || games["valorant"] || games["cs2"] {
		return nativeError(errors.New("Close supported games before changing adapter settings"))
	}
	if op == "adapter/rss-enable" {
		var q struct {
			GUID string `json:"guid"`
		}
		if e = json.Unmarshal(data, &q); e == nil {
			e = applyRSS(q.GUID)
		}
	} else {
		e = restoreRSS()
	}
	if e != nil {
		return nativeError(e)
	}
	v, e := rssStatus()
	if e != nil {
		return nativeError(e)
	}
	if op == "adapter/rss-enable" {
		v.Message = "RSS configuration verified; no adapter restart requested. Windows or your driver may require a restart before it takes effect. Original setting saved."
	} else {
		v.Message = "Original RSS setting restored or already unchanged. Driver restart may be required."
	}
	return jsonReply(v)
}
