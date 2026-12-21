package main

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func metrics(n, good int, ms float64) WarpMetrics {
	p := make([]Probe, n)
	for i := 0; i < good; i++ {
		p[i] = Probe{OK: true, MS: ms}
	}
	return warpMetrics(p)
}
func TestWarpPreference(t *testing.T) {
	for _, c := range []struct {
		d, w WarpMetrics
		want bool
	}{{metrics(20, 20, 40), metrics(20, 20, 30), true}, {metrics(20, 20, 40), metrics(20, 20, 38), false}, {metrics(20, 20, 40), metrics(20, 19, 10), false}, {metrics(20, 18, 40), metrics(20, 20, 50), true}, {metrics(20, 0, 0), metrics(20, 3, 10), false}} {
		if preferWarp(c.d, c.w) != c.want {
			t.Fatal(c)
		}
	}
}
func TestWarpStatus(t *testing.T) {
	for _, c := range []struct{ raw, want string }{{"Status update: Connected\nReason: OK", "connected"}, {"Status update: Disconnected\nReason: Manual", "disconnected"}, {"Not connected", "unknown"}, {"Status update: Connecting", "connecting"}} {
		if parseWarpStatus(c.raw) != c.want {
			t.Fatal(c)
		}
	}
}
func TestWarpBenchmark(t *testing.T) {
	for _, scenario := range []string{"warp", "direct", "verify failure", "connect failure"} {
		t.Run(scenario, func(t *testing.T) {
			state := "disconnected"
			owned := false
			ops := warpOps{status: func(context.Context) (string, error) { return state, nil }, change: func(_ context.Context, a string) error {
				if a == "connect" {
					state = "connected"
					if scenario == "connect failure" {
						return errors.New("failed after connect")
					}
				} else {
					state = "disconnected"
				}
				return nil
			}, verify: func(context.Context) (string, error) {
				if scenario == "verify failure" {
					return "", errors.New("not tunneled")
				}
				return "KHI", nil
			}, sample: func(_ context.Context, _ netip.Addr) (WarpMetrics, error) {
				if state == "connected" && scenario == "warp" {
					return metrics(20, 20, 20), nil
				}
				return metrics(20, 20, 40), nil
			}, save: func() error { owned = true; return nil }, clear: func() error { owned = false; return nil }}
			v, e := benchmarkWarp(context.Background(), ops, netip.MustParseAddr("9.9.9.9"))
			if scenario == "warp" {
				if e != nil || v.Winner != "warp" || state != "connected" || !owned {
					t.Fatalf("%+v %v %s %v", v, e, state, owned)
				}
			} else {
				if state != "disconnected" || owned {
					t.Fatal("did not restore")
				}
				if scenario == "direct" {
					if e != nil || v.Winner != "direct" {
						t.Fatal(v, e)
					}
				} else if e == nil {
					t.Fatal("expected error")
				}
			}
		})
	}
}
