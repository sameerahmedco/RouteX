//go:build windows

package main

import (
	"context"
	"net/netip"
	"testing"
	"time"
)

// Exercise the real Windows ICMP API without depending on a public service.
// A loopback result proves the adapter works, not that a WAN path is faster.
func TestWindowsLoopbackComparison(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	v, e := captureConnection(ctx, func(netip.Addr) (Probe, error) { return ping(netip.MustParseAddr("127.0.0.1")) }, 0)
	if e != nil || v.Replies != comparisonCount || v.Average < 0 || v.P95 < 0 || v.Jitter < 0 {
		t.Fatalf("Windows ICMP loopback: %+v, %v", v, e)
	}
}
