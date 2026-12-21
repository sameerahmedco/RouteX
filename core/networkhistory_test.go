package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func historyTestEnv(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
}
func historyRequest(t *testing.T, h *networkHistory, op, body string, now time.Time) historyView {
	t.Helper()
	c, b := h.dispatch(op, json.RawMessage(body), now)
	if c != 200 {
		t.Fatal(c, string(b))
	}
	var v historyView
	if e := json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func TestNetworkHistoryOptInAndPersistence(t *testing.T) {
	historyTestEnv(t)
	now := time.Unix(1800000000, 0)
	h := &networkHistory{}
	p, _ := statePath(networkHistoryFile)
	if v := historyRequest(t, h, "history/status", "{}", now); v.Enabled || v.Replies != 0 || v.Mean != -1 || len(v.Means) != 96 || v.Misses[95] != -1 {
		t.Fatal(v)
	}
	h.record(now, Probe{OK: true, MS: 10})
	if _, e := os.Stat(p); !os.IsNotExist(e) {
		t.Fatal("history saved without opt-in", e)
	}
	historyRequest(t, h, "history/set", `{"enabled":true}`, now)
	h.record(now.Add(time.Second), Probe{OK: true, MS: 20})
	h.record(now.Add(2*time.Second), Probe{OK: true, MS: 40})
	h.record(now.Add(3*time.Second), Probe{Error: "No reply"})
	v := historyRequest(t, h, "history/status", "{}", now.Add(4*time.Second))
	if v.Replies != 2 || v.Missed != 1 || v.Mean != 30 || v.Peak != 40 || v.Means[95] != 30 || v.Misses[95] != 1 || v.Means[94] != -1 {
		t.Fatal(v)
	}
	var disk historyState
	if _, e := readState(networkHistoryFile, &disk); e != nil || len(disk.Buckets) != 0 {
		t.Fatal("did not coalesce writes", e, disk)
	}
	h.record(now.Add(time.Minute), Probe{OK: true, MS: 60})
	reopened := &networkHistory{}
	v = historyRequest(t, reopened, "history/status", "{}", now.Add(time.Minute))
	if !v.Enabled || v.Replies != 3 || v.Mean != 40 || v.Missed != 1 {
		t.Fatal(v)
	}
	historyRequest(t, h, "history/set", `{"enabled":false}`, now.Add(61*time.Second))
	h.record(now.Add(62*time.Second), Probe{OK: true, MS: 1000})
	v = historyRequest(t, h, "history/status", "{}", now.Add(63*time.Second))
	if v.Enabled || v.Replies != 3 {
		t.Fatal(v)
	}
	v = historyRequest(t, h, "history/clear", "{}", now.Add(64*time.Second))
	if v.Enabled || v.Replies != 0 || v.Missed != 0 || v.Mean != -1 {
		t.Fatal(v)
	}
}
func TestNetworkHistoryRetentionAndGaps(t *testing.T) {
	historyTestEnv(t)
	h := &networkHistory{}
	now := time.Unix(1800000000, 0)
	historyRequest(t, h, "history/set", `{"enabled":true}`, now)
	// Old and future intervals disappear when the system clock moves; no gap is counted as a miss.
	for i := 0; i < 100; i++ {
		h.record(now.Add(time.Duration(i)*15*time.Minute), Probe{OK: true, MS: float64(i)})
	}
	end := now.Add(99 * 15 * time.Minute)
	v := historyRequest(t, h, "history/status", "{}", end)
	if v.Replies != 96 || v.Means[0] != 4 || v.Means[95] != 99 || v.Missed != 0 || len(h.state.Buckets) != 96 {
		t.Fatal(v)
	}
	v = historyRequest(t, h, "history/status", "{}", end.Add(2*15*time.Minute))
	if v.Replies != 94 || v.Means[95] != -1 || v.Misses[95] != -1 {
		t.Fatal(v)
	}
	v = historyRequest(t, h, "history/status", "{}", now.Add(-time.Minute))
	if v.Replies != 0 || v.Missed != 0 {
		t.Fatal(v)
	}
}
func TestNetworkHistoryInvalidStateAndWriteFailure(t *testing.T) {
	historyTestEnv(t)
	now := time.Unix(1800000000, 0)
	h := &networkHistory{}
	p, _ := statePath(networkHistoryFile)
	os.MkdirAll(filepath.Dir(p), 0700)
	bad := []byte(`{"enabled":true,"buckets":[{"start":1800000000,"replies":1,"sum":100,"peak":2}]}`)
	if e := os.WriteFile(p, bad, 0600); e != nil {
		t.Fatal(e)
	}
	if c, _ := h.dispatch("history/status", nil, now); c == 200 {
		t.Fatal("corrupt state accepted")
	}
	if h.record(now, Probe{OK: true, MS: 20}) == "" {
		t.Fatal("missing warning")
	}
	if b, _ := os.ReadFile(p); string(b) != string(bad) {
		t.Fatal("invalid file overwritten")
	}
	os.Remove(p)
	historyRequest(t, h, "history/set", `{"enabled":true}`, now)
	os.Remove(p)
	os.Mkdir(p, 0700)
	if warn := h.record(now.Add(time.Minute), Probe{OK: true, MS: 25}); warn == "" || !h.dirty {
		t.Fatal("write failure not retained")
	}
	v := historyRequest(t, h, "history/status", "{}", now.Add(time.Minute))
	if v.Warning == "" || v.Replies != 1 {
		t.Fatal(v)
	}
	v = historyRequest(t, h, "history/set", `{"enabled":false}`, now.Add(time.Minute))
	if v.Enabled || v.Warning == "" || !h.dirty {
		t.Fatal("failed pause did not stop collection", v)
	}
	h.record(now.Add(61*time.Second), Probe{OK: true, MS: 1000})
	if h.state.Buckets[0].Replies != 1 {
		t.Fatal("recorded after pause")
	}
	os.Remove(p)
	v = historyRequest(t, h, "history/status", "{}", now.Add(2*time.Minute))
	if v.Warning != "" || h.dirty {
		t.Fatal(v)
	}
	if c, _ := h.dispatch("history/set", json.RawMessage(`{}`), now); c == 200 {
		t.Fatal("missing explicit consent accepted")
	}
}
func TestNetworkHistoryMonitorFailureDoesNotCount(t *testing.T) {
	historyTestEnv(t)
	n := testEngine()
	now := time.Now()
	historyRequest(t, &n.history, "history/set", `{"enabled":true}`, now)
	n.route.Lock()
	c, _ := safeDispatch(n, nativeRequest{1, "dashboard/sample", json.RawMessage(`{}`)})
	n.route.Unlock()
	if c != 429 {
		t.Fatal(c)
	}
	v := historyRequest(t, &n.history, "history/status", "{}", now)
	if v.Replies+v.Missed != 0 {
		t.Fatal("busy counted as failed reply")
	}
	n.history.record(now, Probe{OK: true, MS: -1})
	v = historyRequest(t, &n.history, "history/status", "{}", now)
	if v.Replies+v.Missed != 0 {
		t.Fatal("invalid sample counted")
	}
}
