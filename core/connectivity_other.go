//go:build !windows

package main

import "errors"

func queryProxySettings() (proxySettings, error) { return proxySettings{}, errors.New("Windows only") }
func setProxySettings(proxySettings) error       { return errors.New("Windows only") }
