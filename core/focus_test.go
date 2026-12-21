package main

import (
	"errors"
	"testing"
)

func fakeFocus(t *testing.T) (*focusIdentity, *uint32, *bool) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	orig := focusOpen
	t.Cleanup(func() { focusOpen = orig })
	i := focusIdentity{PID: 123, Stamp: "12345", Exe: "cs2.exe", Priority: focusNormal}
	priority := focusNormal
	fail := false
	focusOpen = func(pid uint32, change bool) (focusHandle, error) {
		v := i
		v.Priority = priority
		return focusHandle{identity: v, close: func() {}, read: func() (uint32, error) { return priority, nil }, set: func(p uint32) error {
			if _, ok, e := focusRecord(); !ok || e != nil {
				t.Fatal("missing recovery before write", e)
			}
			if fail {
				return errors.New("permission denied")
			}
			priority = p
			return nil
		}}, nil
	}
	return &i, &priority, &fail
}
func TestFocusApplyAndRestore(t *testing.T) {
	i, p, _ := fakeFocus(t)
	if e := applyFocus(*i); e != nil || *p != focusAbove {
		t.Fatal(e, *p)
	}
	if e := applyFocus(*i); e == nil {
		t.Fatal("allowed second session")
	}
	if _, e := restoreFocus(); e != nil || *p != focusNormal {
		t.Fatal(e, *p)
	}
	if _, ok, e := focusRecord(); ok || e != nil {
		t.Fatal("record retained", e)
	}
}
func TestFocusIdentityAndFailure(t *testing.T) {
	i, p, fail := fakeFocus(t)
	q := *i
	q.Stamp = "42"
	if e := applyFocus(q); e == nil || *p != focusNormal {
		t.Fatal("stale PID applied")
	}
	*fail = true
	if e := applyFocus(*i); e == nil {
		t.Fatal("failure ignored")
	}
	if _, ok, e := focusRecord(); !ok || e != nil {
		t.Fatal("missing recovery", e)
	}
	*fail = false
	if _, e := restoreFocus(); e != nil {
		t.Fatal(e)
	}
	if e := applyFocus(*i); e != nil {
		t.Fatal(e)
	}
	i.Stamp = "999"
	*p = focusAbove
	if _, e := restoreFocus(); e != nil || *p != focusAbove {
		t.Fatal("reused PID changed", e, *p)
	}
}
func TestFocusExternalPriorityAndValidation(t *testing.T) {
	i, p, _ := fakeFocus(t)
	q := *i
	q.Exe = "csrss.exe"
	if e := applyFocus(q); e == nil {
		t.Fatal("system process accepted")
	}
	*p = 0x80
	if e := applyFocus(*i); e == nil {
		t.Fatal("overwrote external priority")
	}
	*p = focusNormal
	if e := applyFocus(*i); e != nil {
		t.Fatal(e)
	}
	*p = 0x80
	if _, e := restoreFocus(); e != nil || *p != 0x80 {
		t.Fatal("external priority changed", e)
	}
}

func TestIndependentBackgroundRelief(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	old := focusOpen
	t.Cleanup(func() { focusOpen = old })
	g := focusIdentity{PID: 100, Stamp: "123", Exe: "cs2.exe", Priority: focusNormal}
	b := focusIdentity{PID: 101, Stamp: "124", Exe: "discord.exe", Priority: focusNormal}
	priorities := map[uint32]uint32{100: focusNormal, 101: focusNormal}
	focusOpen = func(pid uint32, change bool) (focusHandle, error) {
		i := g
		if pid == 101 {
			i = b
		}
		i.Priority = priorities[pid]
		return focusHandle{identity: i, close: func() {}, read: func() (uint32, error) { return priorities[pid], nil }, set: func(v uint32) error {
			if _, ok, e := priorityRecord(pid == 101); !ok || e != nil {
				t.Fatal("missing recovery", e)
			}
			priorities[pid] = v
			return nil
		}}, nil
	}
	if e := applyPriority(b, false); e == nil {
		t.Fatal("background app accepted as foreground")
	}
	if e := applyPriority(g, true); e == nil {
		t.Fatal("game accepted as background")
	}
	if e := applyFocus(g); e != nil {
		t.Fatal(e)
	}
	if e := applyPriority(b, true); e != nil {
		t.Fatal(e)
	}
	if priorities[100] != focusAbove || priorities[101] != focusBelow {
		t.Fatal(priorities)
	}
	if e := applyPriority(b, true); e == nil {
		t.Fatal("duplicate relief session")
	}
	priorities[101] = 0x80 // external priority change must be preserved
	if _, e := restoreAllPriorities(); e != nil {
		t.Fatal(e)
	}
	if priorities[100] != focusNormal || priorities[101] != 0x80 {
		t.Fatal(priorities)
	}
	if _, ok, e := priorityRecord(true); ok || e != nil {
		t.Fatal(ok, e)
	}
}

func TestClearExitedPriorityKeepsLiveAndUnknown(t *testing.T) {
	i, p, _ := fakeFocus(t)
	if e := applyFocus(*i); e != nil {
		t.Fatal(e)
	}
	if gone, e := clearExitedPriority(false); gone || e != nil || *p != focusAbove {
		t.Fatal(gone, e, *p)
	}
	live := focusOpen
	focusOpen = func(uint32, bool) (focusHandle, error) { return focusHandle{}, errors.New("access denied") }
	if gone, e := clearExitedPriority(false); gone || e == nil {
		t.Fatal(gone, e)
	}
	if _, ok, e := focusRecord(); !ok || e != nil {
		t.Fatal(ok, e)
	}
	focusOpen = live
	i.Stamp = "98765"
	if gone, e := clearExitedPriority(false); !gone || e != nil || *p != focusAbove {
		t.Fatal(gone, e, *p)
	}
	if _, ok, e := focusRecord(); ok || e != nil {
		t.Fatal(ok, e)
	}
}
