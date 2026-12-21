//go:build !windows

package main

import "errors"

func appNetSnapshot() (appNetReport, error) {
	return appNetReport{}, errors.New("App connections require Windows 10 or 11")
}
