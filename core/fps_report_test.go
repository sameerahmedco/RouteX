package main

import (
	"encoding/csv"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFPSComparisonExport(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := FPSResult{FPS: 100, Low: 60, P95: 20, P99: 30, SlowPercent: 1, Frames: 200}
	b := FPSResult{FPS: 120, Low: 70, P95: 18, P99: 25, SlowPercent: 0, Frames: 220}
	q := fpsComparison{"cs2", a, b}
	p, e := exportFPS(q)
	if e != nil {
		t.Fatal(e)
	}
	if filepath.Base(filepath.Dir(p)) != "Reports" {
		t.Fatal(p)
	}
	f, e := os.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	rows, e := r.ReadAll()
	if e != nil || len(rows) != 11 {
		t.Fatal(e, rows)
	}
	if strings.Join(rows[6], ",") != "Average FPS change (%),,,20.0000" {
		t.Fatal(rows[6])
	}
	p2, e := exportFPS(q)
	if e != nil || p == p2 {
		t.Fatal(p2, e)
	}
	q.Game = "=evil"
	if _, e = exportFPS(q); e == nil {
		t.Fatal("unsafe game accepted")
	}
	q.Game = "cs2"
	q.After.Frames = 99
	if _, e = exportFPS(q); e == nil {
		t.Fatal("short sample accepted")
	}
	q.After = b
	q.After.FPS = math.NaN()
	if _, e = exportFPS(q); e == nil {
		t.Fatal("NaN accepted")
	}
}
