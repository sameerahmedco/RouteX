//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

func processOwner(h syscall.Handle) (string, error) {
	var t syscall.Token
	if e := syscall.OpenProcessToken(h, syscall.TOKEN_QUERY, &t); e != nil {
		return "", e
	}
	defer t.Close()
	u, e := t.GetTokenUser()
	if e != nil {
		return "", e
	}
	return u.User.Sid.String()
}
func openFocusProcess(pid uint32, change bool) (focusHandle, error) {
	var empty focusHandle
	if pid <= 4 || pid == uint32(os.Getpid()) {
		return empty, errors.New("System and RouteX processes are excluded")
	}
	access := uint32(0x1000)
	if change {
		access |= 0x0200
	}
	h, e := syscall.OpenProcess(access, false, pid)
	if e != nil {
		if errors.Is(e, syscall.Errno(87)) {
			return empty, errFocusGone
		}
		return empty, fmt.Errorf("Process access denied or unavailable: %w", e)
	}
	closed := false
	closeHandle := func() {
		if !closed {
			syscall.CloseHandle(h)
			closed = true
		}
	}
	ok := false
	defer func() {
		if !ok {
			closeHandle()
		}
	}()
	// A retained process handle prevents accidentally writing to a reused PID.
	var c, x, k, u syscall.Filetime
	if e = syscall.GetProcessTimes(h, &c, &x, &k, &u); e != nil {
		return empty, e
	}
	var exit uint32
	if e = syscall.GetExitCodeProcess(h, &exit); e != nil {
		return empty, e
	}
	if exit != 259 {
		return empty, errFocusGone
	}
	session, e := windowSession(pid)
	if e != nil {
		return empty, e
	}
	self, e := windowSession(uint32(os.Getpid()))
	if e != nil || session != self {
		return empty, errors.New("Only this interactive Windows session is supported")
	}
	owner, e := processOwner(h)
	if e != nil {
		return empty, fmt.Errorf("Cannot verify process owner: %w", e)
	}
	me, e := processOwner(syscall.Handle(^uintptr(0)))
	if e != nil || owner != me {
		return empty, errors.New("Only applications belonging to the current Windows user are supported")
	}
	var path [32768]uint16
	n := uint32(len(path))
	r, _, e := queryImage.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 || n == 0 || n >= uint32(len(path)) {
		return empty, fmt.Errorf("Cannot verify executable: %v", e)
	}
	exe := strings.ToLower(filepath.Base(syscall.UTF16ToString(path[:n])))
	if priorityLabel(exe) == "" {
		return empty, errFocusGone
	}
	read := func() (uint32, error) {
		r, _, e := pcKernel.NewProc("GetPriorityClass").Call(uintptr(h))
		if r == 0 {
			return 0, fmt.Errorf("Read priority: %w", e)
		}
		return uint32(r), nil
	}
	p, e := read()
	if e != nil {
		return empty, e
	}
	ok = true
	return focusHandle{identity: focusIdentity{PID: pid, Stamp: strconv.FormatUint(uint64(c.HighDateTime)<<32|uint64(c.LowDateTime), 10), Exe: exe, Priority: p}, read: read, close: closeHandle, set: func(p uint32) error {
		if p != focusNormal && p != focusAbove && p != focusBelow {
			return errors.New("Unsupported priority class")
		}
		r, _, e := pcKernel.NewProc("SetPriorityClass").Call(uintptr(h), uintptr(p))
		if r == 0 {
			return fmt.Errorf("Windows rejected priority change: %w", e)
		}
		return nil
	}}, nil
}
func listFocusProcesses() ([]focusRow, error) {
	scan, e := scanUserWindows("")
	if e != nil {
		return nil, e
	}
	names := scan.focusIDs
	ids := make([]int, 0)
	for pid, name := range names {
		if priorityLabel(strings.ToLower(name)) != "" {
			ids = append(ids, int(pid))
		}
	}
	sort.Ints(ids)
	// Preserve room for background relief even when many foreground apps are open.
	rows, background := []focusRow{}, []focusRow{}
	seen := map[string]bool{}
	for index, id := range ids {
		if index >= 128 {
			break
		}
		if len(rows) >= 4 && len(background) >= 2 {
			break
		}
		h, e := openFocusProcess(uint32(id), false)
		if e != nil {
			continue
		}
		i := h.identity
		h.close()
		if seen[i.Exe] {
			continue
		}
		seen[i.Exe] = true
		r := focusRow{focusIdentity: i, Label: priorityLabel(i.Exe), Relief: reliefApps[i.Exe] != ""}
		if r.Relief {
			if len(background) < 2 {
				background = append(background, r)
			}
		} else if len(rows) < 4 {
			rows = append(rows, r)
		}
	}
	return append(rows, background...), nil
}
