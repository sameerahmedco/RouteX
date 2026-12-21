# Windows device validation

```text
SINGLE-EXECUTABLE RELEASE CHECKLIST
- Verify SHA-256 and run RouteX.exe from a clean folder, including a path with spaces.
- Verify embedded engine starts, all four artwork assets render, and help dialogs open.
- Run RouteX.exe --self-test and check exit code 0.
- Exit normally; verify no application-side files remain and temporary engine is cleaned.
- Run all device-level feature checks below; legacy installer checks no longer apply.

WORKLOAD PROFILES WINDOWS CHECKLIST (not yet device-validated)
[ ] Save a supported pair, restart RouteX and reopen both apps. Load the pair; verify no priority change before confirmation.
[ ] Restart the selected background app; confirm stale selections clear and a fresh pair can load. Forget must leave Windows priority unchanged.
[ ] Test missing saved app, normal/non-normal priority, corrupt saved profile and recovery access denial.
[ ] Verify background recovery during minimized, hidden and FPS capture states.
[ ] Check network adapter RX/TX link rates and error/discard deltas against Windows statistics, including reset and reconnect.
[ ] Confirm automatic PC/Home ping polling pauses during FPS capture, resumes on stop, and passive traffic continues.
[ ] Test at 100%, 125%, 150%, 200% DPI and minimum window size; verify text, focus and hit targets.
[ ] Benchmark same-scene FPS and 1% low with/without RouteX using independent captures.

STABILITY UPDATE DEVICE CHECKS (not yet performed)
- Open Smart Optimize from Home; Diagnose should be selected. Compare all
  Windows settings before/after running diagnosis. Toggle Optimize and verify
  changes only occur with explicit consent.
- Run a supported game, boost priority, close game; after 15 seconds check
  that only its recovery record has cleared. Verify another process is untouched.
- Capture PresentMon twice in the same scene; verify P99 and slow-frame share
  and no comparison if fewer than 100 frames.
- Compare alternate trusted routes and confirm fallback after degraded recheck.

PERFORMANCE & NETWORK BOOST NATIVE CHECKLIST
- Launch supported app, refresh focus list, boost and verify Above normal in Task Manager.
- Restore, check normal; test process exit, restart, permission denial and normal RouteX exit.
- Check Maximum AC preset and downgrade; verify restored CPU values.
- Run test-only and conditional upload cap; verify actual policy and release.
- Try offline, cancellation, short upload, denied policy changes; ensure no false success.
- Compare identical gameplay FPS and 1% lows via PresentMon; test latency while syncing.
- No native Windows verification claimed.

BANDWIDTH CONTROL WINDOWS CHECKLIST (new)
- On an isolated personal Windows test PC, open Internet > Bandwidth limits.
- Refresh with no RouteX caps: all three groups show no limit. Confirm that no policies changed.
- Run a speed test. Select each group and check suggested rate without applying.
- Confirm a cloud-sync group limit; approve UAC if requested. Verify Get-NetQosPolicy
  -PolicyStore ActiveStore has the intended application and raw rate. Measure
  actual outgoing traffic separately; the status card is not throughput proof.
- Apply a new rate, then release only that group; verify other groups unaffected.
- Cancel UAC and check that UI shows an error and asks for status refresh.
- In a disposable VM, exercise a same-name conflicting policy and a failed
  modification; confirm the conflict blocks changes and verify rollback manually.
- Try starting a speed or TCP sample during a QoS operation; it should be blocked.
- Clear recognized caps before finishing. Verify reboot clears ActiveStore caps.
- Verify all UI layouts on Windows 10/11 at typical DPI settings.

APP BANDWIDTH TESTS (native Windows, outstanding)
- Launch RouteX as normal user. Open Live traffic > App connections; choose
  a process making an established TCP transfer. Try Start TCP sample. If
  Windows rejects statistics access, verify the explicit permission error.
  Restore any managed settings and close RouteX normally before retrying
  as administrator. Do not elevate for everyday monitoring.
- Test sustained TCP IPv4 and IPv6 transfers against a trusted local server.
  Compare approximate payload rates with controlled bytes/time. Test idle,
  closed/reopened sockets, multiple process IDs, UDP-only processes, failed
  queries, and no comparable readings. Verify no stale rate or fabricated zero.
- Verify pre-existing EStats flags are unchanged; flags temporarily enabled
  by RouteX are disabled on normal sample completion where still identifiable.
  If a restore warning appears, close the sampled app connections to end
  their temporary TCP collection. A forced engine exit may leave collection
  enabled until those sockets close. Verify no persistent system policy change.
- Verify Resource Monitor shortcut, page navigation, DPI, sample button states,
  and continued adapter monitoring in the tray. Do not infer UDP/QUIC traffic
  or complete application totals from TCP samples.

CONNECTION RECOVERY TESTS (native Windows, still outstanding)
- Install authorized test VPN, stop/remove the service externally with auto reconnect off; confirm recovery record and attention state persist.
- Reconnect from VPN, cancel UAC, repeat, and confirm saved recovery record is retained; verify actual HTTPS and public IP.
- Enable auto reconnect only on a test connection, stop service, check missing-service recovery and cooldown. Disable it before deliberate external disconnect.
- Confirm tray warnings when visible/minimized/paused; live traffic remains sampled while enabled. Windows can suppress notifications.
- Run optional setup in a fresh standard-user account. Test Start menu link, blocked duplicate install, removal, preservation of settings and custom files.
- Confirm no kill-switch claim; traffic may be direct during failures.

ROUTEX | WINDOWS 10 / 11 VALIDATION CHECKLIST

Perform these on a normal interactive Windows account. Save all work first.
1. Extract the complete package to a fresh folder. Launch RouteX.exe; check
   taskbar icon, resizing, idle CPU / memory in Task Manager. Confirm Home,
   PC Care, Internet, and Settings are the only primary navigation items.
   Open each tool, verify Back, keyboard focus, text fit, and operation states
   at 100%, 125%, and 150% Windows display scaling.
2. Memory: refresh with no supported apps visible. Expect an empty-state message,
   never 'exit status 1'. Open a browser or Discord, refresh, check the displayed
   application and window count. Select only a disposable test app/window,
   confirm close, verify it closes or prompts for save. Verify no system process
   is terminated. Refresh and confirm it disappears if closed.
3. Internet > Check connection: expect 20 ICMP attempts, result or explicit
   inconclusive/error. No VPN or settings change. Confirm results show on Internet
   page. Check cancel and repeat.
3a. Home > Live system monitor: wait for CPU/RAM readings. Confirm GPU
    unavailable counters stay unavailable; graph retains at most 60 samples.
    Test Refresh now and Task Manager. PC Care > Quick PC review must scan
    only; no files should be deleted or power settings changed.
3b. Internet > Live connection: Start and wait for multiple replies. Verify
    average, no-reply and jitter; stop and confirm samples cease. Start a new
    test, leave the page or minimize; sampling should stop automatically.
    Check failure guidance with network disconnected. No routing changes.
4. Free setup: check WireGuard detection before/after official install. Import
   a provider-issued free .conf; reject invalid input, show configured status,
   preserve original file. Confirm only actual saved configs appear. Test connect,
   disconnect, comparison and cancel. Check IP/DNS/IPv6 behavior independently.
5. All mode: verify no unprovisioned locations are listed. If an authorized
   regional relay exists, check it appears in Configured regions. Verify Free
   mode excludes regional/custom routes. Verify recovery menu is available.
6. External comparison: capture baseline with VPN disconnected. Connect a trusted
   free provider app and measure; check failure messages when network is down.
7. Check performance power apply/restore, storage scan/delete only eligible old
   temporary files, proxy add/test/activate/restore, DNS and HTTPS diagnostics,
   lab history, QoS and optional FPS tool (PresentMon required).
8. Run Settings > Tool health check; examine each result. Check missing
   dependencies and permission failures include corrective instructions.
9. Test normal exit with no tracked tunnel, then test recovery when a tool is busy.
   Do not delete any recovery data; restore old settings before uninstalling.

Source-level Windows smoke: from core/ with Go installed, run:
  go test -run TestNativeWindowEnumeration -v
This only inspects visible application windows and checks that an unsupported
system-process name is rejected. It does not request any supported app closure.

Report issues with the exact tool, Error details, Windows version, and steps.
Do not share private WireGuard keys or proxy credentials in diagnostic reports.

SMART OPTIMIZE / VPN ADDITIONAL NATIVE TESTS
- On Windows 10 and 11, check the new page at normal and high DPI, including keyboard tab focus and detail dialogs.
- Run recommended preset with no VPN; verify honest setup recommendation and independent DNS, HTTPS, storage results.
- Run with one and multiple trusted free VPN configurations. Verify HTTPS selection, slower-VPN preference, final connectivity, cancellation, UAC refusal and recovery. Disconnect all external VPNs first. Do not test while transmitting sensitive data.
- Cancel during each step; ensure no later tool starts and already-completed actions are listed accurately.
- Verify opted-in power and upload changes, power restoration and clearing only RouteX QoS policies.
- Run IP check with working IPv4, optional IPv6, unavailable endpoint and TLS failures. Confirm no IP history; do not treat as DNS leak or kill switch verification.
- Confirm no parallel route/maintenance mutations during Smart Optimize, normal closing and error recovery.

ADVANCED PC CARE - additional manual release gates (test on a disposable Windows VM or backed-up PC):
- Open PC Care > Optimization presets; compare catalog and original values to Windows settings. Verify disabled/guide cards cannot change settings.
- Apply each supported visual/AC setting one at a time, compare actual values, restore, then test external changes and forced exit/recovery. Run Light/Balanced/Maximum on AC; confirm no service/security changes. Switch Maximum to Light and verify only newly preset-owned settings are restored; verify an individual boost and pre-upgrade journal are preserved. Test the three new visual animation controls individually and restore. Use Scan all categories, verify six file scans and no deletion, then inspect one deliberately unavailable cache.
- Test installed power plans, missing Ultimate plan, and interaction with existing performance mode. Do not change DC settings.
- With informed consent, test optional services individually, after closing print jobs. Verify original running state returns; verify denied permissions and timeouts retain recovery records.
- Test cleanup with disposable fixture cache directories, old/fresh files, links, locked files and browser running/closed. Verify file counts and unrelated data not touched. Do not test on irreplaceable documents.
- Verify System Protection opens (no automatic checkpoint). Verify Settings > Restore advanced boosts; test normal exit, engine failure, and relaunch recovery.
- Verify new pages in native Windows at 100%, 125%, 150% and different window sizes, search, keyboard, categories, pagination, and all buttons.

CONNECTIVITY DASHBOARD - manual Windows gates
- On Home, verify small ping/jitter samples; minimize and navigate away. Disconnect network, test no reply and engine error states.
- Run speed test only with consent; check both results, partial failure, server rejection, cancellation and stale test time. Compare with an independent speed test; small transfers may underestimate fast lines.
- On a backed-up personal Windows machine or disposable VM with one DHCP physical adapter, run as administrator, compare DNS, apply only when eligible. Verify IPv4 DNS through Windows adapter settings, then restore. Test denied admin, existing static DNS, multiple adapters, external change, and crash/restart recovery. Never test on a managed or production network.
- Test optional Xbox services one at a time with no games or sync activity. Verify start type untouched and original state restored.

LIVE TRAFFIC - native Windows acceptance checks
- Launch and wait for two samples; idle can be 0 Mbps, missing is --. Stream
  or download a trusted file and compare activity to Task Manager's physical
  adapters. Rates represent current transfer activity, not maximum capacity.
- Switch pages, minimize, then use Live traffic > Minimize to notification
  area. Transfer data while hidden; confirm the tooltip updates and recent
  history/totals advance. Open via tray menu and via a second launch.
- Pause, verify no new samples; resume and expect a new baseline. Switch
  Wi-Fi/Ethernet, disconnect, sleep/wake and verify no fabricated spikes.
- With VPN active, compare physical adapter traffic; tunnel adapters should
  not be double counted. Check UI text fit at 100/125/150% scaling.
- Test valid/invalid HTTP Basic and SOCKS5 credentials on a trusted proxy;
  verify masked password and no stored secrets. No Windows proxy change.
- Opt in to same-VPN reconnect on a disposable authorized connection. Verify
  a stopped service and repeated failures, UAC cancellation, cooldown,
  manual disconnect, and no alternate provider selection. Check real traffic
  independently: recovery mode does not guarantee leak protection.
- Check tray cleanup on normal exit and restoration after Explorer restart.

PRIVACY CONNECTIVITY - OUTSTANDING NATIVE TESTS
- Open Internet > VPN > Privacy & IP. Inspect with no VPN, a full
  authorized running VPN, a split VPN and a missing service. Verify no live
  firewall protection claim and no false connected state.
- Safe recovery defaults on. With an owned service running but no ICMP/HTTPS
  response, test that the watchdog pauses rather than stops the service.
  Missing service recovery remains opt-in through auto reconnect.
- Test encrypted DNS. Confirm no changes to adapter settings and show
  individual failures on an unreachable network. Check provider reachability.
- Public IP: capture a session reference, connect a trusted VPN, check again,
  compare IPv4/IPv6; verify failed results are unavailable, not stale values.
  Clear the reference and restart; it must not be persisted.
- Repeat install/remove in the current desktop-widget folder.
- Use a disposable test system for actual firewall/leak validation.

DESKTOP WIDGET - OUTSTANDING NATIVE ACCEPTANCE CHECKS
- Open Home > Speed widget. Check it is topmost, has no separate taskbar button, and does not steal focus on launch. Drag the header; test Open and X.
- Minimize main window and hide in tray, start a trusted transfer, check widget continues with real rates. Pause and resume from tray; close only widget and verify monitor stays active.
- Check UI at 100%, 125%, 150%, and 200% DPI, multiple monitors, and after screen resolution changes. Reopen widget to recover its default position if needed.
- Check adapter page with simultaneous Wi-Fi/Ethernet, disconnect/reconnect, sleep/wake and a trusted VPN. Compare local measurements with Windows Task Manager.
- Simulate a failed VPN status and confirm warning appears in widget. Confirm full shutdown closes widget and cleans up tray icon.
- Check install and removal, old edition preservation, and actual idle CPU/RAM usage. No Windows runtime measurements from build environment.

SCHEDULED REVIEW CHECKLIST (native Windows still required)
- Fresh profile: review defaults Off and Run review now works without changes.
- Select Daily/Weekly; confirm next time, restart app, verify persistence.
- On test profile set next due time to past; hide in tray; check a review runs
  after the next one-minute poll. Confirm no deletion or setting change.
- Start cleanup or Smart Optimize when due; confirm review defers.
- Select Off, restart; confirm no further scheduled review.
- Test corrupt schedule/read-only settings directory; show actionable error.
- Privacy > encrypted DNS: click each completed result; correct detail dialog,
  no widget opening, no adapter-page transition.

WINDOWS ENCRYPTED DNS CHECKLIST (run on a disposable Windows 11 test PC)
- Confirm the setup page opens from Settings and VPN > Privacy & IP.
- In standard user mode, Enable must explain administrator access. No changes.
- On a supported unmanaged PC with a single physical default adapter, use an
  existing official Cloudflare, Google or Quad9 IPv4 DNS pair. Record the
  entries using Get-DnsClientDohServerAddress before testing.
- Enable; verify both exact server entries show AutoUpgrade=True and
  AllowFallbackToUdp=False; addresses/templates unchanged. Test browsing.
- Verify DNS restoration and VPN route changes are blocked until the DoH
  journal is restored. Restore and compare both entries to their originals.
- Test unreachable secondary, custom template, domain policy, multiple default
  adapters, and unsupported DNS; verify no change and a useful message.
- Interrupt during a test change; restart the same build and restore.
- Change a managed flag externally: verify restore refuses to overwrite it.
- Verify normal exit restores DoH before adapter DNS. Do not delete recovery
  records or run older editions before resolving recovery.
- Test with packet capture if you need proof of encrypted DNS; configuration
  flags and a successful lookup alone do not certify leak protection.

PROXY SESSION - OUTSTANDING WINDOWS TESTS
- Connect using a trusted Basic HTTP proxy and an authenticated SOCKS5 proxy;
  check normal HTTP and HTTPS from Edge/Chrome or another Windows-proxy-aware app.
  Confirm the Windows user proxy points only to the local bridge while connected.
- Verify invalid credentials, denied service, unreachable upstream, and TLS errors
  do not activate settings. Confirm existing external changes are not overwritten.
- Restore and confirm the exact original Windows proxy/PAC/bypass flags.
  Check that the bridge port closes and browsing resumes using the previous path.
- Force-close the GUI, then separately force-close the engine in a disposable
  session. Test the explicit recovery action after restart and the Windows proxy
  settings fallback. Never clear the recovery record while the local bridge is set.
- Confirm scope using an app that bypasses the system proxy; it is not a VPN.
- Confirm no supplied username/password in recovery files and test masked input.
- Do not use a shared or untrusted Windows PC: other local processes may access
  the loopback bridge. Upstream Basic/SOCKS5 authentication is not encrypted.

APP CONNECTIONS (new)
1. Open Live traffic > App connections. Compare a snapshot against Resource Monitor
   or Get-NetTCPConnection and Get-NetUDPEndpoint grouped by owning process.
2. Start and close a browser, then refresh. Verify TCP and UDP counts change;
   counts represent sockets, not transfer speed. Test IPv6 enabled/disabled.
3. Enable auto refresh, minimize, then restore. Verify no connection scans
   while hidden and new snapshots on return. Leave the page: auto stops.
4. Test under a non-admin account, with rapidly exiting processes, and in a VPN.
   Incomplete data must be identified, not presented as complete.
5. Confirm the existing one-second physical-adapter monitor/widget continue
   while the main window is hidden and the recovery watchdog remains active.

NETWORK HISTORY EDITION - native verification checklist
- Open from Home and Internet; check layout, DPI, keyboard navigation.
- Confirm default off on a new user profile. Enable, collect Home samples,
  refresh, restart normally, and confirm saved history. Pause, collect more,
  check counts unchanged; clear with confirmation. Check storage errors.
- Collect quiet samples, then run a normal large transfer; possible congestion
  should appear only for repeated higher ping with valid activity readings.
- Disconnect/change adapters or a managed VPN; verify no stale advisory.
- Verify installer Start menu shortcut points to the new separate edition.

DIRECT OPTIMIZE WINDOWS CHECKLIST
[ ] Apply Quick Optimize; verify each reported setting and restore it.
[ ] Enable and restore each visual effect; verify live setting and restart.
[ ] Verify maximum AC CPU setting using powercfg; restore original value.
[ ] Disable each supported startup entry, restart RouteX, restore exact value.
[ ] Modify a managed startup entry externally; verify conflict and no overwrite.
[ ] Quick Clean: test locked files, open browser, empty categories and totals.
[ ] Test and apply DNS on a supported adapter; cancel and verify no mutation;
    test recovery and failed/inconclusive benchmarks.
[ ] Verify Smart Optimize DNS opt-in and protection when a VPN is active.
[ ] Confirm manual settings are hidden by default and do not launch Settings.
```

### Native startup regression

CI also invokes `RouteX.exe --startup-test` in an isolated runner directory. The hidden native window uses the actual message loop and engine startup sequence. It must reach ready state without a fatal global startup warning within 180 seconds. Optional unavailable system checks remain reviewable; this does not replace interactive testing or confirm every optimization on physical hardware.


### Adapter optimization (RSS) — manual Windows validation

- Test the read-only status on a supported disabled adapter, an enabled adapter, a non-RSS adapter, and with multiple routes or a VPN. Confirm unsupported/ambiguous status remains local to the page.
- With an expendable test system, disconnect VPNs, close games and launch as administrator. Record the original RSS state with Windows NetAdapter cmdlets. Enable via RouteX, verify the recovery record and configured value, then restore. Verify the original state again. A driver restart may be necessary; RouteX does not request one.
- Repeat with a simulated missing adapter and verify the record survives. Do not claim a throughput or latency gain without same-workload before/after device measurements.

## Before / after network benchmark (beta.14)
- Open Internet, select Before / after benchmark, and capture the baseline. Wait for 12 fixed-destination ICMP attempts. Verify missing latency shows a dash if there are no replies.
- Apply a chosen reversible change separately and capture the after sample in comparable conditions. Verify export opens the Reports directory and CSV values match the displayed metrics.
- Capture a replacement baseline and verify the old after sample is cleared. Trigger an API failure if safely possible and verify the prior baseline remains visible.
- Enable optional network history, collect readings, and export the history CSV. Confirm empty intervals are blank and measured no-reply intervals are labeled correctly. Disable collection and verify export does not change that preference.
- On a Windows CI runner, run the loopback and report tests documented in the workflow. A loopback pass validates the Windows ICMP API path, not the internet or FPS improvement.

## Benchmark interpretation (beta.15)
- Capture both samples, verify the assessment is visible and included in CSV. Repeat a test with missing replies and verify that no latency improvement is inferred. Small or conflicting changes must not be presented as a guaranteed performance gain.
