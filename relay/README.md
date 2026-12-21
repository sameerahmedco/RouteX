Bring your own WireGuard relay
==============================
This is a manual setup guide for an authorized server you own or control.
It is NOT a ready-to-use public relay or a service with provided credentials.

A relay near an efficient peering point may help, but geographic proximity
alone does not guarantee better latency. Compare paths to the SAME game IP.

The steps below describe split routing. See the full-device option at the end
for the recommended Valorant / CS2 configuration.

1. Provision a Linux VPS and install WireGuard using the distribution's
   package manager. Ensure you can administer its firewall securely.
2. Generate a separate private/public WireGuard keypair on each device.
   For Linux, use `umask 077; wg genkey | tee server.key | wg pubkey > server.pub`.
   On Windows, the official WireGuard UI can generate a keypair by creating an
   empty tunnel. Never send private keys to another person or service.
3. Configure the server interface with a private tunnel IP, e.g. 10.77.0.1/24,
   and UDP listen port 51820. Register the client's PUBLIC key as a peer with
   AllowedIPs = 10.77.0.2/32. A server config example is included.
4. Enable IPv4 forwarding and configure the host/cloud firewall for UDP
   51820, authenticated WireGuard peer traffic, and established return traffic.
   Configure NAT/masquerade for packets from the client tunnel IP to the
   selected game IPv4 destination on the server's real outbound interface.
   Restrict permitted forwarding to the intended destination. Do not open
   unrestricted forwarding, disable the firewall, or flush existing rules.
   Firewall setup depends on your distro and existing nftables/iptables/UFW
   rules; have the server administrator integrate the rules safely.
5. Start the server tunnel and verify it is listening. Replace EVERY
   placeholder in RouteX-example.conf with your real values. Set AllowedIPs
   to the SAME specific IPv4 /32 selected in RouteX. The client interface
   Address must also be /32 and different from the game destination.
6. Save the client config in a private local folder. In RouteX, validate
   and connect it. The app invokes the official WireGuard tunnel-service
   command after you approve UAC. Verify the handshake in WireGuard and test
   the actual destination. A service can be running without a handshake.
7. Disconnect via RouteX before changing routes. If RouteX closes unexpectedly,
   verify service status in services.msc or use the official command in an
   Administrator Command Prompt (substitute your exact tunnel name):
     "C:\Program Files\WireGuard\wireguard.exe" /uninstalltunnelservice RouteX-example
   This removes that tunnel service; it does not remove WireGuard itself.

The server and client config examples contain placeholders, not valid keys
or actual server addresses. They are not intended to be imported unchanged.

FULL-DEVICE IPv4 OPTION (recommended for changing game endpoints)
----------------------------------------------------------------
Use RouteX-full-example.conf instead of the single-destination example.
The relay administrator must deliberately allow IPv4 internet forwarding
and NAT for the authenticated client's private tunnel address (10.77.0.2/32
in the example), including access to the chosen IPv4 DNS resolver. Restrict
forwarding to authenticated clients, block access to private infrastructure
unless explicitly needed, and apply appropriate egress restrictions and
bandwidth limits. Do not run an open proxy or allow unrestricted incoming
forwarding. Do not flush or disable existing firewall rules.

Set the client AllowedIPs = 0.0.0.0/0 and a reachable IPv4 DNS address. The
server peer's AllowedIPs must remain the client's 10.77.0.2/32, NOT /0.
The official Windows WireGuard client enforces its /0 kill switch, meaning
IPv6 and other non-tunneled traffic may be blocked. This build does not
support dual-stack IPv6 tunnels. Connect and test before opening the game.
If the tunnel interrupts internet connectivity, disconnect in RouteX or
remove the exact RouteX tunnel service with the command above. A relay can
be slower than your ISP; prefer the path supported by repeated measurements.
