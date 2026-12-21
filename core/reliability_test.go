package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestErrorAdvice(t *testing.T) {
	for _, v := range []struct {
		s    int
		m, c string
	}{{400, "Install the official WireGuard for Windows client first", "DEPENDENCY"}, {400, "x509 certificate expired", "TLS"}, {429, "busy", "BUSY"}, {500, "Read timed out", "TIMEOUT"}, {400, "Windows elevation failed", "PERMISSION"}, {400, "Recovery record retained", "RECOVERY"}, {400, "Saved data corrupted", "STORAGE"}, {404, "Unknown operation", "UNKNOWN_TOOL"}, {409, "This tunnel is not tracked by RouteX", "CONFLICT"}} {
		c, h := errorAdvice(v.s, v.m)
		if c != v.c || h == "" {
			t.Errorf("%q => %q: %s", v.m, c, h)
		}
	}
}
func TestPipeProtocolAndErrors(t *testing.T) {
	n := testEngine()
	s, b := safeDispatch(n, nativeRequest{1, "engine/info", json.RawMessage(`{}`)})
	if s != 200 || !strings.Contains(string(b), `"protocol":2`) {
		t.Fatal(s, string(b))
	}
	s, b = safeDispatch(n, nativeRequest{2, "unknown", json.RawMessage(`{}`)})
	if s != 404 || !strings.Contains(string(b), `"hint"`) {
		t.Fatal(s, string(b))
	}
	s, b = safeDispatch(&nativeEngine{}, nativeRequest{3, "unknown", json.RawMessage(`{}`)})
	if s != 500 || !strings.Contains(string(b), "Unexpected local engine error") {
		t.Fatal(s, string(b))
	}
}
func TestPipeBackpressureAndReservedCancel(t *testing.T) {
	n := testEngine()
	n.app.settingsMu.Lock()
	locked := true
	defer func() {
		if locked {
			n.app.settingsMu.Unlock()
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n.cancel = cancel
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	defer inW.Close()
	defer outR.Close()
	done := make(chan struct{})
	go func() { serveNative(n, bufio.NewScanner(inR), outW); outW.Close(); close(done) }()
	answers := make(chan nativeResponse, 20)
	go func() {
		d := json.NewDecoder(outR)
		for {
			var r nativeResponse
			if d.Decode(&r) != nil {
				return
			}
			answers <- r
		}
	}()
	for i := 1; i <= 9; i++ {
		fmt.Fprintf(inW, "{\"id\":%d,\"op\":\"profiles\",\"data\":{}}\n", i)
	}
	fmt.Fprintln(inW, `{"id":10,"op":"native/cancel","data":{}}`)
	gotBusy, gotCancel := false, false
	timer := time.After(3 * time.Second)
	for !gotBusy || !gotCancel {
		select {
		case a := <-answers:
			if a.ID == 9 && a.Status == 429 {
				gotBusy = true
			}
			if a.ID == 10 && a.Status == 200 {
				gotCancel = true
			}
		case <-timer:
			t.Fatal("cancel or busy response blocked")
		}
	}
	if ctx.Err() == nil {
		t.Fatal("cancellation not delivered")
	}
	n.app.settingsMu.Unlock()
	locked = false
	inW.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("workers did not exit")
	}
}
func TestStorageSizeAndCorruption(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	if e := writeState("test.json", map[string]string{"valid": "yes"}); e != nil {
		t.Fatal(e)
	}
	if e := writeState("test.json", strings.Repeat("x", 65537)); e == nil {
		t.Fatal("oversize saved")
	}
	var v map[string]string
	if ok, e := readState("test.json", &v); !ok || e != nil || v["valid"] != "yes" {
		t.Fatal(v, ok, e)
	}
	p, _ := statePath("test.json")
	if e := os.WriteFile(p, []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := readState("test.json", &v); e == nil || !strings.Contains(e.Error(), "test.json") {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, bytes.Repeat([]byte("x"), 65537), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := readState("test.json", &v); e == nil {
		t.Fatal("oversize read")
	}
}
func TestOnlyOwnedTunnelDisconnect(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	cfg := filepath.Join(t.TempDir(), "RouteX-Other.conf")
	b, _ := json.Marshal(Request{Config: cfg})
	s, d := testEngine().dispatch(nativeRequest{1, "relay/disconnect", b})
	if s != 409 || !strings.Contains(string(d), "not tracked") {
		t.Fatal(s, string(d))
	}
}
func TestProxyChangesRespectRouteLock(t *testing.T) {
	n := testEngine()
	n.route.Lock()
	defer n.route.Unlock()
	for _, op := range []string{"proxy/apply", "proxy/restore", "proxy/keep", "health/run"} {
		s, b := n.dispatch(nativeRequest{1, op, json.RawMessage(`{}`)})
		if s == 200 || !strings.Contains(string(b), "current route operation") {
			t.Fatal(op, s, string(b))
		}
	}
}
func TestDNSFailureAndPartialResults(t *testing.T) {
	v := dnsResult{}
	sampleDNS(&v, func(context.Context, string) (bool, error) { return false, errors.New("blocked") })
	if v.Replies != 0 || v.Median != -1 || !strings.Contains(v.Error, "blocked") {
		t.Fatal(v)
	}
	sampleDNS(&v, func(_ context.Context, h string) (bool, error) { return h != "example.net.", nil })
	if v.Replies != 2 || v.Median < 0 || !strings.Contains(v.Error, "no IPv4 records") {
		t.Fatal(v)
	}
}
func TestHealthReportFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	p, e := healthFile("OK - sample\r\nACTION - setup\r\n")
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(p)
	if e != nil || !strings.Contains(string(b), "ACTION") || filepath.Base(filepath.Dir(p)) != "Reports" {
		t.Fatal(p, e)
	}
}

// Exercise a real SOCKS5 TCP handshake against a local TLS origin, including
// proxy rejection. No external proxy, relay or website is required.
func TestSOCKS5VerifiedHTTPS(t *testing.T) {
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") }))
	defer origin.Close()
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	tlsCfg := &tls.Config{RootCAs: roots}
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				c.SetDeadline(time.Now().Add(5 * time.Second))
				h := make([]byte, 2)
				if _, e := io.ReadFull(c, h); e != nil || h[0] != 5 {
					return
				}
				methods := make([]byte, int(h[1]))
				if _, e := io.ReadFull(c, methods); e != nil {
					return
				}
				c.Write([]byte{5, 0})
				head := make([]byte, 4)
				if _, e := io.ReadFull(c, head); e != nil || head[1] != 1 {
					return
				}
				var host string
				switch head[3] {
				case 1:
					b := make([]byte, 4)
					if _, e := io.ReadFull(c, b); e != nil {
						return
					}
					host = net.IP(b).String()
				case 3:
					b := make([]byte, 1)
					if _, e := io.ReadFull(c, b); e != nil {
						return
					}
					name := make([]byte, int(b[0]))
					if _, e := io.ReadFull(c, name); e != nil {
						return
					}
					host = string(name)
				default:
					return
				}
				p := make([]byte, 2)
				if _, e := io.ReadFull(c, p); e != nil {
					return
				}
				up, e := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprint(binary.BigEndian.Uint16(p))), time.Second)
				if e != nil {
					c.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
					return
				}
				defer up.Close()
				c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				go func() { io.Copy(up, c); up.Close() }()
				io.Copy(c, up)
			}(c)
		}
	}()
	u, e := proxyURL("socks5://" + l.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, e := webCheckAt(ctx, u, origin.URL, tlsCfg)
	if e != nil || s.Code != 200 || s.TLS < 0 || s.TTFB < 0 {
		t.Fatal(s, e)
	}
	if _, e = webCheckAt(ctx, u, origin.URL, nil); e == nil {
		t.Fatal("accepted untrusted certificate via SOCKS5")
	}
}
