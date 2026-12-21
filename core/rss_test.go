package main

import (
	"errors"
	"testing"
)

const rssTestGUID = "381b4222-f694-41f0-9685-ff5bb260df2e"
const rssOtherGUID = "381b4222-f694-41f0-9685-ff5bb260df2f"

func TestRSSJournalAndRecovery(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	q, s, a := rssQuery, rssSet, rssAdmin
	t.Cleanup(func() { rssQuery, rssSet, rssAdmin = q, s, a })
	cur := rssAdapter{GUID: rssTestGUID, Supported: true}
	admin := true
	fail := false
	calls := 0
	rssAdmin = func() bool { return admin }
	rssQuery = func(guid string) (rssAdapter, error) { return cur, nil }
	rssSet = func(guid string, enable bool) error {
		calls++
		r, ok, e := loadRSS()
		if e != nil || !ok || r.GUID != guid || guid != cur.GUID {
			t.Fatal("mutation without correct journal", r, e)
		}
		cur.Enabled = enable
		if fail {
			return errors.New("simulated partial failure")
		}
		return nil
	}
	if v, e := rssStatus(); e != nil || !v.Supported || v.Enabled || v.Managed {
		t.Fatal(v, e)
	}
	admin = false
	if applyRSS(rssTestGUID) == nil || calls != 0 {
		t.Fatal("changed without admin")
	}
	admin = true
	if applyRSS(rssOtherGUID) == nil || calls != 0 {
		t.Fatal("changed stale adapter")
	}
	cur.Supported = false
	if applyRSS(rssTestGUID) == nil || calls != 0 {
		t.Fatal("changed unsupported adapter")
	}
	cur.Supported = true
	cur.Enabled = true
	if applyRSS(rssTestGUID) == nil || calls != 0 {
		t.Fatal("changed already enabled adapter")
	}
	cur.Enabled = false
	if e := applyRSS(rssTestGUID); e != nil || !cur.Enabled || calls != 1 {
		t.Fatal(e, cur, calls)
	}
	if applyRSS(rssTestGUID) == nil || calls != 1 {
		t.Fatal("overwrote recovery record")
	}
	cur.GUID = rssOtherGUID
	if restoreRSS() == nil || calls != 1 {
		t.Fatal("restored wrong adapter")
	}
	cur.GUID = rssTestGUID
	admin = false
	if restoreRSS() == nil || calls != 1 {
		t.Fatal("restored without permission")
	}
	admin = true
	if e := restoreRSS(); e != nil || cur.Enabled || calls != 2 {
		t.Fatal(e, cur, calls)
	}
	if _, ok, e := loadRSS(); ok || e != nil {
		t.Fatal("record not cleared", ok, e)
	}
	fail = true
	if applyRSS(rssTestGUID) == nil || !cur.Enabled {
		t.Fatal("partial write not reported")
	}
	if v, e := rssStatus(); e != nil || !v.Managed {
		t.Fatal("recovery missing", v, e)
	}
	fail = false
	if e := restoreRSS(); e != nil || cur.Enabled {
		t.Fatal(e, cur)
	}
	if e := writeState(rssJournal, rssRecord{rssTestGUID, 99}); e != nil {
		t.Fatal(e)
	}
	prev := calls
	if restoreRSS() == nil || calls != prev {
		t.Fatal("invalid journal caused mutation")
	}
}
func TestRSSReadUnavailableIsLocal(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	q, a := rssQuery, rssAdmin
	t.Cleanup(func() { rssQuery, rssAdmin = q, a })
	rssAdmin = func() bool { return false }
	rssQuery = func(string) (rssAdapter, error) { return rssAdapter{}, errors.New("No eligible adapter") }
	v, e := rssStatus()
	if e != nil || v.Supported || v.Managed || v.Message == "" {
		t.Fatal(v, e)
	}
	if e := writeState(rssJournal, rssRecord{rssTestGUID, 1}); e != nil {
		t.Fatal(e)
	}
	v, e = rssStatus()
	if e != nil || !v.Managed || v.Supported || v.GUID != rssTestGUID {
		t.Fatal(v, e)
	}
}
