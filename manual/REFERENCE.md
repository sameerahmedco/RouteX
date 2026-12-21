# RouteX reference library

Current packaging: download one RouteX.exe; no adjacent engine, setup, artwork or text files. The guides below preserve previous development documentation for all retained features. Older references to individual text files or multi-file installers are historical; use the corresponding sections here and the current Getting Started page instead.

## Advanced Pc Care

```text
DIRECT OPTIMIZE UPDATE: See DIRECT-OPTIMIZE.txt for the latest direct
controls, including supported startup entries, visual effects and AC CPU
maximum performance. Older descriptions below are historical.

ROUTEX | ADVANCED PC CARE
This release extends the native C++ desktop application and private-pipe Go engine. No browser or WebView renders the interface.

QUICK START
PC Care > Optimization presets: choose Light (visual settings), Balanced (plus minimum AC CPU performance), or Maximum (plus AC core parking, boost and energy preference). New presets track their own changes. Switching to a lower profile restores only settings owned by the earlier preset that are outside the new profile. Individually enabled and legacy changes are preserved; use Managed only or Restore boosts to review them. If a downgrade cannot be restored, no additional settings are applied. They do not guarantee FPS or CPU speed improvements. Maximum can increase heat and electricity consumption. Select Boosts to filter or search by category, read Details, and apply/restore supported settings individually. The count is the number of confirmed RouteX-managed changes, not a performance percentage.
PC Care > Clean storage: select Scan all categories for a read-only review, or select a category and Scan. Review counts, then confirm Clean individually. The all-category scan excludes DNS flush and guided Windows tools; partial failures remain visible and no files are deleted. Close browser/Discord processes completely before cache cleanup. Clear DNS is an explicit separate action. Cache deletion and recent shortcut deletion are permanent; caches will rebuild, which may temporarily slow apps. Never force-delete locked files. Browser cache paths are restricted to known disk/code/GPU cache directories (Chrome, Edge, Brave, Firefox). No cookies, passwords, browsing history, personal documents or Discord messages are targeted. The old basic temporary-file tool remains available.

IMPLEMENTATION COVERAGE
50 advanced entries: 19 direct reversible settings; 26 guided controls; 5 not recommended/disabled. 9 cleanup categories: 7 directly executable actions (including DNS flush), 2 guided Windows-managed cleanup categories. The catalog covers the visible screenshot topics, with safe alternatives for risky or unsupported ones. It does not implement all 48 boosts advertised by the other product; not all of those were visible in screenshots.
Direct: installed High/Ultimate power plans, AC core parking, processor boost, energy preference, PCIe link state, USB selective suspend, minimum processor performance, mouse acceleration, client animations, minimize/maximize animations, menu animations, tooltip animations, transparency preference, window snap, temporary pauses of Windows Search, Print Spooler, Fax and SysMain. Windows may reject unavailable settings. Service changes may require running RouteX as administrator; these do not alter startup types. They are not in automatic presets. Save work and finish printing before applying. Do not elevate RouteX unnecessarily. No driver modifications, no process injection, no global timer override, no disabling Windows Update, security, compatibility assistance or crash reporting. NVIDIA/AMD/HAGS and other vendor-dependent settings use guides. A setting's stored value is not proof of hardware performance gains.
Cleanup: temp (older than 7 days), known browser caches, thumbnail/icon databases, Recent .lnk shortcuts, Discord cache, known GPU shader caches (older than 24 hours), DNS flush. Windows logs/font cache remain guided; event logs and system font files are not deleted. Scans are bounded, may return partial results, and skip reparse points, locked files and new files. Clean rescans the selected category under the same restrictions. Do not interpret skipped files as removed. Cleanup history stored locally; no telemetry.

RECOVERY
Use Restore boosts on Advanced optimization or Settings. Original values are journaled to %APPDATA%\RouteX\tuning.json BEFORE writes. RouteX restores values only if they still match its applied value. External settings changes are preserved. Power settings refer to the original scheme even if the active scheme later changes. Normal exit attempts restoration and blocks on recovery errors. Forced shutdown may leave settings applied. Reopen RouteX and restore; retain the journal. System Restore opens Windows System Protection to let you create/manage a restore point; it does not silently create one. This is NOT a replacement for backups. Never delete recovery files to hide errors.

RELEASE STATUS
Windows x64 executables compiled. Linux logic, local tests and simulated Win32 UI checks passed. Actual Windows settings, permission checks, services, cache cleanup, native rendering and performance gains must be verified on a real Windows PC. Unsigned beta; no stable-release certification. Existing Smart Optimize, authorized VPNs, proxies, DNS benchmarking, network tools, FPS monitoring and RAM tools retained. No hosted VPN/relay servers bundled.
```

## App Bandwidth

```text
ROUTEX | APP BANDWIDTH
Home > Live traffic > App connections > Measure TCP > Start TCP sample.
Choose one process with established TCP sockets. Keep its download/upload or
website active for the approximately three-second measurement. Received and
sent rates are TCP payload octets per second converted to Mbps. Retransmitted
payload and LAN traffic may count. No extra traffic is generated by this tool.

The tool reads Windows GetExtendedTcpTable owner-module entries and the TCP
extended statistics APIs GetPerTcpConnectionEStats / GetPerTcp6ConnectionEStats.
It measures a maximum of 64 initial established IPv4/IPv6 connections with
nonzero bind timestamps and comparable byte counters at both ends of the sample.
It does not capture packets or store destinations, credentials or sample history.
Only the selected PID is measured, not other processes with the same app name.
UDP, QUIC, new connections, closed connections, reset counters and unverified
identities are excluded. A partial sample is not a total for the app. A true
zero indicates no counted data on measured connections, not no network activity.
Use the Windows Resource Monitor shortcut for broader Windows diagnostics.

PERMISSIONS AND RECOVERY
Windows may require administrator permission to read/enable extended statistics.
If denied, the app reports an error. Restore managed settings and exit normally
before relaunching as administrator, if you choose to do so. Ordinary monitoring
can remain non-elevated. RouteX enables collection only for the selected sample
where not already enabled, and attempts to restore flags for the same connection
identity at completion, including failure. Another collector may race with this
change; avoid running concurrent EStats monitoring utilities. A closing socket
may no longer be identifiable, and a failed restore or forced engine termination
can leave collection active until that socket closes. Close the sampled app's
connections normally if you see a restore warning. No persistent network policy
or adapter setting is changed. This is a short diagnostic sample, not an
always-on per-app meter, network throttle or full packet capture.

Native Windows x64 execution, administrator access and rate accuracy must still
be verified using the checklist. This package does not provide hosted relays,
proxies, a VPN kill switch, or automatic software updates.
```

## App Connections

```text
ROUTEX | APP CONNECTIONS
Home > Live traffic > App connections

This tool takes read-only snapshots of Windows IPv4 and IPv6 TCP/UDP
owner-PID tables using documented IP Helper APIs. It does not send packets,
intercept connections, open ports, terminate processes or change any settings.

TCP OPEN = established TCP entries; LISTENING = listening TCP sockets;
OTHER TCP = all other TCP states; UDP BOUND = local UDP endpoints, not
necessarily active traffic. Results include local/loopback connections.
These numbers do not identify which process uses the most bandwidth and are
not a security assessment. Process IDs may be reused and snapshots are not
atomic; a process name may be missing or may change between readings.

Click Refresh connections for a new snapshot. Auto refresh is opt-in and
runs about every five seconds only while this page is visible. Leaving the
page turns it off. Minimize/hide suspends refresh, not the independent live
physical-adapter monitor. Incomplete table results show a warning and the
number of successfully read tables. A failed scan clears the previous rows
and stops automatic scanning. The most recent rows are held in memory only;
no addresses, ports or process connection history are written to disk.
The top 120 owners, ranked by established TCP then UDP and listening counts,
are displayed in pages of eight. Zero PID means ownership is unavailable.

If scanning fails, refresh or reopen RouteX, and inspect Error details.
No administrator elevation is requested by the scan. Windows runtime and
permissions must be verified on your PC; Linux tests use synthetic tables.
No hosted VPNs, proxies or independent kill switch are included.

UPDATE: Select Measure TCP to open the optional new bandwidth sample page.
See APP-BANDWIDTH.txt for limitations and recovery. The connection list itself
remains read-only and never enables TCP statistics.
```

## Bandwidth Control

```text
ROUTEX | UPLOAD LIMITS
Internet > Bandwidth limits. Select Cloud sync, Game launchers or Web browsers.
Refresh policies reads current Windows QoS configuration. The group cards show
how many recognized executable policies exist, a matching rate or mixed rates,
and any same-name policy conflict. This is policy status, not observed speed.

Choose a whole number from 1 to 100 Mbps PER EXECUTABLE. Apply only after
reviewing the group and confirming. Each group may contain multiple executables;
this is not a shared group cap. Uploads only; not downloads, other computers,
or router settings. Browser uploads and file synchronization may slow down.
The optional Smart Optimize cloud-sync setting retains its explicit 5 Mbps/app
cap and now verifies the full group readback. No new caps are applied by default.

Use suggested rate fills the input without applying it. A completed upload
speed test in the past 15 minutes in this session is required. The suggestion
is floor(upload Mbps / (2 * number of group executables)), within 1-100 Mbps;
when below 1 Mbps no suggestion is offered. This heuristic budgets roughly half
of the tested upload capacity for that one group. It is not a guaranteed speed
or congestion improvement. Other groups/devices, changing network conditions,
LAN traffic, existing policies and limited HTTPS test accuracy affect results.
Run a fresh test after changing network or VPN. Suggested rate is cleared on
recognized RouteX route changes. Actual adapter changes may not be detected.

Release selected group removes only recognized policies for that group. Clear
all RouteX limits covers the eight supported executable names. Name, WMI owner,
application match and rate are checked before changing a policy; conflicts stop
changes. This is a naming/shape check, not cryptographic ownership proof. Do not
use these names for other administrators' policies. Never remove arbitrary
external policies to fix a conflict. Changes use Windows ActiveStore, which may
outlive RouteX until the PC restarts. Remove limits before exiting/updating if
no longer wanted. A failed command attempts to roll back recognized rates changed
in the current operation; interruption, external changes or failed rollback can
leave partial policies. Refresh status before retrying and contact your Windows
administrator if needed. These are optional local controls, not packet shaping
or guaranteed low latency. Windows QoS module and elevation may be required.

The C++ interface and Go logic are tested on Linux with Windows cross builds.
Actual Windows QoS cmdlet behavior, native rendering, upload rate enforcement,
and recovery need real Windows validation. No independent VPN kill switch or
hosted VPN/proxy servers are included.
```

## Changelog

```text
WORKLOAD PROFILES UPDATE
- Local executable-only saved pairs; load/forget with explicit boost confirmation and current process identity.
- Periodic visible performance-lab refresh; session-only recovery when hidden.
- Per-adapter reported RX/TX link speeds and error/discard counter deltas.
- Suspend automatic PC and Home ping polls during FPS capture; passive traffic and recovery continue.
- Reject upload-cap advice when recovery tail is unstable.
- Refined native controls and GitHub landing page.

ADAPTIVE PERFORMANCE UPDATE
- Linked CPU priority session and verified recovery; hardware guidance; same-game FPS CSV; reduced idle polling; unstable-idle upload skip.

STABILITY UPDATE - December 20, 2026
- Diagnostic-first Smart Optimize: separate Diagnose, Optimize and VPN presets.
- Route selection bounds latency/jitter regressions even with fewer missed pings.
- Reconnect verification compares against the original route as well.
- Detect short upload latency spikes without applying a cap from inconclusive data.
- P99 and >50 ms slow-frame share; both comparison samples require 100 frames.
- Auto-clear confirmed exited process priority records; retain ambiguous recovery.
- Sustained CPU/GPU load hints, revised native dashboard and GitHub site.

PERFORMANCE PLUS - December 20, 2026
- Independent, verified background CPU priority relief with recovery.
- Restore both priorities on normal exit or UI pipe closure.
- Session FPS baseline and 10-second capture start interval.
- Reject invalid route RTTs; conservative relay selection and reconnect latency guard.
- Loaded P95 latency surfaced in the performance lab.
- Refined native dashboard, source packaging, CI and GitHub Pages.

PERFORMANCE & NETWORK BOOST
- Added native Focus Boost and process-specific priority restoration.
- Added bounded before/during/after upload latency test and conditional QoS.
- Smart Optimize uses measured upload limits; Maximum AC profile updated.
- Added two direct visual fade preferences.

DIRECT OPTIMIZE EDITION
- Added Quick Optimize, Quick Clean and one-step DNS test/apply.
- Added direct AC maximum CPU performance, four visual effects and five
  current-user startup controls with saved originals and conflict checks.
- Default catalog shows actionable controls; manual items are informational.
- Existing native interface and monitoring preserved.

NETWORK HISTORY EDITION
- Optional 96-slot rolling local latency history, default off; enable, pause,
  refresh and confirmed clear controls. No extra network probes.
- Distinguishes no replies, unavailable measurements and missing time slots.
- Advisory repeated latency increases during active traffic, quiet baseline,
  stale/adapter/path reset handling; no automatic throttle or route change.
- Home, Internet and Live connection history shortcuts; storage warnings.
- New isolated installer edition and corrected edition-specific Start menu name.

BANDWIDTH CONTROL EDITION
- Grouped upload limits for cloud sync, launchers and browsers.
- Suggested per-executable cap from a recent completed upload test; opt-in only.
- Single-group release, structured status, conflict detection, readback and attempted rollback.
- Prevent QoS changes during route/speed/TCP measurements; improved sample shutdown state.
- Native UI and installer edition updated; no new hosted servers or kill switch.

APP BANDWIDTH EDITION
- Opt-in three-second TCP receive/send samples for a selected process.
- Windows TCP extended statistics, IPv4/IPv6, bind-timestamp identity matching.
- Up to 64 existing established connections per sample, comparable counters only.
- Clear coverage, unavailable, partial-result, and restore-warning states.
- Windows Resource Monitor shortcut, no active test traffic or persistent results.
- Original TCP collection flags preserved where possible; no UDP/QUIC rates.
- New isolated installer edition; no independent VPN kill switch.

APP CONNECTIONS EDITION
- Native read-only IPv4/IPv6 TCP and UDP owner-PID snapshots.
- Process names, established/listening/other TCP and UDP bound counts.
- Manual scan, optional visible-only refresh, pagination and partial errors.
- Reduced hidden-window power and untracked VPN polling; live traffic retained.
- New isolated installer edition. No independent VPN kill switch or per-app byte counters.

PROXY SESSION EDITION
- Session-only authenticated HTTP Basic and SOCKS5 connections for compatible Windows apps.
- Loopback-only bridge, HTTPS preflight, bounded concurrent requests and no direct fallback inside bridge.
- Credentials excluded from RouteX recovery journal; masked password input.
- Disconnect and restore controls, interrupted-session status and parent-exit recovery attempt.
- New isolated installer edition. No independent VPN kill switch.

ENCRYPTED DNS EDITION
- Optional verified Windows DoH flags for supported existing IPv4 DNS server entries.
- Primary and secondary TLS endpoint preflight; post-change resolver check.
- Journaled restoration, rollback, conflict detection and separate recovery controls.
- Recovery guards for DNS/VPN changes, exit and installation.
- No new hosted relays, kill switch or authenticated proxy activation.

SCHEDULED REVIEW EDITION
- Opt-in daily/weekly read-only PC review, persisted schedule and latest result.
- Manual review, memory/storage warnings, temporary-file scan report.
- Fixed encrypted DNS result controls colliding with widget/adapter controls.
- New isolated setup edition.

DESKTOP WIDGET EDITION
- Optional native always-on-top speed widget, accessible from Home, Live traffic and tray.
- Independent minimized/hidden main window behavior, move/open/close actions.
- Per-adapter Wi-Fi/Ethernet rates using existing physical counters; paginated view.
- Kbps/Mbps/Gbps display, missing-rate and VPN warning states.
- Reusable widget paint buffer and reduced hidden-window resource/latency polling.
- New isolated installer edition; all existing backend tools retained.

PRIVACY CONNECTIVITY EDITION
- Native Connection privacy page, encrypted DNS tests (Cloudflare, Google, Quad9).
- Saved VPN configuration eligibility inspection; no firewall certification.
- Default safe recovery avoids automatically stopping a running VPN service.
- Session-only public IPv4/IPv6 reference comparison, clear and failure states.
- 134 Go tests/subtests and 5504 native UI logic assertions.
- No independent always-on kill switch or system-wide encrypted DNS changes.

CONNECTION RECOVERY EDITION
- Retain the VPN journal when the service is missing.
- Reconnect the same saved configuration without discarding the journal.
- VPN attention state on Home, Internet, VPN and tray.
- Optional hash-checked per-user setup and conservative removal.
- 114 backend/setup tests and subtests, 5224 UI logic assertions.
- No kill switch; no hosted relays or native Windows runtime verification.

CONNECTIVITY DASHBOARD
- Home internet speed estimates, live ping and jitter, separate failure states.
- Explicit limited HTTPS speed test with cancel and partial results.
- Optional measured IPv4 DNS configuration with DHCP recovery and VPN guard.
- Three optional Xbox service controls, excluded from presets.
- Existing native navigation, connectivity and PC Care preserved.

PC CARE PLUS
- Preset ownership and downgrade recovery; legacy/manual settings preserved.
- Three more reversible Windows visual controls; managed-only filter and availability counts.
- Scan all six file cleanup categories without deleting files; report each failure independently.
- Bound temporary-folder reads and recheck directory identity before removing files.
- Matching native client and engine edition checks.

SMART OPTIMIZE & VPN UPDATE
- Added selectable Smart Optimize workflow with live progress and detailed individual results.
- Added Recommended and VPN-only presets, including explicit preference for a tested VPN.
- Tested alternate paths with both ICMP and HTTPS before selecting and rechecking a winner.
- Added DNS recommendations, verified HTTPS checks, optional reversible power mode, storage review and opt-in cloud-sync upload caps.
- Added explicit public IPv4/IPv6 checks using ipify HTTPS, with partial-failure reporting.
- Added exclusive optimization gate, status polling, cancellation and Settings upload-limit clearing.
- Existing native interface, all previous manual tools and Free/All scope retained.
- No hosted VPN/proxy servers, automatic DNS adapter changes or kill switch added.

ROUTEX | LIVE MONITOR & DESKTOP EXPERIENCE UPDATE

- Richer native Overview, PC Care and Internet dashboards; four main pages retained.
- CPU/GPU/RAM live trend charts, resource monitor and hardware/drive details.
- Quick PC review starts read-only app, storage, resource and power checks.
- Connection monitor: 60 recent ICMP samples, average, latest, jitter and no-reply.
- No-reply is distinct from tool failure or contention. Stops on page exit/minimize.
- Free/All scope switch on main VPN page, with only configured alternatives.
- Contextual access to DNS, comparison, proxies and bandwidth tools.
- Keyboard activation checks current enabled hit regions. Task Manager resolves
  through the Windows system directory rather than the current directory.
- Session-only bounded histories; no browser-based renderer or new hosted relays.

ROUTEX | SIMPLIFIED EXPERIENCE UPDATE

- Four main destinations: Home, PC Care, Internet and Settings.
- New native overview and task-centered cards, explicit parent navigation.
- Simplified VPN, storage, memory and browsing screens; optional advanced
  screens retain diagnostics, route modes, profiles, bandwidth, and FPS tools.
- First-time guidance for trusted free VPN configuration; no fake servers.
- More explicit scan states and saved proxy selection before application.
- Readings and errors remain separate from optimization claims.
- Native UI logic test harness included in native/tests/check_ui.py.

FIRST-TIME EXPERIENCE UPDATE

- Replaced PowerShell RAM app scan with native Win32 window enumeration.

- Redesigned Overview, Memory, VPN, free provider setup and external comparison.

- Free routing default; configured-only regional selection; WireGuard detection.

- Clearer command errors, read-only direct testing, improved recovery.

ROUTEX | RELIABILITY & EFFICIENCY UPDATE

New:
- Native Diagnostics > Tool health check: 16 individual read-only checks,
  selectable outcomes, local text report and Last error detail dialog.
- Engine protocol verification on launch, explicit failure if matching core
  is missing or does not answer, and stable error categories with recovery tips.

Efficiency:
- Native Windows process enumeration replaces repeated tasklist subprocesses.
- Hardware identification runs off the metrics request; GPU sampling every
  30 seconds rather than 20. Less frequent idle power, route and metric polling.
- Reuse the native GDI back buffer and fonts rather than recreating them every
  paint; avoid duplicate catalog, route, profiles, app and diagnostics requests.
- Eight bounded engine worker slots; cancellation has a reserved path and busy
  requests receive an explicit response rather than queuing indefinitely.

Reliability fixes:
- Restrict tunnel disconnect to the exact configuration recorded by RouteX.
- Current-path-only routing tests no longer require game detection or WARP status.
- Preserve individual relay and DNS failure reasons, incomplete results and
  cleanup skip counts; show failed final-route verification and actual QoS errors.
- Guard proxy setting changes during route or Connection Lab benchmarks.
- Report unavailable system/proxy/tunnel data without displaying stale success.
- Bound saved JSON reads/writes and report corrupt filenames without overwriting
  saved data; check local WireGuard configuration paths and reparse points.
- When ICMP is blocked but verified HTTPS works, a full-tunnel watchdog keeps
  the current connection rather than switching solely on missing ICMP replies.
- Pending tasks and recovery conditions are surfaced on exit.

See VALIDATION.txt for tests actually run, and WINDOWS-TESTING.txt for the
native Windows operations that remain to be checked on the target PC.

PREVIOUS UPDATE
ROUTEX | PERFORMANCE & CONNECTIVITY
Connection Lab update

New:
- Native Connection Lab page, accessible from Overview, Browsing, and Proxies.
- Website hostname entry and three verified HTTPS header-timing samples per
  current-network and saved proxy path, with bounded timeouts and no redirects.
- Reliability-first ranking, median and worst time, visible failures, and
  per-row error details. No automatic proxy application.
- Local history of the last eight explicitly requested comparisons; review,
  clear, or export CSV to the user's RouteX Reports folder.
- Live system-drive usage, available space, and low-space warnings.

Improved:
- Read-only DNS and HTTPS tests no longer hold the proxy settings mutex.
- RouteX-managed routing changes are serialized with the website comparison;
  watchdog polling is deferred in the UI during comparisons.
- Saved proxy selection is correctly recalculated after list changes.
- Windows settings descriptions use general PC terminology.
- Existing native interface, logo/icon, VPN Free/All modes, proxy restoration,
  bandwidth controls, cleanup, and optional gaming features retained.

Known limitations:
- Requires Windows x64; native UI/runtime has not been executed in this build
  environment. No browser or embedded web renderer is used.
- VPNs/proxies need trusted authorized configurations. No servers included.
- SOCKS5 is still diagnostic-only in RouteX; system proxy activation is HTTP.
- Comparison is not an internet speed test or guaranteed improvement.

ADVANCED PC CARE UPDATE
- New searchable 47-entry optimization catalog, categorized Boosts and Light/Balanced/Maximum presets.
- 16 reversible Windows tuning actions, 26 guides, 5 deliberately unsupported/not recommended controls.
- Recovery journal, verification, conflict handling, normal exit restoration and System Protection shortcut.
- 9 cleanup categories with scan/confirm, per-category results and local history. 7 direct actions, 2 guided categories.
- Existing native UI, networking and Smart Optimize retained.

LIVE TRAFFIC UPDATE
- Native 1 Hz physical-interface traffic sampler with 64-bit counters,
  bounded history, peak rates, session totals, adaptive units, pause/reset.
- Continues on other pages, while minimized, and while hidden in the tray.
- Windows notification area icon with rate tooltip and open/pause/exit menu.
- Home keeps measured speed-test estimates separate from live activity.
- One-time authenticated HTTP Basic and SOCKS5 proxy diagnostics, no saved
  credentials or system-wide authenticated proxy activation.
- Opt-in same-tunnel reconnect, no silent provider/direct fallback in UI.
  Not a kill switch; direct traffic remains possible during recovery.
- Existing native dashboard, PC Care, VPN/routing and other tools retained.
```

## Connection Recovery

```text
ROUTEX | CONNECTION RECOVERY (retained in Desktop Widget)
Windows 10/11 x64 - unsigned beta

VPN recovery
- RouteX preserves the ownership record if its WireGuard tunnel service is
  stopped or missing. Only explicit disconnect/benchmark cleanup clears it.
- Home, Internet and VPN display an attention state when a saved service is
  not confirmed running. The tray tooltip carries the warning alongside live
  traffic; Windows may also show a one-time notification on a state change.
- VPN > Reconnect saved VPN retries the original configuration. If a service
  is missing, it installs it; otherwise it stops and reinstalls that service.
  It validates the saved file, endpoint, mode, WARP conflict and game state
  before touching the service. Configuration edits or elevation failures may
  require manual recovery. The journal remains intact across failed retries.
- VPN > Use normal connection explicitly clears a missing/stopped tunnel's
  recovery record after confirmation. Restore any other managed settings too.
- Optional auto reconnect uses the same recovery action after repeated failed
  checks, including missing services. Safe recovery is on by default and
  pauses rather than stops a running service. See PRIVACY-CONNECTIVITY.txt.
  Turn auto reconnect off before stopping
  the service externally. Service state is polled, not instantaneous.
- A running service is not proof of a working encrypted path. Check actual
  connectivity and the public IP; split tunnels do not cover all traffic.
  RouteX does NOT implement an independent always-on kill switch. Traffic can use your ISP
  during a failure or reconnect. Do not rely on it for mandatory VPN privacy.

Optional installation
1. Restore all managed settings in the current app, clear upload limits,
   disconnect VPN, exit normally. Extract the ENTIRE new ZIP to a local folder.
2. Launch RouteX-Setup.exe and choose 1. This copies the checked runtime payload
   to %LOCALAPPDATA%\Programs\RouteX\desktop-widget, without overwriting
   an earlier edition. The source code stays in the extracted ZIP folder.
3. Open RouteX Desktop Widget from Start, or the installed RouteX.exe.
   If shortcut creation fails the setup reports the actual installation path.
   The executable remains usable directly from the extracted folder instead.
4. Keep the extracted setup bundle for removal. Restore all managed settings
   and exit RouteX, run the SAME RouteX-Setup.exe and choose 2, then type REMOVE.
   The helper removes only its matching, unchanged payload. Modified files,
   custom relay invitations, or recovery records block automated removal.
   Preserve your files manually before retrying. Shared AppData profiles and
   recovery data are never deleted by setup. Older editions are untouched.

This is an optional per-user console setup helper, not an MSI or a signed
installer. It creates a version-specific Start menu link; it does not register
in Apps & Features, create scheduled tasks, install drivers, or auto-update.
No administrator approval is needed for copying files. VPN operations still
require the official WireGuard client and an authorized configuration. Setup
hashes check payload consistency, not publisher authenticity.

Validation: Linux unit tests and Windows cross-compilation, plus native UI
logic using Win32 stubs. Actual Windows service restart, notifications,
shortcut creation, and install/remove execution require Windows verification.
```

## Connectivity Dashboard

```text
ROUTEX | CONNECTIVITY DASHBOARD

Home shows CPU, GPU and memory alongside live download/upload activity,
ping and jitter. Live traffic is now independent of the ping sampling
policy described below. See LIVE-TRAFFIC.txt for continuous passive
monitoring and the latest speed-test display.
Ping uses a small ICMP request to 1.1.1.1 approximately every eight seconds while
Home is visible and no conflicting tool is active. Jitter is the mean absolute
difference of up to eight adjacent successful samples. Missing or old values are
not shown as zero. Sampling pauses when minimized or on another page. ICMP
may be blocked, even when browsing works; it does not measure game packet loss.

Run speed test is on demand, with a confirmation and cancellation control.
Cloudflare's speed test endpoints are used over verified HTTPS, without an HTTP
proxy or redirect. A 10 MB download and 2 MB upload of random test data estimate
single-request end-to-end throughput, including setup overhead. No personal
files are sent. A successful reading is shown only for a completed transfer.
The speed service receives your current network address and test requests. It
may rate-limit, reject or require authorization. A successful local test is not
proof that Cloudflare will accept requests from your location. The results are
not an ISP line-rate certification or a full multi-stream speed test. Results
are held in the current application session and labelled with their test time.
Cloudflare WARP is not required or activated by this test.

Internet > DNS comparison: run the read-only comparison first. Apply faster
DNS is a separate, confirmed action that reruns the comparison. It uses a
public resolver only when all three lookups succeed and the measured benefit
is clear (at least 5 ms and 20% over a successful system baseline, or the
system baseline fails). This is IPv4 only, administrator-only, on a single
physical default adapter already using automatic DNS from DHCP. It refuses
static, ambiguous or unsupported configurations and domain-managed PCs.
Disconnect all VPNs before using it; do not use on managed work networks.
The original automatic setting and adapter identity are journaled before
mutation. Restore automatic DNS from the DNS page or Settings. RouteX guards
its own VPN switching while a DNS recovery record exists. The application
attempts to restore DNS on normal exit. If recovery fails, preserve
%APPDATA%\RouteX\dns-recovery.json (actual settings folder may vary) and use
Windows adapter IPv4 DNS settings to review or restore automatic DNS. Do not
delete recovery records simply to clear the warning. RouteX does not alter
IPv6 DNS, browser Secure DNS, or DNS-over-HTTPS settings.

PC Care > Advanced performance includes three separate optional Xbox service
controls (Auth Manager, Game Save, Networking). These stop a running service
for the session; startup type is not changed. They are never in presets. Save
and close Xbox apps/games first; sign-in, cloud saves and multiplayer can be
interrupted. Use individual restore or Restore advanced boosts. If a service
is missing, stopped, or access denied, status reflects that condition.
Windows Update, crash reporting and compatibility services remain protected
from automatic stopping. Foreground-priority and WinSAT controls remain guided.

VPN kill switch, automatic reconnect, authenticated proxies, installer, tray
integration and scheduled maintenance remain pending. Existing VPN, proxy,
optimization and diagnostic features remain present. No hosted relays are
included. The UI is native Win32 C++ with a separate local Go companion.
```

## Desktop Widget

```text
ROUTEX | DESKTOP WIDGET
Windows 10 / 11 x64 | Native Win32

Home > Speed widget (or Live traffic > Speed widget, or the RouteX tray
menu > Show speed widget) opens a compact always-on-top desktop window.
Drag its top bar to move it. Open returns to the main window; X or Esc
closes only the widget. It is off by default and is a session-only choice.
The widget stays independent of main-window minimize and tray hide. Closing
RouteX ends both windows and their monitor. No separate engine, browser or
speed-test traffic is required. While RouteX is asleep, the widget cannot
sample; a fresh baseline is established after a gap. A VPN warning indicates
an unconfirmed saved service, not measured tunnel leak protection.

Home > Live traffic > Network adapters shows each active physical network
adapter with its current inbound/outbound rates, including Wi-Fi and Ethernet.
Six rows per page; Previous and Next appear only when usable. Rates match
interface identifiers even when Windows returns them in a different order.
VPN, filter, loopback and virtual interfaces remain excluded to avoid double
counting. The monitor includes LAN traffic and physical VPN transport overhead.
It is not per-process bandwidth accounting, ISP capacity or a speed test.

Pause or reset from Live traffic. Invalid counters, adapter changes, no active
network and pause display -- rather than stale rates. The first sample is a
baseline. A valid idle measurement is 0 Mbps. Kbps, Mbps and Gbps are chosen
from actual measured rates. Monitoring shares the existing one-second timer.
PC resource polling and Home ICMP checks pause when the main window is hidden;
VPN recovery and explicitly enabled automatic tools keep their normal policy.

Install optionally with RouteX-Setup.exe. This edition uses a separate folder:
%LOCALAPPDATA%\Programs\RouteX\desktop-widget. Restore managed settings and
close the previous edition before running setup. Use the complete ZIP, not a
mixture of old and new executables. All previous tools remain accessible.

TESTING LIMITS: The adapter arithmetic, state transitions, window flags and
click/drag hit regions were tested using Win32 stubs, not a live Windows desktop.
Run the WINDOWS-TESTING.txt checklist to confirm visibility, resizing/DPI,
resource use, real network counters, and setup on Windows. No hosted relays,
independent kill switch, system-wide encrypted DNS, per-app bandwidth, or
scheduled maintenance added in this edition. No new Windows setting is changed
by the widget or adapter page.
```

## Direct Optimize

```text
ROUTEX | DIRECT OPTIMIZE EDITION

QUICK START
Home > Quick Optimize: review the confirmation and apply the Balanced preset.
Home > Quick Clean: confirm once to scan and clean eligible temporary and
cache files. The result reports files, bytes, skipped files and failures.
PC Care > Advanced Optimization: direct reversible settings are shown by
default. Use a setting's Enable/Restore control or select a preset. Manual
and unsupported items are hidden unless Show manual is selected; these are
informational, not simulated successful optimizations.
PC Care > Startup apps: disable or restore supported current-user startup
entries for Steam, Discord, Spotify, Epic Games Launcher and OneDrive.
Internet > DNS: Test & apply faster DNS measures available resolvers, checks
compatibility and only applies a clear improvement. Smart Optimize also
has an optional Apply DNS improvement selection (off by default).

RECOVERY AND LIMITS
Session boosts are restored on normal exit where possible. Startup changes
persist until explicitly restored. Restore boosts before upgrading or
removing RouteX. Startup changes only cover existing supported HKCU Run
entries; other startup mechanisms and apps that re-register themselves are
not controlled. No startup program is executed or terminated by this tool.
Original registry value types and data are retained locally for recovery.
External changes cause a conflict rather than being silently overwritten.

Quick Clean excludes logs, font cache, shader cache, recent shortcuts and
DNS; it skips locked files, and browser and Discord cache cleanup requires
the relevant app to be closed. File deletion is permanent; confirm first.
Visual effects may change appearance; AC CPU maximum performance may increase
power use and heat. Some power settings and service controls need elevation
or hardware support. No FPS or speed increase is promised.
DNS automation requires a compatible automatic IPv4 DNS configuration, a
single supported physical adapter, administrator rights, and no conflicting
VPN/managed configuration. Restore original DNS settings from RouteX.
A failed or inconclusive benchmark does not justify changing DNS.
GPU vendor controls, Game Mode, hardware GPU scheduling and undocumented
scheduler settings remain manual or unsupported. Windows security updates
are not disabled. Windows recovery utilities and provider enrollment may
still require an external interface; no hosted VPN relays are bundled.

TESTING
See VALIDATION.txt for the actual cross-build and automated checks. Native
Windows execution and all live settings changes still require testing.
```

## Encrypted Dns Setup

```text
ROUTEX | WINDOWS ENCRYPTED DNS (BETA)

Settings > Encrypted DNS setup & restore, or VPN > Privacy & IP > Configure
Windows encrypted DNS. The existing encrypted DNS benchmark is read-only.
The new separate tool is opt-in and requires Windows 11, administrator access,
no managed RouteX VPN/WARP session and a single physical IPv4 default adapter.
Only Cloudflare, Google and Quad9 server addresses already configured on that
adapter, with their existing recognized official DoH templates, are supported.
A network using router DNS or an ISP's custom resolver is not eligible. You can
use the existing DNS comparison or manually review Windows DNS first. The tool
will not override custom templates, domain policies or effective NRPT policies.

What it does: verifies each configured DNS-over-HTTPS endpoint with TLS and
three fixed example-domain queries; rechecks the network configuration; writes
an original-state journal; changes existing known-server flags to automatic
upgrade enabled, plaintext UDP fallback disabled; reads back the flags and
checks that a system lookup succeeds. If verification fails it attempts rollback.
It does not add a resolver, change its template, set a new DNS address, alter
IPv6 DNS, set global DoH policy, or promise that all DNS traffic is encrypted.
These known-server flags are machine-wide and can affect other networks using
the same resolver addresses. Strict fallback settings can break name resolution
if encrypted queries become unavailable. Do not enable on a work/managed PC.

Restore using the same page. Original values are journaled in
%APPDATA%\RouteX\doh-recovery.json. Restore encryption before changing VPNs or
restoring automatic IPv4 DNS; RouteX normal exit attempts this order as well.
If you see a recovery warning, use the new build with administrator access.
Do not delete recovery records or run older editions while changes are pending.
If flags changed externally, RouteX refuses to overwrite them; inspect the
original journal with an administrator, and reconcile Windows settings manually.
The installer refuses to proceed while a recovery record exists.

The official Windows cmdlets are documented by Microsoft:
https://learn.microsoft.com/powershell/module/dnsclient/set-dnsclientdohserveraddress
https://learn.microsoft.com/en-us/windows-server/networking/dns/doh-client-support

Verified in this build: cross-compilation and simulated state, policy rejection,
rollback and UI logic tests. Not verified: actual Windows DoH cmdlet behavior,
provider availability, encrypted packet capture, system-wide DNS leak protection,
or any live speed gain. No independent VPN kill switch is included.
```

## Free Routing

```text
ROUTEX | FREE ROUTING GUIDE

Default: Free mode. Your current connection can be tested immediately.
If you have no saved VPN configurations, there is no alternate server to test.
RouteX does not own or provide a public relay fleet. No subscription is required
for the RouteX application itself.

OPTION 1: AUTOMATIC PROTON FREE ROUTING (one-time setup)
  a. Install official WireGuard for Windows:
     https://www.wireguard.com/install/
  b. Create a free account or sign in:
     https://account.protonvpn.com/
  c. Open Downloads > WireGuard configuration. Choose the Windows platform,
     an available free server, create the configuration and download its .conf.
     Official guide: https://protonvpn.com/support/wireguard-configurations
  d. In RouteX: Internet > Manage VPN > Set up a free VPN > Import configuration.
     Confirm it is issued to you and free under your provider plan.
     Refresh setup status after installing WireGuard.
  e. Connect VPN or Compare free routes. RouteX automatically includes
     up to four valid imported configurations in Free and All mode.
     Route selection compares the same IPv4 target, and may prefer current
     internet connection. Configured does not mean live or reachable.
  f. Disconnect RouteX VPN before using another provider or exiting RouteX.
  Only supported full-tunnel configs with public IPv4 relay endpoints can
  be imported. Some provider features are only available in their own app.

OPTION 2: FREE PROVIDER APPS (manual connect, automatic measurement)
  Windscribe: https://windscribe.com/features/windows
  Free plan with monthly data limit and account setup.
  hide.me: https://hide.me/en/software/windows
  Official free client advertises no sign-up requirement for free use.
  In RouteX > Internet > VPN > Set up a free VPN > Compare external connection: measure normal connection with other VPNs
  off, install/connect the official provider app, measure the connected VPN.
  RouteX does not operate these provider apps or authenticate on your behalf.
  Provider terms and accessible locations may change.

OPTION 3: TRUSTED OWN / AUTHORIZED RELAY
  All mode includes additional regional/custom profiles, up to four alongside
  the four imported free profiles. Advanced routing > Relay setup / recovery
  opens the local relay catalog, key copy, profile management and setup guide.
  Riyadh remains an internal preference when configured; no Riyadh server is
  bundled. A free-tier VM depends on provider eligibility, capacity, region,
  authorization and applicable charges; it is not automatically provisioned.

WARP remains disabled by default. A previous RouteX-owned WARP session may be
restored from the advanced recovery menu. RouteX does not activate WARP here.
Do not import random credentials or untrusted relay configurations.
```

## Live Traffic

```text
ROUTEX | LIVE TRAFFIC

Home displays live download and upload activity (adaptive Kbps/Mbps), plus
existing on-demand speed-test results, latency and jitter. Open Live traffic
for a graph of the last 60 readings, peak rates and session totals. Sampling
starts automatically and runs approximately every second while RouteX is
open, even when minimized or explicitly hidden to the Windows notification
area. It is independent of the Go networking engine. Select Pause to stop,
Resume to restart, or Reset session totals to clear the recorded session.
The tray icon tooltip shows the current rates; right-click to open RouteX,
open Live traffic, pause/resume, or exit. Exit still follows the normal
settings recovery workflow. Windows sleep and closing the app stop sampling.

What it measures: Windows IP Helper GetIfTable2 returns 64-bit byte counters
for active hardware adapters. RouteX excludes loopback, tunnel, filter and
non-operational interfaces; it sums counter differences over measured time.
This includes LAN traffic, background traffic, VPN encapsulation overhead
and speed tests. It is NOT ISP maximum bandwidth, web page load time or a
packet-loss measurement. Some VM/virtual-only adapters may be unavailable.
Counter resets, adapter changes, query errors and long gaps invalidate the
sample instead of showing false spikes. Session totals omit invalid gaps.
Passive sampling generates no download/upload test traffic. Separate ping
and on-demand speed tests retain their existing network activity.

VPN recovery: optional, OFF by default and only for a tracked configuration.
After repeated failures, a recovery check can retry the same tunnel. Full
VPNs also use HTTPS connectivity checks. It defers changes during detected
games, pauses after a failed or recently repeated reconnect, and may request
administrator approval. Traffic may use the direct connection during a
failure/restart. This is NOT a kill switch or a complete leak test. Manual
Find best route remains available. Hosted VPN servers are not bundled.

Authenticated proxies: Proxies > Connect with credentials. Enter a trusted
HTTP or SOCKS5 endpoint and username/password. Password entry is masked and
cleared after dispatch. No credentials are saved to profiles, history or
Windows settings, and responses exclude credentials. Use of HTTP Basic or
SOCKS5 username/password may send credentials in cleartext to the proxy.
Only test trusted endpoints. The HTTPS destination is certificate-verified.
Test connection is diagnostic only. Connect proxy additionally sets the Windows
user HTTP proxy to a temporary loopback bridge, for applications that honor
Windows proxy settings. See PROXY-SESSION.txt for scope and recovery.

Windows APIs:
https://learn.microsoft.com/en-us/windows/win32/api/netioapi/nf-netioapi-getiftable2
https://learn.microsoft.com/en-us/windows/win32/api/netioapi/ns-netioapi-mib_if_row2
https://learn.microsoft.com/en-us/windows/win32/shell/notification-area
```

## Network History

```text
ROUTEX | NETWORK HISTORY AND CONNECTION INSIGHTS

Open Network history from Home, Internet or Live connection. Saving is OFF by
default. Enable local history to keep aggregate samples from the existing
Home and Live connection monitors. These are ICMP checks to the fixed target
1.1.1.1, not application packet-loss measurements or ISP speed tests.

- No new probes, download tests or background traffic are generated by history.
- Up to 96 consecutive 15-minute time slots (roughly 24 hours) are retained.
- History shows mean and peak replies, reply count, no-reply percentage and a
  time-aligned average latency graph. Gaps mean no usable replies; amber dots
  identify slots with at least one ICMP no-reply result. Busy or failed tool
  requests do not count as missed ICMP replies.
- Samples can come from different routes during the day. They are NOT a
  like-for-like route benchmark. No route identity is retained.
- The history is stored locally in the RouteX user settings directory as
  network-history.json. It contains timestamps, counts and aggregate ping
  statistics only, not public IP records, websites, payloads or credentials.
- Regular writes are coalesced to at most once per minute; graceful engine
  shutdown attempts a final flush. Recent unsaved readings may be lost after
  an abrupt termination or storage failure. Refresh history to see current
  results. Expired slots are pruned when history is read or updated.
- Pause saving stops new recordings, while existing history remains visible
  until it expires or is cleared. If saving this preference fails, collection
  pauses for the current session and a warning tells you to fix the storage
  problem before reopening (the previous disk preference may still be on).
- Clear saved history removes only these aggregate readings after confirmation;
  the current saving preference stays unchanged. Do not delete unrelated
  RouteX recovery files. Storage errors and invalid files are reported without
  silently overwriting them. Back up the settings folder before repairing.

CONNECTION INSIGHT (always advisory)
Home and Live connection compare fresh paired ICMP readings and passive
physical-interface traffic. Three quiet replies (both rates <= 0.25 Mbps)
form a median baseline. Three consecutive busy replies (either rate >= 1
Mbps) at least 20 ms or 50% above the quiet median, whichever is greater,
produce a possible-congestion message. Valid traffic readings are required at
both request and response; the baseline expires after five minutes and resets
on detected adapter changes, managed route changes or gaps over 20 seconds.
The notice does not prove congestion, a saturated line, or the source of a
problem. Traffic includes LAN and background transfers. Third-party route
changes cannot always be detected. Pause heavy uploads and recheck, or use
Internet > Bandwidth limits to review optional supported upload limits.
No network settings are changed automatically by this feature.

The native GUI and backend were cross-compiled. Automated logic tests use
simulated Windows calls; live measurements, rendering, QoS and installation
still require native Windows testing. See VALIDATION.txt.
```

## Performance Network

```text
ROUTEX | PERFORMANCE & NETWORK BOOST (beta)

Open Home, PC Care or Internet > FPS & network boost.

FOCUS BOOST
Start the application you want to prioritize, then Refresh open apps. Select
Boost next to a normal-priority supported app. RouteX uses the Windows
SetPriorityClass API to raise that process to ABOVE_NORMAL_PRIORITY_CLASS.
It checks the interactive session, user, executable, process ID and creation
stamp. Only one process is managed at a time. No real-time/high-priority,
DLL injection, game file changes, memory access or anti-cheat changes.
Windows or protected games may deny access. Do not try to bypass protections.
CPU-bound workloads may benefit; GPU-bound workloads may not. Other apps
can become less responsive. Restore focus session when finished. On normal
exit RouteX restores the saved priority if it still matches; exited/reused
processes are not modified, and external changes are preserved. A failed
operation retains its recovery record; refresh and retry restoration.
Only supported visible apps are listed (up to six); refresh after launching.

MAXIMUM AC PROFILE
The maximum preset now includes a 100% maximum processor-performance index
for the active AC power plan, where supported. It retains core parking,
boost mode, energy performance preference, minimum CPU setting, and visual
preferences. It is not an overclock. Temperature, battery and power usage
may increase; restore advanced tuning if it worsens performance. RouteX
also provides separate menu and tooltip fade preference controls. Fade
changes may replace a fade with a slide rather than eliminating animation.
Use FPS monitoring with PresentMon (optional external dependency) to compare
similar gameplay before and after applying changes. Do not expect every
setting to raise FPS, especially on GPU-bound or thermally limited systems.

NETWORK LOAD TEST
Pause other large transfers before testing. Test only sends up to 8 MB of
random test data to https://speed.cloudflare.com (not WARP), plus overhead;
ICMP probes use 1.1.1.1. The test compares before/during/after latency and
uses only completed samples within the upload request after its body starts.
A fast or failed transfer may give insufficient samples; no cap is suggested.
This is a bounded diagnostic, not a standardized bufferbloat certification
or proof of in-game packet loss. It does not change ISP international routes.

Test & reduce congestion additionally permits a Windows QoS cap for the
three supported cloud-sync apps (OneDrive, Dropbox, GoogleDriveFS). It
requires a successful upload, reliable samples before/during/after, a
stable recovery baseline and a substantial increase in median latency.
It recommends half of measured upload speed divided by the three apps,
rounded down to whole Mbps, within 1-100 Mbps. It refuses to replace existing
RouteX policies or known policy-name conflicts. An applied cap is verified
against policy status; enforcement and actual latency improvement must be
tested on the device. The policy is per-app outbound only, not a router-wide
limit. It may slow syncing. Manage / restore upload limits from the same page.
The Smart Optimize bandwidth option now uses this same measurement rather
than a fixed 5 Mbps limit. It runs only if explicitly selected.

RELEASE LIMITS
Native C++ GUI plus Go engine. No web renderer. Windows x64 builds are
unsigned. Native Windows runtime tests, anti-cheat compatibility, Windows
QoS enforcement, actual FPS and latency gains remain unverified. VPN and
Riyadh routing still require authorized relay configurations; no hosted
server or independent VPN kill switch is included. Restore focus, tuning,
VPN, DNS, proxy and QoS settings before installing or removing an edition.
```

## Performance Plus

```text
ROUTEX | PERFORMANCE PLUS / STABILITY UPDATE (development build)

START HERE
Restore all previous RouteX changes, including upload caps, DNS, proxy,
power, tune and focus settings, then exit the old app. Extract the entire
new runtime ZIP to a new folder. Run RouteX.exe. No account is required.
The existing optional per-user installer does not overwrite an installed
copy: uninstall the old edition using its own setup after restoration,
or run this portable edition from its new folder.

1. Open FPS & network boost from Home, PC Care or Internet.
   Refresh open apps, choose a normal-priority supported game/workload and
   click Boost. You may independently select one supported visible optional
   background app and click Reduce CPU priority. RouteX verifies each change
   and preserves its original priority and exact process identity. The app
   remains running; voice chat or syncing may become less responsive. Use
   Restore both priorities at any time. Normal exit and unexpected UI pipe
   closure attempt restoration, with recovery records retained on failure.
   While RouteX is running, a periodic status check clears confirmed exited
   process recovery records. Access denial preserves the recovery record.
   Only user-owned, allowlisted applications are supported. No injection,
   game file modifications, system processes, real-time priority or bypass.
2. Choose the optional maximum AC profile only when plugged in and cooled.
   It can increase power, temperatures and noise. Restore in Advanced
   performance if the device slows down or gets too warm.
3. In Performance details, optionally install Intel's official PresentMon
   console executable as PresentMon.exe alongside RouteX. Select Valorant
   or CS2, start capture, and save a baseline after a recent capture of at
   least 100 frames. Repeat the same in-game scene after optimization.
   The comparison shows average FPS percentage, 1% low FPS difference and
   P95/P99 frame-time differences and percentage-point change in frames
   over 50 ms. Both samples must have at least 100 frames. Captures start no more than once per 10 sec;
   each is a five-second sample. Baseline is session-only and cleared on
   switching games. It is not a controlled benchmark or guaranteed gain.
4. Run Test only in FPS & network boost. Check the median before/during/after
   and loaded P95. If supported, Test & reduce congestion may apply a
   measured outbound cap for selected cloud-sync apps. Restore upload limits
   when done. See PERFORMANCE-NETWORK.txt for the 8 MB test and limitations.
5. Compare direct and authorized VPN paths. RouteX now rejects marginal
   improvements with worse jitter/average latency, rejects invalid latency
   samples, and checks latency stability again after connecting the winner.
   A failed optional relay recheck restores the direct path; VPN-only mode
   reports failure, not a kill switch. No hosted relay is included.

LIMITS
Windows 10/11 x64 only for the GUI. Unsigned development binaries. Actual
Windows runtime, installation, QoS enforcement, anti-cheat compatibility,
FPS changes, device temperatures and relay performance still require testing
on your PC. Neither FPS nor ping improvements can be guaranteed.

SMART OPTIMIZE
Diagnose is the default preset and does not change the system. Choose
Optimize or VPN only explicitly to authorize supported writes. Short
upload latency spikes with a low median produce an inconclusive result,
not an automatic cap. Network checks contact external endpoints.

Adaptive workflow: Select Pair beside one optional background app, then Start linked boost beside the workload. Use Restore both priorities to end manually. Linked recovery runs while RouteX is open or on reopening; no background service. Select the same game and collect at least 100 frames in each capture before exporting the local FPS CSV. Compare identical scenes/settings where possible. Hardware guidance is advisory. An unstable idle path skips the optional upload test.

WORKLOAD PROFILES AND ADAPTER HEALTH
- Pair a currently visible background app; Save pair beside the foreground workload. Only supported executable names are stored locally. Load pair selects a current normal-priority background app, not an old process ID. Start linked boost still requires confirmation and verifies the current process identities. Forget changes preferences only. The list is limited to four foreground and two background apps; missing pairs cannot be loaded.
- The visible lab refreshes periodically (about 15 seconds outside FPS capture). Recovery polling continues while the app runs, even if hidden; it uses session-only status when hidden.
- Automatic PC and Home ping checks pause during live FPS capture and resume on stop; passive network traffic and recovery continue. Explicit diagnostics remain available, so avoid running them during comparisons.
- Network adapters shows driver-reported RX/TX link rates and error/discard changes over the last valid interval. Unavailable and reset counters are not reported as zero. Link rate is not ISP bandwidth; local interface errors are not internet packet loss. No driver settings are changed.
- Upload caps are not recommended if recovery tail delay is still elevated.
```

## Privacy Connectivity

```text
ROUTEX | PRIVACY CONNECTIVITY
Unsigned Windows x64 beta

Internet > VPN > Privacy & IP opens Connection privacy. The ordinary DNS
comparison page also links to the encrypted DNS tool.

VPN PROTECTION INSPECTION
The inspector reads the saved RouteX-owned WireGuard configuration and
checks the service status. RouteX's validated full mode requires a single
peer, a literal IPv4 default route, DNS servers, and no Table=off. These
conditions are eligible for WireGuard for Windows' own blocking rules.
See https://git.zx2c4.com/wireguard-windows/tree/docs/netquirk.md
This is a configuration snapshot, NOT an inspection of the actual loaded
configuration, Windows Filtering Platform rules, tunnel handshake or leaks.
A split tunnel is not eligible. An inactive service is not protected.
A saved IPv6 default route is reported separately; it is not proof of IPv6
reachability or absence of leaks. Traffic may use the ISP when the service
stops, even if it had blocked other traffic while running. RouteX does not
implement an independent persistent kill switch. Do not rely on these tests
for mandatory privacy or leak-free operation.

SAFE RECOVERY
On by default each session. If auto reconnect is enabled, missing/stopped
owned services can still be retried; when a running VPN has repeated ICMP
failures and cannot verify HTTPS connectivity, the watchdog pauses and asks
the user to inspect it instead of automatically stopping it. Explicitly
turning Safe recovery off allows the prior same-VPN restart behavior, after
confirmation. No new firewall rule is installed. Manual disconnect and
reconnect can expose ISP traffic. Turn auto reconnect off before stopping a
VPN externally. No changes to third-party VPN clients.

ENCRYPTED DNS
Select Test encrypted DNS to query example.com, example.net and example.org
through Cloudflare, Google and Quad9. Fixed documented IPv4 bootstrap
addresses and HTTPS hostname/certificate verification are used; no HTTP
proxy or redirects. RFC 8484 DNS messages are validated, including record
bounds, question match, response flags, and a usable IPv4 answer. Each of
three queries is bounded to 2.5 seconds; providers are tested concurrently.
Median successful request time includes the HTTPS transport and possibly
its initial TLS handshake. Failed lookups are reported independently. No
system-wide DoH configuration is applied; this is not a DNS leak test or
proof that the browser or OS uses DoH. The providers receive the test names
and your current observed IP. No browsing history is queried or stored.
Cloudflare DNS here is not WARP routing.

PUBLIC IP REFERENCE
Select Public IP & reference, run Check public IP, then Save reference IP.
Connect or change the authorized VPN separately, run a fresh IP check and
choose Compare reference. The result reports changed/unchanged/unavailable
for each IP family. A changed IP does not prove encryption; an unchanged IP
is not by itself proof of a leak. References exist only in UI memory and can
be cleared; no IP address history is written. External VPN changes are not
tracked automatically, so explicitly recheck after any connection change.

INSTALLATION
Extract the complete package and run RouteX.exe. Optionally use
RouteX-Setup.exe for the version-specific Start menu entry and separate
per-user installation. Restore previous managed settings first. See
CONNECTION-RECOVERY.txt. No browser renderer or new dependency.

TEST LIMITATIONS
Local HTTPS and parser tests, Windows cross-builds, and native UI stub
checks passed. Actual public resolver access, Windows runtime, firewall
behavior, VPN recovery, and Windows install/remove require native testing.

NEW: Configure Windows encrypted DNS opens separate optional settings. The
benchmark itself still does not change Windows DNS. See ENCRYPTED-DNS-SETUP.txt.
```

## Proxy Session

```text
ROUTEX | AUTHENTICATED PROXY CONNECTION
Windows user proxy for apps that honor system settings

1. Use a trusted personal PC and a proxy account that you are authorized to use.
2. Internet > Proxies > Connect with credentials.
3. Enter http://host:port or socks5://host:port and your username/password.
   Do not put credentials in the address. HTTP Basic or SOCKS5 username/password
   authentication can be transmitted unencrypted to your proxy provider.
4. Test connection checks HTTPS without changing settings. Connect proxy first
   verifies HTTPS through the local bridge, then saves and applies the Windows
   user proxy settings. If a check fails, read the status and Last error.
5. Restore / disconnect (or Settings > Restore proxy) restores the original
   settings and closes the bridge. Close RouteX normally after restoring.

WHAT THE BRIDGE DOES
- Listens only on IPv4 loopback, 127.0.0.1, on a temporary port. It is not a LAN
  proxy, remote service, browser renderer or UI web server.
- Sends normal HTTP and HTTPS CONNECT through the selected upstream. HTTPS is
  tunneled; RouteX does not install a root certificate or decrypt TLS.
- Never falls back to a direct route within the bridge on upstream failure.
- New credentials live only in memory while the session exists. They are not
  added to saved profiles, logs or the recovery journal. Password input is masked
  and cleared after dispatch. Other local processes/users can access the bridge
  while active; do not use this mode on a shared or untrusted computer.
- Up to 32 concurrent request handlers. HTTP requests and tunnels have finite
  timeouts (two-minute HTTP read/write, 30-minute CONNECT lifetime). Long
  transfers may need to reconnect. No UDP, WebRTC or transparent routing.

SCOPE AND RECOVERY
This is not a VPN, global SOCKS driver, privacy guarantee, kill switch, or
speed guarantee. Only applications respecting the Windows user proxy are
covered; local destinations, custom proxy settings, VPN traffic, and applications
that bypass it may follow other routes. Use a reputable provider. RouteX does
not supply proxy credentials, a hosted relay network, or anonymous proxies.

If RouteX crashes or is force-closed, Windows may still point to the local port.
The core attempts restoration if its parent pipe closes, but a killed core
cannot do so. Reopen RouteX and use Restore proxy. If the app is unavailable,
open Windows Settings > Network & Internet > Proxy and restore your previous
manual/automatic proxy settings. Do not delete the recovery journal. RouteX
will not overwrite settings changed externally. Clear the recovery record only
after the old settings have been restored manually and no longer use the
local bridge. Normal quit attempts restoration. No credentials are persisted,
so restarting RouteX requires entering the proxy credentials again.

LIMITATIONS
Local HTTP, HTTPS through HTTP and SOCKS5, certificate verification, and simulated
settings recovery were tested on Linux. Windows settings changes, browser use,
real providers and crash behavior must still be verified on Windows.
```

## Regional Setup

```text
RouteX | Riyadh-first independent routing
=========================================
No public relay service is bundled. This release provides local automatic
relay discovery, device-specific invitations, full IPv4 routing, benchmark
selection, and tools to generate a dedicated authorized relay. It does NOT
create cloud accounts, rent servers, discover anonymous public VPNs, or
claim any region is online before a relay has actually been provisioned.

WINDOWS USER (ONE-TIME ENROLLMENT)
1. Install official WireGuard for Windows from https://www.wireguard.com/install/.
2. Extract the entire RouteX ZIP and start RouteX.exe. The gaming home screen opens by
   default. Open Network & Routing. Riyadh is the preferred region. No traffic is changed on launch.
3. Click Copy device public key. Give only that public key to a trusted operator who can administer
   the relay. The private key and generated configurations are local plaintext
   credentials under your Windows user profile (Windows user ACLs apply).
   Do not copy them to shared folders or upload them. Protect that profile.
4. The operator sends a device-specific .relay.json file for each real server.
   Verify its provenance over a trusted channel. Place each invitation in
   the invitation folder shown by RouteX, or in the relays folder next to
   RouteX.exe. These are local discovery directories, not an online registry.
   Invitations contain no private key; their endpoint/region claims must be
   verified with the operator. Deleting an invitation removes the candidate,
   but the generated config remains locally; disconnect before deletion.
5. Click Refresh discovery. Select Riyadh or another region. A trusted invitation
   supplies a benchmark destination and description, so you need not
   type server IPs. Compare the SAME destination over all selected paths.
6. Close Valorant, CS2, and other VPNs. Click Find best route. It tries
   up to four preferred candidates and direct ISP, measuring 20 ICMP probes per
   candidate; relay candidates need >=16 replies. The direct route wins near ties; final
   winner must return all five verification replies. Declining UAC or a failed
   route may require cleanup. RouteX tries to restore direct if tests fail.
7. Launch the game only after selection. Use in-game RTT, packet loss, and FPS
   telemetry in a practice match. Operator test addresses are not necessarily
   actual game addresses; ICMP no replies are NOT measured game UDP loss.
8. Keep RouteX open if you enable watchdog, and leave mid-game switching off.
   Use Route optimizer > Disconnect relay to restore direct before exiting.
   IPv4 is tunneled; WireGuard /0 kill switch may block IPv6 and other traffic.
   WARP is never selected in this native client. If a prior managed WARP session
   exists, use Network & Routing > Restore previous WARP session.

RELAY OPERATOR (AUTHORIZED, DEDICATED LINUX VPS)
The suggested deployment order is Riyadh, Jeddah, Bahrain, Dubai, Abu Dhabi,
Doha, Mumbai, Singapore, Frankfurt; prefer independent upstream providers.
Oracle lists Riyadh (me-riyadh-1) and Jeddah (me-jeddah-1) as live regions:
https://docs.oracle.com/en-us/iaas/Content/General/Concepts/regions.htm
https://www.oracle.com/sa/cloud/public-cloud-regions/
Availability, billing, quota and peering are not guaranteed. An authorized
account, reserved public IPv4, VM, and network access must exist first. Choose
Ubuntu/Debian x86_64; reserve one dedicated relay VM per pack. Do not install
on a production router or existing VPN host. The generator does not log in or
change the machine. It creates a one-device config, firewall fragment, and
public invitation. Multiple users need distinct assigned tunnel addresses and
peer records; this generator intentionally supports one device per VM only.

1. On your dedicated VPS, install WireGuard and nftables via your distro:
   sudo apt update
   sudo apt install wireguard nftables
   Check real WAN interface: ip route show default
   Confirm reserved public IPv4 from the provider console (may be NATed).
   Obtain the user's RouteX device PUBLIC key and choose an ICMP-responsive
   public IPv4 probe destination that you are authorized to test, different
   from the VPS endpoint. Prefer a responsive test server close to the desired
   game region, or the actual game address if known and appropriate. Do not
   invent game server IPs, and label proxy/test targets accurately.
2. Copy relay/routex-relay-pack-linux-amd64 to the VPS over authenticated SSH.
   Run the generator (replace every bracketed argument):
   ./routex-relay-pack-linux-amd64 -region riyadh -provider '[provider label]' \
     -public-ip '[reserved IPv4]' -client-public-key '[device public key]' \
     -probe-target '[authorized probe IPv4]' -probe-label '[honest label]' \
     -wan '[actual interface]' -out riyadh-pack
   Other regions use the region code from the client: jeddah, bahrain, dubai,
   abu-dhabi, doha, mumbai, singapore, frankfurt. A Windows generator is also
   included for operators who prepare the pack locally. Do not share the
   server private key in rxwg0.conf; only transfer the .relay.json to the user.
3. Review the generated nftables table. It guards only rxwg0 traffic, drops
   private/reserved destinations and access to the relay host, and masquerades
   the single authorized client's IPv4 address out of the specified WAN.
   Check for conflicts: existing rxwg0 service, 10.77.0.0/24 routes, nft table
   routex_regional, overlapping firewall rules or other forwarding services.
   Do not proceed if conflicts exist. Keep cloud/host firewall policies intact.
   nftables rules do not override other chains that drop traffic; an operator
   must integrate them with existing host rules. Restrict inbound UDP 51820
   (or the chosen port) to authorized client source addresses where practical;
   allow only authorized management access (SSH). Allow outbound traffic in
   cloud policy as appropriate; the generated rules never open an anonymous
   proxy. Check provider terms, configure sensible usage limits/monitoring.
4. After review, install the two files on the dedicated VPS:
   sudo install -m 600 riyadh-pack/rxwg0.conf /etc/wireguard/rxwg0.conf
   sudo install -m 600 riyadh-pack/routex-firewall.nft /etc/wireguard/routex-firewall.nft
   sudo nft -c -f /etc/wireguard/routex-firewall.nft
   Record original IPv4 forwarding value: sysctl net.ipv4.ip_forward
   On THIS dedicated relay only, enable IPv4 forwarding:
   sudo sysctl -w net.ipv4.ip_forward=1
   If appropriate, persist using a dedicated /etc/sysctl.d/ file after review.
   sudo systemctl start wg-quick@rxwg0
   sudo wg show rxwg0
   Confirm NAT/forwarding policy, the peer handshake, and client egress from
   Windows before enabling boot startup with systemctl enable wg-quick@rxwg0.
   If startup fails, stop the service and inspect the specific generated
   nftables table. Do not flush the system firewall. To remove only the relay,
   stop and disable wg-quick@rxwg0, delete the routex_regional table only if it
   still exists and belongs to this deployment, remove the two generated files,
   and restore the original forwarding setting if no other service needs it.
5. Transfer ONLY riyadh-pack/riyadh.relay.json via authenticated SSH or another
   trusted channel. Repeat on separately provisioned servers with the same
   device public key; the Windows app automatically discovers all invitations.
   Never share server private keys, Windows private keys, or generated configs.

NOTES
- No need to run WARP; if it performed poorly on your connection, leave it off.
- Changing egress may disconnect a match. Region labels and probe performance
  do not establish Riot/Valve server location or actual game UDP performance.
- Riot recommends testing without VPN/proxy when troubleshooting connectivity:
  https://support.riotgames.com/en-us/valorant/support-tools/troubleshooting-your-network-connection
- Native Windows, actual cloud VM firewall/forwarding, live gaming, and
  anti-cheat compatibility remain unverified. Test in practice before ranked.
- This is not a hosted network or a promise of lower ping/FPS gains.
```

## Scheduled Review

```text
ROUTEX | AUTOMATIC PC REVIEW

Open PC Care > Automatic PC review. Off is the default. Choose Daily (24 hours)
or Weekly (7 days) to schedule a read-only review; or choose Run review now.
The schedule, next due time and most recent review are stored locally in
%APPDATA%\RouteX\maintenance-review.json. No telemetry is sent.

RouteX must be running; it may be minimized or hidden in the tray. The native
window checks for a due review once per minute. The schedule is not a Windows
Task Scheduler job, does not start RouteX or wake the PC, and does not run after
RouteX exits. An overdue review is checked after reopening. Busy operations
defer the review rather than competing with cleanup or Smart Optimize. Daily
and weekly use elapsed intervals rather than a fixed local clock time. A manual
review updates the next due time if scheduling is enabled.

The review reads system-drive capacity and available memory and scans old
eligible files in the current user's temporary folder. It does not remove files,
change DNS/power/registry settings, start a VPN or run network speed tests.
Less than 10% free drive space or available memory is flagged for review;
that is a simple threshold, not a diagnosis of a hardware fault. Partial
results are labeled Needs attention. Use the cleanup center to review and
explicitly authorize deletion; this scheduled review does not delete anything.

If a saved schedule is corrupt or unreadable, RouteX disables automatic
checking until the problem is resolved. Back up the settings folder first,
then repair the file or move only maintenance-review.json aside and refresh.
Do not remove recovery journals. Failed writes do not report success.

The encrypted DNS result cards now have distinct click IDs, so clicking a
provider result opens its own details rather than opening the speed widget or
adapter page. All existing routing and desktop monitoring tools remain.
```

## Start Here

```text
WORKLOAD PROFILES UPDATE
Open Home > FPS & network boost. Pair an optional background app, then
Save pair on the workload. On future visits Load pair selects a currently
visible matching app. Confirm Start linked boost to change priorities.
Use Forget to remove the saved preference, or Restore both priorities
to recover active changes. Network adapters shows local link speeds and
interface counter changes. See PERFORMANCE-PLUS.txt.

STABILITY UPDATE
Home > Smart Optimize opens Diagnose by default. The diagnosis never changes
VPN, DNS, power or upload settings. Choose Optimize or VPN only for writes.
FPS monitoring now includes P99 and >50 ms slow-frame share. Compare two
recent 100-frame samples in the same game scene. The FPS lab clears verified
exited app recovery records while RouteX remains open; restore active ones
explicitly. Read PERFORMANCE-PLUS.txt and CHANGELOG.txt.

PERFORMANCE PLUS EDITION
See PERFORMANCE-PLUS.txt for independent focus/background priority, FPS baseline and route stability verification.

PERFORMANCE & NETWORK BOOST EDITION
Home, PC Care or Internet > FPS & network boost. See PERFORMANCE-NETWORK.txt.
Restore any focus session before upgrading or removing RouteX.

DIRECT OPTIMIZE EDITION
See DIRECT-OPTIMIZE.txt for the new one-click actions, recovery and scope.
Home: Quick Optimize and Quick Clean. PC Care: Startup apps and direct
boosts. Internet: Test & apply faster DNS. Smart Optimize: optional DNS apply.
Restore startup entries explicitly before upgrading or removing this edition.
The remaining sections document retained features from earlier editions.

ROUTEX | PC & INTERNET
Windows 10 / 11, x64 | Native desktop client

START IN THREE STEPS
1. If replacing an older RouteX build, disconnect its VPN and restore its
   managed encrypted DNS flags, DNS, proxy, advanced boosts, upload limits and power settings, then exit normally.
2. Download and double-click the single portable RouteX.exe. No installation or adjacent engine, graphics or guide files are needed. See Connection Recovery below.
3. Choose an action on Home. You do not need a RouteX account or VPN for
   everyday PC tools or the basic connection check.

NETWORK HISTORY & CONNECTION INSIGHTS (new)
Home or Internet > Network history. Enable optional local 24-hour aggregate
ping history; saving is off by default. Refresh, pause or clear readings.
Home also warns about repeated higher ping during busy transfers, based on
existing passive traffic and ICMP measurements. No automatic policy changes.
See NETWORK-HISTORY.txt.

UPLOAD LIMITS
Internet > Bandwidth limits. Choose Cloud sync, Game launchers or Web browsers.
Refresh to see the actual Windows policies. Use suggested rate after a recent
upload test, or enter a manual rate. Apply only after reviewing and confirming.
Release a single group or clear all recognized RouteX caps. See BANDWIDTH-CONTROL.txt.

APP CONNECTIONS & TCP BANDWIDTH
Home > Live traffic > App connections lists process IDs with established TCP,
listening TCP, other TCP states and bound UDP socket counts. IPv4 and IPv6
are included when available. Select Refresh or opt into five-second updates
while the page is visible. Select Measure TCP beside an established process,
then Start TCP sample. Three-second counter samples use temporary Windows TCP
statistics and may require administrator access. TCP only; not total per-app
traffic. Resource Monitor is available for broader diagnostics. No packet
contents, endpoint history or sample results are saved. See APP-BANDWIDTH.txt.

AUTHENTICATED PROXY CONNECTION (optional)
Internet > Proxies > Connect with credentials. Enter the trusted HTTP or
SOCKS5 endpoint, username and password. Test first or select Connect proxy.
RouteX checks HTTPS through a temporary loopback bridge before applying the
Windows user proxy. Restore / disconnect returns the previous settings.
Only compatible Windows applications are affected, not all traffic. Credentials
stay in memory, and other local users/processes can access the loopback bridge.
Use on a trusted personal PC only. See PROXY-SESSION.txt for recovery.

WINDOWS ENCRYPTED DNS (optional)
Settings > Encrypted DNS setup & restore. Windows 11 and administrator
access required. Only supported public IPv4 DNS server entries already in
use on a single physical default adapter are eligible. RouteX verifies both
configured endpoints, saves original flags, enables auto-upgrade and disables
plaintext fallback. It does not change DNS addresses or global policy.
Restore encryption flags before switching VPNs or restoring IPv4 DNS.
See ENCRYPTED-DNS-SETUP.txt.

AUTOMATIC PC REVIEW
PC Care > Automatic PC review offers Off, Daily, Weekly and Run review now.
Read-only checks run while RouteX is open or in the tray. No scheduled file
deletion or Windows setting changes. See SCHEDULED-REVIEW.txt.

DESKTOP SPEED WIDGET
Home > Speed widget opens an optional always-on-top download/upload display.
Drag the title bar to move it; use Open to return to RouteX or X to close only
the widget. Live traffic > Network adapters shows per-adapter activity. Both
use the existing passive counter monitor. See DESKTOP-WIDGET.txt.

SMART OPTIMIZE
From Home or Internet, open Smart Optimize. The Recommended preset tests
Internet/VPN, DNS and HTTPS and scans eligible storage. Power mode and cloud-
sync upload caps are off by default; explicitly select them if desired.
Choose Start Smart Optimize and confirm. Each result is displayed separately:
Applied, Checked, Review, Needs attention, Skipped or Cancelled. Click a
result for full details. Cancellation stops future steps and waits for safe
recovery of a route test. Completed changes can remain active.

The VPN-only preset selects an authorized, tested VPN even if your current
connection is faster. Only saved provider-issued or authorized relay configs
are eligible; Free is the default. Close external VPN clients and pause
sensitive activity before comparison. RouteX tests 1.1.1.1 via ICMP and
requires a successful HTTPS check for alternative routes. It is not a full
privacy or throughput test. No kill switch or hosted VPN network is included.
If a required VPN fails, later selected tools are skipped, and normal Internet
may remain available. Use VPN > Disconnect to remove a RouteX tunnel.

Smart Optimize keeps DNS as a recommendation. Internet > DNS comparison has a separate optional managed IPv4 DNS tool; see CONNECTIVITY-DASHBOARD.txt. Storage review never deletes files; confirm
deletions in Clean storage. Optional power mode saves the original plan.
Optional background upload optimization measures latency during an 8 MB upload
and only applies a verified cap when stable measurements support it. Caps
may slow synchronization and can persist until reboot; clear from Settings.
Existing RouteX upload policies are not replaced by Smart Optimize.

Public IP check: Internet > Check IP or VPN > Privacy & IP > Public IP & reference sends two
explicitly confirmed HTTPS requests to ipify (IPv4 and IPv6 separately).
The external service sees your address; no HTTP proxy, geolocation or IP
history is used. A failed IPv6 request is not proof of no leaks. No automatic
IP check runs in the background.

See LIVE-TRAFFIC.txt for the monitor, notification area and proxy tests.
See CONNECTION-RECOVERY.txt for saved VPN recovery and optional setup.
See PRIVACY-CONNECTIVITY.txt for the encrypted DNS test, safe VPN recovery,
configuration inspector and session-only public IP reference.

FOUR MAIN PAGES
Home: Live CPU, graphics and memory readings, plus continuous live download
and upload traffic while RouteX is running, including minimized or hidden
in the notification area. Live traffic uses local adapter counters and
requires no test transfers. ICMP latency and jitter update while Home is
visible. Run speed test on demand for approximate
download/upload estimates; each run uses up to 12 MB of test payload plus
overhead. See CONNECTIVITY-DASHBOARD.txt for the endpoint, limitations,
DNS recovery and optional services. Values are measured, not invented.

PC Care: Quick PC review scans temporary files and supported visible apps,
reads system metrics and power status. It does not apply any change. Review
results on the relevant cards. System monitor retains up to 60 session-only
CPU/GPU/RAM readings; unavailable samples appear as gaps. GPU engine samples
are refreshed less often. Open Task Manager for process-level detail.
Enable the existing Windows High performance plan if available.
Restore normal mode to resolve the saved power-plan record. Higher power
use and temperature are possible; higher speed is not guaranteed.
- Clean storage: Scan files first, review the result, confirm deletion.
  Only eligible old top-level files in your own Temp folder are removed.
- Manage memory: Save work first. Select supported visible browser or
  messaging apps you no longer need, then confirm a normal close request.
  Windows may prompt to save; RouteX does not force applications to exit.
- Startup apps: Opens Windows' own startup settings. Advanced PC tools are
  separate from everyday actions.

Internet: Check connection runs ICMP measurements of the current path to
1.1.1.1, without switching VPNs or changing Windows settings. No-reply is
not equivalent to application packet loss. Browsing tests a small HTTPS
response. Live connection samples 1.1.1.1 roughly every three seconds after
you choose Start live check, and keeps the last 60 samples. Busy operations
are skipped, no ICMP reply is marked separately, and real tool failures stop
the monitor with guidance. Leaving the page, minimizing, or stopping it
ends sampling; starting again clears its session history. The monitor uses
your current network, including any active VPN. The test does not establish
application packet loss or download speed. DNS comparisons, Connection Lab,
proxy tools, bandwidth limits and advanced routing are directly available.
- VPN: Use your normal connection or connect an authorized saved VPN.
  Set up a free VPN guides you through WireGuard installation, provider
  configuration download and import. No hosted RouteX servers are bundled.
  See FREE-ROUTING.txt for instructions and third-party provider options.
  Only configured candidates can be tested. Free mode is the default;
  Free / All is on the main VPN page as well as Advanced routing. Regional
relays remain in Advanced routing. Optional auto reconnect retries the same
  tracked VPN; it is off by default, does not block traffic and does not
  automatically select another provider.
- Proxies: Add and save a trusted HTTP or SOCKS5 address, then test it.
  Only supported saved HTTP endpoints can be applied to Windows user proxy
  settings. Connect with credentials supports a session-only authenticated
  HTTP Basic or SOCKS5 connection through a local bridge. Supplied credentials
  are not saved or applied directly to Windows. Authentication may be
  unencrypted to the proxy. Use a trusted provider on a trusted personal PC;
  restore original settings before leaving an applied session. Saved
  unauthenticated SOCKS5 endpoints remain diagnostic-only.

Settings: Restore RouteX-managed power, proxy and VPN settings; open the
read-only tool health check, quick guide, or specialist tools. Network
adapters, bandwidth, profiles, advanced performance and optional gaming
remain accessible. PresentMon is required for FPS capture.

NAVIGATION AND ERRORS
- The four main pages are always in the sidebar. Detail pages have a Back
  button. Escape returns to the parent page (or Home on a main page).
- The bottom status strip reports current operations. Error details opens
  the last recorded error and available recovery guidance. Some controls
  are disabled until setup, selection or a previous operation is complete.
- Settings > Tool health check reports missing dependencies and configuration.

IMPORTANT
- Unsigned Windows build: cross-compiled and tested on Linux; Windows native
  window rendering, live networking, and real resource improvements are not
  verified. See VALIDATION.txt and WINDOWS-TESTING.txt.
- No automatic public proxy or VPN infrastructure is bundled. Only import
  provider-issued configurations and trusted endpoints. Provider terms vary.
- Do not assume a VPN makes browsing faster, prevents DNS/IPv6 leaks, or
  provides a verified kill switch. IPv6 behavior depends on the configuration.
- Keep existing recovery records until all managed settings are restored.
- The application interface is native Win32. Official setup links open your
  default browser only when explicitly clicked. There is no web-rendered UI.

NEW: Advanced PC Care. Open PC Care > Optimization presets or Advanced performance for Boosts and three presets. Open PC Care > Clean storage for the cleanup center. Read ADVANCED-PC-CARE.txt before applying changes. If an advanced change fails or you force-quit, reopen and use Restore advanced boosts in Settings. Preserve recovery records.

NEW: PC Care Plus. Switching presets restores unneeded preset-owned settings and preserves individually enabled or legacy changes. Managed only reveals saved changes. Scan all categories measures eligible files without deleting anything. Confirm cleanup per category.
```
