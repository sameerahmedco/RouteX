package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

type ipReading struct {
	Address string `json:"address,omitempty"`
	Error   string `json:"error,omitempty"`
}
type ipReport struct {
	IPv4 ipReading `json:"ipv4"`
	IPv6 ipReading `json:"ipv6"`
	Note string    `json:"note"`
}

func readIPResponse(r io.Reader, family int) (netip.Addr, error) {
	b, e := io.ReadAll(io.LimitReader(r, 129))
	if e != nil {
		return netip.Addr{}, e
	}
	if len(b) > 128 {
		return netip.Addr{}, fmt.Errorf("IP response too large")
	}
	a, e := netip.ParseAddr(strings.TrimSpace(string(b)))
	if e != nil || a.Is4In6() || a.Zone() != "" || !a.IsGlobalUnicast() || a.IsPrivate() || (family == 4 && !a.Is4()) || (family == 6 && !a.Is6()) {
		return netip.Addr{}, fmt.Errorf("Provider returned an invalid IPv%d address", family)
	}
	return a, nil
}

// Explicit user action only. Separate address-family connections, no configured HTTP proxy,
// no redirects, normal certificate validation, bounded response, no persistent logging.
func fetchPublicIP(ctx context.Context, family int) ipReading {
	endpoint, network := "https://api.ipify.org/", "tcp4"
	if family == 6 {
		endpoint, network = "https://api6.ipify.org/", "tcp6"
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{DisableKeepAlives: true, TLSHandshakeTimeout: 5 * time.Second, DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) { return d.DialContext(ctx, network, addr) }}
	defer tr.CloseIdleConnections()
	c := http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if e != nil {
		return ipReading{Error: e.Error()}
	}
	req.Header.Set("User-Agent", "RouteX-IP-Check/1")
	resp, e := c.Do(req)
	if e != nil {
		return ipReading{Error: fmt.Sprintf("IPv%d check unavailable: %v", family, e)}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ipReading{Error: fmt.Sprintf("IPv%d service returned HTTP %d", family, resp.StatusCode)}
	}
	a, e := readIPResponse(resp.Body, family)
	if e != nil {
		return ipReading{Error: e.Error()}
	}
	return ipReading{Address: a.String()}
}
func ipCheckDispatch() (int, json.RawMessage) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	r := ipReport{Note: "Observed public IPs via ipify, without an HTTP proxy. An unavailable IPv6 result is not proof of no leaks. No IP is stored."}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); r.IPv4 = fetchPublicIP(ctx, 4) }()
	go func() { defer wg.Done(); r.IPv6 = fetchPublicIP(ctx, 6) }()
	wg.Wait()
	return jsonReply(r)
}
