package main

import (
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func freeFixture() string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(exampleConfig(), "203.0.113.4:51820", "8.8.4.4:51820"), "198.51.100.9/32", "0.0.0.0/0, ::/0"), "[Peer]", "DNS = 10.2.0.1\n[Peer]")
}
func TestFreeImportAndIntegrity(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	p := filepath.Join(t.TempDir(), "Proton-example.conf")
	raw := freeFixture()
	if e := os.WriteFile(p, []byte(raw), 0600); e != nil {
		t.Fatal(e)
	}
	c, e := importFree(p)
	if e != nil || len(c.Routes) != 1 || !c.Routes[0].IPv6 {
		t.Fatalf("%+v %v", c, e)
	}
	r := c.Routes[0]
	b, e := os.ReadFile(r.Config)
	if e != nil || string(b) != raw {
		t.Fatal("config not preserved")
	}
	data, _ := json.Marshal(c)
	if strings.Contains(string(data), "PrivateKey") || strings.Contains(string(data), ".conf") {
		t.Fatal("catalog exposed secrets or paths")
	}
	c, e = importFree(p)
	if e != nil || len(c.Routes) != 1 {
		t.Fatal("duplicate import")
	}
	candidates, e := freeCandidates(netip.MustParseAddr("1.1.1.1"))
	if e != nil || len(candidates) != 1 {
		t.Fatal("missing free candidate", e)
	}
	candidates, e = freeCandidates(netip.MustParseAddr("8.8.4.4"))
	if e != nil || len(candidates) != 0 {
		t.Fatal("endpoint equals target")
	}
	if e = os.WriteFile(r.Config, []byte(raw+"\n#changed"), 0600); e != nil {
		t.Fatal(e)
	}
	c, e = loadFreeCatalog()
	if e != nil || c.Routes[0].Error == "" {
		t.Fatal("tampering undetected")
	}
	c, e = forgetFree(r.ID)
	if e != nil || len(c.Routes) != 0 {
		t.Fatal(e)
	}
	if _, e = os.Stat(p); e != nil {
		t.Fatal("original removed")
	}
}
func TestFreeConfigValidation(t *testing.T) {
	raw := freeFixture()
	ip := netip.MustParseAddr("1.1.1.1")
	if _, e := freeValidate([]byte(raw), ip); e != nil {
		t.Fatal(e)
	}
	dual := strings.Replace(raw, "10.77.0.2/32", "10.77.0.2/32, fd00::2/128", 1)
	if _, e := freeValidate([]byte(dual), ip); e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{strings.ReplaceAll(raw, "8.8.4.4:51820", "10.0.0.1:51820"), strings.ReplaceAll(raw, "8.8.4.4:51820", "example.org:51820"), strings.ReplaceAll(raw, "[Peer]", "PostUp = unwanted.exe\n[Peer]"), strings.ReplaceAll(raw, "::/0", "2000::/3"), strings.ReplaceAll(raw, "::/0", "0.0.0.0/0")} {
		if _, e := freeValidate([]byte(v), ip); e == nil {
			t.Fatal("invalid config accepted")
		}
	}
}
func TestChooseFreeCandidates(t *testing.T) {
	r := []regionalRelay{{Region: "dubai", Config: "d"}, {Region: "riyadh", Config: "r"}, {Config: "a"}, {Config: "b"}, {Config: "extra"}}
	f := []regionalRelay{{Config: "f"}, {Config: "g"}, {Config: "h"}, {Config: "i"}}
	for _, mode := range []string{"", "free"} {
		v := chooseCandidates(r, f, nil, "riyadh", "1.1.1.1", mode)
		if len(v) != 4 || v[0].Config != "f" || v[3].Config != "i" {
			t.Fatal(mode, v)
		}
	}
	v := chooseCandidates(r, f, nil, "riyadh", "1.1.1.1", "all")
	if len(v) != 8 || v[0].Config != "r" || v[4].Config != "f" || v[7].Config != "i" {
		t.Fatal(v)
	}
	for _, mode := range []string{"direct", "invalid"} {
		if len(chooseCandidates(r, f, nil, "riyadh", "1.1.1.1", mode)) != 0 {
			t.Fatal(mode)
		}
	}
	if len(chooseCandidates(r, nil, nil, "riyadh", "1.1.1.1", "free")) != 0 {
		t.Fatal("free fallback included unclassified routes")
	}
	v = chooseCandidates([]regionalRelay{{Config: "f"}, {Config: "bad", Endpoint: "1.1.1.1:51820"}}, f, []regionalRelay{{Config: "saved"}}, "riyadh", "1.1.1.1", "all")
	if len(v) != 5 || v[1].Config != "saved" {
		t.Fatal("deduplication/target exclusion", v)
	}
}
func TestDefaultModeNoFreeConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	n := testEngine()
	for _, mode := range []string{"", "free", "direct"} {
		c, e := n.routeCandidates(Request{Mode: mode, Target: "1.1.1.1"}, netip.MustParseAddr("1.1.1.1"))
		if e != nil || len(c) != 0 {
			t.Fatal(mode, c, e)
		}
	}
	if _, e := n.routeCandidates(Request{Mode: "bad"}, netip.MustParseAddr("1.1.1.1")); e == nil {
		t.Fatal("bad mode accepted")
	}
	// An imported route is automatically considered even when Mode is omitted.
	p := filepath.Join(t.TempDir(), "free-provider.conf")
	if e := os.WriteFile(p, []byte(freeFixture()), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := importFree(p); e != nil {
		t.Fatal(e)
	}
	c, e := n.routeCandidates(Request{Target: "1.1.1.1"}, netip.MustParseAddr("1.1.1.1"))
	if e != nil || len(c) != 1 {
		t.Fatal(c, e)
	}
}
func TestFreeListIndependent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	n := testEngine()
	n.route.Lock()
	defer n.route.Unlock()
	code, b := n.dispatch(nativeRequest{1, "free/list", json.RawMessage(`{}`)})
	if code != 200 {
		t.Fatal(string(b))
	}
}
