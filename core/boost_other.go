//go:build !windows

package main

import "errors"

var windowsOnly = errors.New("Performance controls require Windows")

func activePower() (string, error)          { return "", windowsOnly }
func highPlanAvailable() (bool, error)      { return false, windowsOnly }
func setPower(string) error                 { return windowsOnly }
func detectGames() (map[string]bool, error) { return nil, windowsOnly }
func openGamingSettings(string) error       { return windowsOnly }
func singleInstance() (func(), error)       { return func() {}, nil }
