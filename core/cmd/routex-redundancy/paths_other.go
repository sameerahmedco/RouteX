//go:build !windows

package main

import (
	"net"
	"syscall"
)

func validatePaths(a, b net.IP) error                                     { return nil }
func interfaceControl(net.IP) func(string, string, syscall.RawConn) error { return nil }
