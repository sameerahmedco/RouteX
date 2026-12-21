package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type fpsComparison struct {
	Game   string    `json:"game"`
	Before FPSResult `json:"before"`
	After  FPSResult `json:"after"`
}

func validFPSSample(s FPSResult) bool {
	if s.Frames < 100 || s.Frames > 250000 || s.FPS < 0.1 || s.Low < 0.1 || s.P95 <= 0 || s.P99 < s.P95 || s.SlowPercent < 0 || s.SlowPercent > 100 || s.Low > s.FPS {
		return false
	}
	for _, v := range []float64{s.FPS, s.Low, s.P95, s.P99, s.SlowPercent} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v > 1000000 {
			return false
		}
	}
	return true
}
func exportFPS(q fpsComparison) (string, error) {
	if (q.Game != "valorant" && q.Game != "cs2") || !validFPSSample(q.Before) || !validFPSSample(q.After) {
		return "", errors.New("Both same-game samples must contain at least 100 valid frames")
	}
	p, e := statePath("profiles.json")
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
	f, e := os.CreateTemp(dir, "RouteX-fps-*.csv")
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
	w := csv.NewWriter(f)
	fmt := func(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }
	a, b := q.Before, q.After
	rows := [][]string{{"Exported (UTC)", time.Now().UTC().Format(time.RFC3339)}, {"Game", q.Game}, {"Scope", "Two local capture windows; not a controlled benchmark. Same scene/settings required."}, {"Metric", "Before", "After", "Change (after - before)"}, {"Frames", strconv.Itoa(a.Frames), strconv.Itoa(b.Frames), strconv.Itoa(b.Frames - a.Frames)}, {"Average FPS", fmt(a.FPS), fmt(b.FPS), fmt(b.FPS - a.FPS)}, {"Average FPS change (%)", "", "", fmt(100 * (b.FPS/a.FPS - 1))}, {"1% low FPS", fmt(a.Low), fmt(b.Low), fmt(b.Low - a.Low)}, {"P95 frame time (ms)", fmt(a.P95), fmt(b.P95), fmt(b.P95 - a.P95)}, {"P99 frame time (ms)", fmt(a.P99), fmt(b.P99), fmt(b.P99 - a.P99)}, {"Frames over 50 ms (%)", fmt(a.SlowPercent), fmt(b.SlowPercent), fmt(b.SlowPercent - a.SlowPercent)}}
	for _, row := range rows {
		if e = w.Write(row); e != nil {
			return "", e
		}
	}
	w.Flush()
	if e = w.Error(); e != nil {
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	success = true
	return f.Name(), nil
}
func fpsReportDispatch(data json.RawMessage) (int, json.RawMessage) {
	var q fpsComparison
	if e := json.Unmarshal(data, &q); e != nil {
		return nativeError(e)
	}
	p, e := exportFPS(q)
	if e != nil {
		return nativeError(e)
	}
	return jsonReply(map[string]string{"path": p, "directory": filepath.Dir(p)})
}
