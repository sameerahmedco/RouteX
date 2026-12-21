package main

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func testDNSAnswer(q []byte) []byte {
	b := append([]byte(nil), q...)
	b[2] = 0x81
	b[3] = 0x80
	b[7] = 1
	return append(b, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 192, 0, 2, 1)
}
func TestDNSWireAnswer(t *testing.T) {
	q := dnsQuestion("example.com.")
	good := testDNSAnswer(q)
	if e := validateDNSAnswer(good, "example.com."); e != nil {
		t.Fatal(e)
	}
	for _, v := range []struct {
		name   string
		modify func([]byte) []byte
	}{{"truncated", func(b []byte) []byte { return b[:len(b)-1] }}, {"wrong question", func(b []byte) []byte { b[13] = 'x'; return b }}, {"NXDOMAIN", func(b []byte) []byte { b[3] = 0x83; return b }}, {"not response", func(b []byte) []byte { b[2] = 1; return b }}, {"bad compression", func(b []byte) []byte { b[len(q)+1] = 255; return b }}, {"wrong answer type", func(b []byte) []byte { b[len(q)+3] = 28; return b }}, {"extra data", func(b []byte) []byte { return append(b, 0) }}, {"huge record count", func(b []byte) []byte { binary.BigEndian.PutUint16(b[6:8], 65535); return b }}} {
		t.Run(v.name, func(t *testing.T) {
			if e := validateDNSAnswer(v.modify(append([]byte(nil), good...)), "example.com."); e == nil {
				t.Fatal("bad reply accepted")
			}
		})
	}
}
func TestDoHHTTPS(t *testing.T) {
	for _, mode := range []string{"valid", "bad-media", "http-error", "oversize", "wrong-question", "tls-untrusted", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.Header.Get("Content-Type") != "application/dns-message" || r.Header.Get("Accept") != "application/dns-message" {
					t.Error("invalid request")
					w.WriteHeader(400)
					return
				}
				b, e := io.ReadAll(r.Body)
				if e != nil || string(b) != string(dnsQuestion("example.net.")) {
					t.Error("unexpected DNS query")
					return
				}
				if mode == "http-error" {
					w.WriteHeader(503)
					return
				}
				if mode == "bad-media" {
					w.Header().Set("Content-Type", "text/html")
				} else {
					w.Header().Set("Content-Type", "application/dns-message")
				}
				if mode == "oversize" {
					_, _ = w.Write(make([]byte, 65536))
					return
				}
				if mode == "wrong-question" {
					b = dnsQuestion("example.org.")
				}
				_, _ = w.Write(testDNSAnswer(b))
			}))
			defer srv.Close()
			c := srv.Client()
			if mode == "tls-untrusted" {
				c = http.DefaultClient
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "cancelled" {
				cancel()
			}
			ok, e := dohLookup(ctx, c, srv.URL, "example.net.")
			if mode == "valid" {
				if e != nil || !ok {
					t.Fatal(ok, e)
				}
			} else if e == nil || ok {
				t.Fatal("failure not reported", mode)
			}
		})
	}
}
func TestVPNPrivacyInspection(t *testing.T) {
	old := Relay{Name: "RouteX-owned", Config: filepath.Join(t.TempDir(), "RouteX-owned.conf"), Mode: "full", Target: "198.51.100.9", Endpoint: "203.0.113.4:51820", State: "running"}
	raw := strings.ReplaceAll(strings.ReplaceAll(exampleConfig(), "198.51.100.9/32", "0.0.0.0/0"), "[Peer]", "DNS = 1.1.1.1\n[Peer]")
	read := func(string) ([]byte, error) { return []byte(raw), nil }
	r, e := inspectVPNPrivacy(old, read)
	if e != nil || !r.Eligible || r.IPv6Configured {
		t.Fatal(r, e)
	}
	raw = strings.ReplaceAll(raw, "0.0.0.0/0", "0.0.0.0/0, ::/0")
	raw = strings.ReplaceAll(raw, "10.77.0.2/32", "10.77.0.2/32, fd00::2/128")
	r, e = inspectVPNPrivacy(old, read)
	if e != nil || !r.Eligible || !r.IPv6Configured {
		t.Fatal(r, e)
	}
	raw = strings.ReplaceAll(raw, "0.0.0.0/0, ::/0", "0.0.0.0/1, 128.0.0.0/1")
	r, e = inspectVPNPrivacy(old, read)
	if e != nil || r.Eligible {
		t.Fatal(r, e)
	}
	_, e = inspectVPNPrivacy(old, func(string) ([]byte, error) { return nil, errors.New("missing") })
	if e == nil {
		t.Fatal("missing config accepted")
	}
	old.State = "not installed"
	r, e = inspectVPNPrivacy(old, func(string) ([]byte, error) { t.Fatal("read on stopped tunnel"); return nil, nil })
	if e != nil || r.Eligible || r.State != "Needs attention" {
		t.Fatal(r, e)
	}
	r, e = inspectVPNPrivacy(Relay{}, read)
	if e != nil || r.Eligible {
		t.Fatal(r, e)
	}
	old.State = "running"
	old.Mode = "split"
	r, e = inspectVPNPrivacy(old, read)
	if e != nil || r.Eligible {
		t.Fatal(r, e)
	}
}
func TestSafeRecoveryPolicy(t *testing.T) {
	for _, mode := range []string{"", "safe", "same", "failover"} {
		for _, state := range []string{"running", "not installed", "stopped"} {
			want := (mode == "" || mode == "safe") && state == "running"
			if deferRunningRestart(mode, state) != want {
				t.Fatal(mode, state)
			}
		}
	}
}
func TestPrivacyRouteLock(t *testing.T) {
	n := nativeEngine{app: &App{}}
	n.route.Lock()
	defer n.route.Unlock()
	for _, op := range []string{"vpn/privacy", "dns/encrypted-test"} {
		code, _ := n.dispatch(nativeRequest{Op: op})
		if code != 429 {
			t.Fatal(op, code)
		}
	}
}
