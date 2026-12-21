package main

import (
	"errors"
	"strings"
	"testing"
)

func mockDoH(t *testing.T) (map[string]dohEntry, *int) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	read, write, policy, verify, system, adapter, admin := dohRead, dohWrite, dohPolicy, dohVerify, dohSystemLookup, dnsQuery, dnsAdmin
	t.Cleanup(func() {
		dohRead, dohWrite, dohPolicy, dohVerify, dohSystemLookup, dnsQuery, dnsAdmin = read, write, policy, verify, system, adapter, admin
	})
	entries := map[string]dohEntry{"1.1.1.1": {"1.1.1.1", "https://cloudflare-dns.com/dns-query", false, true}, "1.0.0.1": {"1.0.0.1", "https://cloudflare-dns.com/dns-query", true, true}}
	writes := 0
	dohRead = func(ip string) (dohEntry, error) {
		d, ok := entries[ip]
		if !ok {
			return d, errors.New("missing server")
		}
		return d, nil
	}
	dohWrite = func(d dohEntry) error {
		if _, ok, e := loadDohRecord(); e != nil || !ok {
			t.Fatal("missing recovery before write")
		}
		writes++
		entries[d.Address] = d
		return nil
	}
	dnsQuery = func(string) (dnsAdapter, error) {
		return dnsAdapter{Guid: "381b4222-f694-41f0-9685-ff5bb260df2e", Index: 7, DHCP: "1.1.1.1,1.0.0.1", Effective: "1.1.1.1,1.0.0.1"}, nil
	}
	dnsAdmin = func() bool { return true }
	dohPolicy = func() error { return nil }
	dohVerify = func(string) error { return nil }
	dohSystemLookup = func() error { return nil }
	return entries, &writes
}
func TestDohEnableAndRestore(t *testing.T) {
	entries, writes := mockDoH(t)
	first, second := entries["1.1.1.1"], entries["1.0.0.1"]
	count := 0
	dohVerify = func(string) error { count++; return nil }
	r, e := enableDoH()
	if e != nil || !r.Managed || *writes != 2 || count != 2 {
		t.Fatal(r, e, *writes, count)
	}
	if entries[first.Address] != strictDoh(first) || entries[second.Address] != strictDoh(second) {
		t.Fatal(entries)
	}
	if dnsRouteGuard() == nil || restoreDNS() == nil {
		t.Fatal("routing or DNS change not guarded")
	}
	if _, e = applyBestDNS(); e == nil {
		t.Fatal("DNS change allowed with encrypted DNS recovery")
	}
	if _, e = enableDoH(); e == nil {
		t.Fatal("overwrote journal")
	}
	if e = restoreDoH(); e != nil || *writes != 4 || entries[first.Address] != first || entries[second.Address] != second || dnsRouteGuard() != nil {
		t.Fatal(e, *writes, entries)
	}
}
func TestDohPartialMutationRollsBack(t *testing.T) {
	entries, writes := mockDoH(t)
	first, second := entries["1.1.1.1"], entries["1.0.0.1"]
	set := dohWrite
	dohWrite = func(d dohEntry) error {
		e := set(d)
		if d.Address == second.Address && d == strictDoh(second) {
			return errors.New("timeout after mutation")
		}
		return e
	}
	if _, e := enableDoH(); e == nil || !strings.Contains(e.Error(), "restored") {
		t.Fatal(e)
	}
	if entries[first.Address] != first || entries[second.Address] != second || *writes != 4 || dnsRouteGuard() != nil {
		t.Fatal(entries, *writes)
	}
}
func TestDohSystemLookupFailureRestores(t *testing.T) {
	entries, _ := mockDoH(t)
	first, second := entries["1.1.1.1"], entries["1.0.0.1"]
	dohSystemLookup = func() error { return errors.New("system resolver unavailable") }
	if _, e := enableDoH(); e == nil || entries[first.Address] != first || entries[second.Address] != second || dnsRouteGuard() != nil {
		t.Fatal(e, entries)
	}
}
func TestDohRestorePreservesExternalChange(t *testing.T) {
	entries, writes := mockDoH(t)
	if _, e := enableDoH(); e != nil {
		t.Fatal(e)
	}
	d := entries["1.0.0.1"]
	d.Auto = false
	d.Fallback = false
	entries[d.Address] = d
	if e := restoreDoH(); e == nil || *writes != 2 || dnsRouteGuard() == nil || entries[d.Address] != d {
		t.Fatal(e, *writes, entries)
	}
}
func TestDohRejectsPolicyUnsupportedAndUnreachable(t *testing.T) {
	for _, scenario := range []string{"admin", "policy", "provider", "template", "mixed", "secondary", "changed"} {
		t.Run(scenario, func(t *testing.T) {
			entries, writes := mockDoH(t)
			switch scenario {
			case "admin":
				dnsAdmin = func() bool { return false }
			case "policy":
				dohPolicy = func() error { return errors.New("managed DNS") }
			case "provider":
				dnsQuery = func(string) (dnsAdapter, error) {
					return dnsAdapter{Guid: "381b4222-f694-41f0-9685-ff5bb260df2e", Index: 7, DHCP: "192.168.1.1", Effective: "192.168.1.1"}, nil
				}
			case "template":
				d := entries["1.0.0.1"]
				d.Template = "https://other.example/dns-query"
				entries[d.Address] = d
			case "mixed":
				dnsQuery = func(string) (dnsAdapter, error) {
					return dnsAdapter{Guid: "381b4222-f694-41f0-9685-ff5bb260df2e", Index: 7, DHCP: "1.1.1.1,8.8.8.8", Effective: "1.1.1.1,8.8.8.8"}, nil
				}
				entries["8.8.8.8"] = dohEntry{"8.8.8.8", "https://dns.google/dns-query", false, false}
			case "secondary":
				dohVerify = func(ip string) error {
					if ip == "1.0.0.1" {
						return errors.New("unreachable")
					}
					return nil
				}
			case "changed":
				dohVerify = func(ip string) error { d := entries[ip]; d.Fallback = false; entries[ip] = d; return nil }
			}
			if _, e := enableDoH(); e == nil || *writes != 0 || dnsRouteGuard() != nil {
				t.Fatal(scenario, e, *writes)
			}
		})
	}
}
func TestDohAlreadyStrictNoJournal(t *testing.T) {
	entries, writes := mockDoH(t)
	for ip, d := range entries {
		entries[ip] = strictDoh(d)
	}
	r, e := enableDoH()
	if e != nil || r.Managed || *writes != 0 || dnsRouteGuard() != nil {
		t.Fatal(r, e, *writes)
	}
}
func TestDohRecoverySurvivesDeniedOrFailedRestore(t *testing.T) {
	entries, writes := mockDoH(t)
	if _, e := enableDoH(); e != nil {
		t.Fatal(e)
	}
	dnsAdmin = func() bool { return false }
	if e := restoreDoH(); e == nil || *writes != 2 || dnsRouteGuard() == nil {
		t.Fatal(e, *writes)
	}
	dnsAdmin = func() bool { return true }
	dohWrite = func(dohEntry) error { return errors.New("failed") }
	if e := restoreDoH(); e == nil || dnsRouteGuard() == nil {
		t.Fatal(e, entries)
	}
}
func TestDohRecordRejectsInvalidTemplate(t *testing.T) {
	_, writes := mockDoH(t)
	if e := writeState(dohJournal, dohRecord{Before: []dohEntry{{"1.1.1.1", "https://evil.example/dns-query", true, false}}}); e != nil {
		t.Fatal(e)
	}
	if e := restoreDoH(); e == nil || *writes != 0 || dnsRouteGuard() == nil {
		t.Fatal(e, *writes)
	}
}
func TestDohStatusAndContention(t *testing.T) {
	mockDoH(t)
	n := testEngine()
	n.route.Lock()
	code, _ := n.dohManagedDispatch("dns/encryption-status")
	n.route.Unlock()
	if code == 200 {
		t.Fatal("accepted overlapping route op")
	}
	code, b := n.dohManagedDispatch("dns/encryption-status")
	if code != 200 || !strings.Contains(string(b), `"managed":false`) {
		t.Fatal(code, string(b))
	}
	if _, e := enableDoH(); e != nil {
		t.Fatal(e)
	}
	code, b = n.dohManagedDispatch("dns/encryption-status")
	if code != 200 || !strings.Contains(string(b), `"managed":true`) {
		t.Fatal(code, string(b))
	}
}
