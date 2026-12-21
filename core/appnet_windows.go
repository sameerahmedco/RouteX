//go:build windows

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var appNetTCP = iphlp.NewProc("GetExtendedTcpTable")
var appNetUDP = iphlp.NewProc("GetExtendedUdpTable")

func windowsAppNetTable(t appNetTable) ([]byte, error) {
	proc := appNetUDP
	if t.tcp {
		proc = appNetTCP
	}
	if e := proc.Find(); e != nil {
		return nil, fmt.Errorf("Windows table API unavailable: %w", e)
	}
	var size uint32
	rc, _, _ := proc.Call(0, uintptr(unsafe.Pointer(&size)), 0, uintptr(t.family), uintptr(t.class), 0)
	if rc != 122 && rc != 0 {
		return nil, fmt.Errorf("Windows error %d", rc)
	}
	for attempt := 0; attempt < 3; attempt++ {
		if size < 4 || size > appNetMaxTable {
			return nil, fmt.Errorf("Windows table size out of bounds: %d", size)
		}
		b := make([]byte, size)
		rc, _, _ = proc.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(t.family), uintptr(t.class), 0)
		runtime.KeepAlive(b)
		if rc == 122 {
			continue
		}
		if rc != 0 {
			return nil, fmt.Errorf("Windows error %d", rc)
		}
		if size < 4 || int(size) > len(b) {
			return nil, fmt.Errorf("Windows returned an invalid table size")
		}
		return b[:size], nil
	}
	return nil, fmt.Errorf("Connection table changed during query; retry")
}
func windowsAppNetNames() (map[uint32]string, error) {
	h, e := syscall.CreateToolhelp32Snapshot(2, 0)
	if e != nil {
		return nil, e
	}
	defer syscall.CloseHandle(h)
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	if e = syscall.Process32First(h, &p); e != nil {
		return nil, e
	}
	out := map[uint32]string{}
	for {
		out[p.ProcessID] = syscall.UTF16ToString(p.ExeFile[:])
		e = syscall.Process32Next(h, &p)
		if e == syscall.Errno(18) {
			return out, nil
		}
		if e != nil {
			return nil, e
		}
	}
}
func appNetSnapshot() (appNetReport, error) {
	return collectAppNet(windowsAppNetTable, windowsAppNetNames)
}
