package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const labAttempts = 3
const labHistoryLimit = 8
const labHistoryFile = "connection-lab.json"

var labHistoryMu sync.Mutex

type labRow struct {
	Path     string  `json:"path"`
	Replies  int     `json:"replies"`
	Attempts int     `json:"attempts"`
	Median   float64 `json:"median"`
	Worst    float64 `json:"worst"`
	Error    string  `json:"error,omitempty"`
}
type labRun struct {
	At      string   `json:"at"`
	Host    string   `json:"host"`
	Rows    []labRow `json:"rows"`
	Warning string   `json:"warning,omitempty"`
}

// Accept a website hostname only, not a URL, path, credentials, or query.
// The user explicitly chooses the public test destination; no redirects follow.
func labHost(raw string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(raw))
	if h == "" {
		h = "example.com"
	}
	if len(h) > 253 || !strings.Contains(h, ".") || net.ParseIP(h) != nil || strings.ContainsAny(h, ":/@?#\\%") {
		return "", errors.New("Enter a website hostname such as example.com (no URL, IP, port, or path)")
	}
	if _, e := proxyURL("http://" + h + ":443"); e != nil {
		return "", errors.New("Enter a valid website hostname without a path or query")
	}
	return h, nil
}
func compareHTTPS(ctx context.Context, host string, list []string, check func(context.Context, *url.URL, string) (webSample, error)) labRun {
	run := labRun{At: time.Now().Format(time.RFC3339), Host: host, Rows: make([]labRow, len(list)+1)}
	// Run the small requests concurrently so slow/unreachable endpoints don't
	// stall the UI for minutes. Each path is sampled serially, with a deadline.
	var wg sync.WaitGroup
	for i := range run.Rows {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			row := labRow{Path: "Current network (no HTTP proxy)", Attempts: labAttempts, Median: -1, Worst: -1}
			var u *url.URL
			if i > 0 {
				row.Path = list[i-1]
				var e error
				u, e = proxyURL(row.Path)
				if e != nil {
					row.Error = e.Error()
					run.Rows[i] = row
					return
				}
			}
			vals := []float64{}
			for j := 0; j < labAttempts; j++ {
				if ctx.Err() != nil {
					row.Error = "Test deadline reached"
					break
				}
				attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
				v, e := check(attempt, u, "https://"+host+"/")
				cancel()
				if e != nil {
					row.Error = e.Error()
					if len(row.Error) > 180 {
						row.Error = row.Error[:180]
					}
					continue
				}
				vals = append(vals, v.Total)
			}
			row.Replies = len(vals)
			if len(vals) > 0 {
				sort.Float64s(vals)
				row.Median = vals[len(vals)/2]
				if len(vals)%2 == 0 {
					row.Median = (vals[len(vals)/2-1] + row.Median) / 2
				}
				row.Worst = vals[len(vals)-1]
			}
			run.Rows[i] = row
		}(i)
	}
	wg.Wait()
	// Prefer reliability, then median time to headers, then worst time. Stable
	// ties keep the direct path first. Never auto-apply the winner.
	sort.SliceStable(run.Rows, func(i, j int) bool {
		a, b := run.Rows[i], run.Rows[j]
		if a.Replies != b.Replies {
			return a.Replies > b.Replies
		}
		if a.Median != b.Median {
			return a.Median < b.Median
		}
		return a.Worst < b.Worst
	})
	return run
}
func labHistory() ([]labRun, error) {
	v := []labRun{}
	_, e := readState(labHistoryFile, &v)
	if e != nil {
		return nil, e
	}
	if len(v) > labHistoryLimit {
		return nil, errors.New("Invalid connection history")
	}
	for _, r := range v {
		if len(r.Rows) > proxyLimit+1 {
			return nil, errors.New("Invalid connection history rows")
		}
	}
	return v, nil
}
func saveLabRun(r labRun) error {
	labHistoryMu.Lock()
	defer labHistoryMu.Unlock()
	v, e := labHistory()
	if e != nil {
		return e
	}
	v = append([]labRun{r}, v...)
	if len(v) > labHistoryLimit {
		v = v[:labHistoryLimit]
	}
	return writeState(labHistoryFile, v)
}
func exportLab() (string, error) {
	v, e := labHistory()
	if e != nil {
		return "", e
	}
	if len(v) == 0 {
		return "", errors.New("Run a comparison before exporting history")
	}
	p, e := statePath(labHistoryFile)
	if e != nil {
		return "", e
	}
	dir := filepath.Join(filepath.Dir(p), "Reports")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	f, e := os.CreateTemp(dir, "RouteX-connection-*.csv")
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
	safe := func(s string) string {
		if s != "" && strings.ContainsRune("=+-@\t\r\n", rune(s[0])) {
			return "'" + s
		}
		return s
	}
	if e = w.Write([]string{"Timestamp", "Website", "Path", "Successful requests", "Planned requests", "Median headers (ms)", "Worst headers (ms)"}); e != nil {
		return "", e
	}
	val := func(v float64) string {
		if v < 0 {
			return ""
		}
		return strconv.FormatFloat(v, 'f', 1, 64)
	}
	for _, r := range v {
		for _, row := range r.Rows {
			if e = w.Write([]string{safe(r.At), safe(r.Host), safe(row.Path), strconv.Itoa(row.Replies), strconv.Itoa(row.Attempts), val(row.Median), val(row.Worst)}); e != nil {
				return "", e
			}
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
func labDispatch(op string, data json.RawMessage) (int, json.RawMessage) {
	out := func(v any) (int, json.RawMessage) {
		b, e := json.Marshal(v)
		if e != nil {
			return nativeError(e)
		}
		return 200, b
	}
	if op == "lab/run" {
		var q Request
		if e := json.Unmarshal(data, &q); e != nil {
			return nativeError(e)
		}
		h, e := labHost(q.Target)
		if e != nil {
			return nativeError(e)
		}
		connectivityMu.Lock()
		list, e := proxyProfiles()
		connectivityMu.Unlock()
		if e != nil {
			return nativeError(e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
		defer cancel()
		r := compareHTTPS(ctx, h, list, func(c context.Context, u *url.URL, d string) (webSample, error) { return webCheckAt(c, u, d, nil) })
		if len(r.Rows) > 0 && r.Rows[0].Replies == 0 {
			r.Warning = "No HTTPS path succeeded. Inspect each row for the error; check your network, hostname and proxy configuration."
		} else if len(r.Rows) > 0 && r.Rows[0].Replies < labAttempts {
			r.Warning = "All tested paths were intermittent. Review individual errors before changing settings."
		}
		if e = saveLabRun(r); e != nil {
			r.Warning = strings.TrimSpace(r.Warning + " " + fmt.Sprintf("History could not be saved: %v", e))
		}
		return out(r)
	}
	labHistoryMu.Lock()
	defer labHistoryMu.Unlock()
	switch op {
	case "lab/history":
		v, e := labHistory()
		if e != nil {
			return nativeError(e)
		}
		return out(v)
	case "lab/clear":
		if e := removeState(labHistoryFile); e != nil {
			return nativeError(e)
		}
		return out([]labRun{})
	case "lab/export":
		p, e := exportLab()
		if e != nil {
			return nativeError(e)
		}
		return out(map[string]string{"path": p, "directory": filepath.Dir(p)})
	default:
		return nativeError(errors.New("Unknown connection lab operation"))
	}
}
