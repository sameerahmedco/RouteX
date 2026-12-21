package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Profile struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Config string `json:"config"`
	Mode   string `json:"mode,omitempty"`
}
type Request struct {
	Target     string `json:"target"`
	Config     string `json:"config"`
	Name       string `json:"name"`
	Mode       string `json:"mode"`
	RequireVPN bool   `json:"require_vpn,omitempty"`
	VerifyWeb  bool   `json:"verify_web,omitempty"`
}
type Probe struct {
	OK    bool    `json:"ok"`
	MS    float64 `json:"ms"`
	Error string  `json:"error,omitempty"`
}
type Relay struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	Target   string `json:"target"`
	State    string `json:"state"`
	Mode     string `json:"mode,omitempty"`
	Config   string `json:"config,omitempty"`
}
type App struct {
	token, host               string
	relayMu, probeMu, traceMu sync.Mutex
	settingsMu, catalogMu     sync.Mutex
	boostMu                   sync.Mutex
	fpsMu, qosMu              sync.Mutex
	pcOpMu                    sync.Mutex
	lastProbe                 time.Time
	activeName                string
	quit                      chan struct{}
	quitOnce                  sync.Once
}

func ipv4(s string) (netip.Addr, error) {
	a, e := netip.ParseAddr(strings.TrimSpace(s))
	if e != nil || !a.Is4() || a.IsUnspecified() || a.IsMulticast() || a.String() == "255.255.255.255" {
		return netip.Addr{}, errors.New("Enter a valid unicast IPv4 address")
	}
	return a, nil
}
func resolve(ctx context.Context, s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if a, e := ipv4(s); e == nil {
		return []string{a.String()}, nil
	}
	if len(s) == 0 || len(s) > 253 || strings.ContainsAny(s, " /\\:@?#\r\n\t") {
		return nil, errors.New("Enter a hostname or IPv4 address, without a URL or port")
	}
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, e := net.DefaultResolver.LookupNetIP(c, "ip4", s)
	if e != nil {
		return nil, fmt.Errorf("DNS lookup failed: %w", e)
	}
	out := []string{}
	seen := map[string]bool{}
	for _, a := range addrs {
		if b, e := ipv4(a.String()); e == nil && !seen[b.String()] {
			out = append(out, b.String())
			seen[b.String()] = true
		}
	}
	if len(out) == 0 {
		return nil, errors.New("No usable IPv4 addresses found")
	}
	return out, nil
}
func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code int, e error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	reply(w, map[string]string{"error": e.Error()})
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return errors.New("JSON required")
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return errors.New("Invalid request")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("Invalid request")
	}
	return nil
}
func (a *App) auth(r *http.Request) bool {
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+a.token)) == 1 && (r.Header.Get("Origin") == "" || r.Header.Get("Origin") == "http://"+a.host)
}
func settingsPath() (string, error) {
	d, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(d, "RouteX", "profiles.json"), nil
}
func loadProfiles() ([]Profile, error) {
	p, e := settingsPath()
	if e != nil {
		return nil, e
	}
	b, e := readBoundedFile(p, 128*1024)
	if os.IsNotExist(e) {
		return []Profile{}, nil
	}
	if e != nil {
		return nil, e
	}
	if len(b) > 128*1024 {
		return nil, errors.New("Profiles file is too large")
	}
	var v []Profile
	if e = json.Unmarshal(b, &v); e != nil {
		return nil, e
	}
	if v == nil {
		v = []Profile{}
	}
	return v, nil
}
func saveProfiles(v []Profile) error {
	if len(v) > 40 {
		return errors.New("Maximum 40 profiles")
	}
	for _, p := range v {
		if len(strings.TrimSpace(p.Name)) == 0 || len(p.Name) > 80 || len(p.Config) > 2048 {
			return errors.New("Invalid profile")
		}
		if p.Mode != "" && p.Mode != "full" && p.Mode != "split" {
			return errors.New("Invalid routing mode")
		}
		if _, e := ipv4(p.Target); e != nil {
			return e
		}
	}
	p, e := settingsPath()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), "profiles-*.tmp")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if len(b) > 128*1024 {
		f.Close()
		return errors.New("Profiles file would exceed 128 KiB")
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(tmp, p)
}
func (a *App) handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	if r.Host != a.host {
		http.Error(w, "Invalid host", 403)
		return
	}
	if !a.auth(r) {
		fail(w, 403, errors.New("Invalid local session. Relaunch RouteX."))
		return
	}
	if r.Method != "POST" {
		fail(w, 405, errors.New("POST required"))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	var q Request
	switch r.URL.Path {
	case "/api/profiles/save":
		var v []Profile
		if e := decode(w, r, &v); e != nil {
			fail(w, 400, e)
			return
		}
		a.settingsMu.Lock()
		defer a.settingsMu.Unlock()
		if e := saveProfiles(v); e != nil {
			fail(w, 400, e)
			return
		}
		reply(w, map[string]bool{"ok": true})
		return
	default:
		if e := decode(w, r, &q); e != nil {
			fail(w, 400, e)
			return
		}
	}
	switch r.URL.Path {
	case "/api/pc/status", "/api/pc/temp-scan", "/api/pc/temp-clean", "/api/pc/apps", "/api/pc/close", "/api/game/launch":
		if r.URL.Path != "/api/pc/status" && !a.pcOpMu.TryLock() {
			fail(w, 409, errors.New("Another PC operation is running"))
			return
		}
		if r.URL.Path != "/api/pc/status" {
			defer a.pcOpMu.Unlock()
		}
		var v any
		var e error
		switch r.URL.Path {
		case "/api/pc/status":
			v, e = pcStats()
		case "/api/pc/temp-scan", "/api/pc/temp-clean":
			v, e = tempAction(r.URL.Path == "/api/pc/temp-clean")
		case "/api/pc/apps":
			v, e = backgroundApps()
		case "/api/pc/close":
			e = closeBackground(q.Name)
			v = map[string]bool{"ok": true}
		case "/api/game/launch":
			if !a.relayMu.TryLock() {
				fail(w, 409, errors.New("Wait for routing operation to finish"))
				return
			}
			defer a.relayMu.Unlock()
			e = launchGame(q.Name)
			v = map[string]bool{"ok": true}
		}
		if e != nil {
			fail(w, 400, e)
			return
		}
		reply(w, v)
	case "/api/regional/catalog":
		a.catalogMu.Lock()
		defer a.catalogMu.Unlock()
		v, e := loadRegional()
		if e != nil {
			fail(w, 500, e)
			return
		}
		reply(w, v)
	case "/api/warp/status", "/api/warp/benchmark", "/api/warp/restore":
		if !a.relayMu.TryLock() {
			fail(w, 409, errors.New("Another routing operation is running"))
			return
		}
		defer a.relayMu.Unlock()
		owned, e := managedWarp()
		if e != nil {
			fail(w, 500, e)
			return
		}
		ops := defaultWarpOps()
		if r.URL.Path == "/api/warp/status" {
			v := WarpState{Installed: warpPath() != "", Managed: owned, State: "not installed"}
			if v.Installed {
				v.State, e = ops.status(r.Context())
				if e != nil {
					v.State = "unknown"
				}
			}
			reply(w, v)
			return
		}
		if r.URL.Path == "/api/warp/restore" {
			if !owned {
				fail(w, 409, errors.New("No RouteX-owned WARP session; use the official WARP client"))
				return
			}
			g, e := detectGames()
			if e != nil || g["valorant"] || g["cs2"] {
				fail(w, 409, errors.New("Close Valorant and CS2 before restoring the route; for emergency disconnect use the WARP client"))
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if e = restoreWarp(ctx, ops); e != nil {
				fail(w, 500, e)
				return
			}
			reply(w, map[string]bool{"ok": true})
			return
		}
		if owned {
			fail(w, 409, errors.New("Restore direct from the previous WARP session first"))
			return
		}
		old, e := recoverRelay()
		if e != nil || old.Name != "" {
			fail(w, 409, errors.New("Disconnect any RouteX WireGuard tunnel before WARP benchmarking"))
			return
		}
		g, e := detectGames()
		if e != nil || g["valorant"] || g["cs2"] {
			fail(w, 409, errors.New("Close Valorant and CS2 before benchmarking"))
			return
		}
		ip, e := ipv4(q.Target)
		if e != nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			fail(w, 400, errors.New("Enter a public responsive IPv4 target"))
			return
		}
		if !a.probeMu.TryLock() {
			fail(w, 409, errors.New("Stop live monitoring before benchmarking"))
			return
		}
		defer a.probeMu.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 105*time.Second)
		defer cancel()
		v, e := benchmarkWarp(ctx, ops, ip)
		if e != nil {
			fail(w, 400, e)
			return
		}
		reply(w, v)
	case "/api/fps/capture":
		if !a.fpsMu.TryLock() {
			fail(w, 409, errors.New("FPS capture already running"))
			return
		}
		defer a.fpsMu.Unlock()
		v, e := fpsCapture(q.Name)
		if e != nil {
			fail(w, 400, e)
			return
		}
		reply(w, v)
	case "/api/qos/apply", "/api/qos/release", "/api/qos/clear", "/api/qos/status":
		if !a.qosMu.TryLock() {
			fail(w, 409, errors.New("Bandwidth operation already running"))
			return
		}
		defer a.qosMu.Unlock()
		if r.URL.Path != "/api/qos/status" {
			action := strings.TrimPrefix(r.URL.Path, "/api/qos/")
			if e := qosChange(action, q.Name, q.Mode); e != nil {
				fail(w, 400, fmt.Errorf("Bandwidth operation failed; some policies may have changed. Refresh status or clear RouteX policies: %w", e))
				return
			}
		}
		v, e := qosList()
		if e != nil {
			if r.URL.Path == "/api/qos/status" {
				fail(w, 503, fmt.Errorf("Bandwidth policy status unavailable. Check Windows QoS support and permissions: %w", e))
			} else {
				fail(w, 503, fmt.Errorf("Bandwidth change may be partially applied; use Clear policies or elevated PowerShell Get-NetQosPolicy -PolicyStore ActiveStore to verify: %w", e))
			}
			return
		}
		reply(w, v)
	case "/api/boost/status", "/api/boost/apply", "/api/boost/restore", "/api/boost/settings":
		if !a.boostMu.TryLock() {
			fail(w, 409, errors.New("Performance operation already running"))
			return
		}
		defer a.boostMu.Unlock()
		if r.URL.Path == "/api/boost/settings" {
			if e := openGamingSettings(q.Name); e != nil {
				fail(w, 400, e)
				return
			}
			reply(w, map[string]bool{"ok": true})
			return
		}
		var e error
		if r.URL.Path == "/api/boost/apply" {
			e = applyBoost()
		} else if r.URL.Path == "/api/boost/restore" {
			e = restoreBoost()
		}
		if e != nil {
			fail(w, 400, e)
			return
		}
		v, e := boostStatus()
		if e != nil {
			fail(w, 500, e)
			return
		}
		reply(w, v)
	case "/api/games":
		v, e := detectGames()
		if e != nil {
			fail(w, 500, e)
			return
		}
		reply(w, v)
	case "/api/relay/active":
		if !a.relayMu.TryLock() {
			fail(w, 409, errors.New("Relay operation already running"))
			return
		}
		defer a.relayMu.Unlock()
		v, e := recoverRelay()
		if e != nil {
			fail(w, 500, e)
			return
		}
		a.activeName = v.Name
		reply(w, v)
	case "/api/resolve":
		v, e := resolve(r.Context(), q.Target)
		if e != nil {
			fail(w, 400, e)
			return
		}
		reply(w, v)
	case "/api/probe":
		ip, e := ipv4(q.Target)
		if e != nil {
			fail(w, 400, e)
			return
		}
		if !a.probeMu.TryLock() {
			fail(w, 429, errors.New("Probe already running"))
			return
		}
		defer a.probeMu.Unlock()
		if time.Since(a.lastProbe) < 400*time.Millisecond {
			fail(w, 429, errors.New("Please wait between probes"))
			return
		}
		a.lastProbe = time.Now()
		v, e := ping(ip)
		if e != nil {
			fail(w, 500, e)
			return
		}
		reply(w, v)
	case "/api/trace":
		ip, e := ipv4(q.Target)
		if e != nil {
			fail(w, 400, e)
			return
		}
		if !a.traceMu.TryLock() {
			fail(w, 429, errors.New("Trace already running"))
			return
		}
		defer a.traceMu.Unlock()
		out, e := trace(r.Context(), ip)
		if e != nil && out == "" {
			fail(w, 500, e)
			return
		}
		reply(w, map[string]string{"output": out, "note": errorText(e)})
	case "/api/adapters":
		list := []map[string]any{}
		v, e := net.Interfaces()
		if e != nil {
			fail(w, 500, e)
			return
		}
		for _, i := range v {
			if i.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, _ := i.Addrs()
			ips := []string{}
			for _, x := range addrs {
				ips = append(ips, x.String())
			}
			list = append(list, map[string]any{"name": i.Name, "up": i.Flags&net.FlagUp != 0, "mtu": i.MTU, "addresses": ips})
		}
		reply(w, list)
	case "/api/profiles":
		a.settingsMu.Lock()
		defer a.settingsMu.Unlock()
		v, e := loadProfiles()
		if e != nil {
			fail(w, 500, e)
			return
		}
		reply(w, v)
	case "/api/relay/reconnect":
		if !a.relayMu.TryLock() {
			fail(w, 409, errors.New("Relay operation already running"))
			return
		}
		defer a.relayMu.Unlock()
		old, e := recoverRelay()
		if e != nil {
			fail(w, 409, fmt.Errorf("VPN recovery record could not be read: %w", e))
			return
		}
		if e = restartTrackedRelay(old, validateRestart, wireguardAction, waitService); e != nil {
			fail(w, 409, fmt.Errorf("VPN recovery required; the original record is retained: %w", e))
			return
		}
		old.State = "running"
		a.activeName = old.Name
		reply(w, old)
	case "/api/relay/inspect", "/api/relay/connect", "/api/relay/disconnect", "/api/relay/status":
		if !a.relayMu.TryLock() {
			fail(w, 409, errors.New("Relay operation already running"))
			return
		}
		defer a.relayMu.Unlock()
		name, e := configName(q.Config)
		if e != nil {
			fail(w, 400, e)
			return
		}
		if r.URL.Path == "/api/relay/disconnect" {
			var tracked Relay
			owned, err := readState("relay.json", &tracked)
			if err != nil {
				fail(w, 500, err)
				return
			}
			if !owned || tracked.Name != name || tracked.Config != q.Config {
				fail(w, 409, errors.New("This tunnel is not tracked by RouteX. Use the official WireGuard client to manage it"))
				return
			}
		}
		state, e := serviceState(name)
		if e != nil {
			fail(w, 500, e)
			return
		}
		v := Relay{Name: name, State: state, Mode: q.Mode, Config: q.Config}
		if r.URL.Path == "/api/relay/status" {
			reply(w, v)
			return
		}
		if r.URL.Path == "/api/relay/disconnect" {

			if state == "not installed" {
				if e = forgetRelay(name); e != nil {
					fail(w, 500, e)
					return
				}
				if a.activeName == name {
					a.activeName = ""
				}
				reply(w, v)
				return
			}
			if e = wireguardAction(false, name); e != nil {
				fail(w, 500, e)
				return
			}
			v.State, e = waitService(name, "not installed")
			if e != nil {
				fail(w, 500, e)
				return
			}
			if e = forgetRelay(name); e != nil {
				fail(w, 500, e)
				return
			}
			if a.activeName == name {
				a.activeName = ""
			}
			reply(w, v)
			return
		}
		ip, e := ipv4(q.Target)
		if e != nil {
			fail(w, 400, e)
			return
		}
		file, e := openConfig(q.Config)
		if e != nil {
			fail(w, 400, e)
			return
		}
		defer file.Close()
		b, e := io.ReadAll(io.LimitReader(file, 65537))
		if e != nil || len(b) > 65536 {
			fail(w, 400, errors.New("Cannot read configuration (64 KiB maximum)"))
			return
		}
		if q.Mode == "" {
			q.Mode = "split"
		}
		v.Mode = q.Mode
		v.Endpoint, e = validateConfigMode(string(b), ip, q.Mode)
		if e != nil {
			fail(w, 400, e)
			return
		}
		v.Target = ip.String()
		if r.URL.Path == "/api/relay/connect" {
			owned, err := managedWarp()
			if err != nil || owned {
				fail(w, 409, errors.New("Restore direct from RouteX WARP before connecting a WireGuard relay"))
				return
			}
			if warpPath() != "" {
				ws, err := warpStatus(r.Context())
				if err != nil || ws != "disconnected" {
					fail(w, 409, errors.New("Disconnect WARP in its official client before connecting a WireGuard relay"))
					return
				}
			}
			if state != "not installed" {
				fail(w, 409, errors.New("This tunnel is already installed. Disconnect it before reconnecting."))
				return
			}
			if a.activeName != "" && a.activeName != name {
				old, err := serviceState(a.activeName)
				if err != nil || old != "not installed" {
					fail(w, 409, errors.New("Disconnect the previous RouteX tunnel first."))
					return
				}
				a.activeName = ""
			}
			// Journal before starting a persistent tunnel service, including crash recovery.
			old, err := recoverRelay()
			if err != nil {
				fail(w, 500, err)
				return
			}
			if old.Name != "" {
				fail(w, 409, errors.New("Disconnect the previously tracked tunnel first"))
				return
			}
			if e = writeState("relay.json", v); e != nil {
				fail(w, 500, e)
				return
			}
			a.activeName = name
			if e = wireguardAction(true, q.Config); e != nil {
				fail(w, 500, e)
				return
			}
			v.State, e = waitService(name, "running")
			if e != nil {
				fail(w, 500, e)
				return
			}
			a.activeName = name
		}
		reply(w, v)
	case "/api/quit":
		if !a.pcOpMu.TryLock() {
			fail(w, 409, errors.New("PC maintenance in progress; wait before exiting"))
			return
		}
		defer a.pcOpMu.Unlock()
		if !a.qosMu.TryLock() {
			fail(w, 409, errors.New("Bandwidth operation in progress"))
			return
		}
		defer a.qosMu.Unlock()
		if !a.boostMu.TryLock() {
			fail(w, 409, errors.New("Performance operation in progress"))
			return
		}
		defer a.boostMu.Unlock()
		if !a.relayMu.TryLock() {
			fail(w, 409, errors.New("Relay operation in progress"))
			return
		}
		defer a.relayMu.Unlock()
		owned, e := managedWarp()
		if e != nil || owned {
			fail(w, 409, errors.New("Restore direct from RouteX WARP in Smart routing before quitting"))
			return
		}
		if old, e := recoverRelay(); e != nil || old.Name != "" {
			fail(w, 409, errors.New("Disconnect your RouteX tunnel before quitting."))
			return
		}
		if _, e := restoreAllPriorities(); e != nil {
			fail(w, 409, fmt.Errorf("Restore focus session before exiting: %w", e))
			return
		}
		if e := restoreTuneRecords(true); e != nil {
			fail(w, 409, fmt.Errorf("Restore advanced tuning before exiting: %w", e))
			return
		}
		if e := restoreBoost(); e != nil {
			fail(w, 409, fmt.Errorf("Restore performance settings before exiting: %w", e))
			return
		}
		reply(w, map[string]bool{"ok": true})
		go func() { time.Sleep(250 * time.Millisecond); a.quitOnce.Do(func() { close(a.quit) }) }()
	default:
		fail(w, 404, errors.New("Unknown operation"))
	}
}
func errorText(e error) string {
	if e != nil {
		return e.Error()
	}
	return ""
}
func waitService(name, want string) (string, error) {
	state := "unknown"
	for i := 0; i < 20; i++ {
		s, e := serviceState(name)
		if e != nil {
			return s, e
		}
		state = s
		if s == want {
			return s, nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return state, fmt.Errorf("Expected tunnel %s, but state is %s. Check WireGuard or Windows Services.", want, state)
}

// The embedded engine is started with the portable application's directory as cwd.
// Dependency discovery must not use the temporary embedded executable location.
func desktopDir() (string, error) {
	if len(os.Args) == 2 && os.Args[1] == "--native-pipe" {
		return os.Getwd()
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(exe), nil
}
func main() { runNative() }
