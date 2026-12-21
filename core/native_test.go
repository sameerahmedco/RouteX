package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"testing"
	"time"
)

func testEngine() *nativeEngine {
	return &nativeEngine{app: &App{token: "private-pipe", host: "native-pipe", quit: make(chan struct{})}}
}
func TestCatalogIndependentOfRouting(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	n := testEngine()
	n.route.Lock()
	n.app.relayMu.Lock()
	defer n.route.Unlock()
	defer n.app.relayMu.Unlock()
	done := make(chan int, 1)
	go func() {
		code, b := n.dispatch(nativeRequest{1, "regional/catalog", json.RawMessage(`{}`)})
		if code != 200 {
			t.Log(string(b))
		}
		done <- code
	}()
	select {
	case code := <-done:
		if code != 200 {
			t.Fatal(code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("catalog blocked by routing mutex")
	}
}
func TestNativeRanking(t *testing.T) {
	ip := netip.MustParseAddr("1.1.1.1")
	i := 0
	v, e := measureRoute(context.Background(), ip, "a", "", 5, func(netip.Addr) (Probe, error) {
		i++
		if i == 3 {
			return Probe{}, nil
		}
		return Probe{OK: true, MS: float64(i * 10)}, nil
	}, 0)
	if e != nil || v.Replies != 4 || v.Loss != 20 || v.P95 != 50 || v.Avg != 30 {
		t.Fatalf("%+v %v", v, e)
	}
	if !better(routeStats{Loss: 0, P95: 90}, v) {
		t.Fatal("lower loss must rank first")
	}
}
func TestNativeUnknownOperation(t *testing.T) {
	n := testEngine()
	code, _ := n.dispatch(nativeRequest{1, "unknown", json.RawMessage(`{}`)})
	if code != 404 {
		t.Fatal(code)
	}
}
func TestNativeCancel(t *testing.T) {
	n := testEngine()
	ctx, cancel := context.WithCancel(context.Background())
	n.cancel = cancel
	code, _ := n.dispatch(nativeRequest{1, "native/cancel", json.RawMessage(`{}`)})
	if code != 200 || ctx.Err() == nil {
		t.Fatal("cancel failed")
	}
}

func TestRouteQualityGuard(t *testing.T) {
	baseline := routeStats{Replies: 20, Avg: 45, P95: 60, Jitter: 5}
	tiny := routeStats{Replies: 20, Avg: 44, P95: 58, Jitter: 5, Config: "tiny"}
	if routeMeaningfullyBetter(tiny, baseline) {
		t.Fatal("tiny gain should not switch")
	}
	fast := routeStats{Replies: 20, Avg: 30, P95: 40, Jitter: 4, Config: "fast"}
	if !routeMeaningfullyBetter(fast, baseline) {
		t.Fatal("clear gain rejected")
	}
	jittery := fast
	jittery.Jitter = 30
	if routeMeaningfullyBetter(jittery, baseline) {
		t.Fatal("unstable route accepted")
	}
	if routeRecheckOK(fast, routeStats{Replies: 5, P95: 90, Jitter: 4}) {
		t.Fatal("reconnect regression accepted")
	}
	if !routeRecheckOK(fast, routeStats{Replies: 5, P95: 42, Jitter: 5}) {
		t.Fatal("stable recheck rejected")
	}
}

func TestStartupErrorClassification(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{{errInstanceBusy, "STARTUP_BUSY"}, {errors.New("RouteX is already running"), "STARTUP"}, {errors.New("access denied"), "STARTUP"}} {
		r := startupErrorReply(tc.err)
		var data map[string]string
		if e := json.Unmarshal(r.Data, &data); e != nil || r.Op != "engine/startup" || r.Status != 503 || data["code"] != tc.code || data["error"] != tc.err.Error() || data["hint"] == "" {
			t.Fatalf("invalid startup response: %+v %v", r, data)
		}
	}
}
