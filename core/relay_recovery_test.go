package main

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestMissingRelayPreservesOwnership(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	old := Relay{Name: "RouteX-owned", Config: filepath.Join(t.TempDir(), "RouteX-owned.conf"), Mode: "full", Target: "1.1.1.1", State: "running", Endpoint: "example.com:51820"}
	if e := writeState("relay.json", old); e != nil {
		t.Fatal(e)
	}
	got, e := recoverRelayWith(func(n string) (string, error) {
		if n != old.Name {
			t.Fatal(n)
		}
		return "not installed", nil
	})
	if e != nil || got.Name != old.Name || got.Config != old.Config || got.State != "not installed" {
		t.Fatal(got, e)
	}
	var stored Relay
	ok, e := readState("relay.json", &stored)
	if e != nil || !ok || stored != old {
		t.Fatal(ok, stored, e)
	}
	e = restartTrackedRelay(got, func(Relay) error { return nil }, func(bool, string) error { return errors.New("cancelled UAC") }, func(string, string) (string, error) { t.Fatal("waited after failed start"); return "", nil })
	if e == nil {
		t.Fatal("reported success")
	}
	ok, e = readState("relay.json", &stored)
	if e != nil || !ok || stored != old {
		t.Fatal(ok, stored, e)
	}
	if e = forgetRelay(old.Name); e != nil {
		t.Fatal(e)
	}
	got, e = recoverRelayWith(func(string) (string, error) { t.Fatal("queried removed record"); return "", nil })
	if e != nil || got.Name != "" {
		t.Fatal(got, e)
	}
}
func TestRecoveryStateReadFailureDoesNotClear(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	old := Relay{Name: "RouteX-owned", Config: filepath.Join(t.TempDir(), "RouteX-owned.conf"), Mode: "full", Target: "1.1.1.1"}
	if e := writeState("relay.json", old); e != nil {
		t.Fatal(e)
	}
	if _, e := recoverRelayWith(func(string) (string, error) { return "unknown", errors.New("access denied") }); e == nil {
		t.Fatal("swallowed error")
	}
	var stored Relay
	ok, e := readState("relay.json", &stored)
	if e != nil || !ok || stored != old {
		t.Fatal(stored, e)
	}
}
