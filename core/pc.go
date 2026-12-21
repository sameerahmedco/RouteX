package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type PCStats struct {
	Total       uint64   `json:"total"`
	Available   uint64   `json:"available"`
	CPU         *float64 `json:"cpu"`
	GPU         *float64 `json:"gpu"`
	GPUSequence uint64   `json:"gpu_sequence"`
	DiskTotal   uint64   `json:"disk_total"`
	DiskFree    uint64   `json:"disk_free"`
	CPUName     string   `json:"cpu_name,omitempty"`
	GPUName     string   `json:"gpu_name,omitempty"`
}
type TempResult struct {
	Bytes   uint64 `json:"bytes"`
	Count   int    `json:"count"`
	Skipped int    `json:"skipped"`
}
type BackgroundApp struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Windows int    `json:"windows"`
}

var backgroundNames = map[string]string{"Discord": "Discord", "Spotify": "Spotify", "Slack": "Slack", "ms-teams": "Microsoft Teams", "chrome": "Google Chrome", "msedge": "Microsoft Edge", "firefox": "Firefox", "brave": "Brave"}

// Only explicit, familiar user applications are eligible; never system processes,
// security tools, VPNs, games, or arbitrary process names from the UI.
func backgroundAppName(executable string) string {
	name := strings.TrimSuffix(strings.ToLower(executable), ".exe")
	for key := range backgroundNames {
		if strings.EqualFold(key, name) {
			return key
		}
	}
	return ""
}
func listBackgroundApps(counts map[string]int) []BackgroundApp {
	out := []BackgroundApp{}
	for name, count := range counts {
		if label, ok := backgroundNames[name]; ok && count > 0 {
			out = append(out, BackgroundApp{Name: name, Label: label, Windows: count})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

// Only first-level, old regular files in the current user's local Temp directory.
// No recursive deletion, no paths supplied by the API, no link traversal.
func cleanupTemp(root string, remove bool, now time.Time) (TempResult, error) {
	var result TempResult
	if !filepath.IsAbs(root) {
		return result, errors.New("Temp directory must be absolute")
	}
	for p := filepath.Clean(root); ; p = filepath.Dir(p) {
		i, e := os.Lstat(p)
		if e != nil {
			return result, e
		}
		if !i.IsDir() || !safeFileInfo(i) {
			return result, errors.New("Unsafe temporary directory path")
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	dir, e := os.Open(root)
	if e != nil {
		return result, e
	}
	defer dir.Close()
	initial, e := dir.Stat()
	if e != nil {
		return result, e
	}
	seen := 0
	deadline := time.Now().Add(8 * time.Second)
	for {
		entries, e := dir.ReadDir(256)
		for _, entry := range entries {
			if seen >= 20000 || time.Now().After(deadline) {
				return result, errors.New("Temporary-file scan limit reached; partial results only")
			}
			seen++
			path := filepath.Join(root, entry.Name())
			i, e := os.Lstat(path)
			if e != nil || !i.Mode().IsRegular() || !safeFileInfo(i) || now.Sub(i.ModTime()) < 7*24*time.Hour {
				result.Skipped++
				continue
			}
			if remove {
				// Reject directory replacement or reparse points before deletion.
				if e := safeDirectory(root); e != nil {
					return result, e
				}
				rootInfo, e := os.Lstat(root)
				if e != nil || !os.SameFile(initial, rootInfo) {
					return result, errors.New("Temporary directory changed; stopped cleanup")
				}
				j, e := os.Lstat(path)
				if e != nil || !j.Mode().IsRegular() || !safeFileInfo(j) || !os.SameFile(i, j) || j.ModTime() != i.ModTime() || j.Size() != i.Size() {
					result.Skipped++
					continue
				}
				if e = os.Remove(path); e != nil {
					result.Skipped++
					continue
				}
			}
			result.Count++
			result.Bytes += uint64(i.Size())
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return result, e
		}
	}
	return result, nil
}
