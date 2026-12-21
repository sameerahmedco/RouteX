package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMaintenanceSchedule(t *testing.T) {
	now := time.Unix(1700000000, 0)
	s := maintenanceState{Interval: "off"}
	if scheduleDue(s, now) {
		t.Fatal("disabled schedule due")
	}
	s, e := setMaintenanceInterval(s, "daily", now)
	if e != nil || s.Next != now.Add(24*time.Hour).Unix() {
		t.Fatal(s, e)
	}
	if scheduleDue(s, now) || !scheduleDue(s, now.Add(24*time.Hour)) {
		t.Fatal("incorrect due boundary")
	}
	same, _ := setMaintenanceInterval(s, "daily", now.Add(time.Hour))
	if same.Next != s.Next {
		t.Fatal("same selection postponed scheduled run")
	}
	s, e = setMaintenanceInterval(s, "weekly", now)
	if e != nil || s.Next != now.Add(7*24*time.Hour).Unix() {
		t.Fatal(s, e)
	}
	s, e = setMaintenanceInterval(s, "off", now)
	if e != nil || s.Next != 0 || scheduleDue(s, now.Add(1000*time.Hour)) {
		t.Fatal(s, e)
	}
	if _, e = setMaintenanceInterval(s, "minute", now); e == nil {
		t.Fatal("bad schedule accepted")
	}
}
func TestMaintenancePartialAndLowSpace(t *testing.T) {
	now := time.Now()
	stats := func() (PCStats, error) {
		return PCStats{Total: 8e9, Available: 4e9, DiskTotal: 100e9, DiskFree: 5e9}, nil
	}
	r := collectMaintenance(now, stats, func() (TempResult, error) { return TempResult{Count: 2, Bytes: 1e6, Skipped: 1}, nil })
	if r.State != "Needs attention" || !strings.Contains(r.Storage, "low free space") || !strings.Contains(r.Temp, "Nothing deleted") || !strings.Contains(r.Memory, "4.0 GB") {
		t.Fatal(r)
	}
	r = collectMaintenance(now, func() (PCStats, error) { return PCStats{}, errors.New("stats failed") }, func() (TempResult, error) { return TempResult{}, errors.New("scan failed") })
	if r.State != "Needs attention" || !strings.Contains(r.Memory, "stats failed") || !strings.Contains(r.Temp, "scan failed") {
		t.Fatal(r)
	}
	r = collectMaintenance(now, func() (PCStats, error) {
		return PCStats{Total: 8e9, Available: 4e9, DiskTotal: 100e9, DiskFree: 20e9}, nil
	}, func() (TempResult, error) { return TempResult{}, nil })
	if r.State != "Complete" {
		t.Fatal(r)
	}
}
func TestMaintenanceDispatchPersistenceAndLock(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	n := &nativeEngine{app: &App{}}
	code, b := n.maintenanceDispatch("maintenance/status", nil)
	if code != 200 || !strings.Contains(string(b), `"interval":"off"`) {
		t.Fatal(code, string(b))
	}
	code, b = n.maintenanceDispatch("maintenance/set", json.RawMessage(`{"interval":"daily"}`))
	if code != 200 {
		t.Fatal(code, string(b))
	}
	s, e := loadMaintenance()
	if e != nil || s.Interval != "daily" || s.Next <= time.Now().Unix() {
		t.Fatal(s, e)
	}
	code, b = n.maintenanceDispatch("maintenance/tick", nil)
	if code != 200 || !strings.Contains(string(b), `"ran":false`) {
		t.Fatal(code, string(b))
	}
	s.Next = time.Now().Add(-time.Minute).Unix()
	if e = writeState(maintenanceFile, s); e != nil {
		t.Fatal(e)
	}
	n.app.pcOpMu.Lock()
	code, _ = n.maintenanceDispatch("maintenance/tick", nil)
	n.app.pcOpMu.Unlock()
	if code != 429 {
		t.Fatal(code)
	}
	after, e := loadMaintenance()
	if e != nil || after.Next != s.Next {
		t.Fatal(after, e)
	}
	code, b = n.maintenanceDispatch("maintenance/set", json.RawMessage(`{"interval":"off"}`))
	if code != 200 {
		t.Fatal(code, string(b))
	}
	code, b = n.maintenanceDispatch("maintenance/set", json.RawMessage(`{"interval":"bogus"}`))
	if code != 400 {
		t.Fatal(code, string(b))
	}
	s, e = loadMaintenance()
	if e != nil || s.Interval != "off" {
		t.Fatal(s, e)
	}
}
