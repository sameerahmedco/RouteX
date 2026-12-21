package main

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
	"time"
)

// A local, bounded journal of completed tool requests, not an audit log or
// source of truth for Windows settings. Only fixed operation labels are saved.
const activityFile = "optimization-history.json"
const activityLimit = 40

var activityLabels = map[string]string{
	"boost/apply": "Apply power mode", "boost/restore": "Restore power mode", "boost/settings": "Change power settings",
	"tune/toggle": "Change advanced setting", "tune/preset": "Apply performance preset", "tune/restore": "Restore advanced settings",
	"focus/pair": "Start linked boost", "focus/apply": "Boost app priority", "focus/relief": "Reduce background priority", "focus/restore": "Restore app priorities",
	"adapter/rss-enable": "Enable adapter RSS", "adapter/rss-restore": "Restore adapter RSS",
	"dns/apply": "Apply DNS", "dns/restore": "Restore DNS", "dns/encryption-enable": "Enable encrypted DNS", "dns/encryption-restore": "Restore encrypted DNS",
	"proxy/apply": "Apply proxy", "proxy/auth-activate": "Activate proxy session", "proxy/restore": "Restore proxy", "proxy/keep": "Keep proxy settings",
	"qos/apply": "Apply upload limit", "qos/release": "Remove upload limit", "qos/clear": "Clear upload limits",
	"relay/connect": "Connect VPN", "relay/disconnect": "Disconnect VPN", "relay/reconnect": "Reconnect VPN", "free/connect": "Connect imported VPN", "warp/restore": "Restore WARP", "warp/benchmark": "Compare WARP", "native/benchmark": "Compare routes",
	"smart/run": "Smart Optimize", "network/load-test": "Upload load test", "clean/run": "Run cleanup", "pc/temp-clean": "Clean temporary files",
}

type activityEntry struct {
	At        string `json:"at"`
	Operation string `json:"operation"`
	Result    string `json:"result"`
}
type activityState struct {
	Paused  bool            `json:"paused"`
	Entries []activityEntry `json:"entries"`
}
type recoveryGroup struct {
	ID    string `json:"id"`
	State string `json:"state"`
}
type activityJournal struct {
	mu      sync.Mutex
	warning string
}

func loadActivity() (activityState, error) {
	s := activityState{Entries: []activityEntry{}}
	_, e := readState(activityFile, &s)
	if e != nil {
		return s, e
	}
	if len(s.Entries) > activityLimit {
		return s, errors.New("Invalid activity history; preserve the file before repair")
	}
	for _, v := range s.Entries {
		if _, e := time.Parse(time.RFC3339, v.At); e != nil || activityLabels[v.Operation] == "" || (v.Result != "Returned" && v.Result != "Review" && v.Result != "Failed" && v.Result != "Busy") {
			return s, errors.New("Invalid activity history; preserve the file before repair")
		}
	}
	return s, nil
}

// A 200 response can be a partial outcome. Never label it a verified boost.
func activityResult(status int, body json.RawMessage) string {
	if status == 429 {
		return "Busy"
	}
	if status != 200 {
		return "Failed"
	}
	var v struct {
		Errors    []string `json:"errors"`
		Warning   string   `json:"warning"`
		Error     string   `json:"error"`
		Cancelled bool     `json:"cancelled"`
		Rows      []struct {
			State string `json:"state"`
		} `json:"rows"`
	}
	if json.Unmarshal(body, &v) != nil || len(v.Errors) > 0 || v.Warning != "" || v.Error != "" || v.Cancelled {
		return "Review"
	}
	for _, r := range v.Rows {
		if r.State == "error" || r.State == "failed" || r.State == "cancelled" {
			return "Review"
		}
	}
	return "Returned"
}
func (j *activityJournal) record(op string, status int, body json.RawMessage, now time.Time) {
	if activityLabels[op] == "" {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	s, e := loadActivity()
	if e != nil {
		j.warning = "Activity history could not be read. Existing data was preserved."
		return
	}
	if s.Paused {
		return
	}
	s.Entries = append([]activityEntry{{now.UTC().Format(time.RFC3339), op, activityResult(status, body)}}, s.Entries...)
	if len(s.Entries) > activityLimit {
		s.Entries = s.Entries[:activityLimit]
	}
	if e = writeState(activityFile, s); e != nil {
		j.warning = "Activity history could not be saved. Tool results and recovery records are independent."
		return
	}
	j.warning = ""
}

// This deliberately inspects files only. No driver queries, settings changes,
// restore calls or private record contents are exposed. Absence is not proof
// that a Windows setting is unchanged (QoS policies, for example, live in Windows).
func savedRecoveryGroups() []recoveryGroup {
	groups := []struct {
		id    string
		files []string
	}{
		{"power", []string{"power.json"}}, {"advanced", []string{"tuning.json"}}, {"priority", []string{focusFile, reliefFile, pairFile}},
		{"dns", []string{dnsJournal, dohJournal}}, {"proxy", []string{proxyRecovery}}, {"vpn", []string{"relay.json", warpJournal}}, {"adapter", []string{rssJournal}},
	}
	result := make([]recoveryGroup, 0, len(groups))
	for _, g := range groups {
		state := "No saved record"
		for _, f := range g.files {
			p, e := statePath(f)
			if e != nil {
				state = "Needs review"
				break
			}
			b, e := readBoundedFile(p, 65536)
			if os.IsNotExist(e) {
				continue
			}
			if e != nil || !json.Valid(b) {
				state = "Needs review"
				break
			}
			state = "Record present"
		}
		result = append(result, recoveryGroup{g.id, state})
	}
	return result
}
func (j *activityJournal) dispatch(op string, data json.RawMessage) (int, json.RawMessage) {
	j.mu.Lock()
	defer j.mu.Unlock()
	s, e := loadActivity()
	available := e == nil
	warning := j.warning
	if !available {
		if op != "activity/status" {
			return nativeError(e)
		}
		s = activityState{}
		warning = "Activity history could not be read. Existing data was preserved."
	}
	switch op {
	case "activity/status":
	case "activity/set":
		var q struct {
			Paused *bool `json:"paused"`
		}
		if json.Unmarshal(data, &q) != nil || q.Paused == nil {
			return nativeError(errors.New("Choose whether to pause history"))
		}
		s.Paused = *q.Paused
		if e = writeState(activityFile, s); e != nil {
			return nativeError(e)
		}
		j.warning = ""
		warning = ""
	case "activity/clear":
		var q struct {
			Confirm bool `json:"confirm"`
		}
		if json.Unmarshal(data, &q) != nil || !q.Confirm {
			return nativeError(errors.New("Confirm clearing activity history"))
		}
		s.Entries = []activityEntry{}
		if e = writeState(activityFile, s); e != nil {
			return nativeError(e)
		}
		j.warning = ""
		warning = ""
	default:
		return nativeError(errors.New("Unknown activity operation"))
	}
	type viewEntry struct {
		At     string `json:"at"`
		Label  string `json:"label"`
		Result string `json:"result"`
	}
	rows := make([]viewEntry, 0, len(s.Entries))
	for _, v := range s.Entries {
		rows = append(rows, viewEntry{v.At, activityLabels[v.Operation], v.Result})
	}
	return jsonReply(struct {
		Available bool            `json:"available"`
		Paused    bool            `json:"paused"`
		Rows      []viewEntry     `json:"rows"`
		Recovery  []recoveryGroup `json:"recovery"`
		Warning   string          `json:"warning"`
	}{available, s.Paused, rows, savedRecoveryGroups(), warning})
}
