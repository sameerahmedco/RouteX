package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

// Files are imported only after explicit user selection. Never scrape credentials,
// use shared keys, or treat unconfigured regions as live endpoints.
const freeLimit = 4

var freeMu sync.Mutex

type freeEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type freeCandidate struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	IPv6     bool   `json:"ipv6"`
	Error    string `json:"error,omitempty"`
	Config   string `json:"-"`
}
type freeCatalog struct {
	Routes             []freeCandidate `json:"routes"`
	WireGuardInstalled bool            `json:"wireguard_installed"`
}

func freeDirectory() (string, error) {
	p, e := statePath("free-routes")
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(p, 0700); e != nil {
		return "", e
	}
	info, e := os.Lstat(p)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("Free route directory is not a local directory")
	}
	return p, nil
}
func freeID(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }
func freePath(dir, id string) (string, error) {
	b, e := hex.DecodeString(id)
	if e != nil || len(b) != 32 || id != strings.ToLower(id) {
		return "", errors.New("Invalid free route ID")
	}
	return filepath.Join(dir, "RouteX-Free-"+id[:19]+".conf"), nil
}
func readFreeConfig(path string) ([]byte, error) {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || strings.ContainsAny(path, "\x00\r\n\"") || !strings.EqualFold(filepath.Ext(path), ".conf") {
		return nil, errors.New("Select a local WireGuard .conf file")
	}
	i, e := os.Lstat(path)
	if e != nil || !i.Mode().IsRegular() || i.Size() > 65536 || i.Size() == 0 {
		return nil, errors.New("Configuration is missing, too large, or not a regular file")
	}
	f, e := openConfig(path)
	if e != nil {
		return nil, errors.New("Could not open configuration")
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, 65537))
	if e != nil || len(raw) > 65536 || strings.ContainsRune(string(raw), 0) {
		return nil, errors.New("Invalid configuration file")
	}
	return raw, nil
}
func freeValidate(raw []byte, target netip.Addr) (string, error) {
	endpoint, e := validateConfigMode(string(raw), target, "full")
	if e != nil {
		return "", e
	}
	host, _, e := net.SplitHostPort(endpoint)
	if e != nil {
		return "", errors.New("Invalid relay endpoint")
	}
	// Free provider import expects an explicit public IPv4 endpoint, not a
	// local proxy, private address, or dynamically resolved hostname.
	if _, e = publicIPv4(host); e != nil {
		return "", errors.New("Use an official config with a public IPv4 relay endpoint")
	}
	return endpoint, nil
}
func freeEntries() ([]freeEntry, error) {
	v := []freeEntry{}
	_, e := readState("free-routes.json", &v)
	if e != nil {
		return nil, e
	}
	if len(v) > freeLimit {
		return nil, errors.New("Too many saved free routes")
	}
	return v, nil
}
func freeLabel(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var b strings.Builder
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" -_.#", r) {
			if b.Len()+len(string(r)) > 64 {
				break
			}
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "Imported WireGuard"
	}
	return b.String()
}
func loadFreeCatalog() (freeCatalog, error) {
	freeMu.Lock()
	defer freeMu.Unlock()
	return loadFreeLocked()
}
func loadFreeLocked() (freeCatalog, error) {
	out := freeCatalog{Routes: []freeCandidate{}, WireGuardInstalled: wireguardInstalled()}
	v, e := freeEntries()
	if e != nil {
		return out, e
	}
	dir, e := freeDirectory()
	if e != nil {
		return out, e
	}
	for _, x := range v {
		c := freeCandidate{ID: x.ID, Name: x.Name}
		p, e := freePath(dir, x.ID)
		if e == nil {
			var raw []byte
			raw, e = readFreeConfig(p)
			if e == nil && freeID(raw) != x.ID {
				e = errors.New("Configuration changed; forget and reimport")
			}
			if e == nil {
				c.Endpoint, e = freeValidate(raw, netip.Addr{})
				c.IPv6 = strings.Contains(string(raw), "::/0")
			}
		}
		if e != nil {
			c.Error = e.Error()
		} else {
			c.Config = p
		}
		out.Routes = append(out.Routes, c)
	}
	return out, nil
}
func importFree(path string) (freeCatalog, error) {
	freeMu.Lock()
	defer freeMu.Unlock()
	raw, e := readFreeConfig(path)
	if e != nil {
		return freeCatalog{}, e
	}
	if _, e = freeValidate(raw, netip.Addr{}); e != nil {
		return freeCatalog{}, e
	}
	id := freeID(raw)
	v, e := freeEntries()
	if e != nil {
		return freeCatalog{}, e
	}
	for _, x := range v {
		if x.ID == id {
			return loadFreeLocked()
		}
	}
	if len(v) >= freeLimit {
		return freeCatalog{}, errors.New("Four free routes already imported; forget one before adding another")
	}
	dir, e := freeDirectory()
	if e != nil {
		return freeCatalog{}, e
	}
	p, e := freePath(dir, id)
	if e != nil {
		return freeCatalog{}, e
	}
	if _, e = saveGenerated(dir, filepath.Base(p), string(raw)); e != nil {
		return freeCatalog{}, e
	}
	v = append(v, freeEntry{id, freeLabel(path)})
	if e = writeState("free-routes.json", v); e != nil {
		return freeCatalog{}, e
	}
	return loadFreeLocked()
}
func forgetFree(id string) (freeCatalog, error) {
	freeMu.Lock()
	defer freeMu.Unlock()
	v, e := freeEntries()
	if e != nil {
		return freeCatalog{}, e
	}
	dir, e := freeDirectory()
	if e != nil {
		return freeCatalog{}, e
	}
	p, e := freePath(dir, id)
	if e != nil {
		return freeCatalog{}, e
	}
	next := []freeEntry{}
	found := false
	for _, x := range v {
		if x.ID == id {
			found = true
		} else {
			next = append(next, x)
		}
	}
	if !found {
		return freeCatalog{}, errors.New("Free route not found")
	}
	// Don't remove any original download or any unrelated file.
	if e = writeState("free-routes.json", next); e != nil {
		return freeCatalog{}, e
	}
	if e = os.Remove(p); e != nil && !os.IsNotExist(e) {
		return freeCatalog{}, fmt.Errorf("Route forgotten; remove its copied configuration manually: %w", e)
	}
	return loadFreeLocked()
}
func freeCandidates(target netip.Addr) ([]regionalRelay, error) {
	c, e := loadFreeCatalog()
	if e != nil {
		return nil, e
	}
	out := []regionalRelay{}
	for _, r := range c.Routes {
		if r.Error != "" {
			continue
		}
		h, _, _ := net.SplitHostPort(r.Endpoint)
		if h == target.String() {
			continue
		}
		out = append(out, regionalRelay{Name: "Free: " + r.Name, Config: r.Config, Mode: "full", Endpoint: r.Endpoint, Target: target.String()})
	}
	return out, nil
}
func freeReply(c freeCatalog, e error) (int, json.RawMessage) {
	if e != nil {
		return nativeError(e)
	}
	b, e := json.Marshal(c)
	if e != nil {
		return nativeError(e)
	}
	return 200, b
}
