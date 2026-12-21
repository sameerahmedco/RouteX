package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTempCleanupScope(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	old := filepath.Join(root, "old.tmp")
	fresh := filepath.Join(root, "fresh.tmp")
	sub := filepath.Join(root, "sub")
	for _, p := range []string{old, fresh} {
		if e := os.WriteFile(p, []byte("abc"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.Mkdir(sub, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(sub, "keep"), []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	past := now.Add(-8 * 24 * time.Hour)
	if e := os.Chtimes(old, past, past); e != nil {
		t.Fatal(e)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if e := os.WriteFile(outside, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	_ = os.Symlink(outside, filepath.Join(root, "link"))
	scan, e := cleanupTemp(root, false, now)
	if e != nil || scan.Count != 1 || scan.Bytes != 3 {
		t.Fatalf("scan: %+v %v", scan, e)
	}
	if _, e := os.Stat(old); e != nil {
		t.Fatal("scan deleted file")
	}
	result, e := cleanupTemp(root, true, now)
	if e != nil || result.Count != 1 {
		t.Fatalf("clean: %+v %v", result, e)
	}
	if _, e := os.Stat(old); !os.IsNotExist(e) {
		t.Fatal("old file not deleted")
	}
	for _, p := range []string{fresh, filepath.Join(sub, "keep"), outside} {
		if _, e := os.Stat(p); e != nil {
			t.Fatal("unexpected deletion", p, e)
		}
	}
}

func TestBackgroundAppPolicy(t *testing.T) {
	for input, want := range map[string]string{"CHROME.EXE": "chrome", "Discord.exe": "Discord", "ms-teams.exe": "ms-teams", "svchost.exe": "", "RouteX.exe": "", "VALORANT.exe": "", "wireguard.exe": "", "MsMpEng.exe": ""} {
		if got := backgroundAppName(input); got != want {
			t.Fatalf("%s: got %q want %q", input, got, want)
		}
	}
	empty := listBackgroundApps(nil)
	if empty == nil || len(empty) != 0 {
		t.Fatal("empty enumeration must be an empty list, not a failure")
	}
	got := listBackgroundApps(map[string]int{"chrome": 3, "Discord": 1, "svchost": 5, "Slack": 0})
	if len(got) != 2 || got[0].Name != "Discord" || got[1].Windows != 3 {
		t.Fatalf("unexpected list %+v", got)
	}
}
