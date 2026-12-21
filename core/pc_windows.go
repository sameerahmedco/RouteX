//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var pcKernel = syscall.NewLazyDLL("kernel32.dll")
var pcMu sync.Mutex
var prevIdle, prevKernel, prevUser uint64
var hwOnce sync.Once
var cpuName, gpuName string
var gpuSample *float64
var gpuSampleTime time.Time
var gpuSampling bool
var gpuCompleted time.Time
var gpuSequence uint64

func psOutput(script string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, powershellPath(), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.Output()
	if ctx.Err() != nil {
		return "", errors.New("Windows query timed out; retry or check Windows Management Instrumentation")
	}
	if e != nil {
		if exit, ok := e.(*exec.ExitError); ok {
			return "", fmt.Errorf("Windows query failed (PowerShell exit code %d); check Windows permissions or the relevant service, then retry", exit.ExitCode())
		}
		return "", fmt.Errorf("Could not start Windows query: %w", e)
	}
	return strings.TrimSpace(string(b)), nil
}
func pcStats() (PCStats, error) {
	type memoryStatus struct {
		Length, Load                                                                         uint32
		Total, Available, PageTotal, PageAvailable, VirtualTotal, VirtualAvailable, Extended uint64
	}
	m := memoryStatus{}
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, _ := pcKernel.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return PCStats{}, errors.New("Windows memory status unavailable")
	}
	hwOnce.Do(func() {
		go func() {
			s, e := psOutput(`$ErrorActionPreference='Stop'; (Get-CimInstance Win32_Processor | Select-Object -First 1 -ExpandProperty Name); ((Get-CimInstance Win32_VideoController | Select-Object -ExpandProperty Name) -join ', ')`)
			if e == nil {
				pcMu.Lock()
				defer pcMu.Unlock()
				v := strings.SplitN(s, "\n", 2)
				cpuName = strings.TrimSpace(v[0])
				if len(v) > 1 {
					gpuName = strings.TrimSpace(v[1])
				}
			}
		}()
	})
	v := PCStats{Total: m.Total, Available: m.Available}
	// Query the Windows system volume without PowerShell or modifying files.
	var windows [260]uint16
	if n, _, _ := pcKernel.NewProc("GetWindowsDirectoryW").Call(uintptr(unsafe.Pointer(&windows[0])), uintptr(len(windows))); n > 0 && n < uintptr(len(windows)) {
		root := filepath.VolumeName(syscall.UTF16ToString(windows[:])) + `\`
		if p, e := syscall.UTF16PtrFromString(root); e == nil && len(root) > 1 {
			var free, total, allFree uint64
			if ok, _, _ := pcKernel.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&allFree))); ok != 0 && free <= total {
				v.DiskTotal = total
				v.DiskFree = free
			}
		}
	}

	pcMu.Lock()
	defer pcMu.Unlock()
	v.CPUName, v.GPUName = cpuName, gpuName
	if !gpuCompleted.IsZero() && time.Since(gpuCompleted) <= 45*time.Second {
		v.GPU = gpuSample
		v.GPUSequence = gpuSequence
	}
	if !gpuSampling && time.Since(gpuSampleTime) > 30*time.Second {
		gpuSampling = true
		gpuSampleTime = time.Now()
		go func() {
			s, e := psOutput(`$ErrorActionPreference='Stop'; $eng=Get-CimInstance Win32_PerfFormattedData_GPUPerformanceCounters_GPUEngine; $n=($eng | Group-Object -Property { $_.Name -replace '^pid_[0-9]+_', '' } | ForEach-Object { ($_.Group | Measure-Object -Property UtilizationPercentage -Sum).Sum } | Measure-Object -Maximum).Maximum; if($null -ne $n){ [Math]::Min(100,[double]$n).ToString([Globalization.CultureInfo]::InvariantCulture) }`)
			var value *float64
			if e == nil {
				if n, err := strconv.ParseFloat(s, 64); err == nil && n >= 0 && n <= 100 {
					value = &n
				}
			}
			pcMu.Lock()
			gpuSample = value
			gpuSequence++
			gpuCompleted = time.Now()
			gpuSampling = false
			pcMu.Unlock()
		}()
	}
	var idle, kernel, user uint64
	r, _, _ = pcKernel.NewProc("GetSystemTimes").Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if r != 0 {
		if prevKernel > 0 && kernel >= prevKernel && user >= prevUser && idle >= prevIdle {
			total := (kernel - prevKernel) + (user - prevUser)
			d := idle - prevIdle
			if total > 0 && d <= total {
				n := 100 * float64(total-d) / float64(total)
				v.CPU = &n
			}
		}
		prevIdle, prevKernel, prevUser = idle, kernel, user
	}
	return v, nil
}
func safeFileInfo(i os.FileInfo) bool {
	if i.Mode()&os.ModeSymlink != 0 {
		return false
	}
	a, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return ok && a.FileAttributes&0x400 == 0
}
func tempAction(remove bool) (TempResult, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return TempResult{}, errors.New("Local AppData not available")
	}
	return cleanupTemp(filepath.Join(base, "Temp"), remove, time.Now())
}

// Enumerate actual titled, visible windows in our interactive session instead of
// invoking Get-Process via PowerShell (which fails when no matching process exists).
// Keep the callback allocated once: syscall.NewCallback cannot be freed.
var windowScanMu sync.Mutex
var windowScan *windowScanState
var enumWindows = user32.NewProc("EnumWindows")
var isWindowVisible = user32.NewProc("IsWindowVisible")
var windowTextLength = user32.NewProc("GetWindowTextLengthW")
var windowProcess = user32.NewProc("GetWindowThreadProcessId")
var postWindow = user32.NewProc("PostMessageW")
var sessionForPID = pcKernel.NewProc("ProcessIdToSessionId")
var openProcess = pcKernel.NewProc("OpenProcess")
var queryImage = pcKernel.NewProc("QueryFullProcessImageNameW")

type windowScanState struct {
	session      uint32
	counts       map[string]int
	focusIDs     map[uint32]string
	closeName    string
	sent, failed int
}

func windowSession(pid uint32) (uint32, error) {
	var session uint32
	ok, _, e := sessionForPID.Call(uintptr(pid), uintptr(unsafe.Pointer(&session)))
	if ok == 0 {
		return 0, fmt.Errorf("Windows session query failed: %w", e)
	}
	return session, nil
}

var enumUserWindow = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
	s := windowScan
	if s == nil {
		return 1
	}
	if r, _, _ := isWindowVisible.Call(hwnd); r == 0 {
		return 1
	}
	if r, _, _ := windowTextLength.Call(hwnd); r == 0 {
		return 1
	}
	var pid uint32
	if r, _, _ := windowProcess.Call(hwnd, uintptr(unsafe.Pointer(&pid))); r == 0 || pid == 0 || pid == uint32(os.Getpid()) {
		return 1
	}
	session, e := windowSession(pid)
	if e != nil || session != s.session {
		return 1
	}
	h, _, _ := openProcess.Call(0x1000, 0, uintptr(pid)) // PROCESS_QUERY_LIMITED_INFORMATION only
	if h == 0 {
		return 1
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	var path [32768]uint16
	size := uint32(len(path))
	if r, _, _ := queryImage.Call(h, 0, uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&size))); r == 0 || size == 0 || size >= uint32(len(path)) {
		return 1
	}
	exe := filepath.Base(syscall.UTF16ToString(path[:size]))
	if s.focusIDs != nil && priorityLabel(strings.ToLower(exe)) != "" {
		s.focusIDs[pid] = exe
	}
	name := backgroundAppName(exe)
	if name == "" {
		return 1
	}
	s.counts[name]++
	if name == s.closeName {
		// Reconfirm the window still belongs to the same process immediately before
		// posting WM_CLOSE. No process termination, suspension, or memory trimming.
		var current uint32
		if r, _, _ := windowProcess.Call(hwnd, uintptr(unsafe.Pointer(&current))); r == 0 || current != pid {
			return 1
		}
		if r, _, _ := postWindow.Call(hwnd, 0x0010, 0, 0); r != 0 {
			s.sent++
		} else {
			s.failed++
		}
	}
	return 1
})

func scanUserWindows(closeName string) (windowScanState, error) {
	windowScanMu.Lock()
	defer windowScanMu.Unlock()
	session, e := windowSession(uint32(os.Getpid()))
	if e != nil {
		return windowScanState{}, e
	}
	s := windowScanState{session: session, counts: map[string]int{}, focusIDs: map[uint32]string{}, closeName: closeName}
	windowScan = &s
	defer func() { windowScan = nil }()
	if r, _, e := enumWindows.Call(enumUserWindow, 0); r == 0 {
		return s, fmt.Errorf("Windows could not enumerate application windows: %w", e)
	}
	return s, nil
}
func backgroundApps() ([]BackgroundApp, error) {
	s, e := scanUserWindows("")
	if e != nil {
		return nil, e
	}
	return listBackgroundApps(s.counts), nil
}
func closeBackground(name string) error {
	if _, ok := backgroundNames[name]; !ok {
		return errors.New("Application is not supported for safe close")
	}
	s, e := scanUserWindows(name)
	if e != nil {
		return e
	}
	if s.failed > 0 {
		return fmt.Errorf("Sent %d close requests; %d windows denied the request. Save your work and close remaining windows manually (Windows permission or protection).", s.sent, s.failed)
	}
	if s.sent == 0 {
		return errors.New("No matching visible window remains. The app may already be closed or minimized to the notification area; use Task Manager to review it.")
	}
	return nil
}
func launchGame(name string) error {
	switch name {
	case "cs2":
		r, _, _ := shell32.NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(wide("open"))), uintptr(unsafe.Pointer(wide("steam://rungameid/730"))), 0, 0, 1)
		if r <= 32 {
			return errors.New("Steam launch failed; install or open Steam")
		}
		return nil
	case "valorant": // Read the Riot Client's own install manifest; never execute a user-supplied API path.
		pd := os.Getenv("ProgramData")
		paths := []string{`C:\Riot Games\Riot Client\RiotClientServices.exe`}
		if pd != "" {
			b, e := readBoundedFile(filepath.Join(pd, "Riot Games", "RiotClientInstalls.json"), 1<<20)
			if e == nil && len(b) < 1<<20 {
				var v map[string]any
				if json.Unmarshal(b, &v) == nil {
					for _, k := range []string{"rc_live", "rc_default"} {
						if p, ok := v[k].(string); ok {
							paths = append([]string{p}, paths...)
						}
					}
				}
			}
		}
		for _, p := range paths {
			p = filepath.Clean(p)
			if !filepath.IsAbs(p) || strings.HasPrefix(p, `\\`) || !strings.EqualFold(filepath.Base(p), "RiotClientServices.exe") {
				continue
			}
			if i, e := os.Stat(p); e == nil && i.Mode().IsRegular() {
				cmd := exec.Command(p, "--launch-product=valorant", "--launch-patchline=live")
				cmd.Dir = filepath.Dir(p)
				if e = cmd.Start(); e == nil {
					go cmd.Wait()
					return nil
				}
			}
		}
		return errors.New("Riot Client not found; launch Valorant from Riot Client manually")
	default:
		return errors.New("Unsupported game")
	}
}
