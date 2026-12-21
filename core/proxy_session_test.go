package main

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSessionProxyHTTPForward(t *testing.T) {
	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:secret"))
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != expected || r.URL.Host != "example.invalid" || r.Header.Get("X-Private-Hop") != "" {
			http.Error(w, "unexpected request", 407)
			return
		}
		w.Header().Set("Proxy-Authenticate", "Basic realm=upstream")
		w.Header().Set("Connection", "X-Hop")
		w.Header().Set("X-Hop", "must not pass")
		w.Write([]byte("through upstream"))
	}))
	defer upstream.Close()
	u, e := authenticatedProxy(authProxyRequest{upstream.URL, "alice", "secret"})
	if e != nil {
		t.Fatal(e)
	}
	s, e := newProxySession(u)
	if e != nil {
		t.Fatal(e)
	}
	defer s.stop()
	tr := &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: s.address()})}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, Timeout: 3 * time.Second}
	r, _ := http.NewRequest("GET", "http://example.invalid/path", nil)
	r.Header.Set("Proxy-Authorization", "malicious")
	r.Header.Set("Connection", "X-Private-Hop")
	r.Header.Set("X-Private-Hop", "secret")
	resp, e := c.Do(r)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(b) != "through upstream" || resp.Header.Get("Proxy-Authenticate") != "" || resp.Header.Get("X-Hop") != "" {
		t.Fatal(resp.Status, b, resp.Header)
	}
}
func TestProxySessionActivationJournal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	defer stopProxySession()
	before := proxySettings{Flags: 9, PAC: "https://example.org/proxy.pac"}
	cur := before
	sets := 0
	q := func() (proxySettings, error) { return cur, nil }
	set := func(v proxySettings) error { sets++; cur = v; return nil }
	u, e := authenticatedProxy(authProxyRequest{"http://example.org:8080", "test-user", "private-password"})
	if e != nil {
		t.Fatal(e)
	}
	fail := func(*url.URL) error { return errors.New("bad credential") }
	if e = applyProxySession(u, fail, q, set); e == nil || sets != 0 {
		t.Fatal("changed settings on failed verification", e)
	}
	verify := func(local *url.URL) error {
		if !strings.HasPrefix(local.Host, "127.0.0.1:") {
			return errors.New("not local")
		}
		return nil
	}
	if e = applyProxySession(u, verify, q, set); e != nil || sets != 1 || activeProxySession == nil {
		t.Fatal(e, sets)
	}
	path, e := statePath(proxyRecovery)
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(path)
	if e != nil || strings.Contains(string(b), "private-password") || strings.Contains(string(b), "test-user") {
		t.Fatal("credential leak", e)
	}
	var rec proxyRecord
	if ok, e := readState(proxyRecovery, &rec); !ok || e != nil || !rec.Session || rec.Endpoint != "http://example.org:8080" {
		t.Fatal(rec, e)
	}
	// Cannot replace or lose the saved configuration while active.
	if e = applyProxySession(u, verify, q, set); e == nil || sets != 1 {
		t.Fatal("overwrote live recovery", e)
	}
	saved := cur
	cur = proxySettings{Flags: 1}
	if e = restoreProxyWith(q, set); e == nil || sets != 1 {
		t.Fatal("overwrote externally changed settings", e)
	}
	cur = saved
	addr := activeProxySession.address()
	if e = restoreProxyWith(q, set); e != nil || cur != before {
		t.Fatal(e, cur)
	}
	stopProxySession()
	if c, e := net.DialTimeout("tcp", addr, 200*time.Millisecond); e == nil {
		c.Close()
		t.Fatal("listener still open")
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("journal remains", e)
	}
}
func TestProxySessionRollback(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	defer stopProxySession()
	before := proxySettings{Flags: 1}
	cur := before
	calls := 0
	get := func() (proxySettings, error) { return cur, nil }
	set := func(p proxySettings) error {
		calls++
		cur = p
		if calls == 1 {
			return errors.New("apply failed after write")
		}
		return nil
	}
	u, _ := authenticatedProxy(authProxyRequest{"http://example.org:8080", "user", "password"})
	if e := applyProxySession(u, func(*url.URL) error { return nil }, get, set); e == nil || calls != 2 || cur != before || activeProxySession != nil {
		t.Fatal("rollback failed", e, cur, calls)
	}
	var rec proxyRecord
	if ok, e := readState(proxyRecovery, &rec); ok || e != nil {
		t.Fatal(ok, e)
	}
}
func TestBridgeRefusesOriginFormAndBadConnect(t *testing.T) {
	u, _ := authenticatedProxy(authProxyRequest{"http://example.org:8080", "user", "password"})
	s, e := newProxySession(u)
	if e != nil {
		t.Fatal(e)
	}
	defer s.stop()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, "GET", "http://"+s.address()+"/", nil)
	resp, e := http.DefaultClient.Do(r)
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatal(resp.Status)
	}
}
