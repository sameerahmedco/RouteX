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
	"strings"
	"testing"
	"time"
)

func TestComparisonMetrics(t *testing.T) {
	seq := []Probe{{OK: true, MS: 10}, {OK: true, MS: 30}, {}, {OK: true, MS: 50}, {OK: true, MS: 60}, {}, {}, {}, {}, {}, {}, {}}
	i := 0
	v, e := captureConnection(context.Background(), func(ip netip.Addr) (Probe, error) {
		if ip.String() != comparisonTarget {
			t.Fatal(ip)
		}
		p := seq[i]
		i++
		return p, nil
	}, 0)
	if e != nil || i != 12 || v.Attempts != 12 || v.Replies != 4 || v.Average != 37.5 || v.Median != 40 || v.P95 != 60 || v.Jitter != 15 || math.Abs(v.Missed-100.0*8/12) > 0.001 {
		t.Fatalf("%+v %v", v, e)
	}
	v, e = captureConnection(context.Background(), func(netip.Addr) (Probe, error) { return Probe{}, nil }, 0)
	if e != nil || v.Replies != 0 || v.Missed != 100 || v.Average != -1 || v.Median != -1 || v.P95 != -1 || v.Jitter != -1 {
		t.Fatal(v, e)
	}
	for _, x := range []float64{math.NaN(), math.Inf(1), -1, 60001} {
		if _, e = captureConnection(context.Background(), func(netip.Addr) (Probe, error) { return Probe{OK: true, MS: x}, nil }, 0); e == nil {
			t.Fatal("invalid timing accepted", x)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = captureConnection(ctx, func(netip.Addr) (Probe, error) { t.Fatal("probe after cancellation"); return Probe{}, nil }, 0); e == nil {
		t.Fatal("cancel ignored")
	}
}

func TestComparisonSessionAndCSV(t *testing.T) {
	historyTestEnv(t)
	s := comparisonSession{}
	calls := 0
	measure := func() (connectionSample, error) {
		calls++
		return connectionSample{At: "2026-12-21T00:00:00Z", Attempts: 12, Replies: 12, Average: float64(30 - calls*5), Median: 20, P95: 30, Jitter: 3, Missed: 0}, nil
	}
	dispatch := func(op, raw string, fn func() (connectionSample, error)) (int, connectionComparison) {
		code, b := s.dispatch(op, json.RawMessage(raw), fn)
		var v connectionComparison
		_ = json.Unmarshal(b, &v)
		return code, v
	}
	if code, _ := dispatch("compare/after", "{}", measure); code == 200 || calls != 0 {
		t.Fatal("after accepted without baseline")
	}
	if code, v := dispatch("compare/before", "{}", measure); code != 200 || v.Before == nil || v.After != nil {
		t.Fatal(code, v)
	}
	if code, v := dispatch("compare/after", "{}", measure); code != 200 || v.After == nil || v.After.Average != 20 || !strings.Contains(v.Assessment, "No clear") {
		t.Fatal(code, v)
	}
	if code, _ := dispatch("compare/before", "{}", func() (connectionSample, error) { return connectionSample{}, errors.New("ICMP API failed") }); code == 200 {
		t.Fatal("failure accepted")
	}
	if code, v := dispatch("compare/status", "{}", measure); code != 200 || v.Before.Average != 25 || v.After.Average != 20 || !strings.Contains(v.Assessment, "No clear") {
		t.Fatal("old samples lost", v)
	}
	if code, v := dispatch("compare/export", "{}", measure); code != 200 || v.Directory == "" {
		t.Fatal(code, v)
	} else {
		files, _ := filepath.Glob(filepath.Join(v.Directory, "RouteX-network-comparison-*.csv"))
		if len(files) != 1 {
			t.Fatal(files)
		}
		f, e := os.Open(files[0])
		if e != nil {
			t.Fatal(e)
		}
		r := csv.NewReader(f)
		r.FieldsPerRecord = -1
		rows, e := r.ReadAll()
		f.Close()
		if e != nil || len(rows) != 12 || rows[7][3] != "-5.00" || rows[11][0] != "Assessment (heuristic)" || !strings.Contains(rows[11][1], "No clear") {
			t.Fatal(rows, e)
		}
	}
	if code, _ := dispatch("compare/clear", "{}", measure); code == 200 {
		t.Fatal("clear without confirm")
	}
	if code, v := dispatch("compare/clear", `{"confirm":true}`, measure); code != 200 || v.Before != nil || v.After != nil {
		t.Fatal(v)
	}
	if code, _ := dispatch("compare/export", "{}", measure); code == 200 {
		t.Fatal("export missing data")
	}
	s.mu.Lock()
	code, _ := dispatch("compare/status", "{}", measure)
	s.mu.Unlock()
	if code != 429 {
		t.Fatal("comparison lock", code)
	}
	n := testEngine()
	n.route.Lock()
	code, b := n.dispatch(nativeRequest{1, "compare/before", json.RawMessage(`{}`)})
	n.route.Unlock()
	if code != 429 || !strings.Contains(string(b), "in progress") {
		t.Fatal(code, string(b))
	}
}

func TestHistoryExportDistinguishesGaps(t *testing.T) {
	historyTestEnv(t)
	now := time.Unix(1800000000, 0)
	h := &networkHistory{}
	if code, _ := h.dispatch("history/export", nil, now); code == 200 {
		t.Fatal("empty export")
	}
	historyRequest(t, h, "history/set", `{"enabled":true}`, now)
	h.record(now.Add(-30*time.Minute), Probe{OK: true, MS: 20})
	h.record(now.Add(-30*time.Minute), Probe{OK: true, MS: 40})
	h.record(now, Probe{Error: "No reply"})
	v := historyRequest(t, h, "history/export", "{}", now)
	files, e := filepath.Glob(filepath.Join(v.Directory, "RouteX-network-history-*.csv"))
	if e != nil || len(files) != 1 {
		t.Fatal(files, e)
	}
	f, e := os.Open(files[0])
	if e != nil {
		t.Fatal(e)
	}
	rows, e := csv.NewReader(f).ReadAll()
	f.Close()
	if e != nil || len(rows) != 97 {
		t.Fatal(len(rows), e)
	}
	if rows[94][1] != "2" || rows[94][3] != "30.00" || rows[95][6] != "No samples" || rows[95][2] != "" || rows[96][1] != "0" || rows[96][2] != "1" || rows[96][3] != "" || rows[96][5] != "100.00" {
		t.Fatal(rows[94:])
	}
	if v.Replies != 2 || v.Missed != 1 {
		t.Fatal("export changed state", v)
	}
}

func TestComparisonAssessment(t *testing.T) {
	base := connectionSample{Attempts: 12, Replies: 12, Median: 30, P95: 45, Jitter: 5}
	cases := []struct {
		name  string
		after connectionSample
		want  string
	}{
		{"lower", connectionSample{Attempts: 12, Replies: 12, Median: 24, P95: 39, Jitter: 4}, "Lower"},
		{"higher", connectionSample{Attempts: 12, Replies: 12, Median: 36, P95: 50, Jitter: 8}, "Higher"},
		{"mixed", connectionSample{Attempts: 12, Replies: 12, Median: 24, P95: 55, Jitter: 5}, "Mixed"},
		{"noise", connectionSample{Attempts: 12, Replies: 12, Median: 29, P95: 43, Jitter: 4}, "No clear"},
		{"fewer", connectionSample{Attempts: 12, Replies: 9, Median: 10, P95: 12, Jitter: 1}, "Fewer"},
		{"missing", connectionSample{Attempts: 12, Replies: 0, Median: -1, P95: -1, Jitter: -1}, "Fewer"},
		{"unavailable", connectionSample{Attempts: 12, Replies: 12, Median: math.NaN(), P95: 40, Jitter: 5}, "Some"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := assessComparison(&base, &c.after); !strings.HasPrefix(got, c.want) {
				t.Fatalf("%q not %q", got, c.want)
			}
		})
	}
	fewer := base
	fewer.Replies = 9
	if got := assessComparison(&fewer, &base); !strings.HasPrefix(got, "More") {
		t.Fatal(got)
	}
	if got := assessComparison(&fewer, &fewer); !strings.HasPrefix(got, "Incomplete") {
		t.Fatal(got)
	}
	if got := assessComparison(&base, nil); got != "" {
		t.Fatal(got)
	}
}
