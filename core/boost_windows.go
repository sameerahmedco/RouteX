//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func systemCommand(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	cmd := exec.CommandContext(ctx, filepath.Join(root, "System32", name), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.CombinedOutput()
	if e != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("%s timed out; try again or check Windows permissions", name)
		}
		return "", fmt.Errorf("%s failed: %w", name, e)
	}
	return string(b), nil
}
func activePower() (string, error) {
	s, e := systemCommand("powercfg.exe", "/getactivescheme")
	if e != nil {
		return "", e
	}
	return firstGUID(s)
}
func highPlanAvailable() (bool, error) {
	s, e := systemCommand("powercfg.exe", "/list")
	return strings.Contains(strings.ToLower(s), highPerformance), e
}
func setPower(id string) error {
	if !validGUID(id) {
		return errors.New("Invalid power plan")
	}
	_, e := systemCommand("powercfg.exe", "/setactive", id)
	if e != nil {
		return e
	}
	a, e := activePower()
	if e != nil {
		return e
	}
	if a != id {
		return errors.New("Windows did not activate the requested plan")
	}
	return nil
}

// Enumerate Windows processes directly rather than launching tasklist.exe repeatedly.
func detectGames() (map[string]bool, error) {
	k := syscall.NewLazyDLL("kernel32.dll")
	snapshot, _, err := k.NewProc("CreateToolhelp32Snapshot").Call(2, 0)
	if snapshot == ^uintptr(0) || snapshot == 0 {
		return nil, fmt.Errorf("Cannot enumerate running processes: %w", err)
	}
	defer syscall.CloseHandle(syscall.Handle(snapshot))
	type processEntry struct {
		Size, Usage, PID        uint32
		Heap                    uintptr
		Module, Threads, Parent uint32
		Priority                int32
		Flags                   uint32
		Name                    [260]uint16
	}
	var entry processEntry
	entry.Size = uint32(unsafe.Sizeof(entry))
	first, _, err := k.NewProc("Process32FirstW").Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	if first == 0 {
		return nil, fmt.Errorf("Cannot read process snapshot: %w", err)
	}
	next := k.NewProc("Process32NextW")
	result := map[string]bool{"valorant": false, "cs2": false}
	for {
		switch strings.ToLower(syscall.UTF16ToString(entry.Name[:])) {
		case "valorant-win64-shipping.exe":
			result["valorant"] = true
		case "cs2.exe":
			result["cs2"] = true
		}
		r, _, e := next.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
		if r == 0 {
			if e != syscall.Errno(18) {
				return nil, fmt.Errorf("Process enumeration interrupted: %w", e)
			}
			break
		}
	}
	return result, nil
}
func openGamingSettings(name string) error {
	uris := map[string]string{"game-mode": "ms-settings:gaming-gamemode", "graphics": "ms-settings:display-advancedgraphics", "power": "ms-settings:powersleep", "captures": "ms-settings:gaming-gamedvr", "startup": "ms-settings:startupapps", "storage": "ms-settings:storagesense", "browser": "ms-settings:defaultapps", "proxy": "ms-settings:network-proxy", "network": "ms-settings:network-status", "privacy": "ms-settings:privacy-feedback", "update": "ms-settings:windowsupdate", "accessibility": "ms-settings:easeofaccess-keyboard", "snap": "ms-settings:multitasking", "taskbar": "ms-settings:taskbar", "remote": "SystemPropertiesRemote.exe", "performance": "SystemPropertiesPerformance.exe", "maintenance": "ms-settings:windowsupdate", "restore-point": "SystemPropertiesProtection.exe"}
	uri, ok := uris[name]
	if !ok {
		return errors.New("Unknown settings shortcut")
	}
	if strings.HasSuffix(uri, ".exe") {
		root := os.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		uri = filepath.Join(root, "System32", uri)
	}
	proc := shell32.NewProc("ShellExecuteW")
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(wide("open"))), uintptr(unsafe.Pointer(wide(uri))), 0, 0, 1)
	if r <= 32 {
		return errors.New("Could not open Windows Settings")
	}
	return nil
}
func singleInstance() (func(), error) {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")
	h, _, e := proc.Call(0, 0, uintptr(unsafe.Pointer(wide(`Local\RouteX-Gaming-Session`))))
	if h == 0 {
		return func() {}, e
	}
	if e == syscall.Errno(183) {
		syscall.CloseHandle(syscall.Handle(h))
		return func() {}, errInstanceBusy
	}
	return func() { syscall.CloseHandle(syscall.Handle(h)) }, nil
}
