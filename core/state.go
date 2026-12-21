package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func statePath(name string) (string, error) {
	p, e := settingsPath()
	if e != nil {
		return "", e
	}
	return filepath.Join(filepath.Dir(p), name), nil
}

// Bounded regular-file reads: never allocate according to an untrusted file size.
func readBoundedFile(path string, max int64) ([]byte, error) {
	i, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !i.Mode().IsRegular() || !safeFileInfo(i) {
		return nil, errors.New("Expected a regular local file, not a link or reparse point")
	}
	if i.Size() > max {
		return nil, fmt.Errorf("File exceeds %d byte limit", max)
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	j, e := f.Stat()
	if e != nil || !j.Mode().IsRegular() || !os.SameFile(i, j) {
		return nil, errors.New("File changed during inspection; retry")
	}
	b, e := io.ReadAll(io.LimitReader(f, max+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("File exceeds %d byte limit", max)
	}
	return b, nil
}
func readState(name string, v any) (bool, error) {
	p, e := statePath(name)
	if e != nil {
		return false, e
	}
	b, e := readBoundedFile(p, 65536)
	if os.IsNotExist(e) {
		return false, nil
	}
	if e != nil {
		return false, fmt.Errorf("Saved data %s: %w; back up before repairing", name, e)
	}
	if e := json.Unmarshal(b, v); e != nil {
		return true, fmt.Errorf("Saved data %s is invalid. Back up the RouteX settings folder before repairing: %w", name, e)
	}
	return true, nil
}
func writeState(name string, v any) error {
	p, e := statePath(name)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if len(b) > 65536 {
		return fmt.Errorf("Saved data %s would exceed 64 KiB; no existing data was overwritten", name)
	}
	f, e := os.CreateTemp(filepath.Dir(p), "recovery-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), p)
}
func removeState(name string) error {
	p, e := statePath(name)
	if e != nil {
		return e
	}
	e = os.Remove(p)
	if os.IsNotExist(e) {
		return nil
	}
	return e
}
func recoverRelay() (Relay, error) { return recoverRelayWith(serviceState) }

// Keep the journal even when the service is missing. Only an explicit disconnect
// or benchmark cleanup may discard it. Missing is not the same as disconnected.
func recoverRelayWith(status func(string) (string, error)) (Relay, error) {
	var v Relay
	ok, e := readState("relay.json", &v)
	if e != nil || !ok {
		return Relay{}, e
	}
	name, e := configName(v.Config)
	if e != nil || name != v.Name {
		return Relay{}, errors.New("Invalid relay recovery record; check WireGuard manually")
	}
	v.State, e = status(name)
	if e != nil {
		return v, e
	}
	return v, nil
}
func forgetRelay(name string) error {
	var v Relay
	ok, e := readState("relay.json", &v)
	if e != nil {
		return e
	}
	if ok && v.Name == name {
		return removeState("relay.json")
	}
	return nil
}
