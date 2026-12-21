package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testManifest(t *testing.T, d deviceIdentity, region string) relayManifest {
	t.Helper()
	p, e := devicePublic(d)
	if e != nil {
		t.Fatal(e)
	}
	s, e := newDevice()
	if e != nil {
		t.Fatal(e)
	}
	sp, e := devicePublic(s)
	if e != nil {
		t.Fatal(e)
	}
	return relayManifest{1, region, "Test operator", p, sp, "8.8.4.4:51820", "10.77.0.2/32", "9.9.9.9", "8.8.8.8", "Test only; not game server"}
}
func TestRegionalInvitation(t *testing.T) {
	d, e := newDevice()
	if e != nil {
		t.Fatal(e)
	}
	m := testManifest(t, d, "riyadh")
	name, raw, e := manifestConfig(m, d)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.HasPrefix(name, "RouteX-riyadh-") || !strings.Contains(raw, "AllowedIPs = 0.0.0.0/0") || !strings.Contains(raw, d.Private) {
		t.Fatal("wrong generated config")
	}
	for _, mutate := range []func(*relayManifest){func(m *relayManifest) { m.ClientPublic = m.ServerPublic }, func(m *relayManifest) { m.Endpoint = "192.168.1.1:51820" }, func(m *relayManifest) { m.ProbeTarget = "8.8.4.4" }, func(m *relayManifest) { m.Region = "fake" }, func(m *relayManifest) { m.Address = "8.8.8.8/32" }, func(m *relayManifest) { m.DNS = "8.8.8.8\nPostUp = malware" }, func(m *relayManifest) { m.ProbeTarget = "203.0.113.1" }, func(m *relayManifest) { m.ServerPublic = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=" }} {
		v := m
		mutate(&v)
		if _, _, e = manifestConfig(v, d); e == nil {
			t.Fatalf("accepted bad manifest: %+v", v)
		}
	}
	dir := t.TempDir()
	gen := filepath.Join(t.TempDir(), "generated")
	for i, v := range []relayManifest{testManifest(t, d, "dubai"), m, m, testManifest(t, d, "jeddah")} {
		b, _ := json.Marshal(v)
		if e = os.WriteFile(filepath.Join(dir, string(rune('a'+i))+".relay.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e = os.WriteFile(filepath.Join(dir, "bad.relay.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	c, e := scanRegional(d, []string{dir}, gen)
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Relays) != 3 || c.Relays[0].Region != "riyadh" || c.Relays[1].Region != "jeddah" || len(c.Warnings) != 1 {
		t.Fatalf("wrong order/count: %+v", c)
	}
	b, _ := json.Marshal(c)
	if strings.Contains(string(b), d.Private) {
		t.Fatal("private key exposed")
	}
	c2, e := scanRegional(d, []string{dir}, gen)
	if e != nil || len(c2.Relays) != 3 || c.Relays[0].Config != c2.Relays[0].Config {
		t.Fatal("not stable")
	}
	if e = os.WriteFile(c.Relays[0].Config, []byte("altered"), 0600); e != nil {
		t.Fatal(e)
	}
	c3, e := scanRegional(d, []string{dir}, gen)
	if e != nil || len(c3.Relays) != 2 {
		t.Fatal("altered config not rejected")
	}
}
