package main

import (
	"encoding/csv"
	"errors"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

type FPSResult struct {
	FPS         float64 `json:"fps"`
	Low         float64 `json:"low"`
	P95         float64 `json:"p95"`
	Frames      int     `json:"frames"`
	P99         float64 `json:"p99"`
	SlowFrames  int     `json:"slow_frames"`
	SlowPercent float64 `json:"slow_percent"`
}

// Use the busiest swap chain only, avoiding inflating FPS with secondary windows.
func frameStats(r io.Reader, process string) (FPSResult, error) {
	c := csv.NewReader(r)
	c.FieldsPerRecord = -1
	h, e := c.Read()
	if e != nil {
		return FPSResult{}, e
	}
	cols := map[string]int{}
	for i, v := range h {
		cols[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(v, "\ufeff")))] = i
	}
	app, ok := cols["application"]
	if !ok {
		return FPSResult{}, errors.New("PresentMon CSV has no Application column")
	}
	frame, ok := cols["msbetweenpresents"]
	if !ok {
		frame, ok = cols["frametime"]
	}
	if !ok {
		return FPSResult{}, errors.New("Unsupported PresentMon CSV: no frame-time column")
	}
	swap, hasSwap := cols["swapchainaddress"]
	pid, hasPID := cols["processid"]
	groups := map[string][]float64{}
	count := 0
	for {
		row, e := c.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return FPSResult{}, e
		}
		count++
		if count > 250000 {
			return FPSResult{}, errors.New("Capture too large")
		}
		if len(row) <= app || len(row) <= frame || !strings.EqualFold(strings.TrimSpace(row[app]), process) {
			continue
		}
		x, e := strconv.ParseFloat(strings.TrimSpace(row[frame]), 64)
		if e != nil || math.IsNaN(x) || math.IsInf(x, 0) || x <= 0 || x > 10000 {
			continue
		}
		key := "main"
		if hasSwap && len(row) > swap {
			key = row[swap]
		}
		if hasPID && len(row) > pid {
			key = row[pid] + ":" + key
		}
		groups[key] = append(groups[key], x)
	}
	var f []float64
	chosen := ""
	for key, g := range groups {
		if len(g) > len(f) || (len(g) == len(f) && (chosen == "" || key < chosen)) {
			chosen = key
			f = g
		}
	}
	if len(f) < 5 {
		return FPSResult{}, errors.New("Not enough game frames; run the selected game and grant ETW access if requested")
	}
	sort.Float64s(f)
	sum := 0.0
	slowFrames := 0
	for _, x := range f {
		sum += x
		if x > 50 {
			slowFrames++
		}
	}
	n := int(math.Ceil(float64(len(f)) * .01))
	slow := 0.0
	for _, x := range f[len(f)-n:] {
		slow += x
	}
	return FPSResult{FPS: 1000 * float64(len(f)) / sum, Low: 1000 * float64(n) / slow, P95: f[int(math.Ceil(float64(len(f))*.95))-1], Frames: len(f), P99: f[int(math.Ceil(float64(len(f))*.99))-1], SlowFrames: slowFrames, SlowPercent: 100 * float64(slowFrames) / float64(len(f))}, nil
}
func gameProcess(s string) (string, error) {
	switch s {
	case "valorant":
		return "VALORANT-Win64-Shipping.exe", nil
	case "cs2":
		return "cs2.exe", nil
	}
	return "", errors.New("Select Valorant or CS2")
}
