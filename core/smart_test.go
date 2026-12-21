package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSmartValidate(t *testing.T) {
	for _, q := range []smartOptions{{}, {RequireVPN: true, DNS: true}, {Route: true, RequireVPN: true, Mode: "direct"}, {Route: true, Mode: "regional"}, {Route: true, Mode: "junk"}} {
		if validateSmart(&q) == nil {
			t.Fatalf("accepted invalid: %+v", q)
		}
	}
	q := smartOptions{Route: true, RequireVPN: true}
	if e := validateSmart(&q); e != nil || q.Mode != "free" {
		t.Fatalf("%+v %v", q, e)
	}
}
func TestSmartVPNSelection(t *testing.T) {
	direct := routeStats{Name: "ISP", Replies: 20, Avg: 12, P95: 12, WebChecked: true, WebOK: true}
	broken := routeStats{Config: "broken", Replies: 20, P95: 4, WebChecked: true, WebOK: false}
	slow := routeStats{Config: "slow", Replies: 20, Avg: 80, P95: 80, WebChecked: true, WebOK: true}
	fast := routeStats{Config: "fast", Replies: 20, Avg: 7, P95: 7, WebChecked: true, WebOK: true}
	invalid := routeStats{Config: "invalid", Replies: 15, P95: 1, WebChecked: true, WebOK: true}
	for _, tt := range []struct {
		name       string
		required   bool
		candidates []routeStats
		want       string
	}{{"keep ISP", false, []routeStats{broken, slow}, ""}, {"prefer authorized VPN", true, []routeStats{invalid, broken, slow}, "slow"}, {"select faster verified", false, []routeStats{broken, fast}, "fast"}, {"no verified VPN", true, []routeStats{invalid, broken}, ""}} {
		t.Run(tt.name, func(t *testing.T) {
			if got := chooseRouteWinner(direct, tt.candidates, tt.required); got.Config != tt.want {
				t.Fatalf("got %+v", got)
			}
		})
	}
	direct.WebOK = false
	if v := chooseRouteWinner(direct, []routeStats{slow}, false); v.Config != "slow" {
		t.Fatal("did not prefer a verified HTTPS route over a failing baseline")
	}
}
func TestSmartDNSAdvice(t *testing.T) {
	base := dnsResult{Name: "Current system resolver", Median: 14, Replies: 3}
	other := dnsResult{Name: "Alternate", Address: "8.8.8.8", Median: 5, Replies: 2}
	if s, _ := dnsAdvice([]dnsResult{base, other}); s != "done" {
		t.Fatal("partial resolver ranked")
	}
	other.Replies = 3
	if s, d := dnsAdvice([]dnsResult{base, other}); s != "advice" || !strings.Contains(d, "no DNS settings changed") {
		t.Fatalf("%s %s", s, d)
	}
	if s, _ := dnsAdvice(nil); s != "error" {
		t.Fatal("empty test must not pass")
	}
}
func TestSmartPartialAndCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := [6]int{}
	steps := make([]smartStep, 6)
	for i := range steps {
		i := i
		steps[i] = func(context.Context) (string, string) {
			calls[i]++
			if i == 0 {
				return "error", "Test route failure"
			}
			if i == 1 {
				cancel()
				return "done", "DNS done"
			}
			return "changed", "applied"
		}
	}
	n := testEngine()
	r := executeSmart(ctx, smartOptions{Route: true, DNS: true, Power: true, Storage: true}, steps, n.publishSmart)
	if r.Running || !r.Cancelled || calls[0] != 1 || calls[1] != 1 || calls[3] != 0 || calls[4] != 0 || r.Rows[0].State != "error" || r.Rows[2].State != "skipped" || r.Rows[3].State != "cancelled" {
		t.Fatalf("%+v calls=%v", r, calls)
	}
	if !strings.Contains(r.Summary, "Completed changes may remain") {
		t.Fatal(r.Summary)
	}
	_, b := n.smartStatus()
	var saved smartReport
	_ = json.Unmarshal(b, &saved)
	r.Rows[0].State = "changed"
	if saved.Rows[0].State != "error" {
		t.Fatal("bad snapshot")
	}
}
func TestSmartRequiredVPNStopsFurtherTools(t *testing.T) {
	steps := make([]smartStep, 6)
	steps[0] = func(context.Context) (string, string) { return "error", "No VPN ready" }
	for i := 1; i < 6; i++ {
		steps[i] = func(context.Context) (string, string) {
			t.Fatal("ran a later tool after VPN failure")
			return "error", "unexpected"
		}
	}
	r := executeSmart(context.Background(), smartOptions{Route: true, RequireVPN: true, DNS: true, Web: true, Power: true, Storage: true, Bandwidth: true}, steps, func(smartReport) {})
	if r.Rows[0].State != "error" || r.Rows[5].State != "skipped" || r.Running {
		t.Fatalf("%+v", r)
	}
}
func TestSmartGateAndCancellation(t *testing.T) {
	n := testEngine()
	n.smartGate.Lock()
	defer n.smartGate.Unlock()
	for _, op := range []string{"native/benchmark", "proxy/apply", "boost/apply", "qos/clear", "vpn/ip", "smart/run", "quit"} {
		code, _ := safeDispatch(n, nativeRequest{1, op, json.RawMessage(`{}`)})
		if code != 429 {
			t.Fatalf("%s returned %d", op, code)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n.smartCancel = cancel
	done := make(chan bool, 1)
	go func() {
		code, _ := safeDispatch(n, nativeRequest{1, "smart/status", json.RawMessage(`{}`)})
		cancelCode, _ := safeDispatch(n, nativeRequest{2, "native/cancel", json.RawMessage(`{}`)})
		done <- code == 200 && cancelCode == 200 && ctx.Err() != nil
	}()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("control request failed")
		}
	case <-time.After(time.Second):
		t.Fatal("status or cancellation blocked")
	}
}
func TestSmartNoConfiguredVPN(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	n := testEngine()
	code, b := safeDispatch(n, nativeRequest{1, "smart/run", json.RawMessage(`{"route":true,"require_vpn":true,"mode":"free","web":true}`)})
	var r smartReport
	if code != 200 || json.Unmarshal(b, &r) != nil || len(r.Rows) != 6 || r.Rows[0].State != "error" || r.Rows[2].State != "skipped" {
		t.Fatalf("%d %s", code, b)
	}
	if !strings.Contains(r.Rows[0].Detail, "No authorized VPN is ready") {
		t.Fatal(r.Rows[0].Detail)
	}
}

func TestDiagnoseOnlyForcesDirectAndRejectsWrites(t *testing.T) {
	for _, q := range []smartOptions{{DiagnoseOnly: true, Route: true, RequireVPN: true}, {DiagnoseOnly: true, DNS: true, ApplyDNS: true}} {
		if validateSmart(&q) == nil {
			t.Fatal("accepted incompatible write", q)
		}
	}
	q := smartOptions{DiagnoseOnly: true, Route: true, Mode: "all", Power: true, Bandwidth: true}
	if err := validateSmart(&q); err != nil || q.Mode != "direct" {
		t.Fatal(q, err)
	}
}
func TestSmallLossImprovementCannotBuyHugeLatency(t *testing.T) {
	b := routeStats{Replies: 19, Loss: 5, Avg: 30, P95: 40, Jitter: 5}
	a := routeStats{Config: "slow", Replies: 20, Loss: 0, Avg: 90, P95: 110, Jitter: 8}
	if routeMeaningfullyBetter(a, b) || chooseRouteWinner(b, []routeStats{a}, false).Config != "" {
		t.Fatal("accepted large regression")
	}
	a.Avg = 28
	a.P95 = 38
	a.Jitter = 4
	if !routeMeaningfullyBetter(a, b) {
		t.Fatal("rejected useful loss improvement")
	}
}

func TestDiagnosePowerNeverWrites(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	oldGet, oldAvail, oldSet := powerGet, powerAvailable, powerSet
	defer func() { powerGet, powerAvailable, powerSet = oldGet, oldAvail, oldSet }()
	powerGet = func() (string, error) { return "381b4222-f694-41f0-9685-ff5bb260df2e", nil }
	powerAvailable = func() (bool, error) { return true, nil }
	powerSet = func(string) error { t.Fatal("diagnosis attempted power write"); return nil }
	code, b := safeDispatch(testEngine(), nativeRequest{1, "smart/run", json.RawMessage(`{"diagnose_only":true,"power":true}`)})
	var r smartReport
	if code != 200 || json.Unmarshal(b, &r) != nil || len(r.Rows) != 6 || r.Rows[3].State != "done" || !strings.Contains(r.Rows[3].Detail, "did not change") {
		t.Fatal(code, string(b))
	}
	if _, ok, e := powerRecord(); ok || e != nil {
		t.Fatal(ok, e)
	}
}
