//go:build !windows

package main

func fpsCapture(string) (FPSResult, error)   { return FPSResult{}, windowsOnly }
func qosChange(string, string, string) error { return windowsOnly }
func qosList() (qosReport, error)            { return qosReport{}, windowsOnly }
