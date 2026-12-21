package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"time"
)

const loadUploadBytes int64 = 8_000_000

var loadTarget = netip.MustParseAddr("1.1.1.1")

type loadPhase struct {
	Replies int     `json:"replies"`
	Missed  int     `json:"missed"`
	Errors  int     `json:"errors"`
	Median  float64 `json:"median"`
	P95     float64 `json:"p95"`
}
type loadReport struct {
	Idle      loadPhase    `json:"idle"`
	Loaded    loadPhase    `json:"loaded"`
	After     loadPhase    `json:"after"`
	Upload    speedReading `json:"upload"`
	Increase  float64      `json:"increase"`
	Suggested int          `json:"suggested"`
	Applied   bool         `json:"applied"`
	State     string       `json:"state"`
	Message   string       `json:"message"`
}

func loadStats(samples []Probe, failures int) loadPhase {
	r := loadPhase{Median: -1, P95: -1, Errors: failures}
	v := []float64{}
	for _, p := range samples {
		if !p.OK {
			r.Missed++
			continue
		}
		if math.IsNaN(p.MS) || math.IsInf(p.MS, 0) || p.MS < 0 || p.MS > 10000 {
			r.Errors++
			continue
		}
		v = append(v, p.MS)
	}
	r.Replies = len(v)
	if len(v) > 0 {
		sort.Float64s(v)
		r.Median = v[len(v)/2]
		if len(v)%2 == 0 {
			r.Median = (r.Median + v[len(v)/2-1]) / 2
		}
		r.P95 = v[int(math.Ceil(.95*float64(len(v))))-1]
	}
	return r
}

// Require clean repeated ICMP samples and a completed upload; otherwise don't infer congestion.
func recommendLoad(r *loadReport) {
	r.Increase = -1
	r.Suggested = 0
	r.State = "inconclusive"
	if r.Upload.Error != "" || r.Upload.Bytes != loadUploadBytes || r.Upload.Mbps <= 0 || math.IsNaN(r.Upload.Mbps) || math.IsInf(r.Upload.Mbps, 0) {
		r.Message = "Upload test incomplete; no network setting changed. " + r.Upload.Error
		return
	}
	if r.Idle.Replies < 4 || r.Loaded.Replies < 3 || r.After.Replies < 3 || r.Idle.Missed+r.Loaded.Missed+r.After.Missed+r.Idle.Errors+r.Loaded.Errors+r.After.Errors > 0 || r.Idle.P95-r.Idle.Median > 20 || math.Abs(r.After.Median-r.Idle.Median) > 20 || r.After.P95-r.Idle.P95 > 25 || r.After.P95-r.After.Median > 25 {
		r.Message = "Not enough stable latency samples. A short fast upload may finish before enough replies. No limit recommended."
		return
	}
	r.Increase = r.Loaded.Median - r.Idle.Median
	if r.Increase < 25 || r.Increase < r.Idle.Median*.5 {
		if r.Loaded.P95-r.Idle.P95 >= 40 && r.Loaded.P95-r.Loaded.Median >= 25 {
			r.Message = "Short upload-related latency spikes detected, but median delay stayed low. Repeat the test while idle; no automatic limit recommended."
			return
		}
		r.State = "stable"
		r.Message = "No substantial upload-related median or tail delay measured in this sample. No limit recommended."
		return
	}
	cap := math.Floor(r.Upload.Mbps * .5 / float64(len(qosApps["sync"])))
	if cap < 1 {
		r.Message = "Upload capacity too low for a safe supported per-app cap. No settings changed."
		return
	}
	if cap > 100 {
		cap = 100
	}
	r.Suggested = int(cap)
	r.State = "advice"
	r.Message = fmt.Sprintf("Upload-related delay detected. Suggested %d Mbps cap per supported cloud-sync application; not a router-wide bandwidth guarantee.", r.Suggested)
}

// Only samples whose start AND finish fall within the upload are retained.
// No background transfers; the request is cancellable and data is capped.
func runLoadTest(ctx context.Context, probe func(netip.Addr) (Probe, error), upload func(context.Context, func()) speedReading, interval time.Duration) loadReport {
	r := loadReport{Idle: loadPhase{Median: -1, P95: -1}, Loaded: loadPhase{Median: -1, P95: -1}, After: loadPhase{Median: -1, P95: -1}, Upload: speedReading{Mbps: -1}, Increase: -1, State: "inconclusive"}
	collect := func(ctx context.Context, stop <-chan struct{}, max int) ([]Probe, int) {
		var values []Probe
		errs := 0
		for i := 0; i < max; i++ {
			if ctx.Err() != nil {
				return values, errs
			}
			select {
			case <-stop:
				return values, errs
			default:
			}
			p, e := probe(loadTarget)
			select {
			case <-stop:
				return values, errs
			default:
			}
			if ctx.Err() != nil {
				return values, errs
			}
			if e != nil {
				errs++
			} else {
				values = append(values, p)
			}
			if i+1 == max {
				break
			}
			t := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				t.Stop()
				return values, errs
			case <-stop:
				t.Stop()
				return values, errs
			case <-t.C:
			}
		}
		return values, errs
	}
	idle, ie := collect(ctx, nil, 6)
	r.Idle = loadStats(idle, ie)
	if ctx.Err() != nil {
		r.Message = "Cancelled before upload; no changes made."
		r.State = "cancelled"
		return r
	}
	if r.Idle.Replies < 4 || r.Idle.Errors > 0 || r.Idle.Missed > 0 || r.Idle.P95-r.Idle.Median > 20 {
		r.Message = "Idle latency is already unstable or incomplete; upload skipped. No settings changed."
		return r
	}
	done := make(chan struct{})
	finished := make(chan speedReading, 1)
	started := make(chan struct{})
	go func() { u := upload(ctx, func() { close(started) }); close(done); finished <- u }()
	var loaded []Probe
	var le int
	select {
	case <-started:
		loaded, le = collect(ctx, done, 32)
	case <-done:
	case <-ctx.Done():
	}
	r.Upload = <-finished
	r.Loaded = loadStats(loaded, le)
	if ctx.Err() != nil {
		r.Message = "Test cancelled or timed out; no changes made."
		r.State = "cancelled"
		return r
	}
	after, ae := collect(ctx, nil, 4)
	r.After = loadStats(after, ae)
	if ctx.Err() != nil {
		r.State = "cancelled"
		r.Message = "Test cancelled or timed out; no changes made."
		return r
	}
	recommendLoad(&r)
	return r
}
func applyLoadLimit(ctx context.Context, r *loadReport, status func() (qosReport, error), apply func(int) (qosReport, error)) {
	if r.State != "advice" || r.Suggested < 1 || r.Suggested > 100 {
		return
	}
	if ctx.Err() != nil {
		r.State = "cancelled"
		r.Message = "Cancelled before applying limits."
		return
	}
	q, e := status()
	if e != nil {
		r.State = "error"
		r.Message = "Could not verify current bandwidth policy; no change attempted: " + e.Error()
		return
	}
	if len(q.Groups) != 3 {
		r.State = "error"
		r.Message = "Invalid bandwidth policy response; no change attempted."
		return
	}
	for _, g := range q.Groups {
		if g.Active != 0 || g.Conflicts != 0 {
			r.Message += " Existing RouteX limits or conflicts found; left unchanged."
			return
		}
	}
	if ctx.Err() != nil {
		r.State = "cancelled"
		r.Message = "Cancelled before applying limits."
		return
	}
	q, e = apply(r.Suggested)
	if e != nil {
		r.State = "error"
		r.Message = "Limit not confirmed; inspect or release RouteX upload policies: " + e.Error()
		return
	}
	for _, g := range q.Groups {
		if g.ID == "sync" && g.Active == len(qosApps["sync"]) && g.Conflicts == 0 && g.Rate == uint64(r.Suggested) {
			r.Applied = true
			r.State = "changed"
			r.Message = fmt.Sprintf("Verified %d Mbps per-app cloud-sync upload cap. Test again under normal use to check improvement. Restore in Bandwidth limits.", r.Suggested)
			return
		}
	}
	r.State = "error"
	r.Message = "Policy change not verified. Review Bandwidth limits to recover."
}
func (n *nativeEngine) loadBoost(data json.RawMessage) (int, json.RawMessage) {
	var q struct {
		Apply   bool `json:"apply"`
		Confirm bool `json:"confirm"`
	}
	if e := json.Unmarshal(data, &q); e != nil {
		return nativeError(e)
	}
	if !q.Confirm {
		return nativeError(errors.New("Confirm up to 8 MB upload and optional policy changes first"))
	}
	if !n.route.TryLock() {
		return 429, json.RawMessage(`{"error":"Another network operation is running; retry after it finishes"}`)
	}
	defer n.route.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	n.auto.Lock()
	n.cancel = cancel
	n.auto.Unlock()
	defer func() { cancel(); n.auto.Lock(); n.cancel = nil; n.auto.Unlock() }()
	return jsonReply(n.testLoad(ctx, q.Apply))
}
func (n *nativeEngine) testLoad(parent context.Context, apply bool) loadReport {
	ctx, cancel := context.WithTimeout(parent, 40*time.Second)
	defer cancel()
	dial := net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{DialContext: dial.DialContext, TLSHandshakeTimeout: 5 * time.Second, DisableCompression: true, DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, Timeout: 18 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r := runLoadTest(ctx, ping, func(ctx context.Context, first func()) speedReading {
		return speedTransferObserved(ctx, c, speedEndpoint, true, loadUploadBytes, first)
	}, 200*time.Millisecond)
	if apply {
		applyLoadLimit(ctx, &r, func() (qosReport, error) { var v qosReport; e := n.req("qos/status", Request{}, &v); return v, e }, func(rate int) (qosReport, error) {
			var v qosReport
			e := n.req("qos/apply", Request{Name: "sync", Mode: strconv.Itoa(rate)}, &v)
			return v, e
		})
	}
	return r
}
