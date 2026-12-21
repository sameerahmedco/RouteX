package main

import (
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

func appTable(t appNetTable, pid, state uint32) []byte {
	b := make([]byte, 4+t.stride)
	binary.LittleEndian.PutUint32(b, 1)
	binary.LittleEndian.PutUint32(b[4+t.pidOffset:], pid)
	if t.tcp {
		binary.LittleEndian.PutUint32(b[4+t.stateOffset:], state)
	}
	return b
}
func TestAppNetAggregation(t *testing.T) {
	v, e := collectAppNet(func(a appNetTable) ([]byte, error) { return appTable(a, 42, 5), nil }, func() (map[uint32]string, error) { return map[uint32]string{42: "browser.exe"}, nil })
	if e != nil || v.Tables != 4 || v.Total != 1 || len(v.Rows) != 1 || v.Rows[0].Established != 2 || v.Rows[0].UDP != 2 || v.Rows[0].Name != "browser.exe" || v.Warning != "" {
		t.Fatalf("%+v %v", v, e)
	}
}
func TestAppNetPartial(t *testing.T) {
	v, e := collectAppNet(func(a appNetTable) ([]byte, error) {
		if a.family == 23 {
			return nil, errors.New("unavailable")
		}
		return appTable(a, 0, 2), nil
	}, func() (map[uint32]string, error) { return nil, errors.New("denied") })
	if e != nil || v.Tables != 2 || v.Rows[0].Name != "Owner unavailable" || v.Rows[0].Listening != 1 || !strings.Contains(v.Warning, "IPv6 TCP") || !strings.Contains(v.Warning, "Process names unavailable") {
		t.Fatalf("%+v %v", v, e)
	}
}
func TestAppNetRejectTruncated(t *testing.T) {
	rows := map[uint32]*appNetRow{}
	a := appNetTables[0]
	b := appTable(a, 12, 5)
	binary.LittleEndian.PutUint32(b, 2)
	if readAppNetTable(a, b, rows) == nil || len(rows) != 0 {
		t.Fatal("invalid table accepted")
	}
	_, e := collectAppNet(func(a appNetTable) ([]byte, error) { return b[:3], nil }, func() (map[uint32]string, error) { return nil, nil })
	if e == nil {
		t.Fatal("all failures became success")
	}
}
func TestAppNetCapSort(t *testing.T) {
	v, e := collectAppNet(func(a appNetTable) ([]byte, error) {
		b := make([]byte, 4+150*a.stride)
		binary.LittleEndian.PutUint32(b, 150)
		for i := 0; i < 150; i++ {
			copy(b[4+i*a.stride:], appTable(a, uint32(150-i), 5)[4:])
		}
		return b, nil
	}, func() (map[uint32]string, error) { return map[uint32]string{1: "a\n\u202eb"}, nil })
	if e != nil || v.Total != 150 || len(v.Rows) != 120 || v.Rows[0].PID != 1 || v.Rows[0].Name != "a  b" || !strings.Contains(v.Warning, "120") {
		t.Fatalf("%+v %v", v, e)
	}
}
