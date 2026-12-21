package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProxyValidation(t *testing.T) {
	for _, s := range []string{"http://example.org:8080", "socks5://127.0.0.1:1080", "http://[2001:db8::1]:3128"} {
		if _, e := proxyURL(s); e != nil {
			t.Fatal(s, e)
		}
	}
	for _, s := range []string{"https://x:443", "http://x", "http://x:0", "http://x:65536", "http://a:b@x:8080", "http://x:8080/pac", "http://x:8080?x", "http://x:8080#abc", "http://0.0.0.0:80", "http://224.0.0.1:80", "http://-x:80", "http://x:80\nfoo"} {
		if _, e := proxyURL(s); e == nil {
			t.Fatal("accepted", s)
		}
	}
}
func TestProxySavedCatalog(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	n := testEngine()
	for _, op := range []string{"proxy/save", "proxy/save", "proxy/status"} {
		code, _ := n.dispatch(nativeRequest{1, op, json.RawMessage(`{"target":"http://Example.org:8080"}`)})
		if code != 200 {
			t.Fatal(code)
		}
	}
	v, e := proxyProfiles()
	if e != nil || len(v) != 1 || v[0] != "http://example.org:8080" {
		t.Fatal(v, e)
	}
	code, _ := n.dispatch(nativeRequest{1, "proxy/forget", json.RawMessage(`{"target":"http://example.org:8080"}`)})
	v, e = proxyProfiles()
	if code != 200 || e != nil || len(v) != 0 {
		t.Fatal(code, v, e)
	}
}
func TestProxyRecovery(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	before := proxySettings{Flags: 9, PAC: "https://example.org/proxy.pac"}
	applied := proxySettings{Flags: 3, Server: "example.org:8080", Bypass: "<local>"}
	r := proxyRecord{Before: before, Applied: applied}
	if e := writeState(proxyRecovery, r); e != nil {
		t.Fatal(e)
	}
	cur := proxySettings{Flags: 1}
	sets := 0
	get := func() (proxySettings, error) { return cur, nil }
	set := func(v proxySettings) error { sets++; cur = v; return nil }
	if e := restoreProxyWith(get, set); e == nil || sets != 0 {
		t.Fatal("overwrote external settings")
	}
	cur = applied
	if e := restoreProxyWith(get, set); e != nil || sets != 1 || cur != before {
		t.Fatal(e, cur)
	}
	if ok, e := readState(proxyRecovery, &r); ok || e != nil {
		t.Fatal(ok, e)
	}
}
func TestVerifiedHTTPSAndCONNECT(t *testing.T) {
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer origin.Close()
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	config := &tls.Config{RootCAs: roots}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, e := webCheckAt(ctx, nil, origin.URL, nil); e == nil {
		t.Fatal("accepted untrusted TLS")
	}
	if s, e := webCheckAt(ctx, nil, origin.URL, config); e != nil || s.Code != 200 || s.TLS < 0 || s.TTFB < 0 {
		t.Fatal(s, e)
	}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" {
			http.Error(w, "CONNECT required", 400)
			return
		}
		up, e := net.DialTimeout("tcp", r.Host, time.Second)
		if e != nil {
			http.Error(w, "unavailable", 502)
			return
		}
		client, _, e := w.(http.Hijacker).Hijack()
		if e != nil {
			up.Close()
			return
		}
		client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		go func() { io.Copy(up, client); up.Close() }()
		io.Copy(client, up)
		client.Close()
	}))
	defer proxy.Close()
	u, e := proxyURL(proxy.URL)
	if e != nil {
		t.Fatal(e)
	}
	s, e := webCheckAt(ctx, u, origin.URL, config)
	if e != nil || s.Code != 200 || s.TTFB < 0 || s.Path != proxy.URL {
		t.Fatal(s, e)
	}
}
func TestUnknownFreeVPN(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	n := testEngine()
	code, _ := n.dispatch(nativeRequest{1, "free/connect", json.RawMessage(`{"name":"unknown","target":"1.1.1.1"}`)})
	if code == 200 {
		t.Fatal("accepted unavailable VPN")
	}
}
