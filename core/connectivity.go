package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const proxyLimit = 6
const proxyFile = "proxy-profiles.json"
const proxyRecovery = "proxy-recovery.json"

var connectivityMu sync.Mutex

type proxySettings struct {
	Flags  uint32 `json:"flags"`
	Server string `json:"server"`
	Bypass string `json:"bypass"`
	PAC    string `json:"pac"`
}
type proxyRecord struct {
	Before   proxySettings `json:"before"`
	Applied  proxySettings `json:"applied"`
	Session  bool          `json:"session,omitempty"`
	Endpoint string        `json:"endpoint,omitempty"`
}
type proxyStatus struct {
	Routes   []string `json:"routes"`
	Session  bool     `json:"session"`
	Known    bool     `json:"known"`
	Active   bool     `json:"active"`
	Recovery bool     `json:"recovery"`
	Server   string   `json:"server"`
	Detail   string   `json:"detail"`
}

// No embedded credentials, scripts, URLs with paths, or ambiguous endpoints.
func proxyURL(raw string) (*url.URL, error) {
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || u == nil || (u.Scheme != "http" && u.Scheme != "socks5") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.Opaque != "" || len(raw) > 240 {
		return nil, errors.New("Use http://host:port or socks5://host:port without credentials or paths")
	}
	h, p, e := net.SplitHostPort(u.Host)
	n, pe := strconv.Atoi(p)
	if e != nil || pe != nil || n < 1 || n > 65535 || h == "" {
		return nil, errors.New("Proxy requires a valid host and explicit port")
	}
	if a, e := netip.ParseAddr(h); e == nil {
		if a.IsUnspecified() || a.IsMulticast() || a.Zone() != "" {
			return nil, errors.New("Invalid proxy address")
		}
	} else {
		for _, label := range strings.Split(h, ".") {
			if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return nil, errors.New("Invalid proxy hostname")
			}
			for _, c := range label {
				if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
					return nil, errors.New("Invalid proxy hostname")
				}
			}
		}
	}
	return &url.URL{Scheme: u.Scheme, Host: net.JoinHostPort(strings.ToLower(h), strconv.Itoa(n))}, nil
}
func proxyProfiles() ([]string, error) {
	list := []string{}
	_, e := readState(proxyFile, &list)
	if e != nil {
		return nil, e
	}
	if len(list) > proxyLimit {
		return nil, errors.New("Invalid proxy catalog")
	}
	for _, s := range list {
		if _, e = proxyURL(s); e != nil {
			return nil, e
		}
	}
	return list, nil
}
func savedProxy(s string, list []string) bool {
	for _, v := range list {
		if s == v {
			return true
		}
	}
	return false
}
func proxySnapshot() (proxyStatus, error) {
	list, e := proxyProfiles()
	if e != nil {
		return proxyStatus{}, e
	}
	v := proxyStatus{Routes: list}
	var r proxyRecord
	v.Recovery, e = readState(proxyRecovery, &r)
	if e != nil {
		return v, e
	}
	v.Session = v.Recovery && r.Session
	p, e := queryProxySettings()
	if e != nil {
		v.Detail = "Windows proxy status unavailable: " + e.Error()
		return v, nil
	}
	v.Known = true
	v.Server = p.Server
	v.Active = v.Recovery && p == r.Applied
	if v.Session {
		v.Active = v.Active && activeProxySession != nil && activeProxySession.address() == r.Applied.Server
		if v.Active {
			v.Detail = "Authenticated proxy active for supported Windows apps. Restore to disconnect."
		} else {
			v.Detail = "Authenticated proxy session ended or Windows settings changed. Restore previous settings before reconnecting."
		}
		return v, nil
	}
	if v.Active {
		v.Detail = "RouteX HTTP proxy active in Windows user settings."
	} else if v.Recovery {
		v.Detail = "A previous RouteX proxy recovery record exists. Restore before applying another."
	} else if p.Flags&2 != 0 {
		v.Detail = "A Windows proxy is configured outside RouteX."
	} else {
		v.Detail = "No RouteX-managed proxy. Automatic settings may still apply."
	}
	return v, nil
}
func restoreManagedProxy() error {
	if e := restoreProxyWith(queryProxySettings, setProxySettings); e != nil {
		return e
	}
	stopProxySession()
	return nil
}
func restoreProxyWith(query func() (proxySettings, error), set func(proxySettings) error) error {
	var r proxyRecord
	ok, e := readState(proxyRecovery, &r)
	if e != nil || !ok {
		return e
	}
	cur, e := query()
	if e != nil {
		return e
	}
	if cur == r.Before {
		return removeState(proxyRecovery)
	}
	if cur != r.Applied {
		return errors.New("Windows proxy settings changed outside RouteX. Review Windows Proxy settings; RouteX will not overwrite them")
	}
	if e = set(r.Before); e != nil {
		return e
	}
	cur, e = query()
	if e != nil {
		return e
	}
	if cur != r.Before {
		return errors.New("Windows proxy restoration could not be verified; recovery record retained")
	}
	return removeState(proxyRecovery)
}

// Measure a small HTTPS request, not a speed test. Direct means no HTTP proxy;
// it may still traverse a system VPN. No redirects, cookies, or TLS bypass.
type webSample struct {
	DNS   float64 `json:"dns"`
	TCP   float64 `json:"tcp"`
	TLS   float64 `json:"tls"`
	TTFB  float64 `json:"ttfb"`
	Total float64 `json:"total"`
	Code  int     `json:"code"`
	Path  string  `json:"path"`
}

func webCheck(ctx context.Context, proxy *url.URL) (webSample, error) {
	return webCheckAt(ctx, proxy, "https://example.com/", nil)
}
func webCheckAt(ctx context.Context, proxy *url.URL, destination string, config *tls.Config) (webSample, error) {
	r := webSample{DNS: -1, TCP: -1, TLS: -1, TTFB: -1, Path: "Current network (no HTTP proxy)"}
	if proxy != nil {
		safe := *proxy
		safe.User = nil
		r.Path = safe.String()
	}
	tr := &http.Transport{TLSClientConfig: config, DisableKeepAlives: true, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 7 * time.Second, DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext}
	if proxy != nil {
		tr.Proxy = http.ProxyURL(proxy)
	}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "GET", destination, nil)
	if e != nil {
		return r, e
	}
	req.Header.Set("User-Agent", "RouteX-Connectivity-Check/1")
	start := time.Now()
	var mu sync.Mutex
	var dns, tcp, tlsStart time.Time
	ms := func(t time.Time) float64 { return float64(time.Since(t)) / float64(time.Millisecond) }
	trace := &httptrace.ClientTrace{DNSStart: func(httptrace.DNSStartInfo) { mu.Lock(); defer mu.Unlock(); dns = time.Now() }, DNSDone: func(i httptrace.DNSDoneInfo) {
		mu.Lock()
		defer mu.Unlock()
		if i.Err == nil && !dns.IsZero() {
			r.DNS = ms(dns)
		}
	}, ConnectStart: func(string, string) { mu.Lock(); defer mu.Unlock(); tcp = time.Now() }, ConnectDone: func(_, _ string, e error) {
		mu.Lock()
		defer mu.Unlock()
		if e == nil && !tcp.IsZero() {
			r.TCP = ms(tcp)
		}
	}, TLSHandshakeStart: func() { mu.Lock(); defer mu.Unlock(); tlsStart = time.Now() }, TLSHandshakeDone: func(_ tls.ConnectionState, e error) {
		mu.Lock()
		defer mu.Unlock()
		if e == nil && !tlsStart.IsZero() {
			r.TLS = ms(tlsStart)
		}
	}, GotFirstResponseByte: func() { mu.Lock(); defer mu.Unlock(); r.TTFB = ms(start) }}
	resp, e := c.Do(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	if e != nil {
		return webSample{}, fmt.Errorf("HTTPS connection test failed: %w", e)
	}
	resp.Body.Close()
	mu.Lock()
	defer mu.Unlock()
	r.Total = ms(start)
	r.Code = resp.StatusCode
	if r.Code < 200 || r.Code >= 400 {
		return webSample{}, fmt.Errorf("HTTPS test returned HTTP %d", r.Code)
	}
	return r, nil
}

// Credentials are used only for this explicit test. Never put them in profiles,
// response paths, error messages, or Windows proxy settings.
type authProxyRequest struct {
	Target   string `json:"target"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func authenticatedProxy(q authProxyRequest) (*url.URL, error) {
	u, e := proxyURL(q.Target)
	if e != nil {
		return nil, e
	}
	if len(q.Username) == 0 || len(q.Username) > 255 || len(q.Password) == 0 || len(q.Password) > 255 || strings.Contains(q.Username, ":") {
		return nil, errors.New("Enter a username and password of 1 to 255 UTF-8 bytes; usernames cannot contain a colon")
	}
	for _, v := range q.Username + q.Password {
		if v < 32 || v == 127 {
			return nil, errors.New("Proxy credentials cannot contain control characters")
		}
	}
	u.User = url.UserPassword(q.Username, q.Password)
	return u, nil
}
func authProxyCheckAt(ctx context.Context, q authProxyRequest, destination string, cfg *tls.Config) (webSample, error) {
	u, e := authenticatedProxy(q)
	if e != nil {
		return webSample{}, e
	}
	v, e := webCheckAt(ctx, u, destination, cfg)
	if e == nil {
		return v, nil
	}
	// Transport errors may contain credential-bearing URLs. Do not expose raw details.
	m := strings.ToLower(e.Error())
	switch {
	case strings.Contains(m, "407") || strings.Contains(m, "auth") || strings.Contains(m, "credentials"):
		return webSample{}, errors.New("Proxy authentication failed; check the username, password and provider-supported authentication method")
	case strings.Contains(m, "certificate") || strings.Contains(m, "x509") || strings.Contains(m, "tls"):
		return webSample{}, errors.New("Proxy HTTPS test failed certificate or TLS verification; credentials not saved")
	case strings.Contains(m, "timeout") || strings.Contains(m, "deadline"):
		return webSample{}, errors.New("Authenticated proxy test timed out; check the trusted endpoint and connection")
	default:
		return webSample{}, errors.New("Authenticated proxy connection failed; check the endpoint, credentials and provider access")
	}
}
func authProxyDispatch(data json.RawMessage) (int, json.RawMessage) {
	var q authProxyRequest
	if e := json.Unmarshal(data, &q); e != nil {
		return nativeError(errors.New("Invalid authenticated proxy request"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	v, e := authProxyCheckAt(ctx, q, "https://example.com/", nil)
	if e != nil {
		return nativeError(e)
	}
	b, e := json.Marshal(v)
	if e != nil {
		return nativeError(errors.New("Could not encode proxy test result"))
	}
	return 200, b
}

func connectivityDispatch(op string, data json.RawMessage) (int, json.RawMessage) {
	if op == "proxy/auth-test" {
		return authProxyDispatch(data)
	}
	if op != "browse/dns" && op != "proxy/test" && op != "browse/test" {
		connectivityMu.Lock()
		defer connectivityMu.Unlock()
	}
	var q Request
	if len(data) > 0 {
		if e := json.Unmarshal(data, &q); e != nil {
			return nativeError(e)
		}
	}
	out := func(v any) (int, json.RawMessage) {
		b, e := json.Marshal(v)
		if e != nil {
			return nativeError(e)
		}
		return 200, b
	}
	status := func() (int, json.RawMessage) {
		v, e := proxySnapshot()
		if e != nil {
			return nativeError(e)
		}
		return out(v)
	}
	switch op {
	case "browse/dns":
		return out(dnsCompare())
	case "proxy/status":
		return status()
	case "proxy/save", "proxy/forget":
		u, e := proxyURL(q.Target)
		if e != nil {
			return nativeError(e)
		}
		list, e := proxyProfiles()
		if e != nil {
			return nativeError(e)
		}
		if op == "proxy/save" {
			if !savedProxy(u.String(), list) {
				if len(list) >= proxyLimit {
					return nativeError(errors.New("Remove a saved proxy before adding more (limit six)"))
				}
				list = append(list, u.String())
			}
		} else {
			var r proxyRecord
			if ok, e := readState(proxyRecovery, &r); e != nil {
				return nativeError(e)
			} else if ok && r.Applied.Server == u.Host {
				return nativeError(errors.New("Restore Windows proxy settings before forgetting this endpoint"))
			}
			for i, s := range list {
				if s == u.String() {
					list = append(list[:i], list[i+1:]...)
					break
				}
			}
		}
		if e = writeState(proxyFile, list); e != nil {
			return nativeError(e)
		}
		return status()
	case "proxy/test", "browse/test":
		var u *url.URL
		var e error
		if op == "proxy/test" {
			u, e = proxyURL(q.Target)
			if e != nil {
				return nativeError(e)
			}
		}
		v, e := webCheck(context.Background(), u)
		if e != nil {
			return nativeError(e)
		}
		return out(v)
	case "proxy/auth-activate":
		return activateProxyDispatch(data)
	case "proxy/apply":
		u, e := proxyURL(q.Target)
		if e != nil {
			return nativeError(e)
		}
		if u.Scheme != "http" {
			return nativeError(errors.New("Saved SOCKS5 endpoints are diagnostic-only. For an authenticated SOCKS5 session, open Connect with credentials"))
		}
		list, e := proxyProfiles()
		if e != nil {
			return nativeError(e)
		}
		if !savedProxy(u.String(), list) {
			return nativeError(errors.New("Save the trusted proxy first"))
		}
		var old proxyRecord
		if ok, e := readState(proxyRecovery, &old); e != nil {
			return nativeError(e)
		} else if ok {
			return nativeError(errors.New("Restore the existing RouteX proxy first"))
		}
		if _, e = webCheck(context.Background(), u); e != nil {
			return nativeError(e)
		}
		before, e := queryProxySettings()
		if e != nil {
			return nativeError(e)
		}
		r := proxyRecord{Before: before, Applied: proxySettings{Flags: 3, Server: u.Host, Bypass: "<local>"}}
		if e = writeState(proxyRecovery, r); e != nil {
			return nativeError(e)
		}
		if e = setProxySettings(r.Applied); e != nil {
			return nativeError(fmt.Errorf("Proxy change failed; recovery record retained: %w", e))
		}
		cur, e := queryProxySettings()
		if e != nil || cur != r.Applied {
			return nativeError(errors.New("Proxy change could not be verified. Recovery record retained; review Windows settings"))
		}
		return status()
	case "proxy/keep":
		var record proxyRecord
		if ok, e := readState(proxyRecovery, &record); e != nil {
			return nativeError(e)
		} else if ok && record.Session {
			cur, e := queryProxySettings()
			if e != nil {
				return nativeError(e)
			}
			if strings.Contains(cur.Server, record.Applied.Server) {
				return nativeError(errors.New("Restore the previous proxy first; cannot keep an expiring local proxy"))
			}
			stopProxySession()
		}
		if e := removeState(proxyRecovery); e != nil {
			return nativeError(e)
		}
		return status()
	case "proxy/restore":
		if e := restoreManagedProxy(); e != nil {
			return nativeError(e)
		}
		return status()
	default:
		return nativeError(errors.New("Unknown connectivity operation"))
	}
}
