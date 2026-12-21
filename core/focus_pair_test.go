package main

import (
	"errors"
	"testing"
)

func fakePair(t *testing.T) (focusPair, map[uint32]focusIdentity, map[uint32]uint32, map[uint32]bool) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	old := focusOpen
	t.Cleanup(func() { focusOpen = old })
	g := focusIdentity{PID: 100, Stamp: "123", Exe: "cs2.exe", Priority: focusNormal}
	b := focusIdentity{PID: 101, Stamp: "124", Exe: "discord.exe", Priority: focusNormal}
	ids := map[uint32]focusIdentity{100: g, 101: b}
	priorities := map[uint32]uint32{100: focusNormal, 101: focusNormal}
	fails := map[uint32]bool{}
	focusOpen = func(pid uint32, change bool) (focusHandle, error) {
		i, ok := ids[pid]
		if !ok {
			return focusHandle{}, errFocusGone
		}
		i.Priority = priorities[pid]
		return focusHandle{identity: i, close: func() {}, read: func() (uint32, error) { return priorities[pid], nil }, set: func(v uint32) error {
			if fails[pid] {
				return errors.New("permission denied")
			}
			priorities[pid] = v
			return nil
		}}, nil
	}
	return focusPair{g, b}, ids, priorities, fails
}
func TestPairRestoresWhenWorkloadExits(t *testing.T) {
	p, ids, pri, _ := fakePair(t)
	if e := applyPair(p); e != nil {
		t.Fatal(e)
	}
	if pri[100] != focusAbove || pri[101] != focusBelow {
		t.Fatal(pri)
	}
	if msg, e := reconcilePair(); e != nil || msg != "" {
		t.Fatal(msg, e)
	}
	delete(ids, 100)
	if msg, e := reconcilePair(); e != nil || msg == "" || pri[101] != focusNormal {
		t.Fatal(msg, e, pri)
	}
	if _, ok, e := pairRecord(); ok || e != nil {
		t.Fatal(ok, e)
	}
}
func TestPairDoesNotTouchReusedOrExternalProcess(t *testing.T) {
	p, ids, pri, _ := fakePair(t)
	if e := applyPair(p); e != nil {
		t.Fatal(e)
	}
	newID := ids[100]
	newID.Stamp = "456"
	ids[100] = newID
	pri[100] = 0x80
	pri[101] = 0x80
	if _, e := reconcilePair(); e != nil {
		t.Fatal(e)
	}
	if pri[100] != 0x80 || pri[101] != 0x80 {
		t.Fatal(pri)
	}
}
func TestPairRollsBackPartialFailure(t *testing.T) {
	p, _, pri, fail := fakePair(t)
	fail[101] = true
	if e := applyPair(p); e == nil {
		t.Fatal("accepted failure")
	}
	if pri[100] != focusNormal || pri[101] != focusNormal {
		t.Fatal(pri)
	}
	if _, ok, e := pairRecord(); ok || e != nil {
		t.Fatal(ok, e)
	}
}
func TestPairRetainsRecoveryOnRestoreFailure(t *testing.T) {
	p, ids, pri, fail := fakePair(t)
	if e := applyPair(p); e != nil {
		t.Fatal(e)
	}
	delete(ids, 100)
	fail[101] = true
	if _, e := reconcilePair(); e == nil {
		t.Fatal("failure hidden")
	}
	if _, ok, e := pairRecord(); !ok || e != nil || pri[101] != focusBelow {
		t.Fatal(ok, e, pri)
	}
	fail[101] = false
	if _, e := reconcilePair(); e != nil || pri[101] != focusNormal {
		t.Fatal(e, pri)
	}
}
func TestPairRejectsExistingAndStale(t *testing.T) {
	p, _, pri, _ := fakePair(t)
	if e := applyFocus(p.Foreground); e != nil {
		t.Fatal(e)
	}
	if e := applyPair(p); e == nil || pri[100] != focusAbove || pri[101] != focusNormal {
		t.Fatal(e, pri)
	}
	if _, e := restoreAllPriorities(); e != nil {
		t.Fatal(e)
	}
	p.Background.Stamp = "1234"
	if e := applyPair(p); e == nil || pri[100] != focusNormal {
		t.Fatal(e, pri)
	}
}
func TestPairCrashBeforeForegroundOrRelief(t *testing.T) {
	p, _, pri, _ := fakePair(t)
	if e := writeState(pairFile, p); e != nil {
		t.Fatal(e)
	}
	if _, e := reconcilePair(); e != nil {
		t.Fatal(e)
	}
	if _, ok, e := pairRecord(); ok || e != nil {
		t.Fatal(ok, e)
	}
	if e := writeState(pairFile, p); e != nil {
		t.Fatal(e)
	}
	if e := applyPriority(p.Background, true); e != nil {
		t.Fatal(e)
	}
	if _, e := reconcilePair(); e != nil || pri[101] != focusNormal {
		t.Fatal(e, pri)
	}
}
