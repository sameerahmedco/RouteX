package main

import (
	"errors"
	"testing"
)

func TestPowerSession(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	oldGet, oldAvail, oldSet := powerGet, powerAvailable, powerSet
	defer func() { powerGet = oldGet; powerAvailable = oldAvail; powerSet = oldSet }()
	balanced := "381b4222-f694-41f0-9685-ff5bb260df2e"
	active := balanced
	available := true
	calls := 0
	fail := false
	powerGet = func() (string, error) { return active, nil }
	powerAvailable = func() (bool, error) { return available, nil }
	powerSet = func(s string) error {
		calls++
		if fail {
			return errors.New("denied")
		}
		active = s
		return nil
	}
	if e := applyBoost(); e != nil || active != highPerformance {
		t.Fatalf("apply: %v", e)
	}
	r, ok, e := powerRecord()
	if e != nil || !ok || r.Previous != balanced {
		t.Fatalf("backup invalid: %+v %v", r, e)
	}
	if e := applyBoost(); e != nil || calls != 1 {
		t.Fatal("reapply should be idempotent")
	}
	if e := restoreBoost(); e != nil || active != balanced {
		t.Fatalf("restore: %v", e)
	}
	if _, ok, e := powerRecord(); ok || e != nil {
		t.Fatal("recovery record not cleared")
	}
	if e := applyBoost(); e != nil {
		t.Fatal(e)
	}
	external := "a1841308-3541-4fab-bc81-f71556f20b4a"
	active = external
	before := calls
	if e := restoreBoost(); e != nil || active != external || calls != before {
		t.Fatal("external change overwritten")
	}
	active = balanced
	available = false
	if e := applyBoost(); e == nil {
		t.Fatal("missing power plan accepted")
	}
	available = true
	fail = true
	if e := applyBoost(); e == nil {
		t.Fatal("failed power change reported success")
	}
	if _, ok, _ := powerRecord(); !ok {
		t.Fatal("missing recovery after failure")
	}
	if e := restoreBoost(); e != nil {
		t.Fatal(e)
	}
}
func TestGUID(t *testing.T) {
	if v, e := firstGUID("Power Scheme GUID: 8C5E7FDA-E8BF-4A96-9A85-A6E23A8C635C (High performance)"); e != nil || v != highPerformance {
		t.Fatalf("%s %v", v, e)
	}
	if _, e := firstGUID("no plan"); e == nil {
		t.Fatal("invalid GUID accepted")
	}
}
