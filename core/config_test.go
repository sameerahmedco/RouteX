package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func exampleConfig() string {
	k := base64.StdEncoding.EncodeToString(make([]byte, 32))
	return "[Interface]\nPrivateKey = " + k + "\nAddress = 10.77.0.2/32\n[Peer]\nPublicKey = " + k + "\nEndpoint = 203.0.113.4:51820\nAllowedIPs = 198.51.100.9/32\nPersistentKeepalive = 25\n"
}
func TestConfigAccept(t *testing.T) {
	v, e := validateConfig(exampleConfig(), netip.MustParseAddr("198.51.100.9"))
	if e != nil || v != "203.0.113.4:51820" {
		t.Fatalf("%s %v", v, e)
	}
}
func TestConfigReject(t *testing.T) {
	target := netip.MustParseAddr("198.51.100.9")
	cases := []struct{ label, raw string }{{"default route", strings.ReplaceAll(exampleConfig(), "198.51.100.9/32", "0.0.0.0/0")}, {"wrong IP", strings.ReplaceAll(exampleConfig(), "198.51.100.9/32", "198.51.100.10/32")}, {"extra route", strings.ReplaceAll(exampleConfig(), "198.51.100.9/32", "198.51.100.9/32, 1.1.1.1/32")}, {"subnet", strings.ReplaceAll(exampleConfig(), "10.77.0.2/32", "10.77.0.2/24")}, {"script", strings.ReplaceAll(exampleConfig(), "[Peer]", "PostUp = malicious.exe\n[Peer]")}, {"DNS", strings.ReplaceAll(exampleConfig(), "[Peer]", "DNS = 1.1.1.1\n[Peer]")}, {"extra peer", exampleConfig() + "[Peer]\n"}, {"endpoint same as target", strings.ReplaceAll(exampleConfig(), "203.0.113.4:51820", "198.51.100.9:51820")}, {"invalid key", strings.ReplaceAll(exampleConfig(), base64.StdEncoding.EncodeToString(make([]byte, 32)), "bad")}}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			if _, e := validateConfig(c.raw, target); e == nil {
				t.Fatal("unsafe configuration accepted")
			}
		})
	}
}
func TestAPIAuth(t *testing.T) {
	a := &App{token: "secret", host: "127.0.0.1:8123"}
	for _, c := range []struct {
		label, host, origin, token, method string
		want                               int
	}{{"valid", a.host, "http://" + a.host, "secret", "POST", 200}, {"missing token", a.host, "", "", "POST", 403}, {"wrong host", "evil.invalid", "", "secret", "POST", 403}, {"wrong origin", a.host, "https://evil.invalid", "secret", "POST", 403}, {"GET denied", a.host, "", "secret", "GET", 405}} {
		t.Run(c.label, func(t *testing.T) {
			r := httptest.NewRequest(c.method, "http://"+c.host+"/api/resolve", strings.NewReader(`{"target":"1.1.1.1"}`))
			r.Header.Set("Authorization", "Bearer "+c.token)
			r.Header.Set("Origin", c.origin)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			a.handler(w, r)
			if w.Code != c.want {
				t.Fatalf("got %d want %d: %s", w.Code, c.want, w.Body.String())
			}
		})
	}
}
func TestIPv4(t *testing.T) {
	for _, v := range []string{"::1", "0.0.0.0", "224.0.0.1", "255.255.255.255", "not an IP"} {
		if _, e := ipv4(v); e == nil {
			t.Fatal("invalid IP accepted: " + v)
		}
	}
	if _, e := ipv4("198.51.100.9"); e != nil {
		t.Fatal(e)
	}
}

var _ = http.MethodPost

func TestFullTunnelConfig(t *testing.T) {
	target := netip.MustParseAddr("198.51.100.9")
	raw := strings.ReplaceAll(strings.ReplaceAll(exampleConfig(), "198.51.100.9/32", "0.0.0.0/0"), "[Peer]", "DNS = 1.1.1.1, 9.9.9.9\n[Peer]")
	if _, e := validateConfigMode(raw, target, "full"); e != nil {
		t.Fatal(e)
	}
	for _, c := range []string{strings.ReplaceAll(raw, "DNS = 1.1.1.1, 9.9.9.9\n", ""), strings.ReplaceAll(raw, "0.0.0.0/0", "0.0.0.0/1, 128.0.0.0/1"), strings.ReplaceAll(raw, "1.1.1.1, 9.9.9.9", "not-a-dns"), strings.ReplaceAll(raw, "[Peer]", "PostUp = anything\n[Peer]")} {
		if _, e := validateConfigMode(c, target, "full"); e == nil {
			t.Fatal("invalid full tunnel accepted")
		}
	}
	if _, e := validateConfigMode(raw, target, "split"); e == nil {
		t.Fatal("full route accepted in split mode")
	}
	if _, e := validateConfigMode(exampleConfig(), target, "full"); e == nil {
		t.Fatal("split route accepted in full mode")
	}
	if _, e := validateConfigMode(raw, target, "invalid"); e == nil {
		t.Fatal("unknown mode accepted")
	}
}
