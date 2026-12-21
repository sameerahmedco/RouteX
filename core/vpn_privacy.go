package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type privacyReport struct {
	State          string `json:"state"`
	Detail         string `json:"detail"`
	Eligible       bool   `json:"eligible"`
	IPv6Configured bool   `json:"ipv6_configured"`
}

// This is inspection of a saved configuration, NOT a live WFP firewall check.
// Full mode enforces one peer, literal IPv4 /0, DNS, and no Table=off.
func inspectVPNPrivacy(old Relay, read func(string) ([]byte, error)) (privacyReport, error) {
	r := privacyReport{State: "Not connected", Detail: "No RouteX-managed VPN. External VPNs and firewall rules are not inspected."}
	if old.Name == "" {
		return r, nil
	}
	if old.State != "running" {
		r.State = "Needs attention"
		r.Detail = "Saved VPN service is not running. Traffic may use your ISP; reconnect or disconnect explicitly."
		return r, nil
	}
	r.State = "Not verified"
	r.Detail = "Split tunnel only: other traffic can use the normal connection."
	if old.Mode != "full" {
		return r, nil
	}
	name, e := configName(old.Config)
	if e != nil || name != old.Name {
		return r, fmt.Errorf("Saved VPN configuration identity is invalid")
	}
	target, e := ipv4(old.Target)
	if e != nil {
		return r, e
	}
	b, e := read(old.Config)
	if e != nil {
		return r, fmt.Errorf("Cannot inspect saved VPN configuration: %w", e)
	}
	endpoint, e := validateConfigMode(string(b), target, "full")
	if e != nil || endpoint != old.Endpoint || old.Endpoint == "" {
		r.Detail = "Saved configuration does not match the tracked full-tunnel requirements. No blocking claim can be made."
		return r, nil
	}
	r.Eligible = true
	r.State = "Blocking eligible"
	r.Detail = "Saved full-tunnel settings meet WireGuard's block-untunneled-traffic requirements. The running firewall and loaded configuration have not been verified; stopping the service can remove blocking."
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		p := strings.SplitN(line, "=", 2)
		if len(p) == 2 && strings.TrimSpace(p[0]) == "AllowedIPs" {
			for _, v := range strings.Split(p[1], ",") {
				if strings.TrimSpace(v) == "::/0" {
					r.IPv6Configured = true
				}
			}
		}
	}
	return r, nil
}
func (n *nativeEngine) privacyDispatch() (int, json.RawMessage) {
	if !n.route.TryLock() {
		return 429, json.RawMessage(`{"error":"Wait for the current route operation before inspecting VPN protection"}`)
	}
	defer n.route.Unlock()
	var old Relay
	if e := n.req("relay/active", Request{}, &old); e != nil {
		return nativeError(e)
	}
	r, e := inspectVPNPrivacy(old, readFreeConfig)
	if e != nil {
		return nativeError(e)
	}
	return jsonReply(r)
}

// Default recovery does not tear down a running service. A missing or stopped
// service can be recovered; automatic failover/restart remains explicit opt-in.
func deferRunningRestart(mode, state string) bool {
	return (mode == "" || mode == "safe") && state == "running"
}
