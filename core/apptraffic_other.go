//go:build !windows

package main

import "errors"

func appTrafficSample(pid uint32, name string) (tcpSampleReport, error) {
	return tcpSampleReport{}, errors.New("TCP bandwidth sampling is only on Windows")
}
