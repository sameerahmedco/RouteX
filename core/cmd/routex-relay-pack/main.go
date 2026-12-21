// Generates a single-device, dedicated Linux WireGuard relay pack. Does not
// provision a cloud VM, contact the network, or modify the host firewall.
package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var regionList = "riyadh jeddah bahrain dubai abu-dhabi doha mumbai singapore frankfurt"
var ifaceRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,15}$`)

func validPublic(s string) bool {
	a, e := netip.ParseAddr(s)
	if e != nil || !a.Is4() || !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4"} {
		if netip.MustParsePrefix(p).Contains(a) {
			return false
		}
	}
	return true
}
func label(s string, n int) bool {
	return len(s) > 0 && len(s) <= n && s == strings.TrimSpace(s) && !strings.ContainsAny(s, "\r\n\t\x00")
}
func run() error {
	region := flag.String("region", "riyadh", "Relay region code")
	provider := flag.String("provider", "", "Trusted hosting provider label")
	ip := flag.String("public-ip", "", "Reserved public IPv4 of the VPS")
	target := flag.String("probe-target", "", "Authorized, ICMP-responsive public IPv4 test destination (not this VPS)")
	probeLabel := flag.String("probe-label", "", "Truthful test destination description")
	client := flag.String("client-public-key", "", "RouteX device PUBLIC key")
	wan := flag.String("wan", "", "Actual Linux outbound interface (e.g. ens3)")
	dns := flag.String("dns", "9.9.9.9", "Reachable IPv4 DNS resolver")
	port := flag.Int("port", 51820, "WireGuard UDP port")
	out := flag.String("out", "routex-relay-pack", "New private output directory")
	flag.Parse()
	if !strings.Contains(" "+regionList+" ", " "+*region+" ") || !label(*provider, 60) || !label(*probeLabel, 100) || !validPublic(*ip) || !validPublic(*target) || *ip == *target || !validPublic(*dns) || !ifaceRE.MatchString(*wan) || *wan == "rxwg0" || *wan == "lo" || *port < 1024 || *port > 65535 {
		return errors.New("Invalid or missing region, provider, public IP, probe, WAN, DNS or port. Use -h.")
	}
	b, e := base64.StdEncoding.DecodeString(*client)
	if e != nil || len(b) != 32 {
		return errors.New("Client public key must be a valid base64 X25519 key")
	}
	peer, e := ecdh.X25519().NewPublicKey(b)
	if e != nil {
		return e
	}
	var seed [32]byte
	if _, e = rand.Read(seed[:]); e != nil {
		return e
	}
	seed[0] &= 248
	seed[31] &= 127
	seed[31] |= 64
	k, e := ecdh.X25519().NewPrivateKey(seed[:])
	if e != nil {
		return e
	}
	if _, e = k.ECDH(peer); e != nil {
		return errors.New("Invalid client public key")
	}
	if e = os.Mkdir(*out, 0700); e != nil {
		return fmt.Errorf("Output must be a new private directory: %w", e)
	}
	priv := base64.StdEncoding.EncodeToString(k.Bytes())
	pub := base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
	conf := fmt.Sprintf("[Interface]\nAddress = 10.77.0.1/24\nPrivateKey = %s\nListenPort = %d\nMTU = 1380\nPostUp = nft -f /etc/wireguard/routex-firewall.nft\nPostDown = nft delete table ip routex_regional\n\n[Peer]\nPublicKey = %s\nAllowedIPs = 10.77.0.2/32\n", priv, *port, *client)
	// A dedicated table, not a firewall flush. Block access to the relay host,
	// metadata, private and reserved destinations. Existing host rules still apply.
	nft := fmt.Sprintf(`table ip routex_regional {
 chain input_guard {
  type filter hook input priority -20; policy accept;
  iifname "rxwg0" drop
 }
 chain forward_guard {
  type filter hook forward priority -20; policy accept;
  iifname "rxwg0" ip saddr != 10.77.0.2 drop
  iifname "rxwg0" ip daddr { 0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.0.0.0/24, 192.0.2.0/24, 192.168.0.0/16, 198.18.0.0/15, 198.51.100.0/24, 203.0.113.0/24, 224.0.0.0/4, 240.0.0.0/4 } drop
  iifname "rxwg0" oifname "%s" ct state { new, established, related } accept
  iifname "rxwg0" drop
  oifname "rxwg0" ip daddr 10.77.0.2 ct state { established, related } accept
  oifname "rxwg0" drop
 }
 chain nat_out {
  type nat hook postrouting priority srcnat; policy accept;
  ip saddr 10.77.0.2 oifname "%s" masquerade
 }
}
`, *wan, *wan)
	manifest := map[string]any{"version": 1, "region": *region, "provider": *provider, "client_public_key": *client, "server_public_key": pub, "endpoint": fmt.Sprintf("%s:%d", *ip, *port), "client_address": "10.77.0.2/32", "dns": *dns, "probe_target": *target, "probe_label": *probeLabel}
	data, e := json.MarshalIndent(manifest, "", "  ")
	if e != nil {
		return e
	}
	for name, content := range map[string][]byte{"rxwg0.conf": []byte(conf), "routex-firewall.nft": []byte(nft), *region + ".relay.json": data} {
		if e = os.WriteFile(filepath.Join(*out, name), content, 0600); e != nil {
			return e
		}
	}
	fmt.Println("Generated private server configuration, scoped nftables rules and device-specific public invitation in", *out)
	fmt.Println("Transfer ONLY the .relay.json invitation to the Windows client; keep rxwg0.conf private. Follow the Regional Setup section of manual/REFERENCE.md to deploy on a dedicated VPS.")
	return nil
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
