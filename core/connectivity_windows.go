//go:build windows

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var wininet = syscall.NewLazyDLL("wininet.dll")
var proxyKernel = syscall.NewLazyDLL("kernel32.dll")

// INTERNET_PER_CONN_OPTIONW and INTERNET_PER_CONN_OPTION_LISTW on x64.
type connOption struct {
	ID    uint32
	_     uint32
	Value uintptr
}
type connList struct {
	Size       uint32
	_          uint32
	Connection uintptr
	Count      uint32
	Error      uint32
	Options    *connOption
}

func readWide(p uintptr) string {
	if p == 0 {
		return ""
	}
	s := (*[32768]uint16)(unsafe.Pointer(p))
	n := 0
	for n < len(s) && s[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(s[:n])
}
func queryProxySettings() (proxySettings, error) {
	o := []connOption{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}
	l := connList{Size: uint32(unsafe.Sizeof(connList{})), Count: uint32(len(o)), Options: &o[0]}
	size := l.Size
	r, _, e := wininet.NewProc("InternetQueryOptionW").Call(0, 75, uintptr(unsafe.Pointer(&l)), uintptr(unsafe.Pointer(&size)))
	defer func() {
		for i := 1; i < 4; i++ {
			if o[i].Value != 0 {
				proxyKernel.NewProc("GlobalFree").Call(o[i].Value)
			}
		}
	}()
	if r == 0 {
		return proxySettings{}, fmt.Errorf("query proxy option %d: %w", l.Error, e)
	}
	return proxySettings{uint32(o[0].Value), readWide(o[1].Value), readWide(o[2].Value), readWide(o[3].Value)}, nil
}
func setProxySettings(p proxySettings) error {
	s, e := syscall.UTF16PtrFromString(p.Server)
	if e != nil {
		return e
	}
	b, e := syscall.UTF16PtrFromString(p.Bypass)
	if e != nil {
		return e
	}
	a, e := syscall.UTF16PtrFromString(p.PAC)
	if e != nil {
		return e
	}
	o := []connOption{{ID: 1, Value: uintptr(p.Flags)}, {ID: 2, Value: uintptr(unsafe.Pointer(s))}, {ID: 3, Value: uintptr(unsafe.Pointer(b))}, {ID: 4, Value: uintptr(unsafe.Pointer(a))}}
	l := connList{Size: uint32(unsafe.Sizeof(connList{})), Count: 4, Options: &o[0]}
	f := wininet.NewProc("InternetSetOptionW")
	r, _, e := f.Call(0, 75, uintptr(unsafe.Pointer(&l)), uintptr(l.Size))
	runtime.KeepAlive(s)
	runtime.KeepAlive(b)
	runtime.KeepAlive(a)
	if r == 0 {
		return fmt.Errorf("set proxy option %d: %w", l.Error, e)
	}
	f.Call(0, 39, 0, 0)
	f.Call(0, 95, 0, 0)
	f.Call(0, 37, 0, 0)
	return nil
}
