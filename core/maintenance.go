package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

const maintenanceFile = "maintenance-review.json"

type maintenanceResult struct {
	At      int64  `json:"at"`
	State   string `json:"state"`
	Storage string `json:"storage"`
	Memory  string `json:"memory"`
	Temp    string `json:"temp"`
}
type maintenanceState struct {
	Interval string            `json:"interval"`
	Next     int64             `json:"next"`
	Last     maintenanceResult `json:"last"`
}
type maintenanceView struct {
	maintenanceState
	NextText string `json:"next_text"`
	LastText string `json:"last_text"`
	Ran      bool   `json:"ran"`
}

var maintenanceMu sync.Mutex

func maintenanceInterval(v string) (time.Duration, error) {
	switch v {
	case "off":
		return 0, nil
	case "daily":
		return 24 * time.Hour, nil
	case "weekly":
		return 7 * 24 * time.Hour, nil
	}
	return 0, errors.New("Select Off, Daily or Weekly for automatic review")
}
func loadMaintenance() (maintenanceState, error) {
	s := maintenanceState{Interval: "off"}
	_, e := readState(maintenanceFile, &s)
	if e != nil {
		return s, e
	}
	d, e := maintenanceInterval(s.Interval)
	if e != nil || s.Next < 0 || s.Last.At < 0 || (d > 0 && s.Next == 0) || (d == 0 && s.Next != 0) {
		return s, errors.New("Saved maintenance schedule is invalid. Back up your RouteX settings before repairing it")
	}
	return s, nil
}
func maintenanceDate(v int64) string {
	if v <= 0 {
		return "Not scheduled"
	}
	return time.Unix(v, 0).Local().Format("02 Jan 2006, 15:04")
}
func maintenanceReply(s maintenanceState, ran bool) (int, json.RawMessage) {
	v := maintenanceView{maintenanceState: s, NextText: maintenanceDate(s.Next), LastText: maintenanceDate(s.Last.At), Ran: ran}
	if s.Last.At == 0 {
		v.LastText = "Never reviewed"
	}
	return jsonReply(v)
}

// Read-only, no network requests or deletions. Report partial results explicitly.
func collectMaintenance(at time.Time, stats func() (PCStats, error), temp func() (TempResult, error)) maintenanceResult {
	r := maintenanceResult{At: at.Unix(), State: "Complete"}
	p, e := stats()
	if e != nil {
		r.Storage = "Unavailable: " + e.Error()
		r.Memory = r.Storage
		r.State = "Needs attention"
	} else {
		if p.DiskTotal == 0 || p.DiskFree > p.DiskTotal {
			r.Storage = "System drive usage unavailable"
			r.State = "Needs attention"
		} else {
			r.Storage = fmt.Sprintf("%.1f GB free of %.1f GB", float64(p.DiskFree)/1e9, float64(p.DiskTotal)/1e9)
			if float64(p.DiskFree)/float64(p.DiskTotal) < 0.1 {
				r.Storage += " - low free space"
				r.State = "Needs attention"
			}
		}
		if p.Total == 0 || p.Available > p.Total {
			r.Memory = "Memory readings unavailable"
			r.State = "Needs attention"
		} else {
			r.Memory = fmt.Sprintf("%.1f GB available of %.1f GB", float64(p.Available)/1e9, float64(p.Total)/1e9)
			if float64(p.Available)/float64(p.Total) < 0.1 {
				r.Memory += " - high memory use"
				r.State = "Needs attention"
			}
		}
	}
	t, e := temp()
	if e != nil {
		r.Temp = "Scan unavailable: " + e.Error()
		r.State = "Needs attention"
	} else {
		r.Temp = fmt.Sprintf("%.1f MB in %d eligible files; %d skipped. Nothing deleted.", float64(t.Bytes)/1e6, t.Count, t.Skipped)
	}
	// Bound saved and displayed error strings; keep local settings small.
	for _, p := range []*string{&r.Storage, &r.Memory, &r.Temp} {
		if len(*p) > 480 {
			*p = (*p)[:480]
		}
	}
	return r
}
func scheduleDue(s maintenanceState, now time.Time) bool {
	return s.Interval != "off" && s.Next > 0 && now.Unix() >= s.Next
}
func setMaintenanceInterval(s maintenanceState, interval string, now time.Time) (maintenanceState, error) {
	d, e := maintenanceInterval(interval)
	if e != nil {
		return s, e
	}
	if s.Interval == interval {
		return s, nil
	}
	s.Interval = interval
	s.Next = 0
	if d > 0 {
		s.Next = now.Add(d).Unix()
	}
	return s, nil
}
func (n *nativeEngine) maintenanceDispatch(op string, data json.RawMessage) (int, json.RawMessage) {
	if !maintenanceMu.TryLock() {
		return 429, json.RawMessage(`{"error":"Maintenance review already running; try again shortly"}`)
	}
	defer maintenanceMu.Unlock()
	s, e := loadMaintenance()
	if e != nil {
		return nativeError(e)
	}
	now := time.Now()
	switch op {
	case "maintenance/status":
		return maintenanceReply(s, false)
	case "maintenance/set":
		var q struct {
			Interval string `json:"interval"`
		}
		if e = json.Unmarshal(data, &q); e != nil {
			return nativeError(e)
		}
		s, e = setMaintenanceInterval(s, q.Interval, now)
		if e != nil {
			return nativeError(e)
		}
		if e = writeState(maintenanceFile, s); e != nil {
			return nativeError(e)
		}
		return maintenanceReply(s, false)
	case "maintenance/tick", "maintenance/run":
		if op == "maintenance/tick" && !scheduleDue(s, now) {
			return maintenanceReply(s, false)
		}
		if !n.app.pcOpMu.TryLock() {
			return 429, json.RawMessage(`{"error":"PC maintenance in progress; scheduled review will retry"}`)
		}
		defer n.app.pcOpMu.Unlock()
		s.Last = collectMaintenance(now, pcStats, func() (TempResult, error) { return tempAction(false) })
		if d, _ := maintenanceInterval(s.Interval); d > 0 {
			s.Next = time.Now().Add(d).Unix()
		}
		if e = writeState(maintenanceFile, s); e != nil {
			return nativeError(fmt.Errorf("Review finished but report could not be saved: %w", e))
		}
		return maintenanceReply(s, true)
	default:
		return nativeError(errors.New("Unknown maintenance operation"))
	}
}
