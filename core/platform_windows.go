//go:build windows

package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var iphlp = syscall.NewLazyDLL("iphlpapi.dll")
var icmpCreate = iphlp.NewProc("IcmpCreateFile")
var icmpSend = iphlp.NewProc("IcmpSendEcho")
var icmpClose = iphlp.NewProc("IcmpCloseHandle")
var advapi = syscall.NewLazyDLL("advapi32.dll")
var openSCM = advapi.NewProc("OpenSCManagerW")
var openService = advapi.NewProc("OpenServiceW")
var queryService = advapi.NewProc("QueryServiceStatus")
var closeService = advapi.NewProc("CloseServiceHandle")
var shell32 = syscall.NewLazyDLL("shell32.dll")
var shellExecuteEx = shell32.NewProc("ShellExecuteExW")
var user32 = syscall.NewLazyDLL("user32.dll")
var msgbox = user32.NewProc("MessageBoxW")

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func ping(a netip.Addr) (Probe, error) {
	h, _, e := icmpCreate.Call()
	if h == ^uintptr(0) || h == 0 {
		return Probe{}, fmt.Errorf("Cannot open Windows ICMP: %w", e)
	}
	defer icmpClose.Call(h)
	ip := a.As4()
	data := []byte("RouteX-ping")
	buf := make([]byte, 256)
	n, _, err := icmpSend.Call(h, uintptr(binary.LittleEndian.Uint32(ip[:])), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 1000)
	runtime.KeepAlive(data)
	runtime.KeepAlive(buf)
	if n == 0 {
		if errno, ok := err.(syscall.Errno); ok && errno >= 11000 && errno <= 11050 {
			return Probe{Error: fmt.Sprintf("No ICMP reply (status %d)", errno)}, nil
		}
		return Probe{}, fmt.Errorf("ICMP request failed: %w", err)
	}
	status := binary.LittleEndian.Uint32(buf[4:8])
	if status != 0 {
		return Probe{Error: fmt.Sprintf("ICMP status %d", status)}, nil
	}
	return Probe{OK: true, MS: float64(binary.LittleEndian.Uint32(buf[8:12]))}, nil
}
func trace(parent context.Context, a netip.Addr) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 55*time.Second)
	defer cancel()
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	cmd := exec.CommandContext(ctx, filepath.Join(root, "System32", "tracert.exe"), "-d", "-h", "20", "-w", "700", a.String())
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.CombinedOutput()
	if ctx.Err() != nil {
		e = errors.New("Trace stopped at the time limit; partial hops are shown")
	}
	return string(b), e
}
func openConfig(path string) (*os.File, error) {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || strings.TrimSpace(path) != path || strings.ContainsAny(path, "\x00\r\n\"") {
		return nil, errors.New("Invalid path")
	}
	i, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("Cannot inspect configuration: %w", err)
	}
	if !i.Mode().IsRegular() || !safeFileInfo(i) {
		return nil, errors.New("Select a regular local configuration file, not a shortcut or reparse point")
	}
	p, e := syscall.UTF16PtrFromString(path)
	if e != nil {
		return nil, e
	}
	h, e := syscall.CreateFile(p, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return nil, fmt.Errorf("Cannot open configuration: %w", e)
	}
	f := os.NewFile(uintptr(h), path)
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("Configuration must be a regular local file")
	}
	return f, nil
}
func serviceState(name string) (string, error) {
	h, _, e := openSCM.Call(0, 0, 1)
	if h == 0 {
		return "unknown", fmt.Errorf("Cannot read Windows service manager: %w", e)
	}
	defer closeService.Call(h)
	s, _, e := openService.Call(h, uintptr(unsafe.Pointer(wide("WireGuardTunnel$"+name))), 4)
	if s == 0 {
		if e == syscall.Errno(1060) {
			return "not installed", nil
		}
		return "unknown", fmt.Errorf("Cannot read tunnel status: %w", e)
	}
	defer closeService.Call(s)
	var status [7]uint32
	r, _, e := queryService.Call(s, uintptr(unsafe.Pointer(&status[0])))
	if r == 0 {
		return "unknown", fmt.Errorf("Cannot query tunnel status: %w", e)
	}
	states := map[uint32]string{1: "stopped", 2: "starting", 3: "stopping", 4: "running", 5: "continuing", 6: "pausing", 7: "paused"}
	if st, ok := states[status[1]]; ok {
		return st, nil
	}
	return "unknown", nil
}

type shellInfo struct {
	Size      uint32
	Mask      uint32
	Hwnd      uintptr
	Verb      *uint16
	File      *uint16
	Params    *uint16
	Directory *uint16
	Show      int32
	Inst      uintptr
	IDList    uintptr
	Class     *uint16
	HKey      uintptr
	HotKey    uint32
	Icon      uintptr
	Process   syscall.Handle
}

func runElevated(file, args string) error {
	info := shellInfo{Mask: 0x40 | 0x400, Verb: wide("runas"), File: wide(file), Params: wide(args), Show: 0}
	info.Size = uint32(unsafe.Sizeof(info))
	r, _, e := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(&info)
	if r == 0 {
		return fmt.Errorf("Windows elevation failed or was cancelled: %w", e)
	}
	if info.Process == 0 {
		return errors.New("Could not verify administrator command completion")
	}
	defer syscall.CloseHandle(info.Process)
	result, e := syscall.WaitForSingleObject(info.Process, 120000)
	if e != nil || result != 0 {
		return errors.New("Administrator command did not complete in time; verify the operation before retrying")
	}
	var exit uint32
	if e = syscall.GetExitCodeProcess(info.Process, &exit); e != nil {
		return e
	}
	if exit != 0 {
		return fmt.Errorf("Administrator command returned exit code %d. Verify the operation and permissions.", exit)
	}
	return nil
}
func wireguardExecutable() string {
	for _, k := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
		if root := os.Getenv(k); root != "" {
			path := filepath.Join(root, "WireGuard", "wireguard.exe")
			if f, e := os.Stat(path); e == nil && f.Mode().IsRegular() {
				return path
			}
		}
	}
	return ""
}
func wireguardInstalled() bool { return wireguardExecutable() != "" }
func wireguardAction(connect bool, arg string) error {
	if strings.ContainsAny(arg, "\x00\r\n\"") {
		return errors.New("Invalid argument")
	}
	p := wireguardExecutable()
	if p == "" {
		return errors.New("Install the official WireGuard for Windows client first: wireguard.com/install/")
	}
	if connect {
		return runElevated(p, `/installtunnelservice "`+arg+`"`)
	}
	return runElevated(p, `/uninstalltunnelservice "`+arg+`"`)
}
func showError(s string) {
	msgbox.Call(0, uintptr(unsafe.Pointer(wide(s))), uintptr(unsafe.Pointer(wide("RouteX"))), 0x10)
}
