package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"math"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

const comparisonCount = 12
const comparisonTarget = "1.1.1.1"

type connectionSample struct {
	At       string  `json:"at"`
	Replies  int     `json:"replies"`
	Attempts int     `json:"attempts"`
	Average  float64 `json:"average"`
	Median   float64 `json:"median"`
	P95      float64 `json:"p95"`
	Jitter   float64 `json:"jitter"`
	Missed   float64 `json:"missed"`
}
type connectionComparison struct {
	Before     *connectionSample `json:"before"`
	After      *connectionSample `json:"after"`
	Directory  string            `json:"directory,omitempty"`
	Assessment string            `json:"assessment,omitempty"`
}
type comparisonSession struct {
	mu   sync.Mutex
	data connectionComparison
}

// Fixed destination and equal sample sizes. A failed system API is not packet loss.
// Jitter is the mean absolute change between adjacent successful replies only.
func captureConnection(ctx context.Context, probe func(netip.Addr) (Probe, error), pause time.Duration) (connectionSample, error) {
	s := connectionSample{At: time.Now().UTC().Format(time.RFC3339), Attempts: comparisonCount, Average: -1, Median: -1, P95: -1, Jitter: -1}
	vals := make([]float64, 0, comparisonCount)
	var sum, changes, prev float64
	pairs := 0
	previousOK := false
	for i := 0; i < comparisonCount; i++ {
		if e := ctx.Err(); e != nil {
			return s, e
		}
		p, e := probe(netip.MustParseAddr(comparisonTarget))
		if e != nil {
			return s, e
		}
		if p.OK {
			if math.IsNaN(p.MS) || math.IsInf(p.MS, 0) || p.MS < 0 || p.MS > 60000 {
				return s, errors.New("Invalid ICMP timing; sample not saved")
			}
			vals = append(vals, p.MS)
			sum += p.MS
			if previousOK {
				changes += math.Abs(p.MS - prev)
				pairs++
			}
			prev = p.MS
		}
		previousOK = p.OK
		if i+1 < comparisonCount && pause > 0 {
			select {
			case <-ctx.Done():
				return s, ctx.Err()
			case <-time.After(pause):
			}
		}
	}
	if e := ctx.Err(); e != nil {
		return s, e
	}
	s.Replies = len(vals)
	s.Missed = 100 * float64(comparisonCount-s.Replies) / comparisonCount
	if s.Replies > 0 {
		sort.Float64s(vals)
		s.Average = sum / float64(s.Replies)
		s.Median = vals[s.Replies/2]
		if s.Replies%2 == 0 {
			s.Median = (s.Median + vals[s.Replies/2-1]) / 2
		}
		s.P95 = vals[(95*s.Replies+99)/100-1]
	}
	if pairs > 0 {
		s.Jitter = changes / float64(pairs)
	}
	return s, nil
}

// Only describe observed changes, never infer a causal FPS/network boost from
// two short samples. Missing replies make latency summaries non-comparable.
func assessComparison(a, b *connectionSample) string {
	if a == nil || b == nil {
		return ""
	}
	if a.Attempts != comparisonCount || b.Attempts != comparisonCount || a.Replies != comparisonCount || b.Replies != comparisonCount {
		if b.Replies < a.Replies {
			return "Fewer ICMP replies after the change. Repeat both samples before judging latency."
		}
		if b.Replies > a.Replies {
			return "More ICMP replies after the change, but latency comparison is incomplete. Repeat both samples."
		}
		return "Incomplete ICMP replies. Repeat both samples; missing replies are not game packet loss."
	}
	// Use a modest absolute and relative threshold to avoid celebrating noise.
	// These thresholds are heuristics, not statistical significance tests.
	direction := func(x, y float64) int {
		if y-x >= math.Max(2, 0.1*x) {
			return 1
		}
		if x-y >= math.Max(2, 0.1*x) {
			return -1
		}
		return 0
	}
	for _, v := range []float64{a.Median, b.Median, a.P95, b.P95, a.Jitter, b.Jitter} {
		if v < 0 || v > 60000 || math.IsNaN(v) || math.IsInf(v, 0) {
			return "Some latency measurements are unavailable. Repeat the test before judging changes."
		}
	}
	median, tail, jitter := direction(a.Median, b.Median), direction(a.P95, b.P95), direction(a.Jitter, b.Jitter)
	lower := median < 0 || tail < 0 || jitter < 0
	higher := median > 0 || tail > 0 || jitter > 0
	if lower && higher {
		return "Mixed latency results: one or more metrics rose while others fell. Repeat before deciding."
	}
	if higher {
		return "Higher latency or jitter observed. Repeat the test and consider restoring the last change."
	}
	if lower {
		return "Lower latency or jitter observed. Repeat under the same conditions before drawing conclusions."
	}
	return "No clear latency or jitter change in these short samples. Repeat if needed."
}

func saveConnectionCSV(c connectionComparison) (string, error) {
	if c.Before == nil || c.After == nil {
		return "", errors.New("Capture both connection samples before exporting")
	}
	path, e := statePath("profiles.json")
	if e != nil {
		return "", e
	}
	dir := filepath.Join(filepath.Dir(path), "Reports")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	if e = safeDirectory(dir); e != nil {
		return "", e
	}
	f, e := os.CreateTemp(dir, "RouteX-network-comparison-*.csv")
	if e != nil {
		return "", e
	}
	success := false
	defer func() {
		f.Close()
		if !success {
			os.Remove(f.Name())
		}
	}()
	w := csv.NewWriter(f)
	fmtNum := func(v float64) string {
		if v < 0 {
			return ""
		}
		return strconv.FormatFloat(v, 'f', 2, 64)
	}
	a, b := c.Before, c.After
	rows := [][]string{{"Destination", comparisonTarget}, {"Scope", "Two equal ICMP samples on current network; not application packet loss or a controlled causal benchmark"}, {"Metric", "Before", "After", "Change (after - before)"}, {"Captured UTC", a.At, b.At, ""}}
	metric := func(label string, x, y float64) {
		delta := ""
		if x >= 0 && y >= 0 {
			delta = strconv.FormatFloat(y-x, 'f', 2, 64)
		}
		rows = append(rows, []string{label, fmtNum(x), fmtNum(y), delta})
	}
	metric("Attempts", float64(a.Attempts), float64(b.Attempts))
	metric("Replies", float64(a.Replies), float64(b.Replies))
	metric("No reply (%)", a.Missed, b.Missed)
	metric("Average (ms)", a.Average, b.Average)
	metric("Median (ms)", a.Median, b.Median)
	metric("P95 (ms)", a.P95, b.P95)
	metric("Adjacent reply jitter (ms)", a.Jitter, b.Jitter)
	rows = append(rows, []string{"Assessment (heuristic)", assessComparison(a, b)})
	if e = w.WriteAll(rows); e != nil {
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	success = true
	return f.Name(), nil
}

func (s *comparisonSession) dispatch(op string, raw json.RawMessage, measure func() (connectionSample, error)) (int, json.RawMessage) {
	if !s.mu.TryLock() {
		return 429, json.RawMessage(`{"error":"Connection comparison already running"}`)
	}
	defer s.mu.Unlock()
	switch op {
	case "compare/status":
	case "compare/before", "compare/after":
		if op == "compare/after" && s.data.Before == nil {
			return nativeError(errors.New("Capture a baseline first"))
		}
		v, e := measure()
		if e != nil {
			return nativeError(e)
		}
		if op == "compare/before" {
			s.data.Before = &v
			s.data.After = nil
		} else {
			s.data.After = &v
		}
	case "compare/clear":
		var q struct {
			Confirm bool `json:"confirm"`
		}
		if json.Unmarshal(raw, &q) != nil || !q.Confirm {
			return nativeError(errors.New("Confirm clearing this session comparison"))
		}
		s.data = connectionComparison{}
	case "compare/export":
		p, e := saveConnectionCSV(s.data)
		if e != nil {
			return nativeError(e)
		}
		out := s.data
		out.Assessment = assessComparison(out.Before, out.After)
		out.Directory = filepath.Dir(p)
		return jsonReply(out)
	default:
		return nativeError(errors.New("Unknown comparison operation"))
	}
	out := s.data
	out.Assessment = assessComparison(out.Before, out.After)
	return jsonReply(out)
}
