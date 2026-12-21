package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http/httptest"
	"net/netip"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type nativeRequest struct {
	ID   int             `json:"id"`
	Op   string          `json:"op"`
	Data json.RawMessage `json:"data"`
}
type nativeResponse struct {
	ID     int             `json:"id"`
	Op     string          `json:"op"`
	Status int             `json:"status"`
	Data   json.RawMessage `json:"data"`
}
type nativeEngine struct {
	app           *App
	history       networkHistory
	activity      activityJournal
	comparison    comparisonSession
	route         sync.Mutex
	auto          sync.Mutex
	backup        []regionalRelay
	target        string
	cancel        context.CancelFunc
	failures      int
	lastReconnect time.Time
	smartGate     sync.RWMutex
	smartMu       sync.Mutex
	smart         smartReport
	smartCancel   context.CancelFunc
}

func nativeError(e error) (int, json.RawMessage) {
	b, _ := json.Marshal(map[string]string{"error": e.Error()})
	return 400, b
}
func (n *nativeEngine) call(op string, data json.RawMessage) (int, json.RawMessage) {
	// Invoke the existing validated operation dispatcher in memory. No socket, listener, browser, HTML or web renderer.
	if len(data) == 0 {
		data = []byte(`{}`)
	}
	r := httptest.NewRequest("POST", "http://native-pipe/api/"+op, bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer private-pipe")
	w := httptest.NewRecorder()
	n.app.handler(w, r)
	return w.Code, append(json.RawMessage(nil), w.Body.Bytes()...)
}
func (n *nativeEngine) req(op string, q any, out any) error {
	b, e := json.Marshal(q)
	if e != nil {
		return e
	}
	status, d := n.call(op, b)
	if status != 200 {
		var v map[string]string
		_ = json.Unmarshal(d, &v)
		if v["error"] == "" {
			return fmt.Errorf("%s failed (status %d); check Diagnostics", op, status)
		}
		return errors.New(v["error"])
	}
	if out != nil {
		return json.Unmarshal(d, out)
	}
	return nil
}

type routeStats struct {
	Name       string  `json:"name"`
	Config     string  `json:"config"`
	Loss       float64 `json:"loss"`
	Avg        float64 `json:"avg"`
	P95        float64 `json:"p95"`
	Jitter     float64 `json:"jitter"`
	Replies    int     `json:"replies"`
	Error      string  `json:"error,omitempty"`
	WebChecked bool    `json:"web_checked,omitempty"`
	WebOK      bool    `json:"web_ok,omitempty"`
	WebMS      float64 `json:"web_ms,omitempty"`
}

func measureRoute(ctx context.Context, ip netip.Addr, name, config string, count int, fn func(netip.Addr) (Probe, error), pause time.Duration) (routeStats, error) {
	r := routeStats{Name: name, Config: config}
	samples := []float64{}
	var sum, jitter, prev float64
	for i := 0; i < count; i++ {
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		p, e := fn(ip)
		if e != nil {
			return r, e
		}
		if !p.OK && p.Error != "" {
			r.Error = p.Error
		}
		if p.OK && !math.IsNaN(p.MS) && !math.IsInf(p.MS, 0) && p.MS >= 0 && p.MS <= 10000 {
			if len(samples) > 0 {
				d := p.MS - prev
				if d < 0 {
					d = -d
				}
				jitter += d
			}
			prev = p.MS
			sum += p.MS
			samples = append(samples, p.MS)
		}
		if pause > 0 {
			select {
			case <-ctx.Done():
				return r, ctx.Err()
			case <-time.After(pause):
			}
		}
	}
	r.Replies = len(samples)
	r.Loss = 100 * float64(count-r.Replies) / float64(count)
	if r.Replies > 0 {
		r.Avg = sum / float64(r.Replies)
		sort.Float64s(samples)
		r.P95 = samples[(95*r.Replies+99)/100-1]
		if r.Replies > 1 {
			r.Jitter = jitter / float64(r.Replies-1)
		}
	}
	return r, nil
}
func better(a, b routeStats) bool {
	if a.Loss != b.Loss {
		return a.Loss < b.Loss
	}
	if a.P95 != b.P95 {
		return a.P95 < b.P95
	}
	if a.Jitter != b.Jitter {
		return a.Jitter < b.Jitter
	}
	return a.Avg < b.Avg
}

// Five clean replies alone can hide a route which became much slower after reconnecting.
func routeRecheckOK(winner, check routeStats) bool {
	return validRouteQuality(winner) && validRouteQuality(check) && check.Replies == 5 && check.Loss == 0 && check.P95 <= winner.P95+math.Max(8, winner.P95*.20) && check.Avg <= winner.Avg+math.Max(8, winner.Avg*.20) && check.Jitter <= winner.Jitter+math.Max(5, winner.Jitter*.35)
}
func verifyRouteWeb(ctx context.Context, v *routeStats) {
	v.WebChecked = true
	checkCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	web, e := webCheck(checkCtx, nil)
	if e != nil {
		v.Error = fmt.Sprintf("HTTPS verification failed: %v", e)
		return
	}
	v.WebOK = true
	v.WebMS = web.Total
}
func (n *nativeEngine) disconnect() error {
	var old Relay
	if e := n.req("relay/active", Request{}, &old); e != nil {
		return e
	}
	if old.Name != "" {
		return n.req("relay/disconnect", Request{Config: old.Config, Mode: old.Mode}, nil)
	}
	return nil
}

// Free is the safe default for both the native UI and pipe clients. All
// includes the same free set plus a bounded set of other authorized routes.
const extraRouteLimit = 4

func selectionMode(mode string) (string, error) {
	switch mode {
	case "", "free":
		return "free", nil
	case "all", "regional", "direct":
		return mode, nil
	default:
		return "", errors.New("Unknown route selection mode")
	}
}

func chooseCandidates(regional, free, saved []regionalRelay, preferred, target, mode string) []regionalRelay {
	mode, err := selectionMode(mode)
	out := []regionalRelay{}
	if err != nil || mode == "direct" {
		return out
	}
	sort.SliceStable(regional, func(i, j int) bool { return regional[i].Region == preferred && regional[j].Region != preferred })
	seen := map[string]bool{}
	appendUntil := func(routes []regionalRelay, limit int) {
		for _, r := range routes {
			if len(out) >= limit {
				break
			}
			h, _, _ := net.SplitHostPort(r.Endpoint)
			if h == target || r.Config == "" || seen[r.Config] {
				continue
			}
			out = append(out, r)
			seen[r.Config] = true
		}
	}
	// Every valid imported free route is eligible in Free and All. In All,
	// add up to four other routes, with the selected region first.
	if mode != "free" {
		appendUntil(regional, extraRouteLimit)
		appendUntil(saved, extraRouteLimit)
	}
	if mode != "regional" {
		appendUntil(free, len(out)+freeLimit)
	}
	return out
}
func (n *nativeEngine) routeCandidates(q Request, ip netip.Addr) ([]regionalRelay, error) {
	mode, e := selectionMode(q.Mode)
	if e != nil {
		return nil, e
	}
	if mode == "direct" {
		return []regionalRelay{}, nil
	}
	var regional, free, saved []regionalRelay
	if mode != "regional" {
		free, e = freeCandidates(ip)
		if e != nil {
			return nil, e
		}
	}
	if mode != "free" {
		var catalog regionalCatalog
		if e = n.req("regional/catalog", Request{}, &catalog); e != nil {
			return nil, e
		}
		regional = catalog.Relays
		var profiles []Profile
		if e = n.req("profiles", Request{}, &profiles); e == nil {
			for _, p := range profiles {
				if p.Target == q.Target && p.Mode == "full" && p.Config != "" {
					saved = append(saved, regionalRelay{Name: p.Name, Config: p.Config, Mode: "full", Target: p.Target})
				}
			}
		}
	}
	// With no imported/provisioned candidates, still test the current path.
	return chooseCandidates(regional, free, saved, q.Name, q.Target, mode), nil
}
func (n *nativeEngine) benchmark(data json.RawMessage) (int, json.RawMessage) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	n.auto.Lock()
	n.cancel = cancel
	n.auto.Unlock()
	defer func() { cancel(); n.auto.Lock(); n.cancel = nil; n.auto.Unlock() }()
	return n.benchmarkContext(ctx, data)
}
func (n *nativeEngine) benchmarkContext(ctx context.Context, data json.RawMessage) (int, json.RawMessage) {
	var q Request
	if e := json.Unmarshal(data, &q); e != nil {
		return nativeError(e)
	}
	mode, e := selectionMode(q.Mode)
	if e != nil {
		return nativeError(e)
	}
	q.Mode = mode
	ip, e := ipv4(q.Target)
	if e != nil {
		return nativeError(e)
	}
	if _, e = publicIPv4(ip.String()); e != nil {
		return nativeError(e)
	}
	candidates, e := n.routeCandidates(q, ip)
	if e != nil {
		return nativeError(e)
	}
	if q.RequireVPN && len(candidates) == 0 {
		return nativeError(errors.New("No authorized VPN is ready. Import a trusted provider configuration and install WireGuard first."))
	}
	var g map[string]bool
	// A measurement of the current connection needs no VPN, no game detection,
	// and no tunnel permission. Only operations that change routes need these checks.
	if len(candidates) > 0 {
		if e := dnsRouteGuard(); e != nil {
			return nativeError(e)
		}
		if !wireguardInstalled() {
			return nativeError(errors.New("Install the official WireGuard for Windows client, then refresh VPN setup. You can still test the current connection without WireGuard."))
		}
		if e = n.req("games", Request{}, &g); e != nil {
			return nativeError(fmt.Errorf("Game detection unavailable; route changes not started: %w", e))
		}
		if g["valorant"] || g["cs2"] {
			return nativeError(errors.New("Close Valorant and CS2 before changing routes"))
		}
		var w WarpState
		if e = n.req("warp/status", Request{}, &w); e != nil {
			return nativeError(fmt.Errorf("WARP status unavailable; route changes not started: %w", e))
		}
		if w.Managed || (w.Installed && w.State != "disconnected") {
			return nativeError(errors.New("Disconnect WARP before benchmarking alternate tunnels"))
		}
		var old Relay
		if e = n.req("relay/active", Request{}, &old); e != nil {
			return nativeError(fmt.Errorf("Tracked VPN status unavailable; route changes not started: %w", e))
		}
		if old.Name != "" {
			return nativeError(errors.New("Disconnect the tracked relay before benchmarking alternate tunnels"))
		}
	}

	// Discard stale backups before any new benchmark, including cancellation.
	if len(candidates) > 0 {
		n.backup = nil
		n.target = ""
		n.failures = 0
	}
	baselineName := "Current / direct"
	if len(candidates) == 0 {
		baselineName = "Current connection"
	}
	baseline, e := measureRoute(ctx, ip, baselineName, "", 20, ping, 400*time.Millisecond)
	if e != nil {
		return nativeError(e)
	}
	if q.VerifyWeb && len(candidates) > 0 {
		verifyRouteWeb(ctx, &baseline)
	}
	results := []routeStats{baseline}
	if len(candidates) == 0 { // Read-only measurements must not reset a previously verified failover plan.
		b, _ := json.Marshal(map[string]any{"selected": baseline, "results": results, "target": q.Target, "mode": mode, "candidate_count": 0, "warning": ""})
		return 200, b
	}
	for _, r := range candidates {
		if ctx.Err() != nil {
			return nativeError(errors.New("Benchmark cancelled; no tested tunnel remains active"))
		}
		if e = n.req("games", Request{}, &g); e != nil || g["valorant"] || g["cs2"] {
			return nativeError(errors.New("Game started; benchmark stopped on direct connection"))
		}
		e = n.req("relay/connect", Request{Target: q.Target, Config: r.Config, Mode: "full"}, nil)
		if e != nil {
			results = append(results, routeStats{Name: r.Name, Config: r.Config, Loss: 100, Error: e.Error()})
			if d := n.disconnect(); d != nil {
				return nativeError(fmt.Errorf("Relay recovery required: %w", d))
			}
			continue
		}
		v, err := measureRoute(ctx, ip, r.Name, r.Config, 20, ping, 400*time.Millisecond)
		if err == nil && q.VerifyWeb && ctx.Err() == nil {
			verifyRouteWeb(ctx, &v)
		}
		if d := n.disconnect(); d != nil {
			return nativeError(fmt.Errorf("Relay recovery required: %w", d))
		}
		if ctx.Err() != nil {
			return nativeError(errors.New("Benchmark cancelled; no tested tunnel remains active"))
		}
		if err != nil {
			v.Error = err.Error()
			v.Loss = 100
		}
		results = append(results, v)
	}
	if ctx.Err() != nil {
		return nativeError(errors.New("Benchmark cancelled; no tested tunnel remains active"))
	}
	sort.SliceStable(results, func(i, j int) bool { return better(results[i], results[j]) })
	winner := chooseRouteWinner(baseline, results, q.RequireVPN)
	if q.RequireVPN && winner.Config == "" {
		return nativeError(errors.New("No saved VPN passed the route test. Nothing was connected; normal internet may still be active."))
	}
	if winner.Config != "" {
		if ctx.Err() != nil {
			return nativeError(errors.New("Benchmark cancelled; no tested tunnel remains active"))
		}
		if e = n.req("games", Request{}, &g); e != nil || g["valorant"] || g["cs2"] {
			return nativeError(errors.New("Game started; no route change applied"))
		}
		if e = n.req("relay/connect", Request{Target: q.Target, Config: winner.Config, Mode: "full"}, nil); e != nil {
			if d := n.disconnect(); d != nil {
				return nativeError(fmt.Errorf("Relay recovery required: %w", d))
			}
			return nativeError(e)
		}
	}
	warning := ""
	if winner.Config != "" {
		check, err := measureRoute(ctx, ip, winner.Name, winner.Config, 5, ping, 200*time.Millisecond)
		if err == nil && check.Replies == 5 && q.VerifyWeb {
			webCtx, stop := context.WithTimeout(ctx, 12*time.Second)
			_, err = webCheck(webCtx, nil)
			stop()
		}
		if err != nil || !routeRecheckOK(winner, check) || (!q.RequireVPN && baseline.Replies >= 16 && (check.P95 > baseline.P95+math.Max(8, baseline.P95*.15) || check.Avg > baseline.Avg+math.Max(5, baseline.Avg*.15))) || ctx.Err() != nil {
			if e = n.disconnect(); e != nil {
				return nativeError(fmt.Errorf("Relay recovery required: %w", e))
			}
			if ctx.Err() != nil {
				return nativeError(errors.New("Benchmark cancelled; selected relay disconnected"))
			}
			if q.RequireVPN {
				return nativeError(errors.New("Selected VPN failed final latency or connectivity verification. RouteX disconnected it; normal internet may still be active."))
			}
			winner = baseline
			warning = "Selected relay failed its final latency or connectivity verification; RouteX restored the current path. Review the individual route results."
		}
	}
	n.target = q.Target
	n.backup = nil
	for _, v := range results {
		if v.Config != "" && v.Replies >= 16 && (!v.WebChecked || v.WebOK) && v.Config != winner.Config {
			for _, r := range candidates {
				if r.Config == v.Config {
					n.backup = append(n.backup, r)
					break
				}
			}
		}
	}
	n.failures = 0
	b, _ := json.Marshal(map[string]any{"selected": winner, "results": results, "target": q.Target, "mode": mode, "candidate_count": len(candidates), "warning": warning})
	return 200, b
}

// Measure an externally managed VPN or direct connection without changing any
// routes. The UI compares two measurements for the same destination.
func (n *nativeEngine) measureCurrent(data json.RawMessage) (int, json.RawMessage) {
	var q Request
	if e := json.Unmarshal(data, &q); e != nil {
		return nativeError(e)
	}
	ip, e := publicIPv4(q.Target)
	if e != nil {
		return nativeError(e)
	}
	if q.Mode != "baseline" && q.Mode != "alternative" {
		return nativeError(errors.New("Select a measurement type"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	n.auto.Lock()
	n.cancel = cancel
	n.auto.Unlock()
	defer func() { cancel(); n.auto.Lock(); n.cancel = nil; n.auto.Unlock() }()
	r, e := measureRoute(ctx, ip, q.Mode, "", 20, ping, 400*time.Millisecond)
	if e != nil {
		return nativeError(e)
	}
	b, _ := json.Marshal(map[string]any{"target": ip.String(), "mode": q.Mode, "result": r})
	return 200, b
}
func (n *nativeEngine) dispatch(r nativeRequest) (int, json.RawMessage) {
	if len(r.Op) > 80 || strings.ContainsAny(r.Op, "?#\\ ") {
		return nativeError(errors.New("Invalid operation"))
	}
	if r.Op == "engine/info" {
		return 200, json.RawMessage(`{"protocol":2,"edition":"performance-network"}`)
	}
	if strings.HasPrefix(r.Op, "activity/") {
		return n.activity.dispatch(r.Op, r.Data)
	}
	if strings.HasPrefix(r.Op, "history/") {
		return n.history.dispatch(r.Op, r.Data, time.Now())
	}
	if r.Op == "network/apps" {
		return appNetDispatch()
	}
	if r.Op == "network/app-bandwidth" {
		if !n.smartGate.TryRLock() {
			return 429, json.RawMessage(`{"error":"Smart Optimize is running; retry when finished"}`)
		}
		defer n.smartGate.RUnlock()
		if !n.route.TryLock() {
			return 429, json.RawMessage(`{"error":"Route change in progress; retry when finished"}`)
		}
		defer n.route.Unlock()
		return appTrafficDispatch(r.Data)
	}
	if r.Op == "smart/status" {
		return n.smartStatus()
	}
	if r.Op == "smart/run" {
		if !n.smartGate.TryLock() {
			return 429, json.RawMessage(`{"error":"Another tool is running; wait before starting Smart Optimize"}`)
		}
		defer n.smartGate.Unlock()
		return n.runSmart(r.Data)
	}
	if r.Op != "native/cancel" {
		if !n.smartGate.TryRLock() {
			return 429, json.RawMessage(`{"error":"Smart Optimize is running; wait or cancel it first"}`)
		}
		defer n.smartGate.RUnlock()
	}
	if strings.HasPrefix(r.Op, "maintenance/") {
		return n.maintenanceDispatch(r.Op, r.Data)
	}
	if strings.HasPrefix(r.Op, "compare/") {
		if r.Op == "compare/before" || r.Op == "compare/after" {
			if !n.route.TryLock() {
				return 429, json.RawMessage(`{"error":"Route change or measurement in progress; wait before comparing"}`)
			}
			defer n.route.Unlock()
		}
		return n.comparison.dispatch(r.Op, r.Data, func() (connectionSample, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			return captureConnection(ctx, ping, 250*time.Millisecond)
		})
	}
	if r.Op == "fps/report" {
		return fpsReportDispatch(r.Data)
	}
	if strings.HasPrefix(r.Op, "focus/") {
		if !n.app.boostMu.TryLock() {
			return nativeError(errors.New("Performance operation already running"))
		}
		defer n.app.boostMu.Unlock()
		return focusDispatch(r.Op, r.Data)
	}
	if r.Op == "network/load-test" {
		return n.loadBoost(r.Data)
	}
	if strings.HasPrefix(r.Op, "tune/") {
		if !n.app.boostMu.TryLock() {
			return nativeError(errors.New("Performance operation already running"))
		}
		defer n.app.boostMu.Unlock()
		return tuneDispatch(r.Op, r.Data)
	}
	if strings.HasPrefix(r.Op, "clean/") {
		if !n.app.pcOpMu.TryLock() {
			return nativeError(errors.New("PC maintenance in progress"))
		}
		defer n.app.pcOpMu.Unlock()
		return cleanDispatch(r.Op, r.Data)
	}
	if strings.HasPrefix(r.Op, "adapter/rss-") {
		return n.rssDispatch(r.Op, r.Data)
	}
	if strings.HasPrefix(r.Op, "dns/encryption-") {
		return n.dohManagedDispatch(r.Op)
	}
	if r.Op == "dns/encrypted-test" {
		return n.encryptedDNSDispatch()
	}
	if r.Op == "vpn/privacy" {
		return n.privacyDispatch()
	}
	if r.Op == "vpn/ip" {
		if !n.route.TryLock() {
			return 429, json.RawMessage(`{"error":"Route change in progress; wait before checking public IP"}`)
		}
		defer n.route.Unlock()
		return ipCheckDispatch()
	}

	// Read-only, bounded live monitor. The endpoint is fixed; no route changes.
	if strings.HasPrefix(r.Op, "dns/") {
		return n.dnsManagedDispatch(r.Op)
	}
	if r.Op == "speed/run" {
		return n.speedDispatch()
	}
	if r.Op == "monitor/sample" || r.Op == "dashboard/sample" {
		if !n.route.TryLock() {
			return 429, json.RawMessage(`{"error":"Another routing operation is running; live sample skipped"}`)
		}
		defer n.route.Unlock()
		status, body := n.call("probe", json.RawMessage(`{"target":"1.1.1.1"}`))
		if status == 200 {
			var p Probe
			if json.Unmarshal(body, &p) == nil {
				if warning := n.history.record(time.Now(), p); warning != "" {
					return jsonReply(struct {
						Probe
						HistoryWarning string `json:"history_warning"`
					}{p, warning})
				}
			}
		}
		return status, body
	}
	if r.Op == "health/run" {
		if !n.route.TryLock() {
			return nativeError(errors.New("Wait for the current route operation before running the health check"))
		}
		defer n.route.Unlock()
		return n.healthCheck()
	}
	if r.Op == "native/cancel" {
		n.auto.Lock()
		active := n.cancel != nil
		if active {
			n.cancel()
		}
		n.auto.Unlock()
		if n.stopSmart() {
			active = true
		}
		if !active {
			return 200, json.RawMessage(`{"ok":true,"active":false,"message":"No active cancellable measurement yet. If a benchmark is starting, retry Cancel shortly."}`)
		}
		return 200, json.RawMessage(`{"ok":true,"active":true,"message":"Cancellation requested. Wait for safe tunnel recovery."}`)
	}
	if strings.HasPrefix(r.Op, "lab/") {
		if r.Op == "lab/run" {
			if !n.route.TryLock() {
				return nativeError(errors.New("Wait for the current route operation before comparing websites"))
			}
			defer n.route.Unlock()
		}
		return labDispatch(r.Op, r.Data)
	}
	if strings.HasPrefix(r.Op, "proxy/") || strings.HasPrefix(r.Op, "browse/") {
		if r.Op == "proxy/apply" || r.Op == "proxy/restore" || r.Op == "proxy/keep" || r.Op == "proxy/auth-test" || r.Op == "proxy/auth-activate" {
			if !n.route.TryLock() {
				return nativeError(errors.New("Wait for the current route operation before changing proxy settings"))
			}
			defer n.route.Unlock()
		}
		return connectivityDispatch(r.Op, r.Data)
	}
	// An upload policy change would distort an in-progress speed or TCP sample.
	if r.Op == "qos/apply" || r.Op == "qos/release" || r.Op == "qos/clear" {
		if !n.route.TryLock() {
			return nativeError(errors.New("Another routing or network measurement is running; wait before changing upload limits"))
		}
		defer n.route.Unlock()
	}
	// All route changes share a coordinator; catalog never uses that coordinator.
	if r.Op == "free/connect" || r.Op == "free/import" || r.Op == "free/forget" || r.Op == "native/measure" || r.Op == "native/benchmark" || r.Op == "native/watchdog" || r.Op == "probe" || r.Op == "trace" || strings.HasPrefix(r.Op, "relay/") || strings.HasPrefix(r.Op, "warp/") || r.Op == "quit" || r.Op == "game/launch" {
		if !n.route.TryLock() {
			return nativeError(errors.New("Route change in progress; wait for it to finish"))
		}
		defer n.route.Unlock()
	}
	if r.Op == "free/connect" || r.Op == "relay/connect" || r.Op == "relay/reconnect" || r.Op == "warp/benchmark" || r.Op == "native/watchdog" {
		if e := dnsRouteGuard(); e != nil {
			return nativeError(e)
		}
	}
	if r.Op == "free/connect" {
		var q Request
		if e := json.Unmarshal(r.Data, &q); e != nil {
			return nativeError(e)
		}
		ip, e := publicIPv4(q.Target)
		if e != nil {
			return nativeError(e)
		}
		catalog, e := loadFreeCatalog()
		if e != nil {
			return nativeError(e)
		}
		for _, v := range catalog.Routes {
			if v.ID != q.Name || v.Error != "" || v.Config == "" {
				continue
			}
			host, _, _ := net.SplitHostPort(v.Endpoint)
			if host == ip.String() {
				return nativeError(errors.New("Choose a destination other than the VPN endpoint"))
			}
			n.backup = nil
			n.target = ""
			n.failures = 0
			var relay Relay
			if e = n.req("relay/connect", Request{Config: v.Config, Target: ip.String(), Mode: "full"}, &relay); e != nil {
				return nativeError(e)
			}
			b, _ := json.Marshal(relay)
			return 200, b
		}
		return nativeError(errors.New("Saved free VPN is not available"))
	}
	if r.Op == "free/list" {
		return freeReply(loadFreeCatalog())
	}
	if r.Op == "free/import" || r.Op == "free/forget" {
		var q Request
		if e := json.Unmarshal(r.Data, &q); e != nil {
			return nativeError(e)
		}
		if r.Op == "free/import" {
			return freeReply(importFree(q.Config))
		}
		var old Relay
		if e := n.req("relay/active", Request{}, &old); e != nil || old.Name != "" {
			return nativeError(errors.New("Disconnect the tracked relay before forgetting a configuration"))
		}
		n.backup = nil
		return freeReply(forgetFree(q.Name))
	}
	if r.Op == "native/measure" {
		return n.measureCurrent(r.Data)
	}
	if r.Op == "native/benchmark" {
		return n.benchmark(r.Data)
	}
	if r.Op == "native/watchdog" {
		return n.watch(r.Data)
	}
	if r.Op == "quit" {
		if e := restoreDoH(); e != nil {
			return nativeError(e)
		}
		if e := restoreDNS(); e != nil {
			return nativeError(e)
		}
		connectivityMu.Lock()
		e := restoreManagedProxy()
		connectivityMu.Unlock()
		if e != nil {
			return nativeError(e)
		}
	}
	status, body := n.call(r.Op, r.Data)
	if status == 200 && (r.Op == "relay/connect" || r.Op == "relay/disconnect") {
		n.backup = nil
		n.target = ""
		n.failures = 0
	}
	return status, body
}

// Only a known single-instance conflict is eligible for a bounded UI retry.
// Other launch errors retain their original details and are never auto-retried.
func startupErrorReply(e error) nativeResponse {
	code, hint := "STARTUP", "Check Windows permissions and services. Close any earlier RouteX instance and launch RouteX.exe."
	if errors.Is(e, errInstanceBusy) {
		code, hint = "STARTUP_BUSY", "The previous RouteX engine may still be closing. RouteX will retry briefly. If it persists, close the earlier instance; do not force-stop a settings recovery operation."
	}
	b, _ := json.Marshal(map[string]string{"error": e.Error(), "code": code, "hint": hint})
	return nativeResponse{0, "engine/startup", 503, b}
}

func runNative() {
	// This helper is only started by the C++ parent with inherited private pipes.
	if len(os.Args) != 2 || os.Args[1] != "--native-pipe" {
		return
	}
	release, e := singleInstance()
	if e != nil {
		_ = json.NewEncoder(os.Stdout).Encode(startupErrorReply(e))
		return
	}
	defer release()
	n := nativeEngine{app: &App{token: "private-pipe", host: "native-pipe", quit: make(chan struct{})}}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 4096), 128*1024)
	serveNative(&n, in, os.Stdout)

}

// Opt-in watchdog: no egress changes while a game is detected. Default recovery
// retries the same owned relay; legacy failover requires explicit mode.
func (n *nativeEngine) watch(data json.RawMessage) (int, json.RawMessage) {
	var q Request
	if e := json.Unmarshal(data, &q); e != nil {
		return nativeError(e)
	}
	var old Relay
	if e := n.req("relay/active", Request{}, &old); e != nil {
		return nativeError(e)
	}
	if q.Mode != "" && q.Mode != "safe" && q.Mode != "same" && q.Mode != "failover" {
		return nativeError(errors.New("Invalid VPN recovery mode"))
	}
	if old.Name == "" || old.Target != q.Target {
		n.failures = 0
		return 200, json.RawMessage(`{"message":"No matching tracked tunnel; reconnect manually","changed":false,"stop":true}`)
	}
	ip, e := publicIPv4(q.Target)
	if e != nil {
		return nativeError(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if old.State == "running" {
		sample, e := measureRoute(ctx, ip, old.Name, old.Config, 3, ping, 150*time.Millisecond)
		if e != nil {
			return nativeError(e)
		}
		if sample.Replies > 0 {
			n.failures = 0
			return 200, json.RawMessage(`{"message":"Watchdog: relay responding","changed":false}`)
		}
	} else if old.State != "stopped" && old.State != "not installed" {
		return 200, json.RawMessage(`{"message":"VPN recovery deferred while service is changing state","changed":false}`)
	}

	n.failures++
	if n.failures < 2 {
		return 200, json.RawMessage(`{"message":"Watchdog: checking repeated no-reply samples","changed":false}`)
	}
	if old.Mode == "full" && old.State == "running" {
		checkCtx, stop := context.WithTimeout(ctx, 6*time.Second)
		_, webErr := webCheck(checkCtx, nil)
		stop()
		if webErr == nil {
			n.failures = 0
			return 200, json.RawMessage(`{"message":"Watchdog: ICMP unavailable but HTTPS responds; keeping the current VPN","changed":false}`)
		}
	}

	var g map[string]bool
	if e = n.req("games", Request{}, &g); e != nil || g["valorant"] || g["cs2"] {
		return 200, json.RawMessage(`{"message":"No ICMP replies; route change deferred while game is running or detection unavailable","changed":false}`)
	}
	if deferRunningRestart(q.Mode, old.State) {
		n.failures = 0
		return 200, json.RawMessage(`{"message":"Recovery paused: the VPN service is running but connectivity could not be verified. Check the VPN manually; restarting may expose normal ISP traffic.","changed":false,"stop":true}`)
	}
	if q.Mode != "failover" {
		if !n.lastReconnect.IsZero() && time.Since(n.lastReconnect) < 2*time.Minute {
			return 200, json.RawMessage(`{"message":"VPN recovery paused after a recent reconnect; check the tunnel manually","changed":false,"stop":true}`)
		}
		n.lastReconnect = time.Now()
		n.failures = 0
		e = n.req("relay/reconnect", Request{}, nil)
		if e != nil {
			return nativeError(fmt.Errorf("VPN recovery failed; reconnect manually and check settings. Traffic may use your normal connection: %w", e))
		}
		v, err := measureRoute(ctx, ip, old.Name, old.Config, 3, ping, 150*time.Millisecond)
		if old.Mode == "full" {
			verifyRouteWeb(ctx, &v)
			if !v.WebOK {
				return nativeError(errors.New("VPN recovery required: service restarted but HTTPS verification failed; check connection manually. This is not a kill switch"))
			}
		} else if err != nil || v.Replies == 0 {
			return nativeError(errors.New("Same split tunnel restarted but no verified reply; check connection manually"))
		}
		return 200, json.RawMessage(`{"message":"Same VPN restarted; connectivity check passed. No alternate provider selected.","changed":true}`)
	}
	if e = n.disconnect(); e != nil {
		return nativeError(e)
	}
	n.failures = 0
	baseline, e := measureRoute(ctx, ip, "Current / direct", "", 5, ping, 200*time.Millisecond)
	if e != nil {
		return nativeError(e)
	}
	selected := baseline
	if n.target == q.Target && baseline.Replies < 4 {
		for _, r := range n.backup {
			if r.Config == old.Config {
				continue
			}
			if e = n.req("games", Request{}, &g); e != nil || g["valorant"] || g["cs2"] {
				break
			}
			if e = n.req("relay/connect", Request{Target: q.Target, Config: r.Config, Mode: "full"}, nil); e != nil {
				if d := n.disconnect(); d != nil {
					return nativeError(d)
				}
				continue
			}
			v, err := measureRoute(ctx, ip, r.Name, r.Config, 5, ping, 200*time.Millisecond)
			if err == nil && v.Replies >= 4 && better(v, baseline) {
				selected = v
				break
			}
			if e = n.disconnect(); e != nil {
				return nativeError(e)
			}
		}
	}
	b, _ := json.Marshal(map[string]any{"message": "Watchdog selected " + selected.Name + " after repeated ICMP failures. Validate in-game telemetry.", "changed": true, "selected": selected})
	return 200, b
}
