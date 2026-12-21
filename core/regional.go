package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

var regionOrder = []string{"riyadh", "jeddah", "bahrain", "dubai", "abu-dhabi", "doha", "mumbai", "singapore", "frankfurt"}
var regionLabels = map[string]string{"riyadh": "Riyadh", "jeddah": "Jeddah", "bahrain": "Bahrain", "dubai": "Dubai", "abu-dhabi": "Abu Dhabi", "doha": "Doha", "mumbai": "Mumbai", "singapore": "Singapore", "frankfurt": "Frankfurt"}

type deviceIdentity struct {
	Private string `json:"private_key"`
}
type relayManifest struct {
	Version      int    `json:"version"`
	Region       string `json:"region"`
	Provider     string `json:"provider"`
	ClientPublic string `json:"client_public_key"`
	ServerPublic string `json:"server_public_key"`
	Endpoint     string `json:"endpoint"`
	Address      string `json:"client_address"`
	DNS          string `json:"dns"`
	ProbeTarget  string `json:"probe_target"`
	ProbeLabel   string `json:"probe_label"`
}
type regionalRelay struct {
	Name       string `json:"name"`
	Region     string `json:"region"`
	Provider   string `json:"provider"`
	Endpoint   string `json:"endpoint"`
	Config     string `json:"config"`
	Target     string `json:"target"`
	ProbeLabel string `json:"probe_label"`
	Mode       string `json:"mode"`
}
type regionalCatalog struct {
	PublicKey        string          `json:"public_key"`
	Directory        string          `json:"directory"`
	PackageDirectory string          `json:"package_directory"`
	Relays           []regionalRelay `json:"relays"`
	Warnings         []string        `json:"warnings"`
}

func regionIndex(r string) int {
	for i, v := range regionOrder {
		if r == v {
			return i
		}
	}
	return len(regionOrder)
}
func newDevice() (deviceIdentity, error) {
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		return deviceIdentity{}, e
	}
	b[0] &= 248
	b[31] &= 127
	b[31] |= 64
	return deviceIdentity{base64.StdEncoding.EncodeToString(b[:])}, nil
}
func devicePublic(d deviceIdentity) (string, error) {
	b, e := base64.StdEncoding.DecodeString(d.Private)
	if e != nil {
		return "", errors.New("Invalid device identity")
	}
	k, e := ecdh.X25519().NewPrivateKey(b)
	if e != nil {
		return "", errors.New("Invalid device identity")
	}
	return base64.StdEncoding.EncodeToString(k.PublicKey().Bytes()), nil
}
func localDevice() (deviceIdentity, error) {
	var d deviceIdentity
	ok, e := readState("regional-device.json", &d)
	if e != nil {
		return d, e
	}
	if ok {
		_, e = devicePublic(d)
		return d, e
	}
	d, e = newDevice()
	if e != nil {
		return d, e
	}
	return d, writeState("regional-device.json", d)
}
func publicIPv4(s string) (netip.Addr, error) {
	a, e := ipv4(s)
	if e != nil || !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return netip.Addr{}, errors.New("Expected a public IPv4 address")
	}
	for _, v := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4"} {
		if netip.MustParsePrefix(v).Contains(a) {
			return netip.Addr{}, errors.New("Expected a public, non-placeholder IPv4 address")
		}
	}
	return a, nil
}
func plainLabel(s string, n int) bool {
	return s == strings.TrimSpace(s) && len(s) > 0 && len(s) <= n && !strings.ContainsAny(s, "\r\n\t\x00")
}
func manifestConfig(m relayManifest, d deviceIdentity) (string, string, error) {
	if m.Version != 1 || regionLabels[m.Region] == "" || !plainLabel(m.Provider, 60) || !plainLabel(m.ProbeLabel, 100) {
		return "", "", errors.New("Unsupported manifest version, region or label")
	}
	pub, e := devicePublic(d)
	if e != nil {
		return "", "", e
	}
	if m.ClientPublic != pub {
		return "", "", errors.New("Invitation belongs to another device")
	}
	if !keyOK(m.ServerPublic) || m.ServerPublic == pub {
		return "", "", errors.New("Invalid server public key")
	}
	// Reject low-order public keys before allowing a configuration.
	sp, _ := base64.StdEncoding.DecodeString(m.ServerPublic)
	sk, _ := base64.StdEncoding.DecodeString(d.Private)
	priv, _ := ecdh.X25519().NewPrivateKey(sk)
	peer, e := ecdh.X25519().NewPublicKey(sp)
	if e != nil {
		return "", "", errors.New("Invalid server public key")
	}
	if _, e = priv.ECDH(peer); e != nil {
		return "", "", errors.New("Invalid server public key")
	}
	host, port, e := net.SplitHostPort(m.Endpoint)
	n, ne := strconv.Atoi(port)
	if e != nil || ne != nil || n < 1 || n > 65535 {
		return "", "", errors.New("Invalid relay endpoint")
	}
	endpoint, e := publicIPv4(host)
	if e != nil {
		return "", "", e
	}
	target, e := publicIPv4(m.ProbeTarget)
	if e != nil || target == endpoint {
		return "", "", errors.New("Probe must be a public destination different from relay endpoint")
	}
	addr, e := netip.ParsePrefix(m.Address)
	if e != nil || !addr.Addr().Is4() || !addr.Addr().IsPrivate() || addr.Bits() != 32 {
		return "", "", errors.New("Expected private client IPv4 /32")
	}
	if _, e = publicIPv4(m.DNS); e != nil {
		return "", "", errors.New("Expected a public IPv4 DNS server")
	}
	raw := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = %s\nDNS = %s\nMTU = 1380\n\n[Peer]\nPublicKey = %s\nEndpoint = %s\nAllowedIPs = 0.0.0.0/0\nPersistentKeepalive = 25\n", d.Private, addr, m.DNS, m.ServerPublic, net.JoinHostPort(endpoint.String(), strconv.Itoa(n)))
	if _, e = validateConfigMode(raw, target, "full"); e != nil {
		return "", "", e
	}
	// Stable, content-addressed name: changed endpoint/key generates a new service name.
	sum := sha256.Sum256([]byte(raw))
	name := "RouteX-" + m.Region + "-" + hex.EncodeToString(sum[:4]) + ".conf"
	return name, raw, nil
}
func readManifest(path string) (relayManifest, error) {
	var m relayManifest
	b, e := readBoundedFile(path, 16384)
	if e != nil {
		return m, e
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&m); e != nil {
		return m, errors.New("Invalid invitation JSON")
	}
	var x any
	if dec.Decode(&x) != io.EOF {
		return m, errors.New("Unexpected invitation data")
	}
	return m, nil
}
func saveGenerated(dir, name, raw string) (string, error) {
	path := filepath.Join(dir, name)
	if _, e := configName(path); e != nil {
		return "", e
	}
	// Never overwrite a config already installed or altered by the user.
	if i, e := os.Lstat(path); e == nil {
		if !i.Mode().IsRegular() || i.Size() > 65536 {
			return "", errors.New("Generated configuration path is unsafe")
		}
		b, e := readBoundedFile(path, 65536)
		if e != nil || string(b) != raw {
			return "", errors.New("Generated configuration differs from expected content; inspect local files")
		}
		return path, nil
	} else if !os.IsNotExist(e) {
		return "", e
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return "", e
	}
	_, e = f.WriteString(raw)
	ce := f.Close()
	if e != nil || ce != nil {
		_ = os.Remove(path)
		if e != nil {
			return "", e
		}
		return "", ce
	}
	return path, nil
}
func scanRegional(d deviceIdentity, directories []string, generated string) (regionalCatalog, error) {
	c := regionalCatalog{Relays: []regionalRelay{}, Warnings: []string{}}
	pub, e := devicePublic(d)
	if e != nil {
		return c, e
	}
	c.PublicKey = pub
	if len(directories) > 0 {
		c.Directory = directories[0]
	}
	if len(directories) > 1 {
		c.PackageDirectory = directories[1]
	}
	if e = os.MkdirAll(generated, 0700); e != nil {
		return c, e
	}
	seen := map[string]bool{}
	count := 0
	for _, dir := range directories {
		entries, e := os.ReadDir(dir)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			c.Warnings = append(c.Warnings, "Cannot read invitation folder: "+dir)
			continue
		}
		for _, entry := range entries {
			if !strings.HasSuffix(strings.ToLower(entry.Name()), ".relay.json") {
				continue
			}
			count++
			if count > 64 {
				c.Warnings = append(c.Warnings, "Invitation limit reached (64)")
				break
			}
			m, e := readManifest(filepath.Join(dir, entry.Name()))
			if e != nil {
				c.Warnings = append(c.Warnings, entry.Name()+": "+e.Error())
				continue
			}
			name, raw, e := manifestConfig(m, d)
			if e != nil {
				c.Warnings = append(c.Warnings, entry.Name()+": "+e.Error())
				continue
			}
			if seen[name] {
				continue
			}
			path, e := saveGenerated(generated, name, raw)
			if e != nil {
				c.Warnings = append(c.Warnings, entry.Name()+": "+e.Error())
				continue
			}
			seen[name] = true
			c.Relays = append(c.Relays, regionalRelay{Name: regionLabels[m.Region] + " · " + m.Provider, Region: m.Region, Provider: m.Provider, Endpoint: m.Endpoint, Config: path, Target: m.ProbeTarget, ProbeLabel: m.ProbeLabel, Mode: "full"})
		}
		if count > 64 {
			break
		}
	}
	sort.SliceStable(c.Relays, func(i, j int) bool {
		a, b := c.Relays[i], c.Relays[j]
		if a.Region != b.Region {
			return regionIndex(a.Region) < regionIndex(b.Region)
		}
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		return a.Endpoint < b.Endpoint
	})
	return c, nil
}
func loadRegional() (regionalCatalog, error) {
	d, e := localDevice()
	if e != nil {
		return regionalCatalog{}, e
	}
	p, e := settingsPath()
	if e != nil {
		return regionalCatalog{}, e
	}
	root := filepath.Dir(p)
	dir := filepath.Join(root, "relay-invitations")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return regionalCatalog{}, e
	}
	appDir, e := desktopDir()
	if e != nil {
		return regionalCatalog{}, e
	}
	return scanRegional(d, []string{dir, filepath.Join(appDir, "relays")}, filepath.Join(root, "regional-configs"))
}
