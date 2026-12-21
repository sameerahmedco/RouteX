package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type healthRow struct {
	Tool   string `json:"tool"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

func healthResult(tool, state, detail string) healthRow { return healthRow{tool, state, detail} }
func healthFile(text string) (string, error) {
	p, e := statePath("health.txt")
	if e != nil {
		return "", e
	}
	dir := filepath.Join(filepath.Dir(p), "Reports")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	f, e := os.CreateTemp(dir, "RouteX-health-*.txt")
	if e != nil {
		return "", e
	}
	name := f.Name()
	if _, e = f.WriteString(text); e != nil {
		f.Close()
		os.Remove(name)
		return "", e
	}
	if e = f.Close(); e != nil {
		os.Remove(name)
		return "", e
	}
	return name, nil
}
func (n *nativeEngine) healthCheck() (int, json.RawMessage) {
	pass := func(tool, detail string) healthRow { return healthResult(tool, "OK", detail) }
	need := func(tool, detail string) healthRow { return healthResult(tool, "ACTION", detail) }
	check := func(tool string, e error) healthRow {
		if e == nil {
			return pass(tool, "Read-only operation succeeded")
		}
		return need(tool, e.Error())
	}
	checks := []func() healthRow{
		func() healthRow {
			var v PCStats
			e := n.req("pc/status", Request{}, &v)
			if e != nil {
				return check("System metrics", e)
			}
			if v.Total == 0 || v.DiskTotal == 0 {
				return need("System metrics", "Some RAM or system-drive data unavailable; check Windows")
			}
			return pass("System metrics", "Memory and storage read; CPU/GPU samples may need time")
		},
		func() healthRow {
			var v BoostStatus
			e := n.req("boost/status", Request{}, &v)
			if e != nil {
				return check("Performance", e)
			}
			if v.Managed {
				return need("Performance", "Saved power recovery exists; Restore if no longer needed")
			}
			if !v.Available {
				return need("Performance", "High performance plan unavailable; use Windows power settings")
			}
			return pass("Performance", "Power plan read; no settings changed")
		},
		func() healthRow {
			var v TempResult
			e := n.req("pc/temp-scan", Request{}, &v)
			if e != nil {
				return check("Storage cleanup", e)
			}
			return pass("Storage cleanup", fmt.Sprintf("Scan only: %d eligible, %d skipped. Deletion not exercised", v.Count, v.Skipped))
		},
		func() healthRow {
			var v []BackgroundApp
			e := n.req("pc/apps", Request{}, &v)
			if e != nil {
				return check("Memory tools", e)
			}
			return pass("Memory tools", fmt.Sprintf("%d supported app windows; closing not exercised", len(v)))
		},
		func() healthRow {
			var v []map[string]any
			e := n.req("adapters", Request{}, &v)
			if e != nil {
				return check("Network adapters", e)
			}
			if len(v) == 0 {
				return need("Network adapters", "No non-loopback adapters found")
			}
			return pass("Network adapters", fmt.Sprintf("%d adapters enumerated", len(v)))
		},
		func() healthRow {
			v, e := ping(netip.MustParseAddr("1.1.1.1"))
			if e != nil {
				return check("Latency", e)
			}
			if !v.OK {
				return need("Latency", "No ICMP reply; may be filtered, not proof of packet loss")
			}
			return pass("Latency", fmt.Sprintf("ICMP reply %.0f ms", v.MS))
		},
		func() healthRow {
			v := dnsCompare()
			good := 0
			for _, r := range v {
				if r.Replies == 3 {
					good++
				}
			}
			if good == 0 {
				return need("DNS", "No resolver completed all queries; check internet / port 53")
			}
			return pass("DNS", fmt.Sprintf("%d of %d resolvers answered all queries", good, len(v)))
		},
		func() healthRow {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			v, e := webCheck(ctx, nil)
			if e != nil {
				return check("Browsing / HTTPS", e)
			}
			return pass("Browsing / HTTPS", fmt.Sprintf("Verified HTTPS response: HTTP %d in %.0f ms; no HTTP proxy", v.Code, v.Total))
		},
		func() healthRow {
			connectivityMu.Lock()
			defer connectivityMu.Unlock()
			v, e := proxySnapshot()
			if e != nil {
				return check("Proxies", e)
			}
			if !v.Known || v.Recovery {
				return need("Proxies", v.Detail)
			}
			return pass("Proxies", fmt.Sprintf("%d saved endpoints; activation and reachability not tested", len(v.Routes)))
		},
		func() healthRow {
			v, e := loadFreeCatalog()
			if e != nil {
				return check("Free VPN catalog", e)
			}
			valid := 0
			for _, r := range v.Routes {
				if r.Error == "" {
					valid++
				}
			}
			if valid == 0 {
				return need("Free VPN catalog", "No valid imported provider configuration; import an official WireGuard .conf")
			}
			return pass("Free VPN catalog", fmt.Sprintf("%d valid of %d saved; live tunnels not tested", valid, len(v.Routes)))
		},
		func() healthRow {
			var v regionalCatalog
			e := n.req("regional/catalog", Request{}, &v)
			if e != nil {
				return check("Regional relays", e)
			}
			if len(v.Warnings) > 0 {
				return need("Regional relays", fmt.Sprintf("%d valid relays; %d catalog warning(s). %s", len(v.Relays), len(v.Warnings), v.Warnings[0]))
			}
			if len(v.Relays) == 0 {
				return need("Regional relays", "No authorized relays configured; direct path still available")
			}
			return pass("Regional relays", fmt.Sprintf("%d configurations discovered; relay reachability not tested", len(v.Relays)))
		},
		func() healthRow {
			if runtime.GOOS != "windows" {
				return need("VPN integration", "Requires native Windows")
			}
			for _, k := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
				if d := os.Getenv(k); d != "" {
					if f, e := os.Stat(filepath.Join(d, "WireGuard", "wireguard.exe")); e == nil && f.Mode().IsRegular() {
						var v Relay
						if e := n.req("relay/active", Request{}, &v); e != nil {
							return check("VPN integration", e)
						}
						if v.Name != "" && v.State != "running" {
							return need("VPN integration", "Tracked tunnel is not running; disconnect or recover it before reconnecting")
						}
						return pass("VPN integration", "WireGuard found; tracked status readable; live tunnel not tested")
					}
				}
			}
			return need("VPN integration", "Install the official WireGuard for Windows client")
		},
		func() healthRow {
			var v map[string]string
			e := n.req("qos/status", Request{}, &v)
			if e != nil {
				return check("Bandwidth", e)
			}
			return pass("Bandwidth", "Windows QoS status read; policy changes not exercised")
		},
		func() healthRow {
			var v map[string]bool
			e := n.req("games", Request{}, &v)
			if e != nil {
				return check("Optional gaming", e)
			}
			appDir, e := desktopDir()
			if e != nil {
				return check("Optional gaming", e)
			}
			if _, e = os.Stat(filepath.Join(appDir, "PresentMon.exe")); e != nil {
				return need("Optional gaming", "Game detection works; optional PresentMon.exe missing")
			}
			return pass("Optional gaming", "Process scan and dependency check; FPS capture not exercised")
		},
		func() healthRow {
			labHistoryMu.Lock()
			defer labHistoryMu.Unlock()
			v, e := labHistory()
			if e != nil {
				return check("Connection Lab", e)
			}
			return pass("Connection Lab", fmt.Sprintf("History readable (%d saved tests); run comparison for live proxy benchmarks", len(v)))
		},
		func() healthRow {
			var v []Profile
			e := n.req("profiles", Request{}, &v)
			if e != nil {
				return check("Connection profiles", e)
			}
			return pass("Connection profiles", fmt.Sprintf("%d saved profiles readable", len(v)))
		},
	}
	rows := make([]healthRow, len(checks))
	var wg sync.WaitGroup
	// Four lightweight workers; long system/network queries run independently.
	jobs := make(chan int)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				rows[j] = func() (r healthRow) {
					defer func() {
						if recover() != nil {
							r = need(fmt.Sprintf("Check %d", j+1), "Unexpected health-check error; retry and inspect Windows settings")
						}
					}()
					return checks[j]()
				}()
			}
		}()
	}
	for i := range checks {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	var summary, full strings.Builder
	fmt.Fprintf(&full, "RouteX health check | %s\r\nOS: %s/%s\r\nRead-only status and connection checks; no settings changed, no files cleaned. Catalog initialization may write local configuration data.\r\n\r\n", time.Now().Format(time.RFC3339), runtime.GOOS, runtime.GOARCH)
	ok := 0
	for _, r := range rows {
		if r.State == "OK" {
			ok++
		}
		fmt.Fprintf(&summary, "%s - %s\n", r.State, r.Tool)
		fmt.Fprintf(&full, "%s - %s: %s\r\n", r.State, r.Tool, r.Detail)
	}
	fmt.Fprintf(&full, "\r\n%d/%d checks OK. ACTION can mean a missing optional dependency, setup, or a failed test; it is not necessarily a defect. Windows mutation, traceroute, FPS capture, and live tunnel tests are manual.\r\n", ok, len(rows))
	path, e := healthFile(full.String())
	warning := ""
	if e != nil {
		warning = "Could not write report: " + e.Error()
	}
	b, _ := json.Marshal(map[string]any{"rows": rows, "summary": summary.String(), "report": path, "warning": warning, "ok": ok, "total": len(rows)})
	return 200, b
}
