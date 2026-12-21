package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestDirectStartupPersistenceAndRestore(t *testing.T) {
	values, fail := fakeTuning(t)
	s, _ := lookupTune("startup-steam")
	original := "1:53007400650061006d002e006500780065000000" // Steam.exe, exact UTF-16 bytes
	values[s.ID] = original
	if e := setTune(s, true); e != nil || values[s.ID] != "absent" {
		t.Fatal(e, values)
	}
	if e := restoreTuneRecords(true); e != nil || values[s.ID] != "absent" {
		t.Fatal("session exit restored persistent startup", e)
	}
	rows, e := tuneRecords()
	if e != nil || len(rows) != 1 || rows[0].Before != original {
		t.Fatal(rows, e)
	}
	// Do not overwrite an externally re-created entry.
	values[s.ID] = "2:78000000"
	if e := setTune(s, false); e == nil || values[s.ID] != "2:78000000" {
		t.Fatal("external entry overwritten", e)
	}
	values[s.ID] = "absent"
	*fail = true
	if e := setTune(s, false); e == nil {
		t.Fatal("restore failure hidden")
	}
	rows, e = tuneRecords()
	if e != nil || len(rows) != 1 {
		t.Fatal("lost recovery record", e)
	}
	*fail = false
	if e := restoreTunes(); e != nil || values[s.ID] != original {
		t.Fatal(e, values)
	}
	rows, e = tuneRecords()
	if e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
}
func TestDirectStartupEncodingAndAvailability(t *testing.T) {
	for _, v := range []string{"1:78000000", "2:78000000", "absent"} {
		if _, _, ok := startupValue(v); !ok {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"3:78000000", "1:ff", "1:7800", "1:00000000", "1:7800000061000000", "1:xyz", "1:" + strings.Repeat("00", 2049)} {
		if _, _, ok := startupValue(v); ok {
			t.Fatal("accepted invalid startup value", v[:min(30, len(v))])
		}
	}
	values, _ := fakeTuning(t)
	values["startup-discord"] = "absent"
	status, e := tuneStatus("", nil)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range status.Rows {
		if row.ID == "startup-discord" && row.State != "Not registered" {
			t.Fatal(row)
		}
	}
	if len(tuneSpecs) > 64 {
		t.Fatal("native catalog bound exceeded")
	}
	for _, id := range []string{"comboanim", "listanim", "selectionfade", "dropshadow", "throttle"} {
		s, ok := lookupTune(id)
		if !ok || !canTune(s) {
			t.Fatal(id)
		}
		if e := setTune(s, true); e != nil {
			t.Fatal(e)
		}
		if e := setTune(s, false); e != nil {
			t.Fatal(e)
		}
	}
}
func TestQuickCleanConfirmationAndIsolation(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	oldScan, oldClean, oldRows := scanCategory, performCleanCategory, cleanRows
	cleanRows = map[string]cleanRow{}
	t.Cleanup(func() { scanCategory, performCleanCategory, cleanRows = oldScan, oldClean, oldRows })
	calls := map[string]int{}
	scanCategory = func(id string) (TempResult, error) {
		calls["scan/"+id]++
		if id == "browser" {
			return TempResult{}, errors.New("scan failed")
		}
		if id == "thumbnail" {
			return TempResult{}, nil
		}
		return TempResult{Count: 2, Bytes: 1024}, nil
	}
	performCleanCategory = func(id string, remove bool) (TempResult, error) {
		if !remove {
			t.Fatal("unexpected call")
		}
		calls["delete/"+id]++
		if id == "discord" {
			return TempResult{}, errors.New("Discord is open")
		}
		return TempResult{Count: 1, Bytes: 512, Skipped: 1}, nil
	}
	if code, _ := cleanDispatch("clean/quick", json.RawMessage(`{}`)); code == 200 || len(calls) > 0 {
		t.Fatal("unconfirmed cleanup ran")
	}
	code, b := cleanDispatch("clean/quick", json.RawMessage(`{"confirm":true}`))
	if code != 200 {
		t.Fatal(string(b))
	}
	if len(calls) != 6 || calls["delete/temp"] != 1 || calls["delete/discord"] != 1 || calls["delete/browser"] != 0 || calls["delete/thumbnail"] != 0 {
		t.Fatal(calls)
	}
	for _, id := range []string{"recent", "shader", "logs", "font", "dnsflush"} {
		if calls["scan/"+id]+calls["delete/"+id] != 0 {
			t.Fatal(id)
		}
	}
	if cleanRows["temp"].State != "Done" || cleanRows["browser"].State != "Error" || cleanRows["discord"].State != "Error" || !strings.Contains(string(b), "2 categories need attention") {
		t.Fatal(string(b))
	}
}
func TestSmartDirectDNSCancellationAndOptIn(t *testing.T) {
	for _, q := range []smartOptions{{ApplyDNS: true, Route: true}, {DNS: true, Route: true, RequireVPN: true, ApplyDNS: true}} {
		if validateSmart(&q) == nil {
			t.Fatal("invalid opt-in accepted", q)
		}
	}
	q := smartOptions{DNS: true, ApplyDNS: true}
	if e := validateSmart(&q); e != nil {
		t.Fatal(e)
	}
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	oldQ, oldS, oldA, oldM := dnsQuery, dnsSet, dnsAdmin, dnsMeasure
	t.Cleanup(func() { dnsQuery, dnsSet, dnsAdmin, dnsMeasure = oldQ, oldS, oldA, oldM })
	dnsAdmin = func() bool { return true }
	dnsQuery = func(string) (dnsAdapter, error) {
		return dnsAdapter{Guid: "381b4222-f694-41f0-9685-ff5bb260df2e", Index: 7, DHCP: "192.168.0.1", Effective: "192.168.0.1"}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dnsMeasure = func() []dnsResult {
		cancel()
		return []dnsResult{{Address: "Windows", Median: 50, Replies: 3}, {Address: "1.1.1.1", Median: 5, Replies: 3}}
	}
	dnsSet = func(int, string, string) error { t.Fatal("cancelled DNS wrote a value"); return nil }
	if _, e := applyBestDNSContext(ctx); e == nil {
		t.Fatal("cancellation ignored")
	}
	if _, ok, e := loadDNSRecord(); ok || e != nil {
		t.Fatal("unexpected journal", ok, e)
	}
}
