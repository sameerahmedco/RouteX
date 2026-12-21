RouteX dual-path transport - experimental single-client laboratory setup
======================================================================
This is a separate transport for an authorized WireGuard server you control.
It duplicates already encrypted WireGuard UDP datagrams over two client
sockets, applies a per-client HMAC, timestamps and session/sequence validation,
then sends only the first accepted copy to the local WireGuard endpoint.
Responses are duplicated to recently authenticated paths and deduplicated at
the client. It is not a new VPN encryption implementation. It does not provide
public relays, encrypted outer metadata, multi-user support or automatic NAT
configuration. Do not deploy this unaudited prototype to a shared public service.

Requirements: Windows 10/11 x64, two active adapters with different local IPv4
addresses, ideally independent ISPs; a trusted x86-64 Linux relay with an
existing authorized WireGuard peer and correctly configured forwarding/NAT;
matching clocks (within 60 seconds). Server should be running WireGuard BEFORE
the proxy. The proxy binds the client UDP sockets to their assigned adapter via
Windows IP_UNICAST_IF and source IP. The two physical networks must actually
route to the relay's public IPv4; verify separately. DHCP IP/interface changes
may require restarting the helper. An unreachable path at startup may prevent
initial connection. Two adapters on one shared ISP are not independent paths.

1. On the Windows client, in a trusted local folder, generate the wrapper key:
   RouteX-Redundancy.exe -mode keygen -key redundancy.key
   It is 32 random bytes in base64, separate from both WireGuard keys. Protect
   its file permissions; securely copy the same key file to the server. Never
   share the key or include it in public repositories.
2. On Linux, copy the included routex-redundancy-linux-amd64 to a private
   folder along with redundancy.key, chmod 600 the key and chmod 700 the binary.
   Start a single-client relay (choose appropriate ports and firewall rules):
   ./routex-redundancy-linux-amd64 -mode server -key redundancy.key -listen 0.0.0.0:51822 -wireguard 127.0.0.1:51820
   Allow inbound UDP 51822 from authorized source networks at cloud and host
   firewalls, and permit loopback. Do not expose local WireGuard port to the
   Internet solely for this helper; if that port is already in use by other
   authorized peers, preserve their existing rules. Never flush firewalls.
3. Use ipconfig or RouteX Diagnostics to find the two real local IPv4 addresses.
   Start the Windows helper in a terminal, substituting REAL values:
   RouteX-Redundancy.exe -mode client -key redundancy.key -listen 127.0.0.1:51821 -remote RELAY_IP:51822 -path-a ADAPTER_A_IP -path-b ADAPTER_B_IP
   The two Windows addresses must be assigned to different active non-loopback
   interfaces. Do not use an existing VPN interface as a physical path.
4. Create a dedicated RouteX-Redundant.conf based on the split example. Preserve
   your own WireGuard client private key, peer public key and tunnel address.
   Set Peer Endpoint = 127.0.0.1:51821, Interface MTU = 1280, Peer
   PersistentKeepalive = 10, and AllowedIPs to one specific test/game IPv4 /32.
   The target MUST NOT be the relay public IPv4. Use no DNS setting in split
   mode. RouteX's existing split validator accepts the local proxy endpoint.
   The server's normal WireGuard peer AllowedIPs remains the client tunnel /32.
5. Connect only that split tunnel using Route optimizer. Verify WireGuard
   handshake and actual transfer, then compare ICMP probes using the same
   destination. Test loss of one uplink in a lab (not a ranked match). Proxy
   consoles print forwarded, sent copies, duplicates, rejected, and I/O errors
   every 10 seconds. Copy counts are not actual in-game loss rates.
6. Disconnect the WireGuard tunnel BEFORE closing the client proxy (Ctrl+C).
   Then stop the server process. If WireGuard changes its local UDP socket or
   the server restarts, restart both helpers; they track one local peer/session.
   A new client session may need a 30-second idle period before acceptance;
   restarting the server resets the experimental session state.

IMPORTANT LIMITATIONS
- Use standard full-device WireGuard mode for everyday Valorant/CS2 routing.
  Do NOT combine the /0 kill switch with the proxy: WireGuard's firewall may
  block the helper's physical-interface UDP traffic. This package intentionally
  does not install bypass routes, disable the kill switch or modify IPv6.
  The redundancy helper is demonstrated only with split routing; it cannot
  automatically capture changing server IPs. Advanced full-device multipath is
  not implemented or verified. No seamless cross-region handoff is claimed.
- Redundancy can use roughly twice the uplink/downlink data plus extra headers.
  Use independent paths with spare bandwidth. It cannot solve congestion at a
  shared bottleneck or a distant relay. MTU 1280 leaves room for outer headers;
  lower MTU may be needed with some networks. Do not assume a fixed FPS or ping gain.
- The HMAC authenticates wrapper packets; WireGuard is responsible for encryption,
  peer authentication and VPN replay protection. The helper is a single-session
  prototype, not security-audited. Limit exposure to your own clients and do not
  use the same wrapper key with multiple clients or unrelated relay endpoints.
- The local UDP sockets are unauthenticated loopback endpoints and local software
  could disrupt them. There is no guarantee of anti-cheat compatibility.
- The included test uses loopback and a simulated WireGuard socket; actual
  WireGuard, Windows physical interfaces, NAT roaming, sustained throughput and
  gameplay behavior have not been tested. Use a private lab first.
