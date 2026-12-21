package main

// The history is optional and contains only aggregate ICMP measurements for the
// existing fixed-destination monitor. No addresses, process names or traffic
// payloads are retained. Writes are coalesced; no new network requests are made.
import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sync"
	"time"
)

const networkHistoryFile = "network-history.json"
const historySlots = 96
const historyPeriod int64 = 900

type historyBucket struct {
	Start   int64   `json:"start"`
	Replies int     `json:"replies"`
	Missed  int     `json:"missed"`
	Sum     float64 `json:"sum"`
	Peak    float64 `json:"peak"`
}
type historyState struct {
	Enabled bool            `json:"enabled"`
	Buckets []historyBucket `json:"buckets"`
}
type historyView struct {
	Enabled   bool      `json:"enabled"`
	Replies   int       `json:"replies"`
	Missed    int       `json:"missed"`
	Mean      float64   `json:"mean"`
	Peak      float64   `json:"peak"`
	Means     []float64 `json:"means"`
	Misses    []int     `json:"misses"`
	At        string    `json:"at"`
	Warning   string    `json:"warning"`
	Directory string    `json:"directory,omitempty"`
}
type networkHistory struct {
	mu            sync.Mutex
	loaded, dirty bool
	state         historyState
	lastWrite     time.Time
	warning       string
}

func historySlot(t time.Time) int64 { return t.Unix() / historyPeriod * historyPeriod }
func validHistory(s historyState) bool {
	if len(s.Buckets) > historySlots {
		return false
	}
	var prev int64
	for _, b := range s.Buckets {
		if b.Start <= prev || b.Start%historyPeriod != 0 || b.Replies < 0 || b.Missed < 0 || b.Replies > 10000 || b.Missed > 10000 || b.Replies+b.Missed > 10000 || b.Replies+b.Missed == 0 || math.IsNaN(b.Sum) || math.IsInf(b.Sum, 0) || math.IsNaN(b.Peak) || math.IsInf(b.Peak, 0) || b.Sum < 0 || b.Peak < 0 || b.Peak > 60000 || b.Sum > b.Peak*float64(b.Replies)+0.01 || b.Sum+0.01 < b.Peak || (b.Replies == 0 && (b.Sum != 0 || b.Peak != 0)) {
			return false
		}
		prev = b.Start
	}
	return true
}
func (h *networkHistory) load() error {
	if h.loaded {
		return nil
	}
	var s historyState
	if _, e := readState(networkHistoryFile, &s); e != nil {
		return e
	}
	if !validHistory(s) {
		return errors.New("Saved data network-history.json is invalid; back up before repairing")
	}
	h.state = s
	h.loaded = true
	return nil
}
func (h *networkHistory) prune(now time.Time) {
	slot := historySlot(now)
	cutoff := slot - (historySlots-1)*historyPeriod
	kept := h.state.Buckets[:0]
	for _, b := range h.state.Buckets {
		if b.Start >= cutoff && b.Start <= slot {
			kept = append(kept, b)
		}
	}
	if len(kept) != len(h.state.Buckets) {
		h.dirty = true
	}
	h.state.Buckets = kept
}
func (h *networkHistory) flush(now time.Time, force bool) error {
	if !h.dirty {
		return nil
	}
	if !force && !h.lastWrite.IsZero() && now.Sub(h.lastWrite) >= 0 && now.Sub(h.lastWrite) < time.Minute {
		return nil
	}
	h.lastWrite = now // throttle failures as well as successful writes
	if e := writeState(networkHistoryFile, h.state); e != nil {
		h.warning = "History could not be saved: " + e.Error()
		if !h.state.Enabled {
			h.warning = "Saving is paused for this session, but the preference or cleanup could not be written. Check storage before restarting: " + e.Error()
		}
		return errors.New(h.warning)
	}
	h.warning = ""
	h.dirty = false
	return nil
}
func (h *networkHistory) record(now time.Time, p Probe) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e := h.load(); e != nil {
		return "History unavailable: " + e.Error()
	}
	if !h.state.Enabled {
		_ = h.flush(now, false)
		return h.warning
	}
	if p.OK && (p.MS < 0 || p.MS > 60000 || math.IsNaN(p.MS) || math.IsInf(p.MS, 0)) {
		return "History skipped an invalid ping measurement"
	}
	h.prune(now)
	slot := historySlot(now)
	if slot <= 0 {
		return "History skipped an invalid system clock"
	}
	n := len(h.state.Buckets)
	if n == 0 || h.state.Buckets[n-1].Start != slot {
		h.state.Buckets = append(h.state.Buckets, historyBucket{Start: slot})
		n++
	}
	b := &h.state.Buckets[n-1]
	if b.Replies+b.Missed < 10000 {
		if p.OK {
			b.Replies++
			b.Sum += p.MS
			if p.MS > b.Peak {
				b.Peak = p.MS
			}
		} else {
			b.Missed++
		}
		h.dirty = true
	}
	_ = h.flush(now, false)
	return h.warning
}
func (h *networkHistory) view(now time.Time) historyView {
	v := historyView{Enabled: h.state.Enabled, Mean: -1, Peak: -1, Means: make([]float64, historySlots), Misses: make([]int, historySlots), At: now.Format("02 Jan, 15:04"), Warning: h.warning}
	for i := range v.Means {
		v.Means[i] = -1
		v.Misses[i] = -1
	}
	start := historySlot(now) - (historySlots-1)*historyPeriod
	sum := 0.0
	for _, b := range h.state.Buckets {
		i := int((b.Start - start) / historyPeriod)
		if i < 0 || i >= historySlots {
			continue
		}
		v.Replies += b.Replies
		v.Missed += b.Missed
		sum += b.Sum
		v.Misses[i] = b.Missed
		if b.Replies > 0 {
			v.Means[i] = b.Sum / float64(b.Replies)
			if b.Peak > v.Peak {
				v.Peak = b.Peak
			}
		}
	}
	if v.Replies > 0 {
		v.Mean = sum / float64(v.Replies)
	}
	return v
}
func (h *networkHistory) dispatch(op string, data json.RawMessage, now time.Time) (int, json.RawMessage) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e := h.load(); e != nil {
		return nativeError(e)
	}
	h.prune(now)
	switch op {
	case "history/status":
		_ = h.flush(now, false)
	case "history/export":
		p, e := exportNetworkHistory(h.state.Buckets, now)
		if e != nil {
			return nativeError(e)
		}
		v := h.view(now)
		v.Directory = filepath.Dir(p)
		return jsonReply(v)
	case "history/set", "history/clear":
		next := h.state
		if op == "history/set" {
			var q struct {
				Enabled *bool `json:"enabled"`
			}
			if e := json.Unmarshal(data, &q); e != nil || q.Enabled == nil {
				return nativeError(errors.New("Choose whether to save network history"))
			}
			next.Enabled = *q.Enabled
		} else {
			next.Buckets = nil
		}
		if e := writeState(networkHistoryFile, next); e != nil {
			if op == "history/set" && !next.Enabled {
				h.state.Enabled = false
				h.dirty = true
				h.lastWrite = now
				h.warning = "Saving is paused for this session, but the preference could not be written. Check storage before restarting: " + e.Error()
				return jsonReply(h.view(now))
			}
			return nativeError(fmt.Errorf("Saved data network history could not be updated: %w", e))
		}
		h.state = next
		h.lastWrite = now
		h.dirty = false
		h.warning = ""
	default:
		return nativeError(errors.New("Unknown network history operation"))
	}
	return jsonReply(h.view(now))
}
func (h *networkHistory) finish() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.loaded && h.dirty {
		h.prune(time.Now())
		_ = h.flush(time.Now(), true)
	}
}
