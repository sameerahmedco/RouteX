package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"
)

// This feature changes only the AutoUpgrade and fallback flags of existing,
// known Windows DoH server entries. It never installs a resolver or edits
// the template, adapter addresses, global DoH policy, firewall or NRPT.
const dohJournal = "doh-recovery.json"

type dohEntry struct {
	Address  string `json:"address"`
	Template string `json:"template"`
	Auto     bool   `json:"auto"`
	Fallback bool   `json:"fallback"`
}
type dohRecord struct {
	Before []dohEntry `json:"before"`
}
type dohManagedStatus struct {
	Managed bool   `json:"managed"`
	Message string `json:"message"`
}

func knownDoH(address string) (dohProvider, bool) {
	for _, p := range dohProviders {
		if address == p.ip || address == dnsPairs[p.ip] {
			p.ip = address
			return p, true
		}
	}
	return dohProvider{}, false
}
func validDohEntry(e dohEntry) bool {
	p, ok := knownDoH(e.Address)
	return ok && e.Template == "https://"+p.host+"/dns-query"
}
func strictDoh(e dohEntry) dohEntry { e.Auto = true; e.Fallback = false; return e }
func validDohList(entries []dohEntry) bool {
	if len(entries) < 1 || len(entries) > 2 {
		return false
	}
	var provider string
	seen := map[string]bool{}
	for _, e := range entries {
		p, _ := knownDoH(e.Address)
		if !validDohEntry(e) || seen[e.Address] || (provider != "" && provider != p.name) {
			return false
		}
		seen[e.Address] = true
		provider = p.name
	}
	return true
}
func loadDohRecord() (dohRecord, bool, error) {
	var r dohRecord
	ok, e := readState(dohJournal, &r)
	if e != nil || !ok {
		return r, ok, e
	}
	if !validDohList(r.Before) {
		return r, true, errors.New("Invalid encrypted DNS recovery record; preserve the record and review Windows DNS settings manually")
	}
	return r, true, nil
}

var dohRead = readWindowsDoH
var dohWrite = writeWindowsDoH
var dohPolicy = checkWindowsDoHPolicy
var dohVerify = verifyDoHEndpoint
var dohSystemLookup = func() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, e := net.DefaultResolver.LookupIPAddr(ctx, "example.net.")
	if e != nil || len(ips) == 0 {
		return errors.New("Windows/system resolver check failed after DNS encryption change")
	}
	return nil
}

func dohCurrentEntries() (dnsAdapter, []dohEntry, error) {
	a, e := dnsQuery("")
	if e != nil {
		return a, nil, e
	}
	addresses, e := normalizeDNS(a.Effective)
	if e != nil || len(addresses) < 1 || len(addresses) > 2 {
		return a, nil, errors.New("Use one supported IPv4 DNS provider on a single physical default adapter first")
	}
	if !validGUID(a.Guid) || a.Index < 1 {
		return a, nil, errors.New("Unable to verify default network adapter identity")
	}
	if _, e := normalizeDNS(a.Static); e != nil {
		return a, nil, e
	}
	// The effective resolver must match the adapter's local configuration.
	configured, e := normalizeDNS(a.Static)
	if strings.TrimSpace(a.Static) == "" {
		configured, e = normalizeDNS(a.DHCP)
	}
	if e != nil || !slices.Equal(addresses, configured) {
		return a, nil, errors.New("Effective DNS differs from adapter settings; managed or unusual DNS is not supported")
	}
	entries := make([]dohEntry, 0, len(addresses))
	for _, address := range addresses {
		if _, ok := knownDoH(address); !ok {
			return a, nil, errors.New("Current IPv4 DNS is not a supported public resolver. Use DNS comparison or Windows Network settings first")
		}
		entry, e := dohRead(address)
		if e != nil {
			return a, nil, e
		}
		if entry.Address != address {
			return a, nil, errors.New("Windows returned an unexpected DNS server")
		}
		entries = append(entries, entry)
	}
	if !validDohList(entries) {
		return a, nil, errors.New("Only one recognized provider with unchanged official DoH templates is supported")
	}
	return a, entries, nil
}
func restoreDoH() error {
	r, ok, e := loadDohRecord()
	if e != nil || !ok {
		return e
	}
	// Preflight all entries before restoring any; external edits must survive.
	current := make([]dohEntry, len(r.Before))
	for i, b := range r.Before {
		c, e := dohRead(b.Address)
		if e != nil {
			return fmt.Errorf("Encrypted DNS recovery required: %w", e)
		}
		if c != b && c != strictDoh(b) {
			return errors.New("Encrypted DNS settings changed outside RouteX; no settings overwritten. Recovery record retained")
		}
		current[i] = c
	}
	for i, b := range r.Before {
		if current[i] == b {
			continue
		}
		if !dnsAdmin() {
			return errors.New("Encrypted DNS restoration requires administrator permission. Recovery record retained")
		}
		// Verify again immediately before mutation.
		c, e := dohRead(b.Address)
		if e != nil || c != current[i] {
			return errors.New("Encrypted DNS changed during recovery; recovery record retained")
		}
		if e = dohWrite(b); e != nil {
			return fmt.Errorf("Encrypted DNS restoration failed; recovery record retained: %w", e)
		}
		c, e = dohRead(b.Address)
		if e != nil || c != b {
			return errors.New("Encrypted DNS restoration not verified; recovery record retained")
		}
	}
	for _, b := range r.Before {
		c, e := dohRead(b.Address)
		if e != nil || c != b {
			return errors.New("Encrypted DNS restoration not verified; recovery record retained")
		}
	}
	return removeState(dohJournal)
}
func enableDoH() (dohManagedStatus, error) {
	if _, ok, e := loadDohRecord(); e != nil || ok {
		if e != nil {
			return dohManagedStatus{}, e
		}
		return dohManagedStatus{}, errors.New("Restore the saved encrypted DNS settings before enabling again")
	}
	if !dnsAdmin() {
		return dohManagedStatus{}, errors.New("Encrypted DNS configuration requires administrator permission. Restart RouteX as administrator")
	}
	if e := dohPolicy(); e != nil {
		return dohManagedStatus{}, e
	}
	a, before, e := dohCurrentEntries()
	if e != nil {
		return dohManagedStatus{}, e
	}
	// Verify both addresses, including the secondary, with TLS and a valid answer.
	changed := false
	for _, b := range before {
		if e = dohVerify(b.Address); e != nil {
			return dohManagedStatus{}, fmt.Errorf("Encrypted DNS endpoint %s did not pass verification; no settings changed: %w", b.Address, e)
		}
		changed = changed || strictDoh(b) != b
	}
	if !changed {
		return dohManagedStatus{Message: "Current supported Windows DoH server entries already request encryption without plaintext fallback. No settings changed; this is not a leak test."}, nil
	}
	if e = dohPolicy(); e != nil {
		return dohManagedStatus{}, e
	}
	a2, b2, e := dohCurrentEntries()
	if e != nil || a.Guid != a2.Guid || a.Index != a2.Index || a.Effective != a2.Effective || !slices.Equal(before, b2) {
		return dohManagedStatus{}, errors.New("Network or DNS changed during verification; no settings modified")
	}
	if e = writeState(dohJournal, dohRecord{Before: before}); e != nil {
		return dohManagedStatus{}, e
	}
	fail := func(e error) (dohManagedStatus, error) {
		if re := restoreDoH(); re != nil {
			return dohManagedStatus{}, fmt.Errorf("%v; recovery required: %w", e, re)
		}
		return dohManagedStatus{}, fmt.Errorf("%v; original encryption settings restored", e)
	}
	for _, b := range before {
		c, e := dohRead(b.Address)
		if e != nil || c != b {
			return fail(errors.New("Encrypted DNS settings changed before application"))
		}
		target := strictDoh(b)
		if c == target {
			continue
		}
		if e = dohWrite(target); e != nil {
			return fail(e)
		}
		c, e = dohRead(b.Address)
		if e != nil || c != target {
			return fail(errors.New("Windows did not verify the requested encrypted DNS flags"))
		}
	}
	if e = dohSystemLookup(); e != nil {
		return fail(e)
	}
	a2, b2, e = dohCurrentEntries()
	if e != nil || a.Guid != a2.Guid || a.Index != a2.Index || a.Effective != a2.Effective || len(b2) != len(before) {
		return fail(errors.New("Network changed during encryption setup"))
	}
	for i, b := range before {
		if b2[i] != strictDoh(b) {
			return fail(errors.New("Encrypted DNS flags changed during verification"))
		}
	}
	return dohManagedStatus{true, "Windows DoH server flags verified (auto-upgrade on, plaintext fallback off). Original values saved. Not a system-wide leak or encryption guarantee."}, nil
}
func (n *nativeEngine) dohManagedDispatch(op string) (int, json.RawMessage) {
	if !n.route.TryLock() {
		return nativeError(errors.New("Another routing operation is running; retry encrypted DNS settings after it finishes"))
	}
	defer n.route.Unlock()
	switch op {
	case "dns/encryption-status":
		_, ok, e := loadDohRecord()
		if e != nil {
			return nativeError(e)
		}
		if ok {
			return jsonReply(dohManagedStatus{true, "Saved encrypted DNS recovery is present. Restore it before changing VPN or DNS addresses."})
		}
		return jsonReply(dohManagedStatus{Message: "No RouteX-managed encrypted DNS settings. Windows may already use encrypted DNS."})
	case "dns/encryption-enable":
		if owned, e := managedWarp(); e != nil || owned {
			return nativeError(errors.New("Restore the RouteX WARP session before changing encrypted DNS"))
		}
		var relay Relay
		if e := n.req("relay/active", Request{}, &relay); e != nil || relay.Name != "" {
			return nativeError(errors.New("Disconnect RouteX VPN and resolve tunnel recovery before changing encrypted DNS"))
		}
		v, e := enableDoH()
		if e != nil {
			return nativeError(e)
		}
		return jsonReply(v)
	case "dns/encryption-restore":
		if e := restoreDoH(); e != nil {
			return nativeError(e)
		}
		return jsonReply(dohManagedStatus{Message: "Original Windows DoH server flags restored or already unchanged."})
	}
	return nativeError(errors.New("Unknown encrypted DNS configuration operation"))
}
