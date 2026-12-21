package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type cleanSpec struct{ ID, Title, Description, Guide string }

var cleanSpecs = []cleanSpec{
	{"temp", "Temporary files", "Old top-level files in your local Temp folder (7 days).", ""},
	{"browser", "Browser cache", "Chrome, Edge, Brave and Firefox disk caches only; close all browsers first.", ""},
	{"logs", "Old Windows logs", "Use Windows Temporary files to review eligible system logs. Event logs are not erased.", "storage"},
	{"thumbnail", "Thumbnail and icon cache", "Old Explorer thumbnail/icon databases. Locked files are skipped; Windows rebuilds them.", ""},
	{"font", "Font cache", "Windows-managed font cache; do not stop services or delete system font files automatically.", "fonts"},
	{"recent", "Recent documents shortcuts", "Recent-document .lnk shortcuts only; actual documents are untouched. History removal is permanent.", ""},
	{"discord", "Discord cache", "Discord disk and code cache only; close Discord first. Messages and settings stay intact.", ""},
	{"shader", "GPU shader cache", "Known DirectX/NVIDIA/AMD user shader cache files. Recompilation can temporarily cause stutter.", ""},
	{"dnsflush", "Flush DNS cache", "Clear cached DNS answers; useful for troubleshooting stale records, not a speed guarantee.", ""},
}

type cleanRow struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Guide       string `json:"guide"`
	State       string `json:"state"`
	Detail      string `json:"detail"`
	Bytes       uint64 `json:"bytes"`
	Count       int    `json:"count"`
	Skipped     int    `json:"skipped"`
	Last        string `json:"last"`
}
type cleanLog struct {
	ID             string
	At             string
	Bytes          uint64
	Count, Skipped int
}

var cleanMu sync.Mutex
var cleanRows = map[string]cleanRow{}

func cleanSpecFor(id string) (cleanSpec, bool) {
	for _, s := range cleanSpecs {
		if s.ID == id {
			return s, true
		}
	}
	return cleanSpec{}, false
}
func cleanBase(s cleanSpec) cleanRow {
	return cleanRow{ID: s.ID, Title: s.Title, Description: s.Description, Guide: s.Guide, State: "Not scanned"}
}
func cleanHistory() ([]cleanLog, error) {
	var rows []cleanLog
	_, e := readState("cleanup-history.json", &rows)
	return rows, e
}
func cleanList() ([]cleanRow, error) {
	history, e := cleanHistory()
	if e != nil {
		return nil, e
	}
	out := []cleanRow{}
	for _, s := range cleanSpecs {
		r, ok := cleanRows[s.ID]
		if !ok {
			r = cleanBase(s)
			if s.Guide != "" {
				r.State = "Windows tool"
			}
			if s.ID == "dnsflush" {
				r.State = "Ready"
			}
		}
		for _, v := range history {
			if v.ID == s.ID {
				r.Last = v.At
				break
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// All-category review is read-only; each category retains its independent
// status. A failure in one category must not hide successful scans elsewhere.
var scanCategory = func(id string) (TempResult, error) { return performCleanCategory(id, false) }
var performCleanCategory = func(id string, remove bool) (TempResult, error) {
	if id == "temp" {
		return tempAction(remove)
	}
	return extraCleanAction(id, remove)
}

// Opt-in batch: only old temp, browser disk caches, Explorer thumbnails and
// Discord caches. Never include recent shortcuts, GPU shader cache, system
// logs, font cache or DNS. Each delete runs the same safety checks as before.
func quickClean() (string, string) {
	history, e := cleanHistory()
	if e != nil {
		return "No files removed.", "Cleanup history unreadable: " + e.Error()
	}
	good, failed, files, skipped := 0, 0, 0, 0
	var bytes uint64
	for _, id := range []string{"temp", "browser", "thumbnail", "discord"} {
		s, _ := cleanSpecFor(id)
		r := cleanBase(s)
		scan, err := scanCategory(id)
		if err != nil {
			r.State = "Error"
			r.Detail = "Scan failed; no deletion attempted: " + err.Error()
			failed++
			cleanRows[id] = r
			continue
		}
		if scan.Count == 0 {
			r.State = "Done"
			r.Detail = "No eligible files found."
			r.Skipped = scan.Skipped
			good++
			skipped += scan.Skipped
			cleanRows[id] = r
			continue
		}
		v, err := performCleanCategory(id, true)
		r.Bytes, r.Count, r.Skipped = v.Bytes, v.Count, v.Skipped
		files += v.Count
		bytes += v.Bytes
		skipped += v.Skipped
		if err != nil {
			r.State = "Error"
			r.Detail = err.Error()
			failed++
		} else {
			r.State = "Done"
			r.Detail = "Cleanup completed; locked or unsafe files skipped."
			good++
		}
		cleanRows[id] = r
		history = append([]cleanLog{{id, time.Now().Format(time.RFC3339), v.Bytes, v.Count, v.Skipped}}, history...)
	}
	msg := fmt.Sprintf("Quick clean: %d files removed (%.1f MB); %d categories completed, %d entries skipped.", files, float64(bytes)/1048576, good, skipped)
	var errorsText string
	if failed > 0 {
		errorsText = fmt.Sprintf("%s %d categories need attention; open Details.", msg, failed)
	}
	if len(history) > 50 {
		history = history[:50]
	}
	if e := writeState("cleanup-history.json", history); e != nil {
		errorsText = msg + " Cleanup history could not be saved: " + e.Error()
	}
	return msg, errorsText
}

func scanAllCategories() (int, int, uint64) {
	succeeded, failed := 0, 0
	var bytes uint64
	for _, s := range cleanSpecs {
		if s.Guide != "" || s.ID == "dnsflush" {
			continue
		}
		r := cleanBase(s)
		v, e := scanCategory(s.ID)
		r.Bytes, r.Count, r.Skipped = v.Bytes, v.Count, v.Skipped
		if e != nil {
			r.State = "Error"
			r.Detail = e.Error()
			failed++
		} else {
			r.State = "Scanned"
			r.Detail = "Review these eligible files before confirming cleanup."
			succeeded++
			bytes += v.Bytes
		}
		cleanRows[s.ID] = r
	}
	return succeeded, failed, bytes
}
func cleanDispatch(op string, data json.RawMessage) (int, json.RawMessage) {
	if !cleanMu.TryLock() {
		return 429, json.RawMessage(`{"error":"Cleanup operation in progress"}`)
	}
	defer cleanMu.Unlock()
	var q struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if len(data) > 0 {
		if e := json.Unmarshal(data, &q); e != nil {
			return nativeError(e)
		}
	}
	var result cleanRow
	msg := "Cleanup catalog loaded."
	var failed string
	switch op {
	case "clean/list":
	case "clean/quick":
		if !q.Confirm {
			return nativeError(errors.New("Explicit quick cleanup confirmation required"))
		}
		msg, failed = quickClean()
	case "clean/scan-all":
		good, bad, bytes := scanAllCategories()
		msg = fmt.Sprintf("Scanned %d categories; %.1f MB eligible. Nothing deleted.", good, float64(bytes)/1048576)
		if bad > 0 {
			failed = fmt.Sprintf("%s %d categories need attention; select Details.", msg, bad)
		}
	case "clean/scan", "clean/run":
		s, ok := cleanSpecFor(q.ID)
		if !ok || s.Guide != "" {
			return nativeError(errors.New("Select a supported cleanup category"))
		}
		result = cleanBase(s)
		remove := op == "clean/run"
		if remove && !q.Confirm {
			return nativeError(errors.New("Explicit cleanup confirmation required"))
		}
		if remove && s.ID != "dnsflush" && cleanRows[s.ID].State != "Scanned" {
			return nativeError(errors.New("Scan this category before cleaning"))
		}
		if !remove && s.ID == "dnsflush" {
			return nativeError(errors.New("DNS cache cannot be measured by file size"))
		}
		var v TempResult
		var e error
		if s.ID == "temp" {
			v, e = tempAction(remove)
		} else {
			v, e = extraCleanAction(s.ID, remove)
		}
		result.Bytes = v.Bytes
		result.Count = v.Count
		result.Skipped = v.Skipped
		result.State = "Scanned"
		if e != nil {
			result.State = "Error"
			result.Detail = e.Error()
			failed = e.Error()
			msg = "Cleanup incomplete; review the error and skipped files."
		} else if remove {
			result.State = "Done"
			msg = "Cleanup completed. Files that could not be safely processed were skipped."
			if s.ID == "dnsflush" {
				msg = "Windows confirmed the DNS cache flush."
			}
			result.Detail = msg
		} else {
			msg = "Scan completed. Review the measured files before cleaning."
		}
		cleanRows[s.ID] = result
		if remove {
			rows, er := cleanHistory()
			if er == nil {
				rows = append([]cleanLog{{s.ID, time.Now().Format(time.RFC3339), v.Bytes, v.Count, v.Skipped}}, rows...)
				if len(rows) > 50 {
					rows = rows[:50]
				}
				er = writeState("cleanup-history.json", rows)
			}
			if er != nil {
				failed = "Cleanup history could not be saved: " + er.Error()
				msg = failed
			}
		}
	default:
		return nativeError(errors.New("Unknown cleanup operation"))
	}
	rows, e := cleanList()
	if e != nil {
		return nativeError(e)
	}
	b, _ := json.Marshal(map[string]any{"rows": rows, "message": msg, "error_detail": failed})
	return 200, b
}

// Bounded scans only inside explicit allowlisted directories. Never follow
// reparse points or delete folders; every deletion is rechecked.
type cleanRoot struct {
	Path      string
	Pattern   string
	Recursive bool
}

func safeDirectory(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("Expected absolute cleanup path")
	}
	for p := filepath.Clean(path); ; p = filepath.Dir(p) {
		i, e := os.Lstat(p)
		if e != nil {
			return e
		}
		if !i.IsDir() || !safeFileInfo(i) {
			return errors.New("Unsafe directory or reparse point skipped")
		}
		if filepath.Dir(p) == p {
			return nil
		}
	}
}
func boundedClean(roots []cleanRoot, remove bool, now time.Time) (TempResult, error) {
	var v TempResult
	seen := 0
	deadline := time.Now().Add(8 * time.Second)
	var issues []string
	for _, root := range roots {
		if e := safeDirectory(root.Path); e != nil {
			if !os.IsNotExist(e) {
				issues = append(issues, e.Error())
			}
			continue
		}
		e := filepath.WalkDir(root.Path, func(path string, d os.DirEntry, err error) error {
			if time.Now().After(deadline) || seen >= 20000 {
				return errors.New("Scan limit reached; partial results only. Retry after reviewing")
			}
			seen++
			if err != nil {
				if path == root.Path {
					return err
				}
				v.Skipped++
				return nil
			}
			if path == root.Path {
				return nil
			}
			i, e := os.Lstat(path)
			if e != nil || !safeFileInfo(i) {
				v.Skipped++
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if !root.Recursive {
					return filepath.SkipDir
				}
				return nil
			}
			if !i.Mode().IsRegular() || now.Sub(i.ModTime()) < 24*time.Hour {
				return nil
			}
			if root.Pattern != "" {
				match, _ := filepath.Match(strings.ToLower(root.Pattern), strings.ToLower(d.Name()))
				if !match {
					return nil
				}
			}
			if remove {
				if e := safeDirectory(filepath.Dir(path)); e != nil {
					v.Skipped++
					return nil
				}
				j, e := os.Lstat(path)
				if e != nil || !safeFileInfo(j) || !j.Mode().IsRegular() || !os.SameFile(i, j) || i.ModTime() != j.ModTime() || i.Size() != j.Size() {
					v.Skipped++
					return nil
				}
				if e = os.Remove(path); e != nil {
					v.Skipped++
					return nil
				}
			}
			v.Bytes += uint64(i.Size())
			v.Count++
			return nil
		})
		if e != nil {
			issues = append(issues, e.Error())
			break
		}
	}
	if len(issues) > 0 {
		return v, fmt.Errorf("%s", strings.Join(issues, "; "))
	}
	return v, nil
}
