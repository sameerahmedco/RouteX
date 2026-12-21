//go:build windows

package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var powDLL = syscall.NewLazyDLL("powrprof.dll")
var tuneAdv = syscall.NewLazyDLL("advapi32.dll")
var tuneSPI = syscall.NewLazyDLL("user32.dll").NewProc("SystemParametersInfoW")

type tuneGUID struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

func guidStruct(s string) tuneGUID {
	var g tuneGUID
	fmt.Sscanf(s, "%08x-%04x-%04x-%02x%02x-%02x%02x%02x%02x%02x%02x", &g.A, &g.B, &g.C, &g.D[0], &g.D[1], &g.D[2], &g.D[3], &g.D[4], &g.D[5], &g.D[6], &g.D[7])
	return g
}
func currentTuneScope(s tuneSpec) (string, error) {
	if !isPower(s) {
		return "", nil
	}
	return tuneActivePower()
}
func tuneActivePower() (string, error) {
	var ptr *tuneGUID
	r, _, _ := powDLL.NewProc("PowerGetActiveScheme").Call(0, uintptr(unsafe.Pointer(&ptr)))
	if r != 0 || ptr == nil {
		return "", fmt.Errorf("Active power scheme unavailable (Windows error %d)", r)
	}
	g := *ptr
	syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree").Call(uintptr(unsafe.Pointer(ptr)))
	return fmt.Sprintf("%08x-%04x-%04x-%02x%02x-%02x%02x%02x%02x%02x%02x", g.A, g.B, g.C, g.D[0], g.D[1], g.D[2], g.D[3], g.D[4], g.D[5], g.D[6], g.D[7]), nil
}
func subgroup(s tuneSpec) string {
	switch s.Kind {
	case "pcie":
		return "501a4d13-42af-4429-9fd1-a8218c268e20"
	case "usb":
		return "2a737441-1930-4402-8d77-b2bebba308a3"
	}
	return "54533251-82be-4824-96c1-47b60b740d00"
}
func tunePowerRead(s tuneSpec, scope string) (string, error) {
	if !validGUID(scope) {
		return "", errors.New("Invalid power plan")
	}
	a, b, c := guidStruct(scope), guidStruct(subgroup(s)), guidStruct(s.Scope)
	var v uint32
	r, _, _ := powDLL.NewProc("PowerReadACValueIndex").Call(0, uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&b)), uintptr(unsafe.Pointer(&c)), uintptr(unsafe.Pointer(&v)))
	if r != 0 {
		return "", fmt.Errorf("Power setting unavailable (Windows error %d)", r)
	}
	return strconv.FormatUint(uint64(v), 10), nil
}
func tunePowerWrite(s tuneSpec, scope, value string) error {
	if !validGUID(scope) {
		return errors.New("Invalid power plan")
	}
	v, e := strconv.ParseUint(value, 10, 32)
	if e != nil {
		return e
	}
	a, b, c := guidStruct(scope), guidStruct(subgroup(s)), guidStruct(s.Scope)
	r, _, _ := powDLL.NewProc("PowerWriteACValueIndex").Call(0, uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&b)), uintptr(unsafe.Pointer(&c)), uintptr(v))
	if r != 0 {
		return fmt.Errorf("Cannot set AC power option (Windows error %d); check administrator permissions", r)
	}
	current, e := tuneActivePower()
	if e != nil {
		return e
	}
	if current == scope {
		return setPower(scope)
	}
	return nil
}

// Documented SPI_GET* IDs; corresponding SET is GET+1.
func spiBoolAction(id string) (uintptr, bool) {
	switch id {
	case "animations":
		return 0x1042, true
	case "snap":
		return 0x0082, true
	case "menuanim":
		return 0x1002, true
	case "tooltipanim":
		return 0x1016, true
	case "menufade":
		return 0x1012, true
	case "tooltipfade":
		return 0x1018, true
	case "comboanim":
		return 0x1004, true
	case "listanim":
		return 0x1006, true
	case "selectionfade":
		return 0x1014, true
	case "dropshadow":
		return 0x1024, true
	}
	return 0, false
}
func readSPI(s tuneSpec) (string, error) {
	if s.ID == "mouse" {
		var a [3]int32
		r, _, e := tuneSPI.Call(3, 0, uintptr(unsafe.Pointer(&a)), 0)
		if r == 0 {
			return "", e
		}
		return fmt.Sprintf("%d,%d,%d", a[0], a[1], a[2]), nil
	}
	if s.ID == "minimizeanim" {
		a := [2]uint32{8, 0}
		r, _, e := tuneSPI.Call(0x0048, 8, uintptr(unsafe.Pointer(&a)), 0)
		if r == 0 {
			return "", fmt.Errorf("Read window animation: %w", e)
		}
		if a[1] != 0 {
			return "1", nil
		}
		return "0", nil
	}
	var v uint32
	action, ok := spiBoolAction(s.ID)
	if !ok {
		return "", errors.New("Unknown visual setting")
	}
	r, _, e := tuneSPI.Call(action, 0, uintptr(unsafe.Pointer(&v)), 0)
	if r == 0 {
		return "", fmt.Errorf("Read visual setting: %w", e)
	}
	if v != 0 {
		return "1", nil
	}
	return "0", nil
}
func writeSPI(s tuneSpec, v string) error {
	var r uintptr
	var e error
	if s.ID == "mouse" {
		var a [3]int32
		_, er := fmt.Sscanf(v, "%d,%d,%d", &a[0], &a[1], &a[2])
		if er != nil {
			return er
		}
		r, _, e = tuneSPI.Call(4, 0, uintptr(unsafe.Pointer(&a)), 3)
	} else {
		n, er := strconv.Atoi(v)
		if er != nil {
			return er
		}
		if n < 0 || n > 1 {
			return errors.New("Invalid visual setting")
		}
		if s.ID == "minimizeanim" {
			a := [2]uint32{8, uint32(n)}
			r, _, e = tuneSPI.Call(0x0049, 8, uintptr(unsafe.Pointer(&a)), 3)
		} else {
			action, ok := spiBoolAction(s.ID)
			if !ok {
				return errors.New("Unknown visual setting")
			}
			r, _, e = tuneSPI.Call(action+1, 0, uintptr(n), 3)
		}
	}
	if r == 0 {
		return fmt.Errorf("Windows visual or pointer setting failed: %w", e)
	}
	return nil
}
func tuneReg(v *string) (string, error) {
	key, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	name, _ := syscall.UTF16PtrFromString("EnableTransparency")
	var h syscall.Handle
	access := uint32(1)
	if v != nil {
		access = 3
	}
	if e := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, key, 0, access, &h); e != nil {
		return "", e
	}
	defer syscall.RegCloseKey(h)
	var data, typ uint32
	size := uint32(4)
	if e := syscall.RegQueryValueEx(h, name, nil, &typ, (*byte)(unsafe.Pointer(&data)), &size); e != nil {
		return "", e
	}
	if typ != 4 || size != 4 || data > 1 {
		return "", errors.New("Unsupported transparency setting")
	}
	if v != nil {
		n, e := strconv.ParseUint(*v, 10, 32)
		if e != nil || n > 1 {
			return "", errors.New("Invalid visual setting")
		}
		data = uint32(n)
		r, _, _ := tuneAdv.NewProc("RegSetValueExW").Call(uintptr(h), uintptr(unsafe.Pointer(name)), 0, 4, uintptr(unsafe.Pointer(&data)), 4)
		if r != 0 {
			return "", syscall.Errno(r)
		}
	}
	return strconv.FormatUint(uint64(data), 10), nil
}

type svcStatus struct{ Type, State, Accepted, Win32Exit, ServiceExit, Checkpoint, WaitHint uint32 }

func serviceHandle(name string, change bool) (uintptr, func(), error) {
	sc, _, e := tuneAdv.NewProc("OpenSCManagerW").Call(0, 0, 1)
	if sc == 0 {
		return 0, func() {}, fmt.Errorf("Service manager unavailable: %w", e)
	}
	close := tuneAdv.NewProc("CloseServiceHandle")
	n, _ := syscall.UTF16PtrFromString(name)
	access := uintptr(4)
	if change {
		access |= 16 | 32
	}
	h, _, e := tuneAdv.NewProc("OpenServiceW").Call(sc, uintptr(unsafe.Pointer(n)), access)
	if h == 0 {
		close.Call(sc)
		return 0, func() {}, fmt.Errorf("Service unavailable or administrator permission required: %w", e)
	}
	return h, func() { close.Call(h); close.Call(sc) }, nil
}
func svcQuery(h uintptr) (uint32, error) {
	var st svcStatus
	r, _, e := tuneAdv.NewProc("QueryServiceStatus").Call(h, uintptr(unsafe.Pointer(&st)))
	if r == 0 {
		return 0, e
	}
	return st.State, nil
}
func svcRead(name string) (string, error) {
	h, close, e := serviceHandle(name, false)
	if e != nil {
		return "", e
	}
	defer close()
	s, e := svcQuery(h)
	if e != nil {
		return "", e
	}
	if s == 1 {
		return "0", nil
	}
	if s == 4 {
		return "1", nil
	}
	return "", errors.New("Service transitioning or paused; retry later")
}
func svcWrite(name, v string) error {
	h, close, e := serviceHandle(name, true)
	if e != nil {
		return e
	}
	defer close()
	var st svcStatus
	var r uintptr
	var er error
	target := uint32(1)
	if v == "0" {
		r, _, er = tuneAdv.NewProc("ControlService").Call(h, 1, uintptr(unsafe.Pointer(&st)))
	} else if v == "1" {
		target = 4
		r, _, er = tuneAdv.NewProc("StartServiceW").Call(h, 0, 0)
	} else {
		return errors.New("Invalid service state")
	}
	if r == 0 {
		return fmt.Errorf("Service change failed; check administrator permissions or dependent services: %w", er)
	}
	for i := 0; i < 50; i++ {
		state, e := svcQuery(h)
		if e != nil {
			return e
		}
		if state == target {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("Service transition timed out; recovery record retained")
}

// Read and remove only an explicitly named HKCU Run value. Never execute it,
// edit RunOnce, touch HKLM, or enable entries that were not saved by RouteX.
func startupReg(s tuneSpec, value *string) (string, error) {
	key, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Run`)
	name, _ := syscall.UTF16PtrFromString(s.Scope)
	var h syscall.Handle
	access := uint32(1)
	if value != nil {
		access = 3
	}
	if e := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, key, 0, access, &h); e != nil {
		if e == syscall.Errno(2) && value == nil {
			return "absent", nil
		}
		return "", fmt.Errorf("Startup registry unavailable: %w", e)
	}
	defer syscall.RegCloseKey(h)
	var data [2048]byte
	size := uint32(len(data))
	var typ uint32
	e := syscall.RegQueryValueEx(h, name, nil, &typ, &data[0], &size)
	current := "absent"
	if e != nil && e != syscall.Errno(2) {
		return "", fmt.Errorf("Read startup entry: %w", e)
	}
	if e == nil {
		if size > uint32(len(data)) {
			return "", errors.New("Startup entry exceeds supported size")
		}
		current = fmt.Sprintf("%d:%s", typ, hex.EncodeToString(data[:size]))
		if _, _, ok := startupValue(current); !ok {
			return "", errors.New("Unsupported startup entry type or data; unchanged")
		}
	}
	if value == nil {
		return current, nil
	}
	if *value == "absent" {
		if current == "absent" {
			return current, nil
		}
		// Verify the value still matches the saved recovery record immediately before deletion.
		rs, e := tuneRecords()
		if e != nil {
			return "", e
		}
		i := findRecord(rs, s.ID)
		if i < 0 || rs[i].Before != current {
			return "", errors.New("Startup entry changed; no deletion attempted")
		}
		r, _, _ := tuneAdv.NewProc("RegDeleteValueW").Call(uintptr(h), uintptr(unsafe.Pointer(name)))
		if r != 0 {
			return "", fmt.Errorf("Remove startup entry: %w", syscall.Errno(r))
		}
		return "absent", nil
	}
	typ, b, ok := startupValue(*value)
	if !ok || typ == 0 {
		return "", errors.New("Invalid saved startup entry")
	}
	if current != "absent" {
		return "", errors.New("Startup entry already exists; no overwrite attempted")
	}
	rs, e := tuneRecords()
	if e != nil {
		return "", e
	}
	i := findRecord(rs, s.ID)
	if i < 0 || rs[i].Before != *value {
		return "", errors.New("Missing startup recovery record")
	}
	r, _, _ := tuneAdv.NewProc("RegSetValueExW").Call(uintptr(h), uintptr(unsafe.Pointer(name)), 0, uintptr(typ), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if r != 0 {
		return "", fmt.Errorf("Restore startup entry: %w", syscall.Errno(r))
	}
	return *value, nil
}
func readTune(s tuneSpec, scope string) (string, error) {
	switch s.Kind {
	case "power", "pcie", "usb":
		return tunePowerRead(s, scope)
	case "spi":
		return readSPI(s)
	case "reg":
		return tuneReg(nil)
	case "startup":
		return startupReg(s, nil)
	case "service":
		return svcRead(s.Scope)
	case "plan":
		out, e := systemCommand("powercfg.exe", "/list")
		if e != nil {
			return "", e
		}
		if !strings.Contains(strings.ToLower(out), s.Desired) {
			return "", errors.New("Requested power plan is unavailable on this PC")
		}
		return tuneActivePower()
	}
	return "", errors.New("Unsupported setting")
}
func writeTune(s tuneSpec, scope, value string) error {
	switch s.Kind {
	case "power", "pcie", "usb":
		return tunePowerWrite(s, scope, value)
	case "spi":
		return writeSPI(s, value)
	case "startup":
		_, e := startupReg(s, &value)
		return e
	case "reg":
		_, e := tuneReg(&value)
		return e
	case "service":
		return svcWrite(s.Scope, value)
	case "plan":
		return setPower(value)
	}
	return errors.New("Unsupported setting")
}
