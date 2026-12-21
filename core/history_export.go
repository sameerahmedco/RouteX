package main

import (
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Export all 96 slots, distinguishing absent samples from measured no-replies.
// No new probes, addresses beyond the documented fixed target, or settings changes.
func exportNetworkHistory(buckets []historyBucket, now time.Time) (string, error) {
	if len(buckets) == 0 {
		return "", errors.New("No saved network history to export")
	}
	p, e := statePath(networkHistoryFile)
	if e != nil {
		return "", e
	}
	dir := filepath.Join(filepath.Dir(p), "Reports")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	if e = safeDirectory(dir); e != nil {
		return "", e
	}
	f, e := os.CreateTemp(dir, "RouteX-network-history-*.csv")
	if e != nil {
		return "", e
	}
	success := false
	defer func() {
		f.Close()
		if !success {
			os.Remove(f.Name())
		}
	}()
	rows := [][]string{{"Interval start UTC", "Replies", "No replies", "Average ICMP (ms)", "Peak ICMP (ms)", "No reply (%)", "State"}}
	byStart := make(map[int64]historyBucket, len(buckets))
	for _, b := range buckets {
		byStart[b.Start] = b
	}
	for slot := historySlot(now) - (historySlots-1)*historyPeriod; slot <= historySlot(now); slot += historyPeriod {
		row := []string{time.Unix(slot, 0).UTC().Format(time.RFC3339), "", "", "", "", "", "No samples"}
		if b, ok := byStart[slot]; ok {
			row[1] = strconv.Itoa(b.Replies)
			row[2] = strconv.Itoa(b.Missed)
			row[5] = strconv.FormatFloat(100*float64(b.Missed)/float64(b.Replies+b.Missed), 'f', 2, 64)
			row[6] = "Measured"
			if b.Replies > 0 {
				row[3] = strconv.FormatFloat(b.Sum/float64(b.Replies), 'f', 2, 64)
				row[4] = strconv.FormatFloat(b.Peak, 'f', 2, 64)
			}
		}
		rows = append(rows, row)
	}
	w := csv.NewWriter(f)
	if e = w.WriteAll(rows); e != nil {
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	success = true
	return f.Name(), nil
}
