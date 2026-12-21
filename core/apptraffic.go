package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Short, opt-in TCP data samples. Connection identity includes the bind timestamp;
// a reused tuple must not be sampled or restored as if it were the old connection.
type tcpSampleKey struct {
	Family  int
	PID     uint32
	Created uint64
	Row     [52]byte
}
type tcpCounters struct{ In, Out uint64 }
type tcpSampleReport struct {
	PID      uint32  `json:"pid"`
	Name     string  `json:"name"`
	Eligible int     `json:"eligible"`
	Measured int     `json:"measured"`
	Down     float64 `json:"down_mbps"`
	Up       float64 `json:"up_mbps"`
	Warning  string  `json:"warning"`
}

const tcpSampleLimit = 64

var tcpSampleMu sync.Mutex

// x64 Windows OWNER_MODULE tables: 8-byte aligned first row and timestamp.
// Copy only the tuple, owner and timestamp; do not retain module metadata.
func parseTCPModule(family int, b []byte, pid uint32) ([]tcpSampleKey, error) {
	stride, state, owner, created := 160, 0, 20, 24
	if family == 23 {
		stride, state, owner, created = 192, 48, 52, 56
	} else if family != 2 {
		return nil, errors.New("Unknown TCP family")
	}
	if len(b) == 4 && binary.LittleEndian.Uint32(b) == 0 {
		return []tcpSampleKey{}, nil
	}
	if len(b) < 8 || len(b) > appNetMaxTable {
		return nil, errors.New("Invalid TCP owner table length")
	}
	count := uint64(binary.LittleEndian.Uint32(b))
	if count > uint64((len(b)-8)/stride) {
		return nil, errors.New("Incomplete TCP owner table")
	}
	out := []tcpSampleKey{}
	seen := map[tcpSampleKey]bool{}
	for i := 0; i < int(count); i++ {
		r := b[8+i*stride : 8+(i+1)*stride]
		if binary.LittleEndian.Uint32(r[state:]) != 5 || binary.LittleEndian.Uint32(r[owner:]) != pid {
			continue
		}
		k := tcpSampleKey{Family: family, PID: pid, Created: binary.LittleEndian.Uint64(r[created:])}
		if k.Created == 0 {
			continue
		}
		if family == 2 {
			copy(k.Row[:20], r[:20])
			k.Row[10], k.Row[11], k.Row[18], k.Row[19] = 0, 0, 0, 0
		} else {
			copy(k.Row[:4], r[48:52])
			copy(k.Row[4:], r[:48])
			k.Row[26], k.Row[27], k.Row[50], k.Row[51] = 0, 0, 0, 0
		}
		if !seen[k] {
			out = append(out, k)
			seen[k] = true
		}
	}
	return out, nil
}

type tcpSampleOps struct {
	list   func(uint32) ([]tcpSampleKey, string, error)
	read   func(tcpSampleKey) (bool, tcpCounters, error)
	enable func(tcpSampleKey, bool) error
	wait   func()
	now    func() time.Time
}
type tcpBaseline struct {
	counters tcpCounters
	at       time.Time
}

func sampleTCP(pid uint32, name string, ops tcpSampleOps) (report tcpSampleReport, err error) {
	report = tcpSampleReport{PID: pid, Name: name, Down: -1, Up: -1}
	notes := []string{}
	initial, w, e := ops.list(pid)
	if e != nil {
		return report, e
	}
	if w != "" {
		notes = append(notes, w)
	}
	report.Eligible = len(initial)
	if len(initial) == 0 {
		return report, errors.New("No established TCP connections with a verified identity. Open an active website or download and refresh App connections.")
	}
	if len(initial) > tcpSampleLimit {
		initial = initial[:tcpSampleLimit]
		notes = append(notes, "Sample limited to 64 connections.")
	}
	owned := map[tcpSampleKey]bool{}
	base := map[tcpSampleKey]tcpBaseline{}
	defer func() {
		if len(owned) > 0 {
			current, w, e := ops.list(pid)
			if e != nil || w != "" {
				notes = append(notes, "Some temporary TCP collection settings could not be verified for restoration; they expire when those sockets close.")
			}
			present := map[tcpSampleKey]bool{}
			for _, k := range current {
				present[k] = true
			}
			failures := 0
			for k := range owned {
				if present[k] {
					if e := ops.enable(k, false); e != nil {
						failures++
					}
				}
			}
			if failures > 0 {
				notes = append(notes, fmt.Sprintf("Restore failed for %d TCP connection(s); collection ends when they close.", failures))
			}
		}
		report.Warning = strings.Join(notes, " ")
		if err != nil && report.Warning != "" {
			err = fmt.Errorf("%w %s", err, report.Warning)
		}
	}()
	failures := 0
	var firstError error
	for _, k := range initial {
		enabled, c, e := ops.read(k)
		if e == nil && !enabled {
			e = ops.enable(k, true)
			if e == nil {
				owned[k] = true
				enabled, c, e = ops.read(k)
			}
		}
		if e != nil || !enabled {
			failures++
			if firstError == nil {
				firstError = e
			}
			continue
		}
		base[k] = tcpBaseline{c, ops.now()}
	}
	if len(base) == 0 {
		if firstError != nil {
			return report, fmt.Errorf("TCP statistics unavailable; administrator permission may be required: %w", firstError)
		}
		return report, errors.New("TCP statistics unavailable for the selected process")
	}
	if failures > 0 {
		notes = append(notes, fmt.Sprintf("%d connection(s) could not be initialized.", failures))
	}
	ops.wait()
	final, w, e := ops.list(pid)
	if e != nil {
		return report, e
	}
	if w != "" {
		notes = append(notes, w)
	}
	down, up := 0.0, 0.0
	for _, k := range final {
		b, ok := base[k]
		if !ok {
			continue
		}
		enabled, c, e := ops.read(k)
		seconds := ops.now().Sub(b.at).Seconds()
		if e != nil || !enabled || seconds < 0.5 || seconds > 15 || c.In < b.counters.In || c.Out < b.counters.Out {
			continue
		}
		down += float64(c.In-b.counters.In) * 8 / seconds / 1e6
		up += float64(c.Out-b.counters.Out) * 8 / seconds / 1e6
		report.Measured++
	}
	if report.Measured == 0 {
		return report, errors.New("No comparable TCP readings. Connections closed, changed or counters were unavailable; retry during a transfer.")
	}
	report.Down, report.Up = down, up
	if report.Measured < report.Eligible {
		notes = append(notes, fmt.Sprintf("Measured %d of %d initial connections; closed, changed or unavailable sockets excluded.", report.Measured, report.Eligible))
	}
	return report, nil
}
func appTrafficDispatch(data json.RawMessage) (int, json.RawMessage) {
	var q struct {
		PID  uint32 `json:"pid"`
		Name string `json:"name"`
	}
	if json.Unmarshal(data, &q) != nil || q.PID == 0 || q.Name == "" || len(q.Name) > 340 {
		return nativeError(errors.New("Select a valid process from App connections"))
	}
	if !tcpSampleMu.TryLock() {
		return 429, json.RawMessage(`{"error":"TCP sample already running; wait for it to finish"}`)
	}
	defer tcpSampleMu.Unlock()
	report, e := appTrafficSample(q.PID, q.Name)
	if e != nil {
		return nativeError(e)
	}
	b, e := json.Marshal(report)
	if e != nil {
		return nativeError(e)
	}
	return 200, b
}
