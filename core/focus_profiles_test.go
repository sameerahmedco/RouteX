package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSavedProfileLifecycle(t *testing.T) {
	_, _, pri, _ := fakePair(t)
	q := focusProfileRequest{"cs2.exe", "discord.exe"}
	if _, e := editFocusProfile(q, false); e != nil {
		t.Fatal(e)
	}
	p, e := readFocusProfiles()
	if e != nil || p[q.Foreground] != q.Background {
		t.Fatal(p, e)
	}
	if pri[100] != focusNormal || pri[101] != focusNormal {
		t.Fatal("saving changed priority", pri)
	}
	q.Background = "spotify.exe"
	if _, e := editFocusProfile(q, false); e != nil {
		t.Fatal(e)
	}
	p, e = readFocusProfiles()
	if e != nil || p[q.Foreground] != q.Background || len(p) != 1 {
		t.Fatal(p, e)
	}
	if _, e = editFocusProfile(q, true); e != nil {
		t.Fatal(e)
	}
	p, e = readFocusProfiles()
	if e != nil || len(p) != 0 {
		t.Fatal(p, e)
	}
}
func TestSavedProfileRejectsUnapprovedAndCorrupt(t *testing.T) {
	fakePair(t)
	for _, q := range []focusProfileRequest{{"winlogon.exe", "discord.exe"}, {"cs2.exe", "msmpeng.exe"}, {"CS2.exe", "discord.exe"}, {"cs2.exe", "../discord.exe"}} {
		if _, e := editFocusProfile(q, false); e == nil {
			t.Fatal(q)
		}
	}
	path, e := statePath(focusProfilesFile)
	if e != nil {
		t.Fatal(e)
	}
	if e = writeState(focusProfilesFile, map[string]string{"cs2.exe": "winlogon.exe"}); e != nil {
		t.Fatal(e)
	}
	before, _ := os.ReadFile(path)
	if _, e = editFocusProfile(focusProfileRequest{"cs2.exe", "discord.exe"}, false); e == nil {
		t.Fatal("overwrote invalid file")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("corrupt data lost")
	}
}
func TestSavedProfileDispatch(t *testing.T) {
	pair, _, pri, _ := fakePair(t)
	old := focusList
	t.Cleanup(func() { focusList = old })
	focusList = func() ([]focusRow, error) {
		return []focusRow{{focusIdentity: pair.Foreground, Label: "CS2"}, {focusIdentity: pair.Background, Label: "Discord", Relief: true}}, nil
	}
	code, raw := focusDispatch("focus/profile-save", json.RawMessage(`{"foreground":"cs2.exe","background":"discord.exe"}`))
	var out focusReply
	if code != 200 || json.Unmarshal(raw, &out) != nil || !out.ProfilesReady || len(out.Rows) != 2 || out.Rows[0].SavedBackground != "discord.exe" || out.Rows[1].SavedBackground != "" || pri[100] != focusNormal {
		t.Fatal(code, string(raw), pri)
	}
	code, raw = focusDispatch("focus/profile-forget", json.RawMessage(`{"foreground":"cs2.exe"}`))
	out = focusReply{}
	if code != 200 || json.Unmarshal(raw, &out) != nil || out.Rows[0].SavedBackground != "" {
		t.Fatal(code, string(raw))
	}
}
