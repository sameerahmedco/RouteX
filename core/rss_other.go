//go:build !windows

package main

func readRSSAdapter(string) (rssAdapter, error) { return rssAdapter{}, windowsOnly }
func writeRSSAdapter(string, bool) error        { return windowsOnly }
