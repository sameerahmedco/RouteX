//go:build !windows

package main

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
)

func ping(netip.Addr) (Probe, error) {
	return Probe{}, errors.New("Windows ICMP engine is available only on Windows")
}
func trace(context.Context, netip.Addr) (string, error) {
	return "", errors.New("Windows traceroute engine is available only on Windows")
}
func openConfig(path string) (*os.File, error) { return os.Open(path) }
func serviceState(string) (string, error) {
	return "unknown", errors.New("WireGuard Windows integration is available only on Windows")
}
func wireguardAction(bool, string) error {
	return errors.New("WireGuard Windows integration is available only on Windows")
}
func showError(s string) { fmt.Fprintln(os.Stderr, s) }

func wireguardInstalled() bool { return false }
