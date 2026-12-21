//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Inspect the process snapshot, not only visible app windows, before touching
// a live browser/Discord cache. No processes are terminated by cleanup.
func cacheAppsRunning(names map[string]bool) (bool, error) {
	k := syscall.NewLazyDLL("kernel32.dll")
	h, _, e := k.NewProc("CreateToolhelp32Snapshot").Call(2, 0)
	if h == 0 || h == ^uintptr(0) {
		return false, e
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	type entry struct {
		Size, Usage, PID        uint32
		Heap                    uintptr
		Module, Threads, Parent uint32
		Priority                int32
		Flags                   uint32
		Name                    [260]uint16
	}
	var p entry
	p.Size = uint32(unsafe.Sizeof(p))
	r, _, e := k.NewProc("Process32FirstW").Call(h, uintptr(unsafe.Pointer(&p)))
	if r == 0 {
		return false, e
	}
	next := k.NewProc("Process32NextW")
	for {
		if names[strings.ToLower(syscall.UTF16ToString(p.Name[:]))] {
			return true, nil
		}
		r, _, e = next.Call(h, uintptr(unsafe.Pointer(&p)))
		if r == 0 {
			if e != syscall.Errno(18) {
				return false, e
			}
			return false, nil
		}
	}
}
func extraCleanAction(id string, remove bool) (TempResult, error) {
	local, roam := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	if !filepath.IsAbs(local) || !filepath.IsAbs(roam) {
		return TempResult{}, errors.New("Windows AppData paths unavailable")
	}
	var roots []cleanRoot
	add := func(base, rel, pattern string, recursive bool) {
		roots = append(roots, cleanRoot{filepath.Join(base, rel), pattern, recursive})
	}
	switch id {
	case "dnsflush":
		if !remove {
			return TempResult{}, errors.New("Use Flush DNS")
		}
		_, e := systemCommand("ipconfig.exe", "/flushdns")
		return TempResult{}, e
	case "browser":
		if remove {
			running, e := cacheAppsRunning(map[string]bool{"chrome.exe": true, "msedge.exe": true, "brave.exe": true, "firefox.exe": true})
			if e != nil {
				return TempResult{}, e
			}
			if running {
				return TempResult{}, errors.New("Close Chrome, Edge, Brave and Firefox completely before cleaning their caches")
			}
		}
		for _, rel := range []string{`Google\Chrome\User Data`, `Microsoft\Edge\User Data`, `BraveSoftware\Brave-Browser\User Data`} {
			base := filepath.Join(local, rel)
			if e := safeDirectory(base); e != nil {
				if os.IsNotExist(e) {
					continue
				}
				return TempResult{}, e
			}
			ds, e := os.ReadDir(base)
			if e != nil {
				return TempResult{}, e
			}
			for _, d := range ds {
				if d.IsDir() && (d.Name() == "Default" || strings.HasPrefix(d.Name(), "Profile ")) {
					for _, cache := range []string{`Cache\Cache_Data`, `Code Cache`, `GPUCache`} {
						add(base, filepath.Join(d.Name(), cache), "", true)
					}
				}
			}
		}
		base := filepath.Join(local, `Mozilla\Firefox\Profiles`)
		if e := safeDirectory(base); e == nil {
			ds, e := os.ReadDir(base)
			if e != nil {
				return TempResult{}, e
			}
			for _, d := range ds {
				if d.IsDir() {
					add(base, filepath.Join(d.Name(), `cache2\entries`), "", true)
				}
			}
		} else if !os.IsNotExist(e) {
			return TempResult{}, e
		}
	case "thumbnail":
		add(local, `Microsoft\Windows\Explorer`, "thumbcache_*.db", false)
		add(local, `Microsoft\Windows\Explorer`, "iconcache_*.db", false)
	case "recent":
		add(roam, `Microsoft\Windows\Recent`, "*.lnk", false)
	case "discord":
		if remove {
			running, e := cacheAppsRunning(map[string]bool{"discord.exe": true, "discordcanary.exe": true, "discordptb.exe": true})
			if e != nil {
				return TempResult{}, e
			}
			if running {
				return TempResult{}, errors.New("Close Discord completely before cleaning its cache")
			}
		}
		for _, dir := range []string{"discord", "discordcanary", "discordptb"} {
			for _, cache := range []string{`Cache\Cache_Data`, `Code Cache`, `GPUCache`} {
				add(roam, filepath.Join(dir, cache), "", true)
			}
		}
	case "shader":
		for _, dir := range []string{`D3DSCache`, `NVIDIA\DXCache`, `NVIDIA\GLCache`, `AMD\DxCache`, `AMD\GLCache`, `AMD\VkCache`} {
			add(local, dir, "", true)
		}
	default:
		return TempResult{}, fmt.Errorf("Unknown cleanup category %s", id)
	}
	return boundedClean(roots, remove, time.Now())
}
