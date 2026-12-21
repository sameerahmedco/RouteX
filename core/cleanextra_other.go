//go:build !windows

package main

func extraCleanAction(string, bool) (TempResult, error) { return TempResult{}, windowsOnly }
