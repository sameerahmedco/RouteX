package main

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"
)

func loadFixture() loadReport {
	return loadReport{Idle: loadPhase{Replies: 6, Median: 20, P95: 25}, Loaded: loadPhase{Replies: 4, Median: 80, P95: 100}, After: loadPhase{Replies: 4, Median: 22, P95: 25}, Upload: speedReading{Mbps: 60, Bytes: loadUploadBytes}}
}
func TestLoadRecommendation(t *testing.T) {
	r := loadFixture()
	recommendLoad(&r)
	if r.State != "advice" || r.Suggested != 10 || r.Increase != 60 {
		t.Fatal(r)
	}
	for _, mutate := range []func(*loadReport){func(v *loadReport) { v.Loaded.Replies = 2 }, func(v *loadReport) { v.Loaded.Missed = 1 }, func(v *loadReport) { v.After.Median = 80 }, func(v *loadReport) { v.Upload.Bytes-- }, func(v *loadReport) { v.Upload.Mbps = 2 }} {
		v := loadFixture()
		mutate(&v)
		recommendLoad(&v)
		if v.Suggested != 0 || v.State != "inconclusive" {
			t.Fatal(v)
		}
	}
	r = loadFixture()
	r.Loaded.Median = 28
	r.Loaded.P95 = 32
	recommendLoad(&r)
	if r.State != "stable" || r.Suggested != 0 {
		t.Fatal(r)
	}
}
func TestLoadTailSpikesDoNotApply(t *testing.T) {
	r := loadFixture()
	r.Loaded.Median = 28
	recommendLoad(&r)
	if r.State != "inconclusive" || r.Suggested != 0 {
		t.Fatal(r)
	}
}
func TestLoadStatsSeparateNoReply(t *testing.T) {
	s := loadStats([]Probe{{OK: true, MS: 10}, {OK: false}, {OK: true, MS: 20}, {OK: true, MS: -2}}, 1)
	if s.Replies != 2 || s.Missed != 1 || s.Errors != 2 || s.Median != 15 || s.P95 != 20 {
		t.Fatal(s)
	}
}
func TestLoadLimitVerification(t *testing.T) {
	base := qosReport{Groups: []qosGroupStatus{{ID: "sync", Total: 3}, {ID: "launchers", Total: 2}, {ID: "browser", Total: 3}}}
	status := func() (qosReport, error) { return base, nil }
	calls := 0
	apply := func(n int) (qosReport, error) {
		calls++
		return qosReport{Groups: []qosGroupStatus{{ID: "sync", Total: 3, Active: 3, Rate: uint64(n)}}}, nil
	}
	r := loadFixture()
	recommendLoad(&r)
	applyLoadLimit(context.Background(), &r, status, apply)
	if !r.Applied || calls != 1 {
		t.Fatal(r, calls)
	}
	base.Groups[0].Active = 1
	r = loadFixture()
	recommendLoad(&r)
	applyLoadLimit(context.Background(), &r, status, apply)
	if r.Applied || calls != 1 {
		t.Fatal("overwrote active", r)
	}
	base.Groups[0].Active = 0
	r = loadFixture()
	recommendLoad(&r)
	applyLoadLimit(context.Background(), &r, status, func(int) (qosReport, error) { return qosReport{}, errors.New("denied") })
	if r.Applied || r.State != "error" {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r = loadFixture()
	recommendLoad(&r)
	applyLoadLimit(ctx, &r, status, apply)
	if r.State != "cancelled" || calls != 1 {
		t.Fatal(r)
	}
}
func TestLoadCancelAndShortUpload(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	probe := func(netip.Addr) (Probe, error) { calls++; return Probe{OK: true, MS: 20}, nil }
	upload := func(ctx context.Context, first func()) speedReading {
		first()
		return speedReading{Mbps: 60, Bytes: loadUploadBytes}
	}
	r := runLoadTest(ctx, probe, upload, time.Millisecond)
	if r.State != "cancelled" || calls != 0 {
		t.Fatal(r, calls)
	}
	r = runLoadTest(context.Background(), probe, upload, time.Millisecond)
	if r.State != "inconclusive" || r.Suggested != 0 {
		t.Fatal(r)
	}
}

func TestLoadSkipsUnstableIdle(t *testing.T) {
	for _, bad := range []Probe{{OK: false}, {OK: true, MS: 100}} {
		count, uploads := 0, 0
		r := runLoadTest(context.Background(), func(netip.Addr) (Probe, error) {
			count++
			if count == 3 {
				return bad, nil
			}
			return Probe{OK: true, MS: 20}, nil
		}, func(context.Context, func()) speedReading { uploads++; return speedReading{} }, time.Microsecond)
		if uploads != 0 || r.State != "inconclusive" || r.Applied || r.Suggested != 0 {
			t.Fatal(r, uploads)
		}
	}
}

func TestLoadRejectsUnstableRecoveryTail(t *testing.T) {
	r := loadFixture()
	r.After.P95 = 95
	recommendLoad(&r)
	if r.State != "inconclusive" || r.Suggested != 0 {
		t.Fatal(r)
	}
}
