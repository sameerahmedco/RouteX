package main

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func TestTCPModuleTables(t *testing.T) {
	for _, family := range []int{2, 23} {
		stride, st, owner, created := 160, 0, 20, 24
		if family == 23 {
			stride, st, owner, created = 192, 48, 52, 56
		}
		b := make([]byte, 8+3*stride)
		binary.LittleEndian.PutUint32(b, 3)
		for i := 0; i < 3; i++ {
			r := b[8+i*stride:]
			binary.LittleEndian.PutUint32(r[st:], 5)
			binary.LittleEndian.PutUint32(r[owner:], 42)
			binary.LittleEndian.PutUint64(r[created:], uint64(123+i))
		}
		binary.LittleEndian.PutUint32(b[8+stride+owner:], 99)
		binary.LittleEndian.PutUint32(b[8+2*stride+st:], 2)
		got, e := parseTCPModule(family, b, 42)
		if e != nil || len(got) != 1 || got[0].Created != 123 || got[0].PID != 42 || binary.LittleEndian.Uint32(got[0].Row[:]) != 5 {
			t.Fatalf("family %d: %+v %v", family, got, e)
		}
		if _, e := parseTCPModule(family, b[:len(b)-1], 42); e == nil {
			t.Fatal("truncated table accepted")
		}
	}
}
func TestTCPBandwidthSample(t *testing.T) {
	a := tcpSampleKey{Family: 2, PID: 77, Created: 1}
	b := tcpSampleKey{Family: 23, PID: 77, Created: 2}
	c := tcpSampleKey{Family: 2, PID: 77, Created: 3}
	reused := c
	reused.Created = 4
	start := time.Unix(100, 0)
	current := start
	enabled := map[tcpSampleKey]bool{a: true}
	values := map[tcpSampleKey]tcpCounters{a: {100, 50}, b: {500, 100}, c: {10, 10}}
	changes := map[tcpSampleKey][]bool{}
	list := func(uint32) ([]tcpSampleKey, string, error) {
		if current == start {
			return []tcpSampleKey{a, b, c}, "", nil
		}
		return []tcpSampleKey{a, b, reused}, "", nil
	}
	read := func(k tcpSampleKey) (bool, tcpCounters, error) { return enabled[k], values[k], nil }
	set := func(k tcpSampleKey, v bool) error { enabled[k] = v; changes[k] = append(changes[k], v); return nil }
	wait := func() {
		current = start.Add(3 * time.Second)
		values[a] = tcpCounters{3000100, 1500050}
		values[b] = tcpCounters{1500500, 750100}
	}
	report, e := sampleTCP(77, "test.exe", tcpSampleOps{list, read, set, wait, func() time.Time { return current }})
	if e != nil || report.Measured != 2 || report.Eligible != 3 || math.Abs(report.Down-12) > 0.001 || math.Abs(report.Up-6) > 0.001 {
		t.Fatalf("%+v %v", report, e)
	}
	if len(changes[a]) != 0 || len(changes[b]) != 2 || changes[b][1] || len(changes[c]) != 1 || len(changes[reused]) != 0 {
		t.Fatalf("bad restoration %+v", changes)
	}
	if !strings.Contains(report.Warning, "2 of 3") {
		t.Fatal(report.Warning)
	}
}
func TestTCPBandwidthErrors(t *testing.T) {
	k := tcpSampleKey{Family: 2, PID: 1, Created: 1}
	now := time.Unix(1, 0)
	count := 0
	enabled := false
	restores := 0
	list := func(uint32) ([]tcpSampleKey, string, error) { return []tcpSampleKey{k}, "", nil }
	read := func(tcpSampleKey) (bool, tcpCounters, error) {
		count++
		return enabled, tcpCounters{uint64(100 - count), 20}, nil
	}
	set := func(_ tcpSampleKey, v bool) error {
		enabled = v
		if !v {
			restores++
		}
		return nil
	}
	r, e := sampleTCP(1, "app", tcpSampleOps{list, read, set, func() { now = now.Add(3 * time.Second) }, func() time.Time { return now }})
	if e == nil || r.Down != -1 || restores != 1 || enabled {
		t.Fatalf("reset error not restored: %+v %v %d", r, e, restores)
	}
	_, e = sampleTCP(1, "app", tcpSampleOps{list, read, func(tcpSampleKey, bool) error { return errors.New("access is denied") }, func() { t.Fatal("wait after failed initialization") }, func() time.Time { return now }})
	if e == nil || !strings.Contains(e.Error(), "administrator") {
		t.Fatalf("%v", e)
	}
}
func TestTCPBandwidthRestoreWarning(t *testing.T) {
	k := tcpSampleKey{Family: 2, PID: 3, Created: 3}
	now := time.Unix(1, 0)
	on := false
	list := func(uint32) ([]tcpSampleKey, string, error) { return []tcpSampleKey{k}, "", nil }
	r, e := sampleTCP(3, "app", tcpSampleOps{list, func(tcpSampleKey) (bool, tcpCounters, error) { return on, tcpCounters{}, nil }, func(_ tcpSampleKey, v bool) error {
		if !v {
			return errors.New("failed")
		}
		on = true
		return nil
	}, func() { now = now.Add(3 * time.Second) }, func() time.Time { return now }})
	if e != nil || r.Measured != 1 || r.Down != 0 || r.Up != 0 || !strings.Contains(r.Warning, "Restore failed") {
		t.Fatalf("%+v %v", r, e)
	}
}
func TestTCPBandwidthInvalidRequest(t *testing.T) {
	for _, s := range []string{`{}`, `{"pid":0,"name":"app"}`, `{"pid":3,"name":""}`, `{"pid":-1,"name":"app"}`} {
		status, _ := appTrafficDispatch([]byte(s))
		if status == 200 {
			t.Fatal(s)
		}
	}
}
