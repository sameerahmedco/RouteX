package main

import (
	"context"
	"fmt"
	"net"
	"sort"
	"sync"
	"time"
)

type dnsResult struct {
	Name    string  `json:"name"`
	Address string  `json:"address"`
	Median  float64 `json:"median"`
	Replies int     `json:"replies"`
	Error   string  `json:"error,omitempty"`
}

// Only fixed, non-personal test domains are queried. The alternate DNS queries
// use ordinary port 53 and do not modify Windows adapter or browser settings.
func dnsCompare() []dnsResult {
	results := []dnsResult{{Name: "Current system resolver", Address: "Windows / system"}, {Name: "Cloudflare DNS", Address: "1.1.1.1"}, {Name: "Google Public DNS", Address: "8.8.8.8"}, {Name: "Quad9 DNS", Address: "9.9.9.9"}}
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := &results[i]
			res := net.DefaultResolver
			if i > 0 {
				addr := net.JoinHostPort(r.Address, "53")
				res = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
					return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, network, addr)
				}}
			}
			sampleDNS(r, func(ctx context.Context, name string) (bool, error) {
				a, e := res.LookupNetIP(ctx, "ip4", name)
				return len(a) > 0, e
			})
		}(i)
	}
	wg.Wait()
	return results
}

// Separate measurement from the resolver to test timeouts and partial failures locally.
func sampleDNS(r *dnsResult, lookup func(context.Context, string) (bool, error)) {
	r.Median = -1
	r.Replies = 0
	r.Error = ""
	var samples []float64
	for _, name := range []string{"example.com.", "example.net.", "example.org."} {
		ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
		start := time.Now()
		ok, e := lookup(ctx, name)
		elapsed := time.Since(start)
		cancel()
		if e == nil && ok {
			samples = append(samples, float64(elapsed)/float64(time.Millisecond))
		} else if e != nil {
			r.Error = fmt.Sprintf("%s: %v", name, e)
		} else {
			r.Error = name + ": no IPv4 records"
		}
	}
	r.Replies = len(samples)
	if len(samples) > 0 {
		sort.Float64s(samples)
		r.Median = samples[len(samples)/2]
		if len(samples)%2 == 0 {
			r.Median = (samples[len(samples)/2-1] + r.Median) / 2
		}
	}
}
