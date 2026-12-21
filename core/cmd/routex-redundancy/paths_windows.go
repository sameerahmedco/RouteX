//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"syscall"
)

func indexFor(ip net.IP) (int, error) {
	ifs, e := net.Interfaces()
	if e != nil {
		return 0, e
	}
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			n, _, e := net.ParseCIDR(a.String())
			if e == nil && n.Equal(ip) {
				return i.Index, nil
			}
		}
	}
	return 0, fmt.Errorf("no active non-loopback adapter owns %s", ip)
}
func validatePaths(a, b net.IP) error {
	ia, e := indexFor(a)
	if e != nil {
		return e
	}
	ib, e := indexFor(b)
	if e != nil {
		return e
	}
	if ia == ib {
		return errors.New("addresses must belong to two distinct active physical network adapters")
	}
	return nil
}

// Windows IP_UNICAST_IF expects an IPv4 interface index in network byte order.
func interfaceControl(ip net.IP) func(string, string, syscall.RawConn) error {
	return func(network, address string, c syscall.RawConn) error {
		idx, e := indexFor(ip)
		if e != nil {
			return e
		}
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(idx))
		v := int(binary.LittleEndian.Uint32(b[:]))
		var se error
		e = c.Control(func(fd uintptr) { se = syscall.SetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IP, 31, v) })
		if e != nil {
			return e
		}
		return se
	}
}
