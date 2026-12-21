//go:build !windows

package main

import "errors"

func checkWindowsDoHPolicy() error {
	return errors.New("Encrypted DNS configuration requires Windows 11 and the Windows DNS client cmdlets")
}
func readWindowsDoH(string) (dohEntry, error) { return dohEntry{}, checkWindowsDoHPolicy() }
func writeWindowsDoH(dohEntry) error          { return checkWindowsDoHPolicy() }
