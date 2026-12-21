package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

const speedDownBytes int64 = 10_000_000
const speedUpBytes int64 = 2_000_000
const speedEndpoint = "https://speed.cloudflare.com"

type speedReading struct {
	Mbps  float64 `json:"mbps"`
	Bytes int64   `json:"bytes"`
	Error string  `json:"error,omitempty"`
}
type speedReport struct {
	Download  speedReading `json:"download"`
	Upload    speedReading `json:"upload"`
	At        string       `json:"at"`
	Note      string       `json:"note"`
	Cancelled bool         `json:"cancelled"`
}
type countedReader struct {
	r         io.Reader
	n         atomic.Int64
	firstRead func()
}

func (r *countedReader) Read(p []byte) (int, error) {
	n, e := r.r.Read(p)
	if n > 0 && r.n.Add(int64(n)) == int64(n) && r.firstRead != nil {
		r.firstRead()
	}
	return n, e
}

// Limited end-to-end transfer estimates, not a line-rate certification.
// The public HTTPS service receives only test traffic, not personal files.
func speedTransfer(ctx context.Context, c *http.Client, base string, upload bool, size int64) speedReading {
	return speedTransferObserved(ctx, c, base, upload, size, nil)
}

func speedTransferObserved(ctx context.Context, c *http.Client, base string, upload bool, size int64, firstRead func()) speedReading {
	r := speedReading{Mbps: -1}
	if size <= 0 || size > speedDownBytes {
		r.Error = "Invalid transfer size"
		return r
	}
	method, path := "GET", "/__down"
	var payload *countedReader
	var body io.Reader
	if upload {
		method, path = "POST", "/__up"
		payload = &countedReader{r: io.LimitReader(rand.Reader, size), firstRead: firstRead}
		body = payload
	}
	req, e := http.NewRequestWithContext(ctx, method, base+path+"?bytes="+strconv.FormatInt(size, 10), body)
	if e != nil {
		r.Error = e.Error()
		return r
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", "RouteX/SpeedCheck")
	if upload {
		req.ContentLength = size
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	start := time.Now()
	resp, e := c.Do(req)
	if payload != nil {
		r.Bytes = payload.n.Load()
	}
	if e != nil {
		r.Error = e.Error()
		return r
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		r.Error = fmt.Sprintf("Speed service returned HTTP %d; retry later or check provider access", resp.StatusCode)
		return r
	}
	limit := size + 1
	if upload {
		limit = 65537
	}
	n, e := io.Copy(io.Discard, io.LimitReader(resp.Body, limit))
	if !upload {
		r.Bytes = n
	}
	if e != nil {
		r.Error = e.Error()
		return r
	}
	if (upload && (n >= limit || r.Bytes != size)) || (!upload && n != size) {
		r.Error = "Incomplete or unexpected transfer size; no speed reported"
		return r
	}
	elapsed := time.Since(start).Seconds()
	if elapsed <= 0 {
		r.Error = "Invalid elapsed time"
		return r
	}
	r.Mbps = float64(size) * 8 / elapsed / 1e6
	return r
}
func runSpeed(ctx context.Context, c *http.Client, base string) speedReport {
	r := speedReport{Download: speedReading{Mbps: -1}, Upload: speedReading{Mbps: -1}, Note: "Approximate single HTTPS transfer rates to Cloudflare, not ISP line speed. Uses current OS network, no HTTP proxy. Up to 12 MB payload plus protocol overhead."}
	r.Download = speedTransfer(ctx, c, base, false, speedDownBytes)
	if ctx.Err() == nil {
		r.Upload = speedTransfer(ctx, c, base, true, speedUpBytes)
	} else {
		r.Upload.Error = "Upload not started: test cancelled or timed out"
	}
	r.Cancelled = ctx.Err() == context.Canceled
	r.At = time.Now().Format(time.RFC3339)
	return r
}
func (n *nativeEngine) speedDispatch() (int, json.RawMessage) {
	if !n.route.TryLock() {
		return nativeError(fmt.Errorf("Another routing operation is running; wait before testing speed"))
	}
	defer n.route.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 38*time.Second)
	n.auto.Lock()
	n.cancel = cancel
	n.auto.Unlock()
	defer func() { cancel(); n.auto.Lock(); n.cancel = nil; n.auto.Unlock() }()
	dial := net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{DialContext: dial.DialContext, TLSHandshakeTimeout: 5 * time.Second, DisableCompression: true, DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, Timeout: 18 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return jsonReply(runSpeed(ctx, c, speedEndpoint))
}
