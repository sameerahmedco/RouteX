package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSameVPNRecovery(t *testing.T) {
	old := Relay{Name: "owned", Config: "owned.conf", Mode: "full", Target: "1.1.1.1", State: "stopped"}
	var calls []string
	validate := func(r Relay) error {
		if r != old {
			t.Fatal(r)
		}
		calls = append(calls, "validate")
		return nil
	}
	change := func(start bool, arg string) error {
		if start {
			calls = append(calls, "start:"+arg)
		} else {
			calls = append(calls, "stop:"+arg)
		}
		return nil
	}
	wait := func(name, state string) (string, error) {
		calls = append(calls, "wait:"+name+":"+state)
		return state, nil
	}
	if e := restartTrackedRelay(old, validate, change, wait); e != nil || strings.Join(calls, ",") != "validate,stop:owned,wait:owned:not installed,start:owned.conf,wait:owned:running" {
		t.Fatal(e, calls)
	}
	calls = nil
	old.State = "not installed"
	if e := restartTrackedRelay(old, validate, change, wait); e != nil || strings.Join(calls, ",") != "validate,start:owned.conf,wait:owned:running" {
		t.Fatal(e, calls)
	}
	calls = nil
	if e := restartTrackedRelay(old, func(Relay) error { return errors.New("invalid config") }, change, wait); e == nil || len(calls) != 0 {
		t.Fatal("changed before validation", e, calls)
	}
	old.State = "stopping"
	if e := restartTrackedRelay(old, validate, change, wait); e == nil || len(calls) != 0 {
		t.Fatal("changed transitional service", e, calls)
	}
	old.State = "stopped"
	calls = nil
	if e := restartTrackedRelay(old, validate, func(start bool, arg string) error {
		if start {
			t.Fatal("started after failed stop")
		}
		return errors.New("denied")
	}, wait); e == nil || len(calls) != 1 {
		t.Fatal("bad failed stop", e, calls)
	}
	if e := restartTrackedRelay(Relay{}, validate, change, wait); e == nil {
		t.Fatal("accepted unknown relay")
	}
}
func TestAuthenticatedProxyAndRedaction(t *testing.T) {
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer origin.Close()
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	cfg := &tls.Config{RootCAs: roots}
	header := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:very-secret"))
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != header {
			w.Header().Set("Proxy-Authenticate", `Basic realm="test"`)
			http.Error(w, "Authentication required", 407)
			return
		}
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	q := authProxyRequest{Target: proxy.URL, Username: "alice", Password: "very-secret"}
	v, e := authProxyCheckAt(ctx, q, origin.URL, cfg)
	b, _ := json.Marshal(v)
	if e != nil || v.Code != 200 || v.Path != proxy.URL || strings.Contains(string(b), "very-secret") || strings.Contains(string(b), "alice") {
		t.Fatal("authenticated test failed or credentials leaked", e, string(b))
	}
	u, err := authenticatedProxy(q)
	if err != nil {
		t.Fatal(err)
	}
	session, err := newProxySession(u)
	if err != nil {
		t.Fatal(err)
	}
	defer session.stop()
	local := &url.URL{Scheme: "http", Host: session.address()}
	if !strings.HasPrefix(local.Host, "127.0.0.1:") {
		t.Fatal("not loopback")
	}
	if v, err := webCheckAt(ctx, local, origin.URL, cfg); err != nil || v.Code != 200 {
		t.Fatal("bridge HTTPS", v, err)
	}
	if _, err := webCheckAt(ctx, local, origin.URL, nil); err == nil {
		t.Fatal("bridge bypassed TLS verification")
	}
	session.stop()
	if _, err := webCheckAt(ctx, local, origin.URL, cfg); err == nil {
		t.Fatal("bridge still listening after stop")
	}
	q.Password = "bad-secret"
	_, e = authProxyCheckAt(ctx, q, origin.URL, cfg)
	if e == nil || strings.Contains(e.Error(), q.Password) || !strings.Contains(e.Error(), "authentication failed") {
		t.Fatal("wrong credential handling", e)
	}
	q.Password = "\n"
	if _, e = authenticatedProxy(q); e == nil {
		t.Fatal("accepted control characters")
	}
	q.Password = "ok"
	q.Target = "http://a:b@example.com:8080"
	if _, e = authenticatedProxy(q); e == nil {
		t.Fatal("accepted credentials in saved URL")
	}
}

func TestAuthenticatedSOCKS5(t *testing.T) {
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer origin.Close()
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	cfg := &tls.Config{RootCAs: roots}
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
				read := func(n int) []byte {
					b := make([]byte, n)
					if _, e := io.ReadFull(c, b); e != nil {
						return nil
					}
					return b
				}
				h := read(2)
				if h == nil || h[0] != 5 {
					return
				}
				m := read(int(h[1]))
				if m == nil {
					return
				}
				has := false
				for _, v := range m {
					if v == 2 {
						has = true
					}
				}
				if !has {
					c.Write([]byte{5, 255})
					return
				}
				c.Write([]byte{5, 2})
				a := read(2)
				if a == nil || a[0] != 1 {
					return
				}
				u := read(int(a[1]))
				p := read(1)
				if p == nil {
					return
				}
				pass := read(int(p[0]))
				if string(u) != "bob" || string(pass) != "test-secret" {
					c.Write([]byte{1, 1})
					return
				}
				c.Write([]byte{1, 0})
				r := read(4)
				if r == nil || r[0] != 5 || r[1] != 1 || r[3] != 1 {
					return
				}
				ip := read(4)
				port := read(2)
				if ip == nil || port == nil {
					return
				}
				up, e := net.DialTimeout("tcp", net.JoinHostPort(net.IP(ip).String(), strconv.Itoa(int(port[0])*256+int(port[1]))), time.Second)
				if e != nil {
					return
				}
				defer up.Close()
				c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				go func() { io.Copy(up, c); up.Close() }()
				io.Copy(c, up)
			}(c)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	q := authProxyRequest{Target: "socks5://" + l.Addr().String(), Username: "bob", Password: "test-secret"}
	v, e := authProxyCheckAt(ctx, q, origin.URL, cfg)
	if e != nil || v.Code != 200 || v.Path != q.Target {
		t.Fatal(e, v)
	}
	u, err := authenticatedProxy(q)
	if err != nil {
		t.Fatal(err)
	}
	session, err := newProxySession(u)
	if err != nil {
		t.Fatal(err)
	}
	defer session.stop()
	local := &url.URL{Scheme: "http", Host: session.address()}
	if v, err := webCheckAt(ctx, local, origin.URL, cfg); err != nil || v.Code != 200 {
		t.Fatal("SOCKS bridge HTTPS", v, err)
	}
	q.Password = "wrong-secret"
	_, e = authProxyCheckAt(ctx, q, origin.URL, cfg)
	if e == nil || strings.Contains(e.Error(), q.Password) {
		t.Fatal("wrong password accepted or leaked", e)
	}
}
