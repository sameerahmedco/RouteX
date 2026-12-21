package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"sort"
	"strings"
	"time"
)

const warpJournal = "warp-session.json"

type WarpState struct {
	Installed bool   `json:"installed"`
	State     string `json:"state"`
	Managed   bool   `json:"managed"`
}
type WarpMetrics struct {
	N      int      `json:"n"`
	Good   int      `json:"good"`
	Loss   float64  `json:"loss"`
	Avg    *float64 `json:"avg"`
	P95    *float64 `json:"p95"`
	Jitter *float64 `json:"jitter"`
}
type WarpResult struct {
	Target string      `json:"target"`
	Direct WarpMetrics `json:"direct"`
	WARP   WarpMetrics `json:"warp"`
	Winner string      `json:"winner"`
	Colo   string      `json:"colo,omitempty"`
	Note   string      `json:"note"`
}
type warpOps struct {
	status func(context.Context) (string, error)
	change func(context.Context, string) error
	verify func(context.Context) (string, error)
	sample func(context.Context, netip.Addr) (WarpMetrics, error)
	save   func() error
	clear  func() error
}

func parseWarpStatus(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.ToLower(strings.TrimSpace(line))
		line = strings.TrimSpace(strings.TrimPrefix(line, "status update:"))
		line = strings.TrimSpace(strings.TrimPrefix(line, "status:"))
		switch line {
		case "connected", "disconnected", "connecting", "disconnecting":
			return line
		}
	}
	return "unknown"
}
func warpMetrics(p []Probe) WarpMetrics {
	m := WarpMetrics{N: len(p), Loss: 100}
	good := []float64{}
	sum, jit := 0.0, 0.0
	pairs := 0
	for i, v := range p {
		if v.OK {
			good = append(good, v.MS)
			sum += v.MS
			if i > 0 && p[i-1].OK {
				jit += math.Abs(v.MS - p[i-1].MS)
				pairs++
			}
		}
	}
	m.Good = len(good)
	if m.N > 0 {
		m.Loss = 100 * float64(m.N-m.Good) / float64(m.N)
	}
	if m.Good > 0 {
		avg := sum / float64(m.Good)
		m.Avg = &avg
		sort.Float64s(good)
		p95 := good[int(math.Ceil(.95*float64(len(good))))-1]
		m.P95 = &p95
	}
	if pairs > 0 {
		j := jit / float64(pairs)
		m.Jitter = &j
	}
	return m
}
func usableWarp(m WarpMetrics) bool { return m.N >= 15 && m.Good*2 >= m.N && m.P95 != nil }

// Conservative tie-breaking: no-reply rate first, then meaningful p95 / jitter gains.
func preferWarp(d, w WarpMetrics) bool {
	if !usableWarp(w) {
		return false
	}
	if !usableWarp(d) {
		return true
	}
	if w.Loss != d.Loss {
		return w.Loss < d.Loss
	}
	if *w.P95+5 < *d.P95 {
		return true
	}
	if *d.P95+5 < *w.P95 {
		return false
	}
	if w.Jitter != nil && d.Jitter != nil && *w.Jitter+3 < *d.Jitter && *w.P95 <= *d.P95+5 {
		return true
	}
	return false
}
func warpSample(ctx context.Context, ip netip.Addr) (WarpMetrics, error) {
	out := make([]Probe, 0, 20)
	for i := 0; i < 20; i++ {
		if ctx.Err() != nil {
			return WarpMetrics{}, ctx.Err()
		}
		p, e := ping(ip)
		if e != nil {
			return WarpMetrics{}, e
		}
		out = append(out, p)
		if i < 19 {
			select {
			case <-ctx.Done():
				return WarpMetrics{}, ctx.Err()
			case <-time.After(400 * time.Millisecond):
			}
		}
	}
	return warpMetrics(out), nil
}
func waitWarp(ctx context.Context, ops warpOps, want string) error {
	deadline := time.Now().Add(18 * time.Second)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s, e := ops.status(ctx)
		if e != nil {
			return e
		}
		if s == want {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("WARP did not reach %s; open its official client to check", want)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
func restoreWarp(ctx context.Context, ops warpOps) error {
	s, e := ops.status(ctx)
	if e != nil {
		return e
	}
	if s != "disconnected" {
		if e = ops.change(ctx, "disconnect"); e != nil {
			return e
		}
		if e = waitWarp(ctx, ops, "disconnected"); e != nil {
			return e
		}
	}
	return ops.clear()
}
func benchmarkWarp(ctx context.Context, ops warpOps, ip netip.Addr) (result WarpResult, err error) {
	result.Target = ip.String()
	s, e := ops.status(ctx)
	if e != nil {
		return result, e
	}
	if s != "disconnected" {
		return result, errors.New("Start with personal WARP disconnected and all other VPNs off")
	}
	result.Direct, e = ops.sample(ctx, ip)
	if e != nil {
		return result, e
	}
	s, e = ops.status(ctx)
	if e != nil || s != "disconnected" {
		return result, errors.New("WARP state changed during the baseline; stop and retry")
	}
	if e = ops.save(); e != nil {
		return result, e
	}
	keep := false
	defer func() {
		if !keep {
			clean, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			if cleanup := restoreWarp(clean, ops); cleanup != nil {
				err = fmt.Errorf("%v; WARP recovery needed: %w. Disconnect in the official WARP client and then use Restore direct", err, cleanup)
			}
		}
	}()
	if e = ops.change(ctx, "connect"); e != nil {
		return result, e
	}
	if e = waitWarp(ctx, ops, "connected"); e != nil {
		return result, e
	}
	// Confirm traffic (not just DNS) reaches the provider over its tunnel.
	result.Colo, e = ops.verify(ctx)
	if e != nil {
		return result, e
	}
	result.WARP, e = ops.sample(ctx, ip)
	if e != nil {
		return result, e
	}
	s, e = ops.status(ctx)
	if e != nil || s != "connected" {
		return result, errors.New("WARP state changed during testing; retry after restoring direct")
	}
	if _, e = ops.verify(ctx); e != nil {
		return result, e
	}
	if !usableWarp(result.Direct) && !usableWarp(result.WARP) {
		return result, errors.New("Neither path returned enough ICMP replies. Try a responsive destination; in-game loss is not measured here")
	}
	if preferWarp(result.Direct, result.WARP) {
		result.Winner = "warp"
		result.Note = "WARP selected and left connected. Validate using in-game telemetry; restore direct before switching other VPNs."
		keep = true
	} else {
		result.Winner = "direct"
		result.Note = "Normal connection selected; WARP is disconnected. Small RTT differences are treated as ties."
	}
	return result, nil
}
func managedWarp() (bool, error) {
	var record struct {
		Restore bool `json:"restore"`
	}
	ok, e := readState(warpJournal, &record)
	if e != nil {
		return false, e
	}
	if ok && !record.Restore {
		return false, errors.New("Invalid WARP recovery record")
	}
	return ok, nil
}
func defaultWarpOps() warpOps {
	return warpOps{status: warpStatus, change: warpChange, verify: verifyWarp, sample: warpSample, save: func() error { return writeState(warpJournal, map[string]bool{"restore": true}) }, clear: func() error { return removeState(warpJournal) }}
}
