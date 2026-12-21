package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func activityTestDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
}
func TestActivityBoundedAndPrivate(t *testing.T) {
	activityTestDir(t)
	j := activityJournal{}
	now := time.Now()
	j.record("pc/status", 200, json.RawMessage(`{"secret":"private"}`), now)
	for i := 0; i < 45; i++ {
		j.record("focus/apply", 200, json.RawMessage(`{"message":"private process name","password":"secret"}`), now.Add(time.Duration(i)*time.Second))
	}
	s, e := loadActivity()
	if e != nil || len(s.Entries) != 40 || s.Entries[0].At != now.Add(44*time.Second).UTC().Format(time.RFC3339) {
		t.Fatalf("%+v %v", s, e)
	}
	p, _ := statePath(activityFile)
	b, e := os.ReadFile(p)
	if e != nil || strings.Contains(string(b), "private") || strings.Contains(string(b), "secret") {
		t.Fatal("private data persisted", e)
	}
	if code, _ := j.dispatch("activity/set", json.RawMessage(`{"paused":true}`)); code != 200 {
		t.Fatal(code)
	}
	j.record("qos/apply", 429, nil, now)
	s, e = loadActivity()
	if e != nil || !s.Paused || s.Entries[0].Operation != "focus/apply" {
		t.Fatal(s, e)
	}
	if code, _ := j.dispatch("activity/clear", json.RawMessage(`{}`)); code == 200 {
		t.Fatal("clear without approval")
	}
	if code, _ := j.dispatch("activity/clear", json.RawMessage(`{"confirm":true}`)); code != 200 {
		t.Fatal(code)
	}
	s, e = loadActivity()
	if e != nil || !s.Paused || len(s.Entries) != 0 {
		t.Fatal(s, e)
	}
}
func TestActivityResultAndDispatch(t *testing.T) {
	activityTestDir(t)
	for _, v := range []struct {
		status     int
		body, want string
	}{{200, `{"errors":["failed"]}`, "Review"}, {200, `{"rows":[{"state":"error"}]}`, "Review"}, {200, `{"cancelled":true}`, "Review"}, {200, `{"warning":"partial"}`, "Review"}, {200, `{"ok":true}`, "Returned"}, {400, `{}`, "Failed"}, {429, `{}`, "Busy"}} {
		if got := activityResult(v.status, json.RawMessage(v.body)); got != v.want {
			t.Errorf("%v: %s", v, got)
		}
	}
	n := testEngine()
	code, _ := safeDispatch(n, nativeRequest{1, "tune/preset", json.RawMessage(`{"preset":"not-valid"}`)})
	if code == 200 {
		t.Fatal("bad preset accepted")
	}
	s, e := loadActivity()
	if e != nil || len(s.Entries) != 1 || s.Entries[0].Result != "Failed" {
		t.Fatal(s, e)
	}
}
func TestActivityRecoveryIndependentOfHistory(t *testing.T) {
	activityTestDir(t)
	j := activityJournal{}
	if e := writeState(rssJournal, map[string]string{"guid": "private adapter id"}); e != nil {
		t.Fatal(e)
	}
	p, _ := statePath(activityFile)
	if e := os.WriteFile(p, []byte(`broken`), 0600); e != nil {
		t.Fatal(e)
	}
	code, b := j.dispatch("activity/status", nil)
	if code != 200 || !strings.Contains(string(b), `"available":false`) || !strings.Contains(string(b), `"id":"adapter","state":"Record present"`) || strings.Contains(string(b), "private adapter") {
		t.Fatal(code, string(b))
	}
	j.record("tune/preset", 200, json.RawMessage(`{}`), time.Now())
	raw, _ := os.ReadFile(p)
	if string(raw) != "broken" {
		t.Fatal("corrupt journal overwritten")
	}
	if code, _ = j.dispatch("activity/clear", json.RawMessage(`{"confirm":true}`)); code == 200 {
		t.Fatal("damaged history overwritten")
	}
	if e := removeState(activityFile); e != nil {
		t.Fatal(e)
	}
	if code, _ = j.dispatch("activity/clear", json.RawMessage(`{"confirm":true}`)); code != 200 {
		t.Fatal(code)
	}
	if _, e := os.Stat(mustStatePath(t, rssJournal)); e != nil {
		t.Fatal("recovery journal removed", e)
	}
}
func mustStatePath(t *testing.T, name string) string {
	t.Helper()
	p, e := statePath(name)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
