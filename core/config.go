package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var tunnelName = regexp.MustCompile(`(?i)^RouteX-[A-Za-z0-9_-]{1,24}$`)

func configName(path string) (string, error) {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || !strings.EqualFold(filepath.Ext(path), ".conf") {
		return "", errors.New("Use a local absolute path to a .conf file, not a network share")
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if !tunnelName.MatchString(name) {
		return "", errors.New("Name the configuration RouteX-<name>.conf (letters, numbers, _ or -)")
	}
	return name, nil
}
func keyOK(v string) bool {
	b, e := base64.StdEncoding.DecodeString(v)
	return e == nil && len(b) == 32
}
func validateConfig(raw string, target netip.Addr) (string, error) {
	return validateConfigMode(raw, target, "split")
}
func validateConfigMode(raw string, target netip.Addr, mode string) (string, error) {
	if mode != "split" && mode != "full" {
		return "", errors.New("Select split or full-device routing explicitly")
	}

	section := ""
	seen := map[string]bool{}
	vals := map[string]string{}
	sections := map[string]bool{}
	for _, l := range strings.Split(strings.TrimPrefix(raw, "\ufeff"), "\n") {
		l = strings.TrimSpace(strings.SplitN(l, "#", 2)[0])
		if l == "" {
			continue
		}
		if l == "[Interface]" || l == "[Peer]" {
			section = strings.Trim(l, "[]")
			if sections[section] {
				return "", errors.New("Only one Interface and one Peer are supported")
			}
			sections[section] = true
			continue
		}
		p := strings.SplitN(l, "=", 2)
		if section == "" || len(p) != 2 {
			return "", errors.New("Invalid WireGuard configuration")
		}
		k := section + "." + strings.TrimSpace(p[0])
		v := strings.TrimSpace(p[1])
		if seen[k] || v == "" {
			return "", fmt.Errorf("Duplicate or empty setting: %s", k)
		}
		seen[k] = true
		vals[k] = v
		switch k {
		case "Interface.PrivateKey", "Peer.PublicKey", "Peer.PresharedKey":
			if !keyOK(v) {
				return "", fmt.Errorf("Invalid key: %s", k)
			}
		case "Interface.Address":
			addresses := strings.Split(v, ",")
			if len(addresses) > 2 || (mode == "split" && len(addresses) != 1) {
				return "", errors.New("Use one IPv4 /32 and optionally one IPv6 /128 for full mode")
			}
			has4, has6 := false, false
			for _, a := range addresses {
				p, e := netip.ParsePrefix(strings.TrimSpace(a))
				if e != nil || !p.Addr().IsGlobalUnicast() || p.Addr().Is4In6() || p.Addr() == target {
					return "", errors.New("Invalid tunnel address")
				}
				if p.Addr().Is4() && p.Bits() == 32 && !has4 {
					has4 = true
				} else if mode == "full" && p.Addr().Is6() && p.Bits() == 128 && !has6 {
					has6 = true
				} else {
					return "", errors.New("Use one IPv4 /32 and optionally one IPv6 /128 for full mode")
				}
			}
			if !has4 {
				return "", errors.New("IPv4 tunnel address required")
			}
		case "Interface.MTU":
			n, e := strconv.Atoi(v)
			if e != nil || n < 576 || n > 1500 {
				return "", errors.New("MTU must be 576-1500")
			}
		case "Interface.DNS":
			if mode != "full" {
				return "", errors.New("DNS is supported only in full-device mode")
			}
			servers := strings.Split(v, ",")
			if len(servers) > 3 {
				return "", errors.New("Use at most three IP DNS servers")
			}
			for _, server := range servers {
				a, e := netip.ParseAddr(strings.TrimSpace(server))
				if e != nil || !a.IsGlobalUnicast() || a.Is4In6() || a.Zone() != "" {
					return "", errors.New("DNS must contain unicast IP addresses")
				}
			}
		case "Peer.AllowedIPs":
			if mode == "full" {
				routes := strings.Split(v, ",")
				has4, has6 := false, false
				for _, route := range routes {
					switch strings.TrimSpace(route) {
					case "0.0.0.0/0":
						if has4 {
							return "", errors.New("Duplicate default route")
						}
						has4 = true
					case "::/0":
						if has6 {
							return "", errors.New("Duplicate default route")
						}
						has6 = true
					default:
						return "", errors.New("Only IPv4 and optional IPv6 default routes are allowed")
					}
				}
				if !has4 {
					return "", errors.New("Full mode requires the IPv4 default route")
				}
			} else {
				p, e := netip.ParsePrefix(v)
				if e != nil || p.Bits() != 32 || p.Addr() != target {
					return "", errors.New("Split mode requires exactly the selected IPv4 address with /32")
				}
			}
		case "Peer.Endpoint":
			h, p, e := net.SplitHostPort(v)
			n, ne := strconv.Atoi(p)
			if e != nil || ne != nil || n < 1 || n > 65535 || h == "" || strings.ContainsAny(h, " /\\?#\t\r\n") {
				return "", errors.New("Invalid relay endpoint")
			}
			if a, e := netip.ParseAddr(h); e == nil && a == target {
				return "", errors.New("Relay endpoint must differ from game destination")
			}
		case "Peer.PersistentKeepalive":
			n, e := strconv.Atoi(v)
			if e != nil || n < 0 || n > 65535 {
				return "", errors.New("Invalid keepalive interval")
			}
		default:
			return "", fmt.Errorf("Unsupported setting: %s. Scripts and unrecognized settings are disabled.", k)
		}
	}
	for _, k := range []string{"Interface.PrivateKey", "Interface.Address", "Peer.PublicKey", "Peer.Endpoint", "Peer.AllowedIPs"} {
		if !seen[k] {
			return "", fmt.Errorf("Missing %s", k)
		}
	}
	if mode == "full" && !seen["Interface.DNS"] {
		return "", errors.New("Full-device mode requires explicit DNS reachable through the relay")
	}
	if mode == "full" && !strings.Contains(vals["Peer.AllowedIPs"], "::/0") {
		if strings.Contains(vals["Interface.Address"], ":") || strings.Contains(vals["Interface.DNS"], ":") {
			return "", errors.New("IPv6 address or DNS requires an IPv6 default route")
		}
	}
	return vals["Peer.Endpoint"], nil
}
