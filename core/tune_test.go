package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fakeTuning(t *testing.T) (map[string]string, *bool) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	oldRead, oldWrite, oldScope := tuneRead, tuneWrite, tuneScope
	t.Cleanup(func() { tuneRead, tuneWrite, tuneScope = oldRead, oldWrite, oldScope })
	values := map[string]string{}
	fail := false
	tuneScope = func(s tuneSpec) (string, error) {
		if isPower(s) {
			return "381b4222-f694-41f0-9685-ff5bb260df2e", nil
		}
		return "", nil
	}
	tuneRead = func(s tuneSpec, scope string) (string, error) {
		if v, ok := values[s.ID]; ok {
			return v, nil
		}
		if s.Kind == "plan" {
			return "381b4222-f694-41f0-9685-ff5bb260df2e", nil
		}
		if s.ID == "mouse" {
			return "6,10,1", nil
		}
		if s.Desired == "0" {
			return "1", nil
		}
		return "0", nil
	}
	tuneWrite = func(s tuneSpec, scope, v string) error {
		rs, e := tuneRecords()
		if e != nil || findRecord(rs, s.ID) < 0 {
			return errors.New("missing journal before write")
		}
		if fail {
			return errors.New("simulated denied")
		}
		values[s.ID] = v
		return nil
	}
	return values, &fail
}
func TestAdvancedTuningRecovery(t *testing.T) {
	v, fail := fakeTuning(t)
	s, _ := lookupTune("parking")
	if e := setTune(s, true); e != nil || v[s.ID] != "100" {
		t.Fatalf("apply %v", e)
	}
	if e := setTune(s, false); e != nil || v[s.ID] != "0" {
		t.Fatalf("restore %v", e)
	}
	if e := setTune(s, true); e != nil {
		t.Fatal(e)
	}
	v[s.ID] = "50"
	if e := setTune(s, false); e != nil || v[s.ID] != "50" {
		t.Fatal("external setting overwritten")
	}
	*fail = true
	if e := setTune(s, true); e == nil {
		t.Fatal("failure hidden")
	}
	rs, e := tuneRecords()
	if e != nil || len(rs) != 1 {
		t.Fatal("recovery missing")
	}
	*fail = false
	if e = restoreTunes(); e != nil {
		t.Fatal(e)
	}
	rs, e = tuneRecords()
	if e != nil || len(rs) != 0 {
		t.Fatal("journal retained after safe restore")
	}
}
func TestTuneCatalogAndPresets(t *testing.T) {
	v, _ := fakeTuning(t)
	seen := map[string]bool{}
	for _, s := range tuneSpecs {
		if seen[s.ID] {
			t.Fatal("duplicate", s.ID)
		}
		seen[s.ID] = true
		if s.Preset > 0 && (!canTune(s) || s.Kind == "service" || s.Kind == "plan") {
			t.Fatal("unsafe preset", s.ID)
		}
	}
	for _, id := range []string{"mmcss", "updates", "hags", "nvidia", "amd", "sysmain", "parking", "usb", "snap", "ultimate"} {
		if !seen[id] {
			t.Fatal("missing", id)
		}
	}
	status, b := tuneDispatch("tune/preset", json.RawMessage(`{"preset":"balanced"}`))
	var r tuneReply
	if status != 200 || json.Unmarshal(b, &r) != nil || len(r.Errors) > 0 || r.Active != 3 {
		t.Fatalf("preset response: %d %+v", status, r)
	}
	if _, ok := v["spooler"]; ok {
		t.Fatal("preset stopped a service")
	}
	if _, ok := v["parking"]; ok {
		t.Fatal("balanced used maximum option")
	}
	if status, _ = tuneDispatch("tune/toggle", json.RawMessage(`{"id":"updates","enabled":true}`)); status != 200 {
		t.Fatal("expected report with failure")
	}
	if _, ok := v["updates"]; ok {
		t.Fatal("update changed")
	}
	if e := restoreTunes(); e != nil {
		t.Fatal(e)
	}
}
func TestCorruptTuningRecovery(t *testing.T) {
	fakeTuning(t)
	if e := writeState("tuning.json", []tuneRecord{{ID: "updates", Before: "1", After: "0"}}); e != nil {
		t.Fatal(e)
	}
	if _, e := tuneRecords(); e == nil {
		t.Fatal("corrupt guide record accepted")
	}
}
func TestExtraCleanupBoundaries(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	old := now.Add(-48 * time.Hour)
	outside := filepath.Join(t.TempDir(), "keep.db")
	for _, name := range []string{"thumbcache_1.db", "fresh.db", "secret.txt"} {
		p := filepath.Join(root, name)
		if e := os.WriteFile(p, []byte("abc"), 0600); e != nil {
			t.Fatal(e)
		}
		if name != "fresh.db" {
			if e := os.Chtimes(p, old, old); e != nil {
				t.Fatal(e)
			}
		}
	}
	if e := os.WriteFile(outside, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	_ = os.Symlink(outside, filepath.Join(root, "thumbcache_link.db"))
	rs := []cleanRoot{{root, "thumbcache_*.db", false}}
	r, e := boundedClean(rs, false, now)
	if e != nil || r.Count != 1 || r.Bytes != 3 {
		t.Fatalf("scan %+v %v", r, e)
	}
	if _, e = os.Stat(filepath.Join(root, "thumbcache_1.db")); e != nil {
		t.Fatal("scan deleted file")
	}
	r, e = boundedClean(rs, true, now)
	if e != nil || r.Count != 1 {
		t.Fatalf("clean %+v %v", r, e)
	}
	for _, p := range []string{outside, filepath.Join(root, "secret.txt"), filepath.Join(root, "fresh.db")} {
		if _, e = os.Stat(p); e != nil {
			t.Fatal("unrelated file deleted", p)
		}
	}
}
func TestCleanupConfirmation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	for _, q := range []string{`{"id":"dnsflush"}`, `{"id":"browser","confirm":true}`, `{"id":"logs","confirm":true}`, `{"id":"../anything","confirm":true}`} {
		if status, _ := cleanDispatch("clean/run", json.RawMessage(q)); status == 200 {
			t.Fatalf("unsafe cleanup accepted %s", q)
		}
	}
	status, b := cleanDispatch("clean/list", nil)
	var r struct {
		Rows []cleanRow `json:"rows"`
	}
	if status != 200 || json.Unmarshal(b, &r) != nil || len(r.Rows) != 9 {
		t.Fatal("cleanup catalog not complete")
	}
}

func TestPresetDowngradePreservesManualAndLegacy(t *testing.T) {
	v, _ := fakeTuning(t)
	s, _ := lookupTune("parking")
	if e := setTune(s, true); e != nil {
		t.Fatal(e)
	}
	s, _ = lookupTune("usb")
	if e := setTune(s, true); e != nil {
		t.Fatal(e)
	}
	if e := switchPreset(3); len(e) > 0 {
		t.Fatal(e)
	}
	if v["boostmode"] != "2" || v["epp"] != "0" {
		t.Fatal(v)
	}
	if e := switchPreset(1); len(e) > 0 {
		t.Fatal(e)
	}
	if v["parking"] != "100" || v["usb"] != "0" || v["boostmode"] != "0" || v["epp"] != "1" || v["mincpu"] != "0" {
		t.Fatal(v)
	}
	r, e := tuneStatus("", nil)
	if e != nil || r.PresetManaged != 2 || r.ManualManaged != 2 {
		t.Fatalf("%+v %v", r, e)
	}
	if e := restoreTunes(); e != nil {
		t.Fatal(e)
	}
}
func TestPresetFailedDowngradeStopsNewChanges(t *testing.T) {
	v, fail := fakeTuning(t)
	if e := switchPreset(3); len(e) > 0 {
		t.Fatal(e)
	}
	*fail = true
	if e := switchPreset(1); len(e) == 0 {
		t.Fatal("failed downgrade hidden")
	}
	rs, e := tuneRecords()
	if e != nil || len(rs) != 7 || v["parking"] != "100" || v["throttle"] != "100" {
		t.Fatal(rs, e)
	}
	*fail = false
	if e := switchPreset(1); len(e) > 0 {
		t.Fatal(e)
	}
}
func TestPresetDetectsExternallyChangedSetting(t *testing.T) {
	v, _ := fakeTuning(t)
	if e := switchPreset(2); len(e) > 0 {
		t.Fatal(e)
	}
	v["mincpu"] = "30"
	if e := switchPreset(2); len(e) == 0 || v["mincpu"] != "30" {
		t.Fatal("external change missed or overwritten")
	}
}

func TestScanAllCleanupReadOnlyPartialResults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	old, oldRows := scanCategory, cleanRows
	cleanRows = map[string]cleanRow{}
	t.Cleanup(func() { scanCategory = old; cleanRows = oldRows })
	called := map[string]bool{}
	scanCategory = func(id string) (TempResult, error) {
		called[id] = true
		if id == "browser" {
			return TempResult{Bytes: 999, Count: 1}, errors.New("browser unavailable")
		}
		return TempResult{Bytes: 1024, Count: 2}, nil
	}
	good, bad, bytes := scanAllCategories()
	if good != 5 || bad != 1 || bytes != 5120 || len(called) != 6 || called["logs"] || called["dnsflush"] || called["font"] {
		t.Fatal(good, bad, bytes, called)
	}
	if cleanRows["browser"].State != "Error" || cleanRows["temp"].State != "Scanned" {
		t.Fatal(cleanRows)
	}
	if rows, e := cleanHistory(); e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
}

func TestLegacyRecordSurvivesPresetChange(t *testing.T) {
	v, _ := fakeTuning(t)
	s, _ := lookupTune("parking")
	if e := setTune(s, true); e != nil {
		t.Fatal(e)
	}
	rs, e := tuneRecords()
	if e != nil {
		t.Fatal(e)
	}
	rs[0].Origin = ""
	if e = saveTune(rs); e != nil {
		t.Fatal(e)
	}
	if e := switchPreset(1); len(e) > 0 {
		t.Fatal(e)
	}
	if v["parking"] != "100" {
		t.Fatal("legacy setting overwritten")
	}
}

func TestXboxServiceTuningManualOnly(t *testing.T) {
	v, _ := fakeTuning(t)
	for _, id := range []string{"xboxauth", "xboxsave", "xboxnet"} {
		s, ok := lookupTune(id)
		if !ok || s.Kind != "service" || s.Preset != 0 {
			t.Fatal("invalid optional Xbox control", id)
		}
		if e := setTune(s, true); e != nil || v[id] != "0" {
			t.Fatal("apply", id, e)
		}
		if e := setTune(s, false); e != nil || v[id] != "1" {
			t.Fatal("restore", id, e)
		}
	}
	for _, id := range []string{"wer", "updates", "pca"} {
		s, ok := lookupTune(id)
		if !ok || canTune(s) {
			t.Fatal("important service exposed as direct tune", id)
		}
	}
}

func TestStandardPresetRestoresOnlyPresetOwnedSettings(t *testing.T) {
	v, _ := fakeTuning(t)
	s, _ := lookupTune("usb")
	if err := setTune(s, true); err != nil {
		t.Fatal(err)
	}
	if errs := switchPreset(3); len(errs) != 0 {
		t.Fatal(errs)
	}
	// External changes are never overwritten by preset restoration.
	v["transparency"] = "1"
	status, b := tuneDispatch("tune/preset", json.RawMessage(`{"preset":"standard"}`))
	var r tuneReply
	if status != 200 || json.Unmarshal(b, &r) != nil || len(r.Errors) != 0 || r.PresetManaged != 0 || r.ManualManaged != 1 {
		t.Fatalf("standard: %d %+v", status, r)
	}
	if v["usb"] != "0" || v["parking"] != "0" || v["boostmode"] != "0" || v["animations"] != "1" || v["transparency"] != "1" {
		t.Fatal(v)
	}
	status, _ = tuneDispatch("tune/preset", json.RawMessage(`{"preset":"unknown"}`))
	if status == 200 {
		t.Fatal("unknown preset accepted")
	}
}
