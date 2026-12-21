package main

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

type tuneSpec struct {
	ID, Category, Title, Description, Kind, Risk, Guide, Scope, Desired string
	Preset                                                              int
}

var tuneSpecs = []tuneSpec{
	{"mmcss", "Performance", "MMCSS gaming priority", "Review multimedia scheduling. Global overrides can affect audio and other apps.", "guide", "Review", "graphics", "", "", 0},
	{"responsiveness", "Performance", "MMCSS system responsiveness", "Avoid unsupported zero background-reservation tweaks.", "guide", "Review", "performance", "", "", 0},
	{"ultimate", "Performance", "Ultimate performance plan", "Select the existing Ultimate Performance plan if installed. Higher energy use.", "plan", "Optional", "", "", "e9a42b02-d5df-448d-aa00-03f14749eb61", 0},
	{"foreground", "Performance", "Foreground priority boost", "Select a running supported app and raise normal CPU priority one level. Restore from RouteX.", "tool", "In-app tool", "focus", "", "", 0},
	{"throttle", "Performance", "Maximum AC CPU performance", "Allow 100% maximum processor performance on AC. May increase heat and energy use; not a global throttling override.", "power", "Optional", "", "bc5038f7-23e0-4960-96da-33abaf5935ec", "100", 3},
	{"timer", "Performance", "High-resolution timer", "Modern Windows timer requests are process-specific; a global timer is not a guaranteed gain.", "avoid", "Not recommended", "", "", "", 0},
	{"maintenance", "System", "Automatic PC review", "Schedule a RouteX storage and memory review without disabling Windows maintenance.", "tool", "In-app tool", "maintenance", "", "", 0},
	{"nolazy", "Performance", "MMCSS NoLazyMode", "Undocumented scheduler override; not applied.", "avoid", "Not recommended", "", "", "", 0},
	{"dwm", "Performance", "DWM MMCSS boost", "Forcing DWM or CSRSS scheduling can compromise stability.", "avoid", "Not recommended", "", "", "", 0},
	{"diagtrack", "Performance", "Diagnostic data preferences", "Review Windows privacy preferences instead of disabling a service.", "guide", "Review", "privacy", "", "", 0},
	{"parking", "Performance", "Core parking off", "Set minimum unparked cores to 100% on AC power if supported.", "power", "Optional", "", "0cc5b647-c1df-4637-891a-dec35c318583", "100", 3},
	{"boostmode", "Performance", "Processor boost: aggressive", "Use AC processor boost mode 2 where supported.", "power", "Optional", "", "be337238-0d82-4146-a960-4f3749d470c7", "2", 3},
	{"epp", "Performance", "Energy performance preference", "Set AC energy preference to performance (0). Hardware dependent.", "power", "Optional", "", "36687f9e-e3a5-4dbf-b1dc-15eb381c6863", "0", 3},
	{"pcie", "Performance", "PCIe link power saving off", "Disable AC PCIe link-state power management. Higher power use.", "pcie", "Optional", "", "ee12f906-d277-404b-b6da-e5fa1a576df5", "0", 0},
	{"usb", "Performance", "USB selective suspend off", "Disable AC USB selective suspend for wake issues. Higher power use.", "usb", "Optional", "", "48e6b7a6-50f5-4782-a5d4-53bb8f07e226", "0", 0},
	{"mouse", "Performance", "Mouse acceleration off", "Disable pointer acceleration; raw-input apps are unaffected.", "spi", "Optional", "", "mouse", "0,0,0", 0},
	{"accessibility", "Performance", "Sticky, Filter and Toggle Keys", "Review accessibility controls; never automatically disable accessibility aids.", "guide", "Review", "accessibility", "", "", 0},
	{"search", "Performance", "Pause Windows Search", "Temporarily stop indexing; search may be incomplete until restored.", "service", "Optional", "", "WSearch", "0", 0},
	{"wer", "Performance", "Windows Error Reporting", "Retain crash reporting; review diagnostic preferences instead.", "guide", "Review", "privacy", "", "", 0},
	{"pca", "Performance", "Program Compatibility Assistant", "Keep compatibility assistance enabled; no established benefit from stopping it.", "avoid", "Not recommended", "", "", "", 0},
	{"gamepriority", "Performance", "Foreground game priority", "Select a running supported game for a reversible above-normal priority session.", "tool", "In-app tool", "focus", "", "", 0},
	{"winsat", "Performance", "WinSAT benchmark", "Review scheduled maintenance; no task automatically disabled.", "guide", "Review", "maintenance", "", "", 0},
	{"updates", "Performance", "Windows Update while gaming", "Use Active hours. RouteX will not disable security updates.", "guide", "Review", "update", "", "", 0},
	{"spooler", "Performance", "Pause Print Spooler", "Temporarily stop printing. Finish print jobs first; restore before printing.", "service", "Optional", "", "Spooler", "0", 0},
	{"fax", "Performance", "Pause Fax service", "Temporarily stop optional Fax service if running.", "service", "Optional", "", "Fax", "0", 0},
	{"xbox", "Performance", "Xbox services", "Use the three individual optional Xbox service controls in RouteX; avoid pausing while playing.", "tool", "In-app tool", "xbox", "", "", 0},
	{"xboxauth", "Performance", "Pause Xbox Live Auth Manager", "Optional session-only pause. Xbox sign-in and some games may stop working. Restore before using Xbox.", "service", "Optional", "", "XblAuthManager", "0", 0},
	{"xboxsave", "Performance", "Pause Xbox Live Game Save", "Optional session-only pause. Close games and finish cloud saves first; restore before playing.", "service", "Optional", "", "XblGameSave", "0", 0},
	{"xboxnet", "Performance", "Pause Xbox Live Networking Service", "Optional session-only pause. Xbox multiplayer may be unavailable until restored.", "service", "Optional", "", "XboxNetApiSvc", "0", 0},
	{"remote", "Performance", "Remote Assistance invites", "Review remote assistance settings; not changed automatically.", "guide", "Review", "remote", "", "", 0},
	{"animations", "Graphics", "Disable window animations", "Turn off client-area animations; reversible visual preference.", "spi", "Low impact", "", "animations", "0", 1},
	{"minimizeanim", "Graphics", "Minimize and maximize animations off", "Disable window minimize/maximize effects using Windows visual settings. Not an FPS guarantee.", "spi", "Low impact", "", "minimizeanim", "0", 0},
	{"menuanim", "Graphics", "Menu animations off", "Disable menu animations. Some applications use their own effects.", "spi", "Low impact", "", "menuanim", "0", 0},
	{"tooltipanim", "Graphics", "Tooltip animations off", "Disable tooltip animation, not tooltips themselves.", "spi", "Low impact", "", "tooltipanim", "0", 0},
	{"transparency", "Graphics", "Disable transparency", "Turn off user transparency effects. Appearance may refresh later.", "reg", "Low impact", "", "transparency", "0", 1},
	{"mpo", "Graphics", "Multi-plane overlay (MPO)", "Undocumented global overlay override; troubleshoot with the GPU vendor.", "avoid", "Not recommended", "", "", "", 0},
	{"hags", "Graphics", "Hardware accelerated GPU scheduling", "Review supported graphics settings. Hardware dependent; may require restart.", "guide", "Restart possible", "graphics", "", "", 0},
	{"nvidia", "Graphics", "NVIDIA Low Latency Mode", "Use NVIDIA Control Panel or in-game Reflex when supported.", "guide", "Vendor-specific", "nvidia", "", "", 0},
	{"amd", "Graphics", "AMD Anti-Lag", "Use AMD Software per-game settings when supported by driver and GPU.", "guide", "Vendor-specific", "amd", "", "", 0},
	{"snap", "Graphics", "Aero Snap / window snap off", "Turn off automatic window arrangement. A preference, not a guaranteed speed boost.", "spi", "Optional", "", "snap", "0", 0},
	{"peek", "Graphics", "Aero Peek / taskbar preview", "Review Windows visual effects settings.", "guide", "Review", "performance", "", "", 0},
	{"compact", "Graphics", "Explorer compact mode", "File Explorer View > Compact view on supported Windows 11 versions.", "guide", "Review", "explorer", "", "", 0},
	{"tray", "Graphics", "Show tray icons", "Review notification-area icon settings.", "guide", "Review", "taskbar", "", "", 0},
	{"shaderlimit", "Graphics", "Shader cache size", "Review GPU driver settings; caches reduce compilation stutter.", "guide", "Vendor-specific", "graphics", "", "", 0},
	{"background", "System", "Manage running apps", "Review supported open applications and close unused ones normally. No blanket process termination.", "tool", "In-app tool", "memory", "", "", 0},
	{"capture", "Graphics", "Background game recording", "Review Windows capture settings; disable recording if unused.", "guide", "Review", "captures", "", "", 0},
	{"fullscreen", "Graphics", "Fullscreen optimizations", "Use per-app compatibility settings for specific issues; no global override.", "guide", "Review", "graphics", "", "", 0},
	{"gamemode", "Graphics", "Windows Game Mode", "Open supported Game Mode settings.", "guide", "Review", "game-mode", "", "", 0},
	{"sysmain", "System", "Pause SysMain (Superfetch)", "Temporarily stop SysMain if running. Caching can help performance; restore after troubleshooting.", "service", "Optional", "", "SysMain", "0", 0},
	{"mincpu", "Performance", "Minimum CPU performance", "Set AC minimum processor performance to 50%. May increase energy use.", "power", "Optional", "", "893dee8e-2bef-41e0-89c6-b55d0929964c", "50", 2},
	{"dns", "Network", "Optimize DNS", "Measure resolvers and apply a verified improvement on compatible networks. Restore from the same page.", "tool", "In-app tool", "dns", "", "", 0},
	{"bandwidth", "Network", "Background bandwidth limits", "Limit supported app uploads and restore policies directly in RouteX.", "tool", "In-app tool", "bandwidth", "", "", 0},
	{"powerplan", "Performance", "High performance power plan", "Select installed High performance plan. Higher energy use.", "plan", "Optional", "", "", "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c", 0},
	{"menufade", "Graphics", "Menu fade off", "Disable menu fade preference; may use slide animation instead. No FPS guarantee.", "spi", "Low impact", "", "menufade", "0", 0},
	{"tooltipfade", "Graphics", "Tooltip fade off", "Disable tooltip fade preference; does not disable tooltips.", "spi", "Low impact", "", "tooltipfade", "0", 0},
	{"comboanim", "Graphics", "Combo box animations off", "Disable slide-open animation in native combo boxes; some apps draw their own effects.", "spi", "Low impact", "", "comboanim", "0", 0},
	{"listanim", "Graphics", "List box smooth scrolling off", "Disable native list box scrolling animation; visual preference, not a speed guarantee.", "spi", "Low impact", "", "listanim", "0", 0},
	{"selectionfade", "Graphics", "Menu selection fade off", "Disable the fade-out effect after choosing a menu item.", "spi", "Low impact", "", "selectionfade", "0", 0},
	{"dropshadow", "Graphics", "Legacy drop shadows off", "Disable supported native drop-shadow effects; modern window shadows may be unaffected.", "spi", "Low impact", "", "dropshadow", "0", 0},
	{"startup-steam", "System", "Steam startup", "Remove Steam's current-user Run entry until restored. Does not close Steam or change scheduled tasks.", "startup", "Optional", "", "Steam", "absent", 0},
	{"startup-discord", "System", "Discord startup", "Remove Discord's current-user Run entry until restored. Does not close Discord.", "startup", "Optional", "", "Discord", "absent", 0},
	{"startup-spotify", "System", "Spotify startup", "Remove Spotify's current-user Run entry until restored. Does not close Spotify.", "startup", "Optional", "", "Spotify", "absent", 0},
	{"startup-epic", "System", "Epic Games startup", "Remove the EpicGamesLauncher current-user Run entry until restored. Does not close the launcher.", "startup", "Optional", "", "EpicGamesLauncher", "absent", 0},
	{"startup-onedrive", "System", "OneDrive startup", "Remove OneDrive's current-user Run entry until restored. It may not sync after your next sign-in; start it manually if needed.", "startup", "Optional", "", "OneDrive", "absent", 0},
}

// Preserve exactly the existing REG_SZ or REG_EXPAND_SZ bytes, not a command
// constructed by RouteX. Only fixed HKCU Run value names are supported.
func startupValue(v string) (uint32, []byte, bool) {
	if v == "absent" {
		return 0, nil, true
	}
	k, raw, ok := strings.Cut(v, ":")
	if !ok || (k != "1" && k != "2") || len(raw) > 4096 {
		return 0, nil, false
	}
	b, e := hex.DecodeString(raw)
	if e != nil || len(b) < 4 || len(b)%2 != 0 || binary.LittleEndian.Uint16(b[len(b)-2:]) != 0 {
		return 0, nil, false
	}
	for i := 0; i < len(b)-2; i += 2 {
		if binary.LittleEndian.Uint16(b[i:]) == 0 {
			return 0, nil, false
		}
	}
	if k == "1" {
		return 1, b, true
	}
	return 2, b, true
}

type tuneRecord struct {
	ID, Scope, Before, After string
	Origin                   string `json:",omitempty"` // empty is a legacy or manually managed setting
}
type tuneRow struct {
	ID          string `json:"id"`
	Category    string `json:"category"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	Risk        string `json:"risk"`
	Guide       string `json:"guide"`
	State       string `json:"state"`
	Detail      string `json:"detail"`
	Managed     bool   `json:"managed"`
	Origin      string `json:"origin,omitempty"`
	Preset      int    `json:"preset"`
}
type tuneReply struct {
	Rows          []tuneRow `json:"rows"`
	Message       string    `json:"message"`
	Active        int       `json:"active"`
	PresetManaged int       `json:"preset_managed"`
	ManualManaged int       `json:"manual_managed"`
	Errors        []string  `json:"errors"`
}

var tuneMu sync.Mutex
var tuneRead = readTune
var tuneWrite = writeTune
var tuneScope = currentTuneScope

func lookupTune(id string) (tuneSpec, bool) {
	for _, s := range tuneSpecs {
		if s.ID == id {
			return s, true
		}
	}
	return tuneSpec{}, false
}
func isPower(s tuneSpec) bool { return s.Kind == "power" || s.Kind == "pcie" || s.Kind == "usb" }
func canTune(s tuneSpec) bool { return s.Kind != "guide" && s.Kind != "avoid" && s.Kind != "tool" }
func validTuneValue(s tuneSpec, v string) bool {
	if s.Kind == "startup" {
		_, _, ok := startupValue(v)
		return ok && v != "absent"
	}
	if s.Kind == "plan" {
		return validGUID(v)
	}
	if s.ID == "mouse" {
		p := strings.Split(v, ",")
		if len(p) != 3 {
			return false
		}
		for _, n := range p {
			a, e := strconv.ParseUint(n, 10, 16)
			if e != nil || a > 100 {
				return false
			}
		}
		return true
	}
	a, e := strconv.ParseUint(v, 10, 32)
	if e != nil {
		return false
	}
	if s.Kind == "spi" || s.Kind == "reg" || s.Kind == "service" {
		return a <= 1
	}
	return a <= 1000
}
func tuneRecords() ([]tuneRecord, error) {
	var rs []tuneRecord
	_, e := readState("tuning.json", &rs)
	if e != nil {
		return nil, e
	}
	seen := map[string]bool{}
	for _, r := range rs {
		s, ok := lookupTune(r.ID)
		if !ok || !canTune(s) || seen[r.ID] || (r.Origin != "" && r.Origin != "manual" && r.Origin != "preset") || (r.Origin == "preset" && s.Preset == 0) || r.After != s.Desired || !validTuneValue(s, r.Before) || isPower(s) && !validGUID(r.Scope) || !isPower(s) && r.Scope != "" {
			return nil, errors.New("Invalid tuning recovery record; preserve it and review settings manually")
		}
		seen[r.ID] = true
	}
	return rs, nil
}
func findRecord(rs []tuneRecord, id string) int {
	for i, r := range rs {
		if r.ID == id {
			return i
		}
	}
	return -1
}
func saveTune(rs []tuneRecord) error {
	if len(rs) == 0 {
		return removeState("tuning.json")
	}
	return writeState("tuning.json", rs)
}
func setTune(s tuneSpec, enabled bool) error { return setTuneOrigin(s, enabled, "manual") }
func setTuneOrigin(s tuneSpec, enabled bool, origin string) error {
	if !canTune(s) {
		return errors.New("Guided or unsupported setting, not an automatic boost")
	}
	rs, e := tuneRecords()
	if e != nil {
		return e
	}
	i := findRecord(rs, s.ID)
	if !enabled {
		if i < 0 {
			return nil
		}
		r := rs[i]
		v, e := tuneRead(s, r.Scope)
		if e != nil {
			return e
		}
		if s.Kind == "startup" && v != r.After && v != r.Before {
			return errors.New("Startup entry changed outside RouteX. Original saved; restore manually or remove the conflicting entry first.")
		}
		if v == r.After {
			if e = tuneWrite(s, r.Scope, r.Before); e != nil {
				return fmt.Errorf("Restore %s: %w", s.Title, e)
			}
			if v, e = tuneRead(s, r.Scope); e != nil || v != r.Before {
				return errors.New("Restore not verified; recovery record retained")
			}
		}
		return saveTune(append(rs[:i], rs[i+1:]...))
	}
	if i >= 0 {
		return errors.New("Restore the saved setting first")
	}
	scope, e := tuneScope(s)
	if e != nil {
		return e
	}
	before, e := tuneRead(s, scope)
	if e != nil {
		return e
	}
	if before == s.Desired {
		return nil
	}
	if !validTuneValue(s, before) {
		return errors.New("Unsupported original setting; no change made")
	}
	if s.Kind == "plan" {
		if _, managed, e := powerRecord(); e != nil || managed {
			return errors.New("Restore the existing RouteX power plan first")
		}
		for _, r := range rs {
			if t, _ := lookupTune(r.ID); t.Kind == "plan" {
				return errors.New("Restore the other managed power plan first")
			}
		}
	}
	rs = append(rs, tuneRecord{ID: s.ID, Scope: scope, Before: before, After: s.Desired, Origin: origin})
	if e = saveTune(rs); e != nil {
		return e
	}
	if s.Kind == "startup" {
		if v, e := tuneRead(s, scope); e != nil || v != before {
			return errors.New("Startup entry changed during backup; recovery retained, no deletion attempted")
		}
	}
	if e = tuneWrite(s, scope, s.Desired); e != nil {
		return fmt.Errorf("%s failed; recovery record saved: %w", s.Title, e)
	}
	if v, e := tuneRead(s, scope); e != nil || v != s.Desired {
		return errors.New("Windows did not confirm the change; recovery record saved")
	}
	return nil
}
func restoreTunes() error { return restoreTuneRecords(false) }
func restoreTuneRecords(sessionOnly bool) error {
	rs, e := tuneRecords()
	if e != nil {
		return e
	}
	var es []string
	for i := len(rs) - 1; i >= 0; i-- {
		s, _ := lookupTune(rs[i].ID)
		if sessionOnly && s.Kind == "startup" {
			continue
		}
		if e := setTune(s, false); e != nil {
			es = append(es, e.Error())
		}
	}
	if len(es) > 0 {
		return errors.New(strings.Join(es, "; "))
	}
	return nil
}
func tuneStatus(msg string, errs []string) (tuneReply, error) {
	r := tuneReply{Message: msg, Errors: errs, Rows: []tuneRow{}}
	rs, e := tuneRecords()
	if e != nil {
		return r, e
	}
	for _, s := range tuneSpecs {
		row := tuneRow{ID: s.ID, Category: s.Category, Title: s.Title, Description: s.Description, Kind: s.Kind, Risk: s.Risk, Guide: s.Guide, State: "Guide", Preset: s.Preset}
		if s.Kind == "avoid" {
			row.State = "Not applied"
		}
		if s.Kind == "tool" {
			row.State = "In-app tool"
		}
		if canTune(s) {
			i := findRecord(rs, s.ID)
			scope := ""
			var err error
			if i >= 0 {
				scope = rs[i].Scope
				row.Managed = true
				row.Origin = rs[i].Origin
				if row.Origin == "preset" {
					r.PresetManaged++
				} else {
					row.Origin = "manual"
					r.ManualManaged++
				}
			} else {
				scope, err = tuneScope(s)
			}
			if err == nil {
				v, e := tuneRead(s, scope)
				if e != nil {
					err = e
				} else if v == s.Desired {
					if i >= 0 {
						row.State = "Active"
						if s.Kind == "startup" {
							row.Detail = "Run entry removed until restored. Does not close the application."
						}
						if isPower(s) {
							if current, e := tuneScope(s); e != nil || current != scope {
								row.State = "Saved on other plan"
								row.Detail = "Original plan setting is saved for restoration; not confirmed active on current plan."
							}
						}
						if row.State == "Active" {
							r.Active++
						}
					} else {
						row.State = "Already set"
						if s.Kind == "startup" {
							row.State = "Not registered"
							row.Detail = "No matching current-user Run entry. Other startup methods are not covered."
						}
					}
				} else if i >= 0 {
					row.State = "Recovery saved"
				} else {
					row.State = "Available"
				}
			}
			if err != nil {
				row.State = "Unavailable"
				row.Detail = err.Error()
			}
		}
		r.Rows = append(r.Rows, row)
	}
	return r, nil
}

// switchPreset owns only records created by the preset workflow. Legacy and
// individually enabled settings are never removed by a preset downgrade.
func switchPreset(level int) []string {
	rs, e := tuneRecords()
	if e != nil {
		return []string{e.Error()}
	}
	var errs []string
	for i := len(rs) - 1; i >= 0; i-- {
		r := rs[i]
		s, _ := lookupTune(r.ID)
		if r.Origin == "preset" && s.Preset > level {
			if e := setTune(s, false); e != nil {
				errs = append(errs, s.Title+": "+e.Error())
			}
		}
	}
	// Do not layer more changes on top of a failed downgrade.
	if len(errs) > 0 {
		return errs
	}
	for _, s := range tuneSpecs {
		if s.Preset == 0 || s.Preset > level {
			continue
		}
		rs, e = tuneRecords()
		if e != nil {
			return append(errs, e.Error())
		}
		if i := findRecord(rs, s.ID); i >= 0 {
			r := rs[i]
			current, er := tuneRead(s, r.Scope)
			if er != nil || current != r.After {
				errs = append(errs, s.Title+": saved setting differs or cannot be read; restore it before retrying.")
			}
			if isPower(s) {
				if scope, er := tuneScope(s); er != nil || scope != r.Scope {
					errs = append(errs, s.Title+": saved on another power plan; restore before retrying.")
				}
			}
			continue
		}
		if e := setTuneOrigin(s, true, "preset"); e != nil {
			errs = append(errs, s.Title+": "+e.Error())
		}
	}
	return errs
}

func tuneDispatch(op string, data json.RawMessage) (int, json.RawMessage) {
	if !tuneMu.TryLock() {
		return 429, json.RawMessage(`{"error":"A tuning operation is running"}`)
	}
	defer tuneMu.Unlock()
	var q struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
		Preset  string `json:"preset"`
	}
	if len(data) > 0 {
		if e := json.Unmarshal(data, &q); e != nil {
			return nativeError(e)
		}
	}
	var errs []string
	msg := "Current settings checked. No changes made."
	switch op {
	case "tune/list":
	case "tune/toggle":
		s, ok := lookupTune(q.ID)
		if !ok {
			return nativeError(errors.New("Unknown boost"))
		}
		if e := setTune(s, q.Enabled); e != nil {
			errs = append(errs, e.Error())
			msg = "Setting not confirmed; inspect details and recovery."
		} else {
			msg = "Setting checked. Original values protected by recovery records."
		}
	case "tune/restore":
		if e := restoreTunes(); e != nil {
			errs = append(errs, e.Error())
			msg = "Some settings could not be restored."
		} else {
			msg = "Saved tuning changes restored; external changes left unchanged."
		}
	case "tune/preset":
		level, valid := map[string]int{"standard": 0, "light": 1, "balanced": 2, "maximum": 3}[q.Preset]
		if !valid {
			return nativeError(errors.New("Choose Standard, Light, Balanced or Maximum"))
		}
		errs = switchPreset(level)
		msg = "Preset switched. Manual and pre-existing settings were preserved."
		if len(errs) > 0 {
			msg = "Preset incomplete. Review errors and saved recovery records."
		}

	default:
		return nativeError(errors.New("Unknown tuning operation"))
	}
	r, e := tuneStatus(msg, errs)
	if e != nil {
		return nativeError(e)
	}
	b, _ := json.Marshal(r)
	return 200, b
}
