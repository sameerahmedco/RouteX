package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const focusNormal uint32 = 0x20
const focusAbove uint32 = 0x8000
const focusBelow uint32 = 0x4000
const reliefFile = "relief-recovery.json"
const focusFile = "focus-recovery.json"

// Explicit allowlist: never adjust system, anti-cheat, security, or service processes.
var focusApps = map[string]string{
	"cs2.exe": "Counter-Strike 2", "valorant-win64-shipping.exe": "VALORANT", "fortniteclient-win64-shipping.exe": "Fortnite", "blender.exe": "Blender", "obs64.exe": "OBS Studio", "davinciresolve.exe": "DaVinci Resolve", "resolve.exe": "DaVinci Resolve", "photoshop.exe": "Photoshop", "premierepro.exe": "Premiere Pro", "adobe premiere pro.exe": "Premiere Pro", "firefox.exe": "Firefox", "chrome.exe": "Chrome", "msedge.exe": "Edge",
}

// Separate allowlist: these are optional user apps, never a game, system or security process.
var reliefApps = map[string]string{"discord.exe": "Discord", "spotify.exe": "Spotify", "slack.exe": "Slack", "ms-teams.exe": "Microsoft Teams", "steam.exe": "Steam", "epicgameslauncher.exe": "Epic Games Launcher", "onedrive.exe": "OneDrive", "dropbox.exe": "Dropbox", "googledrivefs.exe": "Google Drive"}

func priorityLabel(exe string) string {
	if v := focusApps[exe]; v != "" {
		return v
	}
	return reliefApps[exe]
}

type focusIdentity struct {
	PID      uint32 `json:"pid"`
	Stamp    string `json:"stamp"`
	Exe      string `json:"exe"`
	Priority uint32 `json:"priority"`
}
type focusRow struct {
	focusIdentity
	Label           string `json:"label"`
	Relief          bool   `json:"relief,omitempty"`
	SavedBackground string `json:"saved_background,omitempty"`
	SavedLabel      string `json:"saved_label,omitempty"`
}
type focusHandle struct {
	identity focusIdentity
	set      func(uint32) error
	read     func() (uint32, error)
	close    func()
}
type focusReply struct {
	Rows          []focusRow `json:"rows"`
	Managed       bool       `json:"managed"`
	Target        string     `json:"target"`
	Message       string     `json:"message"`
	Warning       string     `json:"warning,omitempty"`
	ReliefManaged bool       `json:"relief_managed"`
	ReliefTarget  string     `json:"relief_target"`
	Linked        bool       `json:"linked"`
	ProfilesReady bool       `json:"profiles_ready"`
}

var errFocusGone = errors.New("Selected process has exited or its PID was reused")
var focusOpen = openFocusProcess
var focusList = listFocusProcesses

func validPriority(i focusIdentity, relief bool) bool {
	v, e := strconv.ParseUint(i.Stamp, 10, 64)
	return i.PID > 4 && e == nil && v > 0 && len(i.Stamp) <= 20 && ((!relief && focusApps[i.Exe] != "") || (relief && reliefApps[i.Exe] != "")) && i.Exe == strings.ToLower(i.Exe)
}
func validFocus(i focusIdentity) bool { return validPriority(i, false) }
func priorityRecord(relief bool) (focusIdentity, bool, error) {
	file := focusFile
	if relief {
		file = reliefFile
	}
	var i focusIdentity
	ok, e := readState(file, &i)
	if e == nil && ok && (!validPriority(i, relief) || i.Priority != focusNormal) {
		e = errors.New("Invalid focus recovery record. Preserve the file; no process changed")
	}
	return i, ok, e
}
func focusRecord() (focusIdentity, bool, error) { return priorityRecord(false) }
func sameFocus(a, b focusIdentity) bool {
	return a.PID == b.PID && a.Stamp == b.Stamp && a.Exe == b.Exe
}

// Clear only a recovery record whose original process is confirmed gone. A live
// process, access denial or unreadable identity keeps the record for recovery.
func clearExitedPriority(relief bool) (bool, error) {
	i, ok, e := priorityRecord(relief)
	if e != nil || !ok {
		return false, e
	}
	h, e := focusOpen(i.PID, false)
	gone := errors.Is(e, errFocusGone)
	if e != nil && !gone {
		return false, e
	}
	if e == nil {
		gone = !sameFocus(i, h.identity)
		h.close()
	}
	if !gone {
		return false, nil
	}
	file := focusFile
	if relief {
		file = reliefFile
	}
	if e = removeState(file); e != nil {
		return false, e
	}
	return true, nil
}
func applyFocus(q focusIdentity) error { return applyPriority(q, false) }
func applyPriority(q focusIdentity, relief bool) error {
	file, desired := focusFile, focusAbove
	if relief {
		file, desired = reliefFile, focusBelow
	}
	if !validPriority(q, relief) {
		return errors.New("Select a supported running application and refresh its identity")
	}
	if _, ok, e := priorityRecord(relief); e != nil {
		return e
	} else if ok {
		return errors.New("Restore the existing focus session before applying another")
	}
	h, e := focusOpen(q.PID, true)
	if e != nil {
		return e
	}
	defer h.close()
	if !sameFocus(q, h.identity) {
		return errFocusGone
	}
	if h.identity.Priority != focusNormal {
		return errors.New("Only normal-priority applications are eligible; existing priority left unchanged")
	}
	if e = writeState(file, h.identity); e != nil {
		return e
	}
	// Verify immediately before applying; do not override external changes.
	if v, e := h.read(); e != nil || v != focusNormal {
		return errors.New("Process priority changed during preparation; recovery saved, no change made")
	}
	if e = h.set(desired); e != nil {
		return fmt.Errorf("Priority change failed; restore saved session: %w", e)
	}
	if v, e := h.read(); e != nil || v != desired {
		return errors.New("Windows did not verify priority change; recovery retained")
	}
	return nil
}
func restoreFocus() (string, error) { return restorePriority(false) }
func restorePriority(relief bool) (string, error) {
	file, desired := focusFile, focusAbove
	if relief {
		file, desired = reliefFile, focusBelow
	}
	i, ok, e := priorityRecord(relief)
	if e != nil {
		return "", e
	}
	if !ok {
		return "No saved focus session.", nil
	}
	h, e := focusOpen(i.PID, true)
	if errors.Is(e, errFocusGone) {
		return "Original process exited; recovery cleared.", removeState(file)
	}
	if e != nil {
		return "", e
	}
	defer h.close()
	if !sameFocus(i, h.identity) {
		return "Original process exited or PID reused; new process unchanged.", removeState(file)
	}
	v, e := h.read()
	if e != nil {
		return "", e
	}
	if v == desired {
		if e = h.set(i.Priority); e != nil {
			return "", e
		}
		if v, e = h.read(); e != nil || v != i.Priority {
			return "", errors.New("Restore not verified; recovery retained")
		}
	} else if v != i.Priority {
		return "Priority changed outside RouteX; external priority preserved.", removeState(file)
	}
	return "Original normal priority restored.", removeState(file)
}

// Both sessions are independent. Attempt both restores even if one fails.
func restoreAllPriorities() (string, error) {
	a, e := restoreFocus()
	b, f := restorePriority(true)
	if e != nil || f != nil {
		return "", errors.Join(e, f)
	}
	if e := removeState(pairFile); e != nil {
		return "", e
	}
	return a + " " + b, nil
}
func focusDispatch(op string, data json.RawMessage) (int, json.RawMessage) {
	msg := "Select a running app to boost, or lower an optional background app one level."
	warning := ""
	switch op {
	case "focus/list", "focus/session":
		var notes []string
		if note, e := reconcilePair(); e != nil {
			notes = append(notes, "Linked recovery retained: "+e.Error())
			warning = e.Error()
		} else if note != "" {
			notes = append(notes, note)
		}
		for _, relief := range []bool{false, true} {
			if cleared, e := clearExitedPriority(relief); e != nil {
				notes = append(notes, "Recovery retained: "+e.Error())
			} else if cleared {
				notes = append(notes, "Exited application session cleared.")
			}
		}
		if len(notes) > 0 {
			msg = strings.Join(notes, " ")
		}
	case "focus/profile-save", "focus/profile-forget":
		var q focusProfileRequest
		if e := json.Unmarshal(data, &q); e != nil {
			return nativeError(e)
		}
		var e error
		msg, e = editFocusProfile(q, op == "focus/profile-forget")
		if e != nil {
			return nativeError(e)
		}
	case "focus/pair":
		var p focusPair
		if e := json.Unmarshal(data, &p); e != nil {
			return nativeError(e)
		}
		if e := applyPair(p); e != nil {
			return nativeError(e)
		}
		msg = "Linked priorities verified. Background priority restores when foreground boost ends while RouteX is open."
	case "focus/apply", "focus/relief":
		if _, ok, e := pairRecord(); e != nil {
			return nativeError(e)
		} else if ok {
			return nativeError(errors.New("Restore the linked session before changing independent priorities"))
		}
		var q focusIdentity
		if e := json.Unmarshal(data, &q); e != nil {
			return nativeError(e)
		}
		if e := applyPriority(q, op == "focus/relief"); e != nil {
			return nativeError(e)
		}
		msg = "Above-normal CPU priority verified. No game memory or files changed."
		if op == "focus/relief" {
			msg = "Below-normal CPU priority verified for selected background app. It remains running."
		}
	case "focus/restore":
		var e error
		msg, e = restoreAllPriorities()
		if e != nil {
			return nativeError(e)
		}
	default:
		return nativeError(errors.New("Unknown focus operation"))
	}
	i, ok, e := focusRecord()
	if e != nil {
		return nativeError(e)
	}
	j, relief, e := priorityRecord(true)
	if e != nil {
		return nativeError(e)
	}
	_, linked, pairErr := pairRecord()
	r := focusReply{Warning: warning, Linked: linked, ReliefManaged: relief, ReliefTarget: reliefApps[j.Exe], Rows: []focusRow{}, Managed: ok, Target: focusApps[i.Exe], Message: msg}
	if pairErr != nil {
		r.Warning = pairErr.Error()
	}
	if op == "focus/session" {
		return jsonReply(r)
	}
	profiles, profileErr := readFocusProfiles()
	r.ProfilesReady = profileErr == nil
	if profileErr != nil {
		r.Warning = strings.TrimSpace(r.Warning + " " + profileErr.Error())
	}
	rows, e := focusList()
	if e != nil {
		r.Warning = strings.TrimSpace(r.Warning + " " + e.Error())
	} else {
		for i := range rows {
			if bg := profiles[rows[i].Exe]; bg != "" {
				rows[i].SavedBackground = bg
				rows[i].SavedLabel = reliefApps[bg]
			}
		}
		r.Rows = rows
	}
	return jsonReply(r)
}
