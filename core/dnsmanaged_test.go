package main

import (
	"errors"
	"testing"
)

func TestBestDNSGuard(t *testing.T) {
	base := dnsResult{Address: "Windows", Median: 25, Replies: 3}
	fast := dnsResult{Address: "1.1.1.1", Median: 10, Replies: 3}
	partial := dnsResult{Address: "8.8.8.8", Median: 1, Replies: 2}
	if r, ok := bestDNS([]dnsResult{base, fast, partial}); !ok || r.Address != fast.Address {
		t.Fatal(r, ok)
	}
	fast.Median = 22
	if _, ok := bestDNS([]dnsResult{base, fast, partial}); ok {
		t.Fatal("small gain treated as certain")
	}
}
func TestManagedDNSApplyRestore(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	q, s, a, m := dnsQuery, dnsSet, dnsAdmin, dnsMeasure
	t.Cleanup(func() { dnsQuery, dnsSet, dnsAdmin, dnsMeasure = q, s, a, m })
	cur := dnsAdapter{Guid: "381b4222-f694-41f0-9685-ff5bb260df2e", Index: 7, DHCP: "192.168.0.1", Effective: "192.168.0.1"}
	dnsQuery = func(string) (dnsAdapter, error) { return cur, nil }
	dnsAdmin = func() bool { return true }
	dnsMeasure = func() []dnsResult {
		return []dnsResult{{Address: "Windows", Median: 50, Replies: 3}, {Address: "1.1.1.1", Median: 9, Replies: 3}}
	}
	partial := false
	calls := 0
	dnsSet = func(i int, p, s string) error {
		calls++
		if _, ok, e := loadDNSRecord(); e != nil || !ok {
			t.Fatal("journal missing before mutation")
		}
		if i != 7 {
			t.Fatal("wrong adapter")
		}
		if p == "" {
			cur.Static = ""
			cur.Effective = cur.DHCP
			return nil
		}
		cur.Static = p
		if partial {
			return errors.New("simulated add failure")
		}
		cur.Static = p + "," + s
		cur.Effective = cur.Static
		return nil
	}
	v, e := applyBestDNS()
	if e != nil || !v.Managed || calls != 1 {
		t.Fatal(v, e, calls)
	}
	if dnsRouteGuard() == nil {
		t.Fatal("VPN not guarded")
	}
	if e = restoreDNS(); e != nil || cur.Static != "" || calls != 2 || dnsRouteGuard() != nil {
		t.Fatal(e, cur, calls)
	}
	partial = true
	if _, e = applyBestDNS(); e == nil || cur.Static != "" || dnsRouteGuard() != nil {
		t.Fatal("failed partial write did not recover", cur, e)
	}
	partial = false
	if _, e = applyBestDNS(); e != nil {
		t.Fatal(e)
	}
	cur.Static = "8.8.8.8"
	prev := calls
	if e = restoreDNS(); e == nil || calls != prev || dnsRouteGuard() == nil {
		t.Fatal("external setting overwritten")
	}
}
func TestManagedDNSRejectStaticOrPermission(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	q, s, a := dnsQuery, dnsSet, dnsAdmin
	t.Cleanup(func() { dnsQuery, dnsSet, dnsAdmin = q, s, a })
	dnsAdmin = func() bool { return false }
	dnsSet = func(int, string, string) error { t.Fatal("unexpected mutation"); return nil }
	if _, e := applyBestDNS(); e == nil {
		t.Fatal("accepted without admin")
	}
	dnsAdmin = func() bool { return true }
	dnsQuery = func(string) (dnsAdapter, error) {
		return dnsAdapter{Guid: "381b4222-f694-41f0-9685-ff5bb260df2e", Index: 7, Static: "8.8.8.8"}, nil
	}
	if _, e := applyBestDNS(); e == nil {
		t.Fatal("accepted static configuration")
	}
	dnsQuery = func(string) (dnsAdapter, error) {
		return dnsAdapter{Guid: "381b4222-f694-41f0-9685-ff5bb260df2e", Index: 7, DHCP: "192.168.0.1", Effective: "8.8.8.8"}, nil
	}
	if _, e := applyBestDNS(); e == nil {
		t.Fatal("accepted policy mismatch")
	}
}
