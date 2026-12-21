//go:build !windows

package main

import "os"

func pcStats() (PCStats, error)                { return PCStats{}, windowsOnly }
func safeFileInfo(i os.FileInfo) bool          { return i.Mode()&os.ModeSymlink == 0 }
func tempAction(bool) (TempResult, error)      { return TempResult{}, windowsOnly }
func backgroundApps() ([]BackgroundApp, error) { return nil, windowsOnly }
func closeBackground(string) error             { return windowsOnly }
func launchGame(string) error                  { return windowsOnly }
