package main

// Session-only proxy bridge. It never listens on a LAN address, never persists
// credentials, never decrypts HTTPS, and never falls back to a direct route.
import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Access to the active session and Windows settings is serialized by connectivityMu.
var activeProxySession *proxySession

type proxySession struct {
	listener  net.Listener
	server    *http.Server
	upstream  *url.URL
	transport *http.Transport
	slots     chan struct{}
	mu        sync.Mutex
	closed    bool
	tunnels   map[net.Conn]struct{}
}

func newProxySession(upstream *url.URL) (*proxySession, error) {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return nil, errors.New("Could not create the local proxy bridge; retry or check local firewall settings")
	}
	p := &proxySession{listener: l, upstream: upstream, slots: make(chan struct{}, 32), tunnels: make(map[net.Conn]struct{})}
	p.transport = &http.Transport{Proxy: http.ProxyURL(upstream), DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext, MaxConnsPerHost: 32, MaxIdleConns: 8, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: 20 * time.Second, TLSHandshakeTimeout: 10 * time.Second, DisableCompression: true}
	p.server = &http.Server{Handler: http.HandlerFunc(p.handle), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 2 * time.Minute, WriteTimeout: 2 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	go func() { _ = p.server.Serve(l) }()
	return p, nil
}
func (p *proxySession) address() string { return p.listener.Addr().String() }
func (p *proxySession) track(c net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		c.Close()
		return false
	}
	p.tunnels[c] = struct{}{}
	return true
}
func (p *proxySession) forget(c net.Conn) {
	p.mu.Lock()
	delete(p.tunnels, c)
	p.mu.Unlock()
	c.Close()
}
func (p *proxySession) stop() {
	p.mu.Lock()
	p.closed = true
	for c := range p.tunnels {
		c.Close()
	}
	p.mu.Unlock()
	p.listener.Close()
	p.server.Close()
	p.transport.CloseIdleConnections()
}
func stopProxySession() {
	if activeProxySession != nil {
		activeProxySession.stop()
		activeProxySession = nil
	}
}

func stripProxyHeaders(h http.Header) {
	for _, v := range h.Values("Connection") {
		for _, k := range strings.Split(v, ",") {
			h.Del(strings.TrimSpace(k))
		}
	}
	for _, k := range []string{"Connection", "Proxy-Connection", "Proxy-Authorization", "Proxy-Authenticate", "Keep-Alive", "Transfer-Encoding", "TE", "Trailer", "Upgrade"} {
		h.Del(k)
	}
}
func (p *proxySession) handle(w http.ResponseWriter, r *http.Request) {
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	default:
		http.Error(w, "RouteX proxy busy; retry shortly", 503)
		return
	}
	if r.Method == http.MethodConnect {
		p.connect(w, r)
		return
	}
	if r.URL.Scheme != "http" || r.URL.Host == "" || r.URL.User != nil || r.URL.Fragment != "" {
		http.Error(w, "RouteX expects HTTP proxy requests or HTTPS CONNECT", 400)
		return
	}
	// For ordinary HTTP, preserve the request target and never forward client-supplied proxy credentials.
	q := r.Clone(r.Context())
	q.RequestURI = ""
	q.Host = q.URL.Host
	stripProxyHeaders(q.Header)
	resp, e := p.transport.RoundTrip(q)
	if e != nil {
		http.Error(w, "Upstream proxy connection failed; check provider and credentials", 502)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == 407 {
		http.Error(w, "Upstream proxy authentication failed; reconnect in RouteX", 502)
		return
	}
	stripProxyHeaders(resp.Header)
	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
func (p *proxySession) connect(w http.ResponseWriter, r *http.Request) {
	host, port, e := net.SplitHostPort(r.Host)
	n, pe := strconv.Atoi(port)
	if e != nil || pe != nil || host == "" || len(host) > 253 || n < 1 || n > 65535 || strings.ContainsAny(host, "\r\n\t /@") {
		http.Error(w, "Invalid CONNECT destination", 400)
		return
	}
	if _, e := proxyURL("http://" + net.JoinHostPort(host, port)); e != nil {
		http.Error(w, "Invalid CONNECT destination", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	up, reader, e := dialSessionTunnel(ctx, p.upstream, host, n)
	if e != nil {
		http.Error(w, "Upstream proxy tunnel failed; check provider and credentials", 502)
		return
	}
	if !p.track(up) {
		return
	}
	defer p.forget(up)
	h, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "Proxy tunnel unavailable", 502)
		return
	}
	local, buf, e := h.Hijack()
	if e != nil {
		return
	}
	if !p.track(local) {
		return
	}
	defer p.forget(local)
	// A finite tunnel lifetime prevents abandoned clients from retaining resources.
	// Browsers may reconnect normally when a tunnel reaches this limit.
	deadline := time.Now().Add(30 * time.Minute)
	_ = local.SetDeadline(deadline)
	_ = up.SetDeadline(deadline)
	if _, e = buf.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); e != nil {
		return
	}
	if e = buf.Flush(); e != nil {
		return
	}
	done := make(chan struct{}, 1)
	go func() { _, _ = io.Copy(up, buf); _ = up.Close(); done <- struct{}{} }()
	_, _ = io.Copy(local, reader)
	_ = local.Close()
	_ = up.Close()
	<-done
}
func dialSessionTunnel(ctx context.Context, u *url.URL, host string, port int) (net.Conn, *bufio.Reader, error) {
	c, e := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", u.Host)
	if e != nil {
		return nil, nil, e
	}
	success := false
	defer func() {
		if !success {
			c.Close()
		}
	}()
	deadline := time.Now().Add(15 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = c.SetDeadline(deadline)
	b := bufio.NewReaderSize(c, 4096)
	switch u.Scheme {
	case "http":
		target := net.JoinHostPort(host, strconv.Itoa(port))
		auth := ""
		if u.User != nil {
			pass, _ := u.User.Password()
			auth = "Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(u.User.Username()+":"+pass)) + "\r\n"
		}
		if _, e = io.WriteString(c, "CONNECT "+target+" HTTP/1.1\r\nHost: "+target+"\r\n"+auth+"\r\n"); e != nil {
			return nil, nil, e
		}
		// Limit response headers while preserving already-buffered tunnel bytes.
		line, e := readProxyLine(b)
		if e != nil {
			return nil, nil, e
		}
		parts := strings.SplitN(line, " ", 3)
		if len(parts) < 2 || (parts[0] != "HTTP/1.0" && parts[0] != "HTTP/1.1") || parts[1] != "200" {
			return nil, nil, errors.New("upstream CONNECT refused")
		}
		size := len(line)
		for {
			line, e = readProxyLine(b)
			if e != nil {
				return nil, nil, e
			}
			size += len(line) + 2
			if size > 32768 {
				return nil, nil, errors.New("upstream headers too large")
			}
			if line == "" {
				break
			}
		}
	case "socks5":
		method := byte(0)
		if u.User != nil {
			method = 2
		}
		if _, e = c.Write([]byte{5, 1, method}); e != nil {
			return nil, nil, e
		}
		var reply [2]byte
		if _, e = io.ReadFull(b, reply[:]); e != nil || reply != [2]byte{5, method} {
			return nil, nil, errors.New("SOCKS5 authentication method refused")
		}
		if method == 2 {
			pw, _ := u.User.Password()
			un := u.User.Username()
			packet := append([]byte{1, byte(len(un))}, []byte(un)...)
			packet = append(packet, byte(len(pw)))
			packet = append(packet, []byte(pw)...)
			if _, e = c.Write(packet); e != nil {
				return nil, nil, e
			}
			if _, e = io.ReadFull(b, reply[:]); e != nil || reply != [2]byte{1, 0} {
				return nil, nil, errors.New("SOCKS5 authentication refused")
			}
		}
		packet := []byte{5, 1, 0}
		if ip := net.ParseIP(host); ip != nil {
			if v4 := ip.To4(); v4 != nil {
				packet = append(packet, 1)
				packet = append(packet, v4...)
			} else {
				packet = append(packet, 4)
				packet = append(packet, ip.To16()...)
			}
		} else {
			packet = append(packet, 3, byte(len(host)))
			packet = append(packet, []byte(host)...)
		}
		packet = binary.BigEndian.AppendUint16(packet, uint16(port))
		if _, e = c.Write(packet); e != nil {
			return nil, nil, e
		}
		var h [4]byte
		if _, e = io.ReadFull(b, h[:]); e != nil || h[0] != 5 || h[1] != 0 || h[2] != 0 {
			return nil, nil, errors.New("SOCKS5 CONNECT refused")
		}
		var count int
		switch h[3] {
		case 1:
			count = 4
		case 4:
			count = 16
		case 3:
			x, er := b.ReadByte()
			if er != nil {
				return nil, nil, er
			}
			count = int(x)
		default:
			return nil, nil, errors.New("Invalid SOCKS5 response")
		}
		if _, e = io.CopyN(io.Discard, b, int64(count+2)); e != nil {
			return nil, nil, e
		}
	default:
		return nil, nil, errors.New("Unsupported proxy type")
	}
	success = true
	return c, b, nil
}
func readProxyLine(b *bufio.Reader) (string, error) {
	v, e := b.ReadSlice('\n')
	if e != nil {
		return "", e
	}
	if len(v) < 2 || v[len(v)-2] != '\r' {
		return "", errors.New("Invalid upstream header")
	}
	return string(v[:len(v)-2]), nil
}

// Check the *actual local bridge* before altering Windows settings. Journal
// before modifying; attempt rollback on failure without destroying recovery data.
func applyProxySession(u *url.URL, verify func(*url.URL) error, query func() (proxySettings, error), set func(proxySettings) error) error {
	var previous proxyRecord
	if ok, e := readState(proxyRecovery, &previous); e != nil {
		return e
	} else if ok || activeProxySession != nil {
		return errors.New("Restore the existing RouteX proxy before connecting another")
	}
	before, e := query()
	if e != nil {
		return e
	}
	p, e := newProxySession(u)
	if e != nil {
		return e
	}
	committed := false
	defer func() {
		if !committed {
			p.stop()
		}
	}()
	local := &url.URL{Scheme: "http", Host: p.address()}
	if e = verify(local); e != nil {
		return errors.New("Authenticated proxy bridge could not verify HTTPS. Check provider, credentials, and network; Windows settings unchanged")
	}
	current, e := query()
	if e != nil || current != before {
		return errors.New("Windows proxy changed during testing. No change applied; retry")
	}
	safe := *u
	safe.User = nil
	r := proxyRecord{Before: before, Applied: proxySettings{Flags: 3, Server: p.address(), Bypass: "<local>"}, Session: true, Endpoint: safe.String()}
	if e = writeState(proxyRecovery, r); e != nil {
		return e
	}
	if e = set(r.Applied); e == nil {
		if cur, err := query(); err == nil && cur == r.Applied {
			activeProxySession = p
			committed = true
			return nil
		}
	}
	if err := restoreProxyWith(query, set); err != nil {
		return errors.New("Proxy activation failed and restoration needs attention. Open Settings > Restore proxy; recovery record retained")
	}
	return errors.New("Proxy activation could not be verified. Original settings restored")
}
func activateProxyDispatch(data json.RawMessage) (int, json.RawMessage) {
	var q authProxyRequest
	if e := json.Unmarshal(data, &q); e != nil {
		return nativeError(errors.New("Invalid authenticated proxy request"))
	}
	u, e := authenticatedProxy(q)
	if e != nil {
		return nativeError(e)
	}
	if e = applyProxySession(u, func(local *url.URL) error {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		_, err := webCheck(ctx, local)
		return err
	}, queryProxySettings, setProxySettings); e != nil {
		return nativeError(e)
	}
	v, e := proxySnapshot()
	if e != nil {
		return nativeError(e)
	}
	b, e := json.Marshal(v)
	if e != nil {
		return nativeError(fmt.Errorf("Could not encode proxy status"))
	}
	return 200, b
}
