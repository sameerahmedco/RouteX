package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Owner-PID table layouts contain only 32-bit-aligned fields. No addresses,
// ports or packet contents are retained. A UDP binding is not active traffic.
type appNetTable struct {
	name                                          string
	family, class, stride, pidOffset, stateOffset int
	tcp                                           bool
}

var appNetTables = []appNetTable{
	{"IPv4 TCP", 2, 5, 24, 20, 0, true}, {"IPv6 TCP", 23, 5, 56, 52, 48, true},
	{"IPv4 UDP", 2, 1, 12, 8, 0, false}, {"IPv6 UDP", 23, 1, 28, 24, 0, false},
}

const appNetMaxTable = 16 << 20
const appNetMaxRows = 120

type appNetRow struct {
	PID         uint32 `json:"pid"`
	Name        string `json:"name"`
	Established int    `json:"established"`
	Listening   int    `json:"listening"`
	Other       int    `json:"other"`
	UDP         int    `json:"udp"`
}
type appNetReport struct {
	At      string      `json:"at"`
	Rows    []appNetRow `json:"rows"`
	Total   int         `json:"total"`
	Tables  int         `json:"tables"`
	Warning string      `json:"warning"`
}

func readAppNetTable(t appNetTable, data []byte, rows map[uint32]*appNetRow) error {
	if len(data) < 4 || len(data) > appNetMaxTable {
		return errors.New("Invalid Windows connection table length")
	}
	count := uint64(binary.LittleEndian.Uint32(data))
	if count > uint64((len(data)-4)/t.stride) {
		return errors.New("Incomplete Windows connection table")
	}
	for i := uint64(0); i < count; i++ {
		b := data[4+int(i)*t.stride : 4+(int(i)+1)*t.stride]
		pid := binary.LittleEndian.Uint32(b[t.pidOffset:])
		r := rows[pid]
		if r == nil {
			r = &appNetRow{PID: pid}
			rows[pid] = r
		}
		if !t.tcp {
			r.UDP++
			continue
		}
		switch binary.LittleEndian.Uint32(b[t.stateOffset:]) {
		case 5:
			r.Established++
		case 2:
			r.Listening++
		default:
			r.Other++
		}
	}
	return nil
}
func safeAppNetName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
	r := []rune(strings.TrimSpace(s))
	if len(r) > 80 {
		r = r[:80]
	}
	return string(r)
}
func collectAppNet(query func(appNetTable) ([]byte, error), names func() (map[uint32]string, error)) (appNetReport, error) {
	report := appNetReport{Rows: []appNetRow{}}
	rows := map[uint32]*appNetRow{}
	warnings := []string{}
	for _, t := range appNetTables {
		b, e := query(t)
		if e == nil {
			e = readAppNetTable(t, b, rows)
		}
		if e != nil {
			warnings = append(warnings, t.name+": "+e.Error())
			continue
		}
		report.Tables++
	}
	if report.Tables == 0 {
		return report, fmt.Errorf("Windows connection table query failed: %s", strings.Join(warnings, "; "))
	}
	ns, e := names()
	if e != nil {
		warnings = append(warnings, "Process names unavailable; showing IDs")
	}
	for _, r := range rows {
		if r.PID == 0 {
			r.Name = "Owner unavailable"
		} else {
			r.Name = safeAppNetName(ns[r.PID])
			if r.Name == "" {
				r.Name = "Process name unavailable"
			}
		}
		report.Rows = append(report.Rows, *r)
	}
	sort.Slice(report.Rows, func(i, j int) bool {
		a, b := report.Rows[i], report.Rows[j]
		if a.Established != b.Established {
			return a.Established > b.Established
		}
		if a.UDP != b.UDP {
			return a.UDP > b.UDP
		}
		if a.Listening != b.Listening {
			return a.Listening > b.Listening
		}
		return a.PID < b.PID
	})
	report.Total = len(report.Rows)
	if len(report.Rows) > appNetMaxRows {
		report.Rows = report.Rows[:appNetMaxRows]
		warnings = append(warnings, "Showing first 120 owners")
	}
	report.At = time.Now().Format("15:04:05")
	report.Warning = strings.Join(warnings, "; ")
	return report, nil
}
func appNetDispatch() (int, json.RawMessage) {
	v, e := appNetSnapshot()
	if e != nil {
		return nativeError(e)
	}
	b, e := json.Marshal(v)
	if e != nil {
		return nativeError(e)
	}
	return 200, b
}
