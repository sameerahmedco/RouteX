//go:build !windows

package main

import "errors"

func readDNSAdapter(string) (dnsAdapter, error) {
	return dnsAdapter{}, errors.New("DNS configuration is supported only on Windows")
}
func writeDNSAdapter(int, string, string) error {
	return errors.New("DNS configuration is supported only on Windows")
}
func dnsAdministrator() bool { return false }
