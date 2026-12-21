package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// Stable error categories and recovery guidance for the native client. Preserve
// the original operation-specific detail; never replace a failure with success.
func errorAdvice(status int, message string) (string, string) {
	s := strings.ToLower(message)
	has := func(parts ...string) bool {
		for _, part := range parts {
			if strings.Contains(s, part) {
				return true
			}
		}
		return false
	}
	switch {
	case has("recovery record", "recovery required", "restore", "partially applied", "some policies may"):
		return "RECOVERY", "Review the tool's Restore or Clear control before retrying. Do not delete saved recovery files."
	case status == 429 || has("already running", "in progress", "current route operation", "operation is running", "engine is busy", "route change in progress"):
		return "BUSY", "Wait for the current operation or cancel its benchmark. Retry once it finishes."
	case has("cancelled", "canceled"):
		return "CANCELLED", "Check the final connection status before starting another operation."
	case has("not tracked by routex"):
		return "CONFLICT", "Only RouteX-managed tunnels can be disconnected here. Use the official WireGuard client for other tunnels."
	case has("presentmon", "official wireguard", "not installed", "require windows", "only on windows", "not found; launch", "high performance plan is unavailable"):
		return "DEPENDENCY", "Install the required official component or use Windows Settings. See the tool's instructions."
	case has("administrator", "access is denied", "permission", "elevation", "privilege"):
		return "PERMISSION", "Approve Windows elevation if requested and check that your account can perform this action."
	case has("certificate", "x509", "tls handshake"):
		return "TLS", "Check your PC clock, certificate trust and proxy. RouteX does not bypass TLS validation."
	case has("timeout", "timed out", "deadline exceeded", "time limit"):
		return "TIMEOUT", "Check your connection or Windows service, then retry. For settings changes, verify current status first."
	case has("proxy authentication failed"):
		return "AUTH", "Check the credentials and proxy authentication method. Credentials are not saved by RouteX."
	case has("no such host", "dns lookup", "connection refused", "network is unreachable", "no route to host", "https connection test failed", "http 407"):
		return "NETWORK", "Verify the hostname, internet connection and trusted proxy endpoint. Use the authenticated proxy test for endpoints requiring a username and password."
	case has("windows query failed", "could not start windows query", "could not enumerate application windows", "windows session query failed", "exit status"):
		return "SYSTEM", "Retry the tool, check Windows permissions and services, or run Diagnostics > Tool health check. No success is assumed."
	case has("saved data", "invalid proxy catalog", "invalid connection history"):
		return "STORAGE", "Back up your RouteX settings directory and inspect the reported file. Do not remove recovery records."
	case status == 409:
		return "CONFLICT", "Resolve the conflicting tool or connection first, then retry."
	case status == 404:
		return "UNKNOWN_TOOL", "Download a fresh matching RouteX.exe."
	case status >= 500:
		return "SYSTEM", "Check Windows settings and permissions, then use Diagnostics > Run health check."
	default:
		return "CHECK_INPUT", "Review the error and the selected tool's inputs before retrying."
	}
}
func safeDispatch(n *nativeEngine, r nativeRequest) (status int, body json.RawMessage) {
	defer func() {
		if recover() != nil {
			status = 500
			body = json.RawMessage(`{"error":"Unexpected local engine error. Verify settings before retrying."}`)
		}
		if status != 200 {
			var v map[string]any
			if json.Unmarshal(body, &v) != nil || v == nil {
				v = map[string]any{}
			}
			msg, _ := v["error"].(string)
			if msg == "" {
				msg = fmt.Sprintf("Operation failed (status %d)", status)
			}
			if strings.HasPrefix(strings.ToLower(msg), "exit status ") {
				label := map[string]string{"pc/apps": "Application scan", "pc/close": "Application close", "qos/status": "Bandwidth policy query", "boost/status": "Power plan query", "boost/apply": "Performance mode", "boost/restore": "Power plan recovery"}[r.Op]
				if label == "" {
					label = "Windows operation"
				}
				msg = label + " failed (" + msg + "). Check Windows permissions or services and retry."
			}
			code, hint := errorAdvice(status, msg)
			v["error"], v["code"], v["hint"] = msg, code, hint
			body, _ = json.Marshal(v)
		}
		n.activity.record(r.Op, status, body, time.Now())
	}()
	if len(r.Data) > 64*1024 {
		return nativeError(errors.New("Request exceeds the 64 KiB input limit"))
	}
	return n.dispatch(r)
}

// Backpressure with a reserved cancellation path: never block the pipe reader
// waiting for a worker. The UI receives a busy reply for every rejected request.
func serveNative(n *nativeEngine, in *bufio.Scanner, writer io.Writer) {
	var wg sync.WaitGroup
	var out sync.Mutex
	enc := json.NewEncoder(writer)
	send := func(r nativeRequest, s int, b json.RawMessage) {
		out.Lock()
		defer out.Unlock()
		_ = enc.Encode(nativeResponse{r.ID, r.Op, s, b})
	}
	sem := make(chan struct{}, 8)
	for in.Scan() {
		var r nativeRequest
		if e := json.Unmarshal(in.Bytes(), &r); e != nil || r.ID < 1 {
			if r.ID > 0 {
				send(r, 400, json.RawMessage(`{"error":"Malformed native request","code":"CHECK_INPUT","hint":"Restart RouteX if this persists."}`))
			}
			continue
		}
		if r.Op == "native/cancel" || r.Op == "smart/status" {
			s, b := safeDispatch(n, r)
			send(r, s, b)
			continue
		}
		// Shutdown is exclusive. Do not acknowledge exit while another tool is
		// still changing settings, and do not admit new work after success.
		if r.Op == "quit" {
			if len(sem) != 0 {
				send(r, 429, json.RawMessage(`{"error":"Engine is busy; shutdown was not started","code":"BUSY","hint":"Wait for current tools to finish, then close again."}`))
				continue
			}
			status, body := safeDispatch(n, r)
			send(r, status, body)
			if status == 200 {
				break
			}
			continue
		}
		select {
		case sem <- struct{}{}:
			wg.Add(1)
			go func(r nativeRequest) {
				defer wg.Done()
				defer func() { <-sem }()
				s, b := safeDispatch(n, r)
				send(r, s, b)
			}(r)
		default:
			send(r, 429, json.RawMessage(`{"error":"RouteX engine is busy; request not started","code":"BUSY","hint":"Wait for current tools to finish and retry."}`))
		}
	}
	// Parent disconnected: cancel a cancellable benchmark and allow its cleanup.
	n.auto.Lock()
	if n.cancel != nil {
		n.cancel()
	}
	n.auto.Unlock()
	n.stopSmart()
	wg.Wait()
	n.history.finish()
	n.app.boostMu.Lock()
	_, _ = restoreAllPriorities()
	n.app.boostMu.Unlock()
	// The parent may have crashed or been closed forcibly. Restore only an owned
	// session proxy, without overwriting externally modified settings.
	connectivityMu.Lock()
	if activeProxySession != nil {
		_ = restoreManagedProxy()
		stopProxySession()
	}
	connectivityMu.Unlock()
}
