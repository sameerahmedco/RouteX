//go:build !windows

package main

func currentTuneScope(tuneSpec) (string, error) { return "", windowsOnly }
func readTune(tuneSpec, string) (string, error) { return "", windowsOnly }
func writeTune(tuneSpec, string, string) error  { return windowsOnly }
