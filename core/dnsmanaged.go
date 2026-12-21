package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"slices"
	"strings"
)

// Narrow, opt-in IPv4 DNS optimization. Only DHCP-origin DNS on a single
// unambiguous physical default adapter is supported. Static/managed setups
// are not changed. The journal is written before the first mutation.
const dnsJournal = "dns-recovery.json"

type dnsAdapter struct {
	Guid      string `json:"guid"`
	Index     int    `json:"index"`
	Static    string `json:"static"`
	Name      string `json:"name"`
	DHCP      string `json:"dhcp"`
	Effective string `json:"effective"`
}
type dnsRecord struct {
	Guid      string `json:"guid"`
	Primary   string `json:"primary"`
	Secondary string `json:"secondary"`
}
type dnsManagedReply struct {
	Managed  bool   `json:"managed"`
	Message  string `json:"message"`
	Resolver string `json:"resolver"`
}

var dnsPairs = map[string]string{"1.1.1.1": "1.0.0.1", "8.8.8.8": "8.8.4.4", "9.9.9.9": "149.112.112.112"}

func bestDNS(rs []dnsResult) (dnsResult, bool) {
	if len(rs) < 2 {
		return dnsResult{}, false
	}
	base := rs[0]
	var best dnsResult
	found := false
	for _, r := range rs[1:] {
		if _, ok := dnsPairs[r.Address]; !ok || r.Replies != 3 || r.Median < 0 || math.IsNaN(r.Median) || math.IsInf(r.Median, 0) {
			continue
		}
		if !found || r.Median < best.Median {
			best = r
			found = true
		}
	}
	if !found {
		return best, false
	}
	// A small difference is noise; retain working system DNS unless a clear
	// measured benefit exists. If current DNS fails, allow a reliable candidate.
	if base.Replies == 3 && base.Median >= 0 && (base.Median-best.Median < 5 || best.Median > base.Median*.8) {
		return best, false
	}
	return best, true
}
func loadDNSRecord() (dnsRecord, bool, error) {
	var r dnsRecord
	ok, e := readState(dnsJournal, &r)
	if e != nil || !ok {
		return r, ok, e
	}
	if !validGUID(r.Guid) || dnsPairs[r.Primary] == "" || dnsPairs[r.Primary] != r.Secondary {
		return r, true, errors.New("Invalid DNS recovery record; review original DNS settings manually")
	}
	return r, true, nil
}
func normalizeDNS(s string) ([]string, error) {
	var out []string
	for _, v := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r' }) {
		a, e := netip.ParseAddr(v)
		if e != nil || !a.Is4() {
			return nil, errors.New("Unsupported IPv4 static DNS value")
		}
		out = append(out, a.String())
	}
	return out, nil
}
func dnsMatch(static string, r dnsRecord) (bool, error) {
	a, e := normalizeDNS(static)
	if e != nil {
		return false, e
	}
	return len(a) == 1 && a[0] == r.Primary || len(a) == 2 && a[0] == r.Primary && a[1] == r.Secondary, nil
}

var dnsQuery = readDNSAdapter
var dnsSet = writeDNSAdapter
var dnsAdmin = dnsAdministrator
var dnsMeasure = dnsCompare

func automaticDNS(a dnsAdapter) bool {
	dhcp, e := normalizeDNS(a.DHCP)
	effective, er := normalizeDNS(a.Effective)
	return strings.TrimSpace(a.Static) == "" && e == nil && er == nil && len(dhcp) > 0 && slices.Equal(dhcp, effective)
}
func dnsRouteGuard() error {
	if _, ok, e := loadDohRecord(); e != nil {
		return e
	} else if ok {
		return errors.New("Restore encrypted DNS in Internet > Privacy & IP before changing VPN routes")
	}
	_, ok, e := loadDNSRecord()
	if e != nil {
		return e
	}
	if ok {
		return errors.New("Restore automatic DNS in Internet > DNS comparison before changing VPN routes")
	}
	return nil
}
func restoreDNS() error {
	if _, ok, e := loadDohRecord(); e != nil {
		return e
	} else if ok {
		return errors.New("Restore encrypted DNS flags before restoring automatic IPv4 DNS")
	}
	r, ok, e := loadDNSRecord()
	if e != nil || !ok {
		return e
	}
	a, e := dnsQuery(r.Guid)
	if e != nil {
		return fmt.Errorf("DNS recovery required: %w", e)
	}
	if !strings.EqualFold(a.Guid, r.Guid) {
		return errors.New("DNS adapter identity changed; recovery record retained")
	}
	if strings.TrimSpace(a.Static) == "" {
		return removeState(dnsJournal)
	}
	same, e := dnsMatch(a.Static, r)
	if e != nil || !same {
		return errors.New("DNS changed outside RouteX; recovery record retained. Review Windows IPv4 DNS before restoring")
	}
	if !dnsAdmin() {
		return errors.New("DNS recovery requires administrator permission. Restart RouteX as administrator and restore DNS")
	}
	if e = dnsSet(a.Index, "", ""); e != nil {
		return fmt.Errorf("Restore DNS: %w", e)
	}
	a, e = dnsQuery(r.Guid)
	if e != nil || !strings.EqualFold(a.Guid, r.Guid) || strings.TrimSpace(a.Static) != "" {
		return errors.New("DNS restoration not verified; recovery record retained")
	}
	return removeState(dnsJournal)
}
func applyBestDNS() (dnsManagedReply, error) { return applyBestDNSContext(context.Background()) }
func applyBestDNSContext(ctx context.Context) (dnsManagedReply, error) {
	if err := ctx.Err(); err != nil {
		return dnsManagedReply{}, err
	}
	if _, ok, e := loadDohRecord(); e != nil {
		return dnsManagedReply{}, e
	} else if ok {
		return dnsManagedReply{}, errors.New("Restore encrypted DNS flags before changing IPv4 DNS")
	}
	if _, ok, e := loadDNSRecord(); e != nil || ok {
		if e != nil {
			return dnsManagedReply{}, e
		}
		return dnsManagedReply{}, errors.New("Restore the saved DNS setting before applying another")
	}
	if !dnsAdmin() {
		return dnsManagedReply{}, errors.New("DNS configuration requires administrator permission. Restart RouteX as administrator, then retry")
	}
	a, e := dnsQuery("")
	if e != nil {
		return dnsManagedReply{}, e
	}
	if !validGUID(a.Guid) || a.Index < 1 || !automaticDNS(a) {
		return dnsManagedReply{}, errors.New("Only automatic IPv4 DNS on a single physical network is supported; existing static settings were not changed")
	}
	best, ok := bestDNS(dnsMeasure())
	if err := ctx.Err(); err != nil {
		return dnsManagedReply{}, err
	}
	if !ok {
		return dnsManagedReply{Message: "No clearly better reliable DNS resolver measured. Original DNS retained."}, nil
	}
	// Recheck interface identity and original DNS after the network measurement.
	b, e := dnsQuery("")
	if e != nil || !strings.EqualFold(a.Guid, b.Guid) || a.Index != b.Index || !automaticDNS(b) || a.DHCP != b.DHCP {
		return dnsManagedReply{}, errors.New("Network or DNS changed during measurement; no settings modified")
	}
	if err := ctx.Err(); err != nil {
		return dnsManagedReply{}, err
	}
	r := dnsRecord{a.Guid, best.Address, dnsPairs[best.Address]}
	if e = writeState(dnsJournal, r); e != nil {
		return dnsManagedReply{}, e
	}
	if e = dnsSet(a.Index, r.Primary, r.Secondary); e != nil {
		rollback := restoreDNS()
		if rollback != nil {
			return dnsManagedReply{}, fmt.Errorf("DNS change failed: %v; %v", e, rollback)
		}
		return dnsManagedReply{}, fmt.Errorf("DNS change failed; previous automatic DNS restored: %w", e)
	}
	a, e = dnsQuery(r.Guid)
	if e != nil {
		return dnsManagedReply{}, fmt.Errorf("DNS recovery saved; cannot verify change: %w", e)
	}
	values, er := normalizeDNS(a.Static)
	effective, effErr := normalizeDNS(a.Effective)
	if er != nil || effErr != nil || !slices.Equal(values, []string{r.Primary, r.Secondary}) || !slices.Equal(effective, values) {
		if er = restoreDNS(); er != nil {
			return dnsManagedReply{}, fmt.Errorf("DNS change not verified; %w", er)
		}
		return dnsManagedReply{}, errors.New("DNS change not verified; original automatic DNS restored")
	}
	return dnsManagedReply{true, "IPv4 DNS changed and verified in adapter configuration. Restore original DNS when needed.", r.Primary + " / " + r.Secondary}, nil
}
func (n *nativeEngine) dnsManagedDispatch(op string) (int, json.RawMessage) {
	return n.dnsManagedDispatchContext(context.Background(), op)
}
func (n *nativeEngine) dnsManagedDispatchContext(ctx context.Context, op string) (int, json.RawMessage) {
	if !n.route.TryLock() {
		return 429, json.RawMessage(`{"error":"Another routing operation is running"}`)
	}
	defer n.route.Unlock()
	switch op {
	case "dns/status":
		r, ok, e := loadDNSRecord()
		if e != nil {
			return nativeError(e)
		}
		if ok {
			return jsonReply(dnsManagedReply{true, "DNS recovery saved. Restore automatic IPv4 DNS before switching networks or VPNs.", r.Primary + " / " + r.Secondary})
		}
		return jsonReply(dnsManagedReply{Message: "No RouteX-managed DNS setting"})
	case "dns/apply":
		if owned, e := managedWarp(); e != nil || owned {
			return nativeError(errors.New("Restore the RouteX WARP session before changing DNS"))
		}
		var relay Relay
		if e := n.req("relay/active", Request{}, &relay); e != nil || relay.Name != "" {
			return nativeError(errors.New("Disconnect RouteX VPN and resolve tunnel recovery before changing DNS"))
		}
		v, e := applyBestDNSContext(ctx)
		if e != nil {
			return nativeError(e)
		}
		return jsonReply(v)
	case "dns/restore":
		if e := restoreDNS(); e != nil {
			return nativeError(e)
		}
		return jsonReply(dnsManagedReply{Message: "Original automatic IPv4 DNS restored or already unchanged."})
	}
	return nativeError(errors.New("Unknown DNS operation"))
}
