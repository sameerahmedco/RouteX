package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type dohProvider struct{ name, host, ip string }

var dohProviders = []dohProvider{{"Cloudflare", "cloudflare-dns.com", "1.1.1.1"}, {"Google", "dns.google", "8.8.8.8"}, {"Quad9", "dns.quad9.net", "9.9.9.9"}}

// RFC 8484 POST: fixed example names only. ID 0; question IN A.
func dnsQuestion(name string) []byte {
	b := []byte{0, 0, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		b = append(b, byte(len(label)))
		b = append(b, label...)
	}
	return append(b, 0, 0, 1, 0, 1)
}

// Parse a compressed DNS name, rejecting loops, forward pointers, truncation
// and overlong names. next is the end of the name in the original field.
func dnsName(b []byte, off int) (string, int, error) {
	next, length := -1, 0
	labels := []string{}
	for steps := 0; steps < 128; steps++ {
		if off < 0 || off >= len(b) {
			break
		}
		n := int(b[off])
		off++
		if n == 0 {
			if next < 0 {
				next = off
			}
			return strings.ToLower(strings.Join(labels, ".")) + ".", next, nil
		}
		if n&0xc0 == 0xc0 {
			if off >= len(b) {
				break
			}
			to := (n&63)*256 + int(b[off])
			if to < 12 || to >= off-1 {
				break
			}
			if next < 0 {
				next = off + 1
			}
			off = to
			continue
		}
		if n > 63 || off+n > len(b) || length+n+1 > 254 {
			break
		}
		labels = append(labels, string(b[off:off+n]))
		length += n + 1
		off += n
	}
	return "", 0, errors.New("Malformed DNS name")
}

func validateDNSAnswer(b []byte, name string) error {
	if len(b) < 12 || len(b) > 65535 {
		return errors.New("Invalid DNS response length")
	}
	u := binary.BigEndian.Uint16
	flags := u(b[2:4])
	if u(b[:2]) != 0 || flags&0x8000 == 0 || flags&0x7800 != 0 || flags&0x0200 != 0 || flags&15 != 0 || u(b[4:6]) != 1 {
		return errors.New("Invalid, truncated, or unsuccessful DNS response")
	}
	q, off, e := dnsName(b, 12)
	if e != nil || q != strings.ToLower(name) || off+4 > len(b) || u(b[off:off+2]) != 1 || u(b[off+2:off+4]) != 1 {
		return errors.New("DNS response question mismatch")
	}
	off += 4
	a := int(u(b[6:8]))
	total := a + int(u(b[8:10])) + int(u(b[10:12]))
	if a == 0 || total > 512 {
		return errors.New("No usable DNS answers or excessive record count")
	}
	addresses := map[string]bool{}
	aliases := map[string]string{}
	for i := 0; i < total; i++ {
		owner, end, e := dnsName(b, off)
		if e != nil || end+10 > len(b) {
			return errors.New("Truncated DNS record")
		}
		typ, cl, n := u(b[end:end+2]), u(b[end+2:end+4]), int(u(b[end+8:end+10]))
		off = end + 10
		if off+n > len(b) {
			return errors.New("Truncated DNS record data")
		}
		if i < a && cl == 1 {
			switch typ {
			case 1:
				if n != 4 {
					return errors.New("Invalid IPv4 answer")
				}
				addresses[owner] = true
			case 5:
				v, end, e := dnsName(b, off)
				if e != nil || end != off+n {
					return errors.New("Invalid DNS alias")
				}
				aliases[owner] = v
			}
		}
		off += n
	}
	if off != len(b) {
		return errors.New("Unexpected DNS response data")
	}
	q = strings.ToLower(name)
	for i := 0; i < 16; i++ {
		if addresses[q] {
			return nil
		}
		v, ok := aliases[q]
		if !ok {
			break
		}
		q = v
	}
	return errors.New("No IPv4 answer for the requested name")
}

func dohLookup(ctx context.Context, c *http.Client, url, name string) (bool, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(dnsQuestion(name)))
	if e != nil {
		return false, e
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	req.Header.Set("User-Agent", "RouteX/EncryptedDNS")
	r, e := c.Do(req)
	if e != nil {
		return false, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return false, fmt.Errorf("DoH HTTP status %d", r.StatusCode)
	}
	typ, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || typ != "application/dns-message" {
		return false, errors.New("Unexpected DoH response type")
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 65536))
	if e != nil {
		return false, e
	}
	if e = validateDNSAnswer(b, name); e != nil {
		return false, e
	}
	return true, nil
}

// Use documented resolver bootstrap IPv4s and TLS hostname validation. No
// HTTP proxy, redirects, local DNS bootstrap, or insecure TLS bypass.
func compareEncryptedDNS() []dnsResult {
	out := make([]dnsResult, len(dohProviders))
	var wg sync.WaitGroup
	for i, p := range dohProviders {
		wg.Add(1)
		go func(i int, p dohProvider) {
			defer wg.Done()
			r := &out[i]
			r.Name = p.name
			r.Address = p.host
			measureDoH(p, r)
		}(i, p)
	}
	wg.Wait()
	return out
}

func measureDoH(p dohProvider, r *dnsResult) {
	d := net.Dialer{Timeout: 2 * time.Second}
	tr := &http.Transport{ForceAttemptHTTP2: true, TLSHandshakeTimeout: 2 * time.Second, MaxIdleConns: 1, MaxIdleConnsPerHost: 1, MaxResponseHeaderBytes: 32768, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != net.JoinHostPort(p.host, "443") {
			return nil, errors.New("Unexpected resolver endpoint")
		}
		return d.DialContext(ctx, "tcp4", net.JoinHostPort(p.ip, "443"))
	}}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, Timeout: 2500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	sampleDNS(r, func(ctx context.Context, name string) (bool, error) {
		return dohLookup(ctx, c, "https://"+p.host+"/dns-query", name)
	})
}
func verifyDoHEndpoint(address string) error {
	p, ok := knownDoH(address)
	if !ok {
		return errors.New("Unknown DoH endpoint")
	}
	r := dnsResult{Name: p.name, Address: p.ip}
	measureDoH(p, &r)
	if r.Replies != 3 {
		return fmt.Errorf("%d/3 encrypted queries succeeded: %s", r.Replies, r.Error)
	}
	return nil
}

func (n *nativeEngine) encryptedDNSDispatch() (int, json.RawMessage) {
	if !n.route.TryLock() {
		return 429, json.RawMessage(`{"error":"Wait for the current routing operation before testing encrypted DNS"}`)
	}
	defer n.route.Unlock()
	return jsonReply(compareEncryptedDNS())
}
