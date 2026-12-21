package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
)

// All writes are explicit opt-ins. Storage is review-only; DNS application is optional.
// A required VPN is a preference for this selection, NOT a kill switch.
type smartOptions struct {
	DiagnoseOnly bool   `json:"diagnose_only"`
	Route        bool   `json:"route"`
	DNS          bool   `json:"dns"`
	ApplyDNS     bool   `json:"apply_dns"`
	Web          bool   `json:"web"`
	Power        bool   `json:"power"`
	Storage      bool   `json:"storage"`
	Bandwidth    bool   `json:"bandwidth"`
	RequireVPN   bool   `json:"require_vpn"`
	Mode         string `json:"mode"`
}
type smartRow struct {
	Tool   string `json:"tool"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}
type smartReport struct {
	Running   bool       `json:"running"`
	Cancelled bool       `json:"cancelled"`
	Summary   string     `json:"summary"`
	Rows      []smartRow `json:"rows"`
}

func jsonReply(v any) (int, json.RawMessage) {
	b, e := json.Marshal(v)
	if e != nil {
		return nativeError(e)
	}
	return 200, b
}
func (n *nativeEngine) smartStatus() (int, json.RawMessage) {
	n.smartMu.Lock()
	defer n.smartMu.Unlock()
	return jsonReply(n.smart)
}
func (n *nativeEngine) publishSmart(r smartReport) {
	n.smartMu.Lock()
	defer n.smartMu.Unlock()
	r.Rows = append([]smartRow(nil), r.Rows...)
	n.smart = r
}
func (n *nativeEngine) stopSmart() bool {
	n.smartMu.Lock()
	defer n.smartMu.Unlock()
	if n.smartCancel == nil {
		return false
	}
	n.smartCancel()
	return true
}
func chooseRouteWinner(baseline routeStats, sorted []routeStats, requireVPN bool) routeStats {
	for _, v := range sorted {
		if v.Config == "" || v.Replies < 16 || !validRouteQuality(v) || (baseline.WebChecked && (!v.WebChecked || !v.WebOK)) {
			continue
		}
		if requireVPN || (baseline.WebChecked && !baseline.WebOK && v.WebOK) || routeMeaningfullyBetter(v, baseline) {
			return v
		}
	}
	return baseline
}

// Avoid trading a tiny latency win for much worse jitter or average delay.
func validRouteQuality(v routeStats) bool {
	for _, value := range []float64{v.Loss, v.Avg, v.P95, v.Jitter} {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
			return false
		}
	}
	return v.Loss <= 100 && v.Avg <= 10000 && v.P95 <= 10000 && v.Jitter <= 10000
}
func routeMeaningfullyBetter(v, b routeStats) bool {
	if !validRouteQuality(v) || !validRouteQuality(b) || v.Replies < 16 || !better(v, b) {
		return false
	}
	if b.Replies < 16 {
		return v.Replies >= 16
	}
	// One or two fewer missed pings must not buy a large latency regression.
	// Even on lossy routes retain an upper bound on tail delay and jitter.
	if v.P95 > b.P95+math.Max(8, b.P95*.15) || v.Avg > b.Avg+math.Max(5, b.Avg*.15) || v.Jitter > b.Jitter+math.Max(5, b.Jitter*.25) {
		return false
	}
	if v.Loss < b.Loss {
		return true
	}
	return v.P95+math.Max(3, b.P95*.05) < b.P95 || v.Jitter+3 < b.Jitter
}
func validateSmart(q *smartOptions) error {
	mode, e := selectionMode(q.Mode)
	if e != nil {
		return e
	}
	q.Mode = mode
	if q.DiagnoseOnly {
		if q.RequireVPN || q.ApplyDNS {
			return errors.New("Diagnosis cannot connect a VPN or change DNS")
		}
		q.Mode = "direct"
	}
	if q.Mode != "free" && q.Mode != "all" && q.Mode != "direct" {
		return errors.New("Select Free or All routes")
	}
	if q.ApplyDNS && !q.DNS {
		return errors.New("Enable DNS optimization before requesting DNS changes")
	}
	if q.RequireVPN && q.ApplyDNS {
		return errors.New("DNS changes are not available in VPN-only mode")
	}
	if q.RequireVPN && (!q.Route || q.Mode == "direct") {
		return errors.New("Enable route comparison and select Free or All to connect a VPN")
	}
	if !q.Route && !q.DNS && !q.Web && !q.Power && !q.Storage && !q.Bandwidth {
		return errors.New("Select at least one optimization tool")
	}
	return nil
}
func dnsAdvice(rows []dnsResult) (string, string) {
	var best *dnsResult
	for i := range rows {
		r := &rows[i]
		if r.Replies == 3 && r.Median >= 0 && !math.IsNaN(r.Median) && !math.IsInf(r.Median, 0) && (best == nil || r.Median < best.Median) {
			best = r
		}
	}
	if best == nil {
		return "error", "No resolver answered all three test domains. Check internet and DNS settings; no settings changed."
	}
	if best.Name == "Current system resolver" {
		return "done", fmt.Sprintf("Current DNS answered all test queries (%.0f ms median). No DNS change needed for this sample.", best.Median)
	}
	return "advice", fmt.Sprintf("%s (%s) was fastest at %.0f ms median. Review DNS comparison and Windows network settings; no DNS settings changed.", best.Name, best.Address, best.Median)
}

type smartStep func(context.Context) (string, string)

func executeSmart(ctx context.Context, q smartOptions, steps []smartStep, publish func(smartReport)) smartReport {
	names := []string{"Internet / VPN", "DNS comparison", "Website check", "PC performance", "Storage review", "Background uploads"}
	enabled := []bool{q.Route, q.DNS, q.Web, q.Power, q.Storage, q.Bandwidth}
	r := smartReport{Running: true, Summary: "Running selected tools. Review each result below.", Rows: make([]smartRow, len(names))}
	for i, name := range names {
		r.Rows[i] = smartRow{Tool: name, State: "pending"}
		if !enabled[i] {
			r.Rows[i].State = "skipped"
			r.Rows[i].Detail = "Not selected"
		}
	}
	publish(r)
	blocked := false
	for i := range names {
		if !enabled[i] {
			continue
		}
		if ctx.Err() != nil {
			r.Cancelled = true
			r.Rows[i].State = "cancelled"
			r.Rows[i].Detail = "Not started; cancellation requested."
			publish(r)
			continue
		}
		if blocked {
			r.Rows[i].State = "skipped"
			r.Rows[i].Detail = "Required VPN was not verified. Connect a VPN and retry."
			publish(r)
			continue
		}
		r.Rows[i].State = "running"
		r.Rows[i].Detail = "Checking..."
		publish(r)
		state, detail := steps[i](ctx)
		if state == "error" {
			_, hint := errorAdvice(400, detail)
			detail += " " + hint
		}
		if len(detail) > 750 {
			detail = detail[:750]
		}
		r.Rows[i].State = state
		r.Rows[i].Detail = detail
		if ctx.Err() != nil {
			r.Cancelled = true
		}
		if i == 0 && q.RequireVPN && state != "changed" && state != "done" {
			blocked = true
		}
		publish(r)
	}
	r.Running = false
	changes, failures, review := 0, 0, 0
	for _, row := range r.Rows {
		switch row.State {
		case "changed":
			changes++
		case "error":
			failures++
		case "advice":
			review++
		}
	}
	if r.Cancelled {
		r.Summary = "Stopped. Completed changes may remain active; use Settings to restore them. Review every result."
	} else {
		r.Summary = fmt.Sprintf("Finished: %d applied, %d need attention, %d suggestions. Review individual results.", changes, failures, review)
	}
	publish(r)
	return r
}
func (n *nativeEngine) runSmart(data json.RawMessage) (int, json.RawMessage) {
	var q smartOptions
	if e := json.Unmarshal(data, &q); e != nil {
		return nativeError(e)
	}
	if e := validateSmart(&q); e != nil {
		return nativeError(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Minute)
	n.smartMu.Lock()
	n.smartCancel = cancel
	n.smartMu.Unlock()
	defer func() { cancel(); n.smartMu.Lock(); n.smartCancel = nil; n.smartMu.Unlock() }()
	// smartGate is held by dispatch for this full sequence; ordinary tool writes cannot interleave.
	steps := []smartStep{
		func(ctx context.Context) (string, string) { return n.smartRoute(ctx, q) },
		func(ctx context.Context) (string, string) {
			if !q.ApplyDNS {
				return dnsAdvice(dnsCompare())
			}
			// Existing RouteX DNS safeguards (route lock, WARP, relay and compatible
			// DHCP adapter checks) also apply inside Smart Optimize.
			var current dnsManagedReply
			code, body := n.dnsManagedDispatchContext(ctx, "dns/status")
			if code != 200 || json.Unmarshal(body, &current) != nil {
				return "error", "DNS recovery status could not be checked; no change attempted."
			}
			if current.Managed {
				return "advice", "A previous DNS change is saved. Restore it in RouteX before applying another."
			}
			code, body = n.dnsManagedDispatchContext(ctx, "dns/apply")
			if ctx.Err() != nil && code != 200 {
				return "cancelled", "DNS operation stopped. Check recovery if a change had started."
			}
			if code != 200 {
				var v map[string]string
				_ = json.Unmarshal(body, &v)
				return "error", v["error"]
			}
			var v dnsManagedReply
			if e := json.Unmarshal(body, &v); e != nil {
				return "error", "DNS result could not be verified."
			}
			if v.Managed {
				return "changed", v.Message
			}
			return "done", v.Message
		},
		func(ctx context.Context) (string, string) {
			v, e := webCheck(ctx, nil)
			if e != nil {
				return "error", e.Error()
			}
			return "done", fmt.Sprintf("Verified HTTPS response: %.0f ms (HTTP %d). This is a small request, not a throughput test.", v.Total, v.Code)
		},
		func(ctx context.Context) (string, string) {
			var before, after BoostStatus
			if e := n.req("boost/status", Request{}, &before); e != nil {
				return "error", e.Error()
			}
			if q.DiagnoseOnly {
				return "done", before.Detail + ". Diagnosis did not change the power plan."
			}
			if before.Active == highPerformance {
				return "done", "High performance plan is already active; no change made."
			}
			if !before.Available {
				return "advice", "High performance is not offered by Windows on this PC. Open Windows power settings."
			}
			if ctx.Err() != nil {
				return "cancelled", "Power change not started."
			}
			if e := n.req("boost/apply", Request{}, &after); e != nil {
				return "error", e.Error()
			}
			if !after.Managed || after.Active != highPerformance {
				return "error", "Power plan change not verified; review Restore power plan."
			}
			return "changed", "High performance plan enabled. Original plan saved; restore from PC Care or Settings. May increase power and heat."
		},
		func(ctx context.Context) (string, string) {
			var v TempResult
			if e := n.req("pc/temp-scan", Request{}, &v); e != nil {
				return "error", e.Error()
			}
			if v.Count == 0 {
				return "done", fmt.Sprintf("No eligible old temp files found. %d entries skipped. Nothing deleted.", v.Skipped)
			}
			return "advice", fmt.Sprintf("%d eligible files (%.1f MB); %d entries skipped. Open Clean storage to review and confirm deletion.", v.Count, float64(v.Bytes)/(1024*1024), v.Skipped)
		},
		func(ctx context.Context) (string, string) {
			r := n.testLoad(ctx, !q.DiagnoseOnly)
			state := r.State
			if state == "stable" {
				state = "done"
			}
			if state == "inconclusive" {
				state = "advice"
			}
			return state, r.Message

		},
	}
	return jsonReply(executeSmart(ctx, q, steps, n.publishSmart))
}
func (n *nativeEngine) smartRoute(ctx context.Context, q smartOptions) (string, string) {
	var active Relay
	if e := n.req("relay/active", Request{}, &active); e != nil {
		return "error", e.Error()
	}
	if active.Name != "" {
		if active.State != "running" {
			return "error", "A tracked VPN needs recovery. Open VPN and disconnect it before retrying."
		}
		if q.RequireVPN && active.Mode != "full" {
			return "error", "The current split tunnel is not a full VPN. Disconnect it before connecting a full VPN."
		}
		if _, e := webCheck(ctx, nil); e != nil {
			return "error", fmt.Sprintf("Existing VPN kept, but HTTPS failed: %v", e)
		}
		return "done", "Existing RouteX VPN kept; HTTPS responded. Disconnect first to compare alternate routes. This does not verify leaks."
	}
	b, _ := json.Marshal(Request{Target: "1.1.1.1", Name: "riyadh", Mode: q.Mode, RequireVPN: q.RequireVPN, VerifyWeb: true})
	code, raw := n.benchmarkContext(ctx, b)
	if code != 200 {
		var v map[string]string
		_ = json.Unmarshal(raw, &v)
		if ctx.Err() != nil {
			return "cancelled", v["error"]
		}
		return "error", v["error"]
	}
	var result struct {
		Selected       routeStats `json:"selected"`
		CandidateCount int        `json:"candidate_count"`
		Warning        string     `json:"warning"`
	}
	if e := json.Unmarshal(raw, &result); e != nil {
		return "error", e.Error()
	}
	if result.Warning != "" {
		return "advice", result.Warning
	}
	v := result.Selected
	if v.Replies < 16 {
		return "advice", fmt.Sprintf("Only %d/20 ICMP replies. Measurement inconclusive; check HTTPS too.", v.Replies)
	}
	if v.Config != "" {
		return "changed", fmt.Sprintf("Connected to %s; %.0f ms average, %.0f%% ICMP no-reply during comparison. Final HTTPS check passed. Not a leak test.", v.Name, v.Avg, v.Loss)
	}
	if v.WebChecked && !v.WebOK {
		return "error", "The current path returned ICMP replies, but HTTPS verification failed. No alternative was connected. Check Internet or add a trusted VPN."
	}
	if q.DiagnoseOnly || q.Mode == "direct" {
		return "done", fmt.Sprintf("Current connection: %.0f ms average, %.0f%% ICMP no-reply. No route change attempted.", v.Avg, v.Loss)
	}
	if result.CandidateCount == 0 {
		return "advice", fmt.Sprintf("Current path: %.0f ms, %.0f%% ICMP no-reply. No VPN alternatives configured; add a trusted free VPN to compare routes.", v.Avg, v.Loss)
	}
	return "done", fmt.Sprintf("Kept current path: %.0f ms, %.0f%% ICMP no-reply. No tested VPN showed a verified improvement.", v.Avg, v.Loss)
}
