//go:build windows

package main

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

var sampleGet4 = iphlp.NewProc("GetPerTcpConnectionEStats")
var sampleGet6 = iphlp.NewProc("GetPerTcp6ConnectionEStats")
var sampleSet4 = iphlp.NewProc("SetPerTcpConnectionEStats")
var sampleSet6 = iphlp.NewProc("SetPerTcp6ConnectionEStats")

func sampleWindowsList(pid uint32) ([]tcpSampleKey, string, error) {
	out := []tcpSampleKey{}
	notes := []string{}
	ok := 0
	for _, f := range []int{2, 23} {
		b, e := windowsAppNetTable(appNetTable{tcp: true, family: f, class: 8})
		if e == nil {
			var rows []tcpSampleKey
			rows, e = parseTCPModule(f, b, pid)
			if e == nil {
				out = append(out, rows...)
				ok++
			}
		}
		if e != nil {
			notes = append(notes, fmt.Sprintf("TCP family %d unavailable: %v.", f, e))
		}
	}
	w := strings.Join(notes, " ")
	if ok == 0 {
		return nil, w, errors.New("Windows TCP owner query failed; administrator permission may be required: " + w)
	}
	return out, w, nil
}
func sampleWindowsRead(k tcpSampleKey) (bool, tcpCounters, error) {
	p := sampleGet4
	if k.Family == 23 {
		p = sampleGet6
	}
	if e := p.Find(); e != nil {
		return false, tcpCounters{}, e
	}
	var enabled byte
	// TCP_ESTATS_DATA_RW_v0: BOOLEAN. DATA_ROD_v0 on x64: 96 bytes,
	// DataBytesOut at 0, DataBytesIn at 16. Use aligned uint64 storage.
	rc, _, _ := p.Call(uintptr(unsafe.Pointer(&k.Row[0])), 1, uintptr(unsafe.Pointer(&enabled)), 0, 1, 0, 0, 0, 0, 0, 0)
	runtime.KeepAlive(&k)
	if rc != 0 {
		return false, tcpCounters{}, fmt.Errorf("TCP statistics Windows error %d", rc)
	}
	if enabled == 0 {
		return false, tcpCounters{}, nil
	}
	var rod [12]uint64
	rc, _, _ = p.Call(uintptr(unsafe.Pointer(&k.Row[0])), 1, uintptr(unsafe.Pointer(&enabled)), 0, 1, 0, 0, 0, uintptr(unsafe.Pointer(&rod[0])), 0, uintptr(unsafe.Sizeof(rod)))
	runtime.KeepAlive(&k)
	if rc != 0 {
		return false, tcpCounters{}, fmt.Errorf("TCP statistics Windows error %d", rc)
	}
	return enabled != 0, tcpCounters{In: rod[2], Out: rod[0]}, nil
}
func sampleWindowsEnable(k tcpSampleKey, on bool) error {
	p := sampleSet4
	if k.Family == 23 {
		p = sampleSet6
	}
	if e := p.Find(); e != nil {
		return e
	}
	var flag byte
	if on {
		flag = 1
	}
	rc, _, _ := p.Call(uintptr(unsafe.Pointer(&k.Row[0])), 1, uintptr(unsafe.Pointer(&flag)), 0, 1, 0)
	runtime.KeepAlive(&k)
	if rc != 0 {
		return fmt.Errorf("TCP collection Windows error %d", rc)
	}
	return nil
}
func appTrafficSample(pid uint32, name string) (tcpSampleReport, error) {
	names, e := windowsAppNetNames()
	if e != nil {
		return tcpSampleReport{}, fmt.Errorf("Could not verify process identity: %w", e)
	}
	actual := safeAppNetName(names[pid])
	if actual == "" || !strings.EqualFold(actual, name) {
		return tcpSampleReport{}, errors.New("Process changed or exited. Refresh App connections before sampling.")
	}
	return sampleTCP(pid, actual, tcpSampleOps{sampleWindowsList, sampleWindowsRead, sampleWindowsEnable, func() { time.Sleep(3 * time.Second) }, time.Now})
}
