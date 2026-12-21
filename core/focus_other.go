//go:build !windows

package main

func openFocusProcess(uint32, bool) (focusHandle, error) { return focusHandle{}, windowsOnly }
func listFocusProcesses() ([]focusRow, error)            { return nil, windowsOnly }
