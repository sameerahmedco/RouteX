<div align="center">
  <img src="docs/banner.svg" width="100%" alt="RouteX — Performance without guesswork">
  <p><strong>Native Windows PC performance and network optimization toolkit.</strong></p>
  <p>Windows 10/11 x64 · C++ desktop UI · Go engine · v0.1.0-beta.15</p>
  <p><a href="#get-started">Get started</a> · <a href="#features">Features</a> · <a href="#build-from-source">Build from source</a> · <a href="#github-pages">Product website</a> · <a href="#releases">Releases</a></p>
</div>

## Performance without guesswork

RouteX brings PC care, resource monitoring, workload prioritization and network diagnostics into a native desktop interface. It is built around measured results and recoverable settings — not guaranteed FPS or ping multipliers. No RouteX account is needed for local PC tools.

## Single-executable release

Download one `RouteX.exe` from Releases. The native interface, Go engine, icon and artwork are embedded; no installer or adjacent RouteX files are needed. The engine is staged in a fresh per-launch Local AppData directory and removed after normal shutdown. Optional PresentMon, WireGuard and authorized relay configurations are still required for their respective features.

## Network benchmark and reports

Open **Internet → Before / after benchmark**. Capture a baseline of 12 ICMP requests to the fixed destination `1.1.1.1`, apply your chosen optimization separately, and capture the after sample under comparable network conditions. See reply count, no-reply rate, mean, median, P95 and adjacent successful-reply jitter. The two samples are kept only for the current engine session; a replacement baseline clears its old after sample. Export an optional CSV to the local Reports folder. Failed system calls preserve earlier samples and do not count as lost packets. A no-reply rate is not game packet loss, and these measurements cannot prove causal performance gains. The comparison now includes a conservative interpretation of median latency, P95 and jitter, both on screen and in the CSV. Incomplete replies, conflicting changes and small differences are flagged rather than presented as a successful boost.

Open **Internet → Network history → Export history CSV** to export all 96 fifteen-minute slots of optional locally collected history, including reply counts, average and peak latency, and no-reply percentage. Empty intervals are marked `No samples`, not 0 ms or 100% loss. Exporting does not send network requests, enable history, or change Windows settings.

## Optimization and recovery history

Open **Settings → Optimization & recovery history**. The optional local journal keeps the last 40 completed requests for supported optimization, restoration and selected measurement tools. It records a UTC time, a fixed operation label and a broad result only. `Returned` means the tool responded, not that a setting changed or performance improved. Partial, warning and failed responses are identified separately. No input parameters, app names, credentials, network addresses or raw error details are saved in this history. Pause saving or clear the history independently of saved recovery records. Requests rejected by the pipe before dispatch, background recovery polls and operations performed outside RouteX are not logged.

The recovery panel inspects saved local recovery files, not live Windows settings. A record may be stale or invalid; open the relevant tool to verify and restore. Windows QoS limits have a separate shortcut because they are stored in Windows itself. Clearing the journal never removes recovery records.

## Reversible network adapter optimization

Open **Internet → Live traffic → Network adapters → Adapter optimization**. RouteX checks Receive Side Scaling (RSS) capability on a single physical IPv4 default adapter. If the driver reports RSS is disabled and administrator access is available, you can explicitly enable it. The original disabled configuration is journaled against the adapter GUID before mutation, then checked again after the supported Windows cmdlet returns. Restore from the same page. No automatic adapter restart is requested; the driver may require a restart before a change takes effect. Unsupported adapters, ambiguous default routes, domain-joined PCs and tracked VPN sessions are not modified. This is not a guaranteed latency or FPS improvement.

## Gaming, Streaming and Productivity modes

Open **PC Care → Workload modes**, select a mode and review the proposed changes before applying. Gaming selects Light or Balanced using the current hardware recommendation; Streaming switches to Light (restores unneeded preset-owned AC processor settings while retaining light visual preferences); Productivity switches to Standard (restores preset-owned settings without applying new ones). No mode automatically changes streaming app priorities, closes applications, switches network routes or modifies upload limits. Separate power-plan changes, individual and legacy tuning, and linked priority sessions remain independent. Manual Light, Balanced and Maximum presets remain available. Each mode provides a shortcut to related workload tools.

## Hardware-aware Quick Optimize

- PC Care recommends Light or Balanced from recent CPU, GPU and memory readings and a read-only Windows AC-power check. Balanced needs six spaced high CPU samples, known GPU load below 85%, memory usage below 85%, at least 4 GB RAM and confirmed AC power. Missing, old or discontinuous data recommends Light. Maximum remains an explicit manual selection.
- Quick Optimize shows the recommendation and its reason before confirmation; it uses the existing journaled preset engine, including restoration of unneeded preset-owned settings. Individually owned changes remain protected. Select recommended on the Presets page only changes the selection, not Windows settings.
- These are conservative heuristics, not a temperature measurement or an FPS prediction. Compare frame times and restore changes that do not help.

## Latest reliability improvements

- Temporary engine contention no longer stops FPS capture or discards the last measured sample. A later sampling cycle can continue; genuine dependency and system errors still stop the capture.
- Busy status checks retain the last known tracked priority and VPN state rather than pretending that a recovery or disconnect occurred.
- Priority recovery and the opt-in VPN watchdog retain overdue deadlines until the engine is available, before optional monitoring polls. A successful retry clears its own resolved feature error. Settings changes are never automatically replayed.

- Feature pages selected during the initial system checks load automatically when the engine is ready; reopening the page is no longer necessary.
- Elapsed-time status scheduling keeps overdue PC, game, power and VPN reads eligible after a busy cycle, with one optional read at a time and fair rotation. Unrelated pages and a hidden idle window skip unnecessary PC sampling. Opt-in game detection, managed VPN checks, priority recovery and passive network throughput monitoring remain active.
- Native graphics backing surfaces are released on minimize/tray hide and recreated on restore. Mouse tracking is registered once per pointer entry; navigation clears stale click targets until the new page is drawn.
- An unresponsive startup check has a 60-second per-request deadline. RouteX identifies the specific failed operation, closes its input pipe and waits for the engine to finish. It does not force-stop an operation or silently replay settings changes.
- A second Windows CI test exercises the actual native window and message loop, including sequential startup checks and persistent fatal error detection. This is separate from the 23-operation pipe smoke test.

## Workload Profiles update

- **Saved pairs:** open FPS & network boost, select Pair on a supported background app and Save pair on the workload. Local preferences contain only allowlisted executable names, not process IDs or paths. On the next run, Load pair selects a matching currently visible normal-priority background app; confirm Start linked boost to apply. Forget removes the preference without changing Windows. If the saved app is not listed, open it and refresh (the list shows up to four foreground and two background apps).
- **Adapter health:** Network adapters now displays Windows-reported receive/transmit link speeds and per-sample error/discard counter changes. Counter resets and unavailable readings remain unknown. These are local interface statistics, not ISP capacity or internet packet loss; this monitoring view does not change adapter driver settings. The separate Adapter optimization page is opt-in.
- **Measurement efficiency:** automatic PC and Home ping polling pauses while FPS capture is enabled or finishing; passive live traffic, explicit diagnostics and priority recovery continue. When the performance lab is visible, the app list refreshes periodically outside capture. Home exposes a direct shortcut to active boosts.
- **Safer congestion advice:** no cap recommendation when latency remains unstable in the recovery tail, even when the recovery median looks normal.

## Adaptive performance update

- Optional linked foreground and background CPU priority sessions. Changes are journaled and verified; a failed second change triggers rollback. When the boosted workload exits or its priority is externally changed, recovery checks can restore the background priority while RouteX runs (approximately every 15 seconds), or when reopened. No background service runs while closed.
- Hardware guidance uses current CPU, GPU and memory measurements; sustained graphics pressure requires distinct samples. GPU driver settings are not changed automatically.
- FPS comparisons reset on game changes. Export same-game baseline and current measurements to a local CSV in Reports, including average FPS, 1% low, P95/P99 frame times and slow-frame share. Both captures need at least 100 frames. This is a comparison, not a controlled benchmark.
- Lower idle polling frequency, and skip the optional upload test if idle latency already shows loss, errors or substantial tail variation.

## Stability update

- **Diagnose** is the default Smart Optimize preset: current-path, DNS, storage and power checks without settings changes. Choose Optimize or VPN only explicitly to apply changes.
- **Frame stability** adds P99 frame time and share of frames above 50 ms, with both baseline and comparison requiring 100 frames.
- **Priority session recovery** clears confirmed exited or replaced processes while retaining ambiguous recovery records.
- **Route quality** refuses small packet-loss gains with large latency regressions and verifies against the original path after reconnecting.
- **Tail latency** identifies spikes without automatically recommending caps from inconclusive samples.

## Features

| Capability | What RouteX actually does |
| --- | --- |
| **CPU focus boost** | Raise an eligible user-owned workload from normal to above-normal priority and verify the change. |
| **Background CPU relief** | Lower one eligible optional background app; save and reload a workload-specific pair, and restore both original priorities. |
| **FPS baseline** | Compare average FPS, 1% low FPS and P95/P99 frame time and slow-frame share in supported games using optional PresentMon. |
| **Performance profiles** | Hardware-aware Light/Balanced recommendation; supported reversible AC power and Windows visual settings; Maximum remains manual. |
| **Congestion diagnostics** | Bounded upload latency test with idle/loaded/recovery medians and loaded P95; optional measured cloud-sync upload limits. |
| **Route comparison** | Compare the current path and authorized WireGuard configurations using loss, P95 latency and jitter. Recheck stability after selection. |
| **Network dashboard** | Live adapter traffic, driver-reported link rates and counter deltas, latency, optional local history, DNS and browsing checks, proxy and VPN controls. |
| **PC care** | Resource monitor, selected startup controls, bounded cleanup, and optional scheduled review. |

## Get started

1. Restore any active RouteX VPN, DNS, proxy, adapter RSS settings, upload limits, priority sessions, power and tuning settings from an earlier build, then exit.
2. Download `RouteX.exe` from GitHub Releases, optionally verify the detached `RouteX.exe.sha256` checksum, and double-click the EXE. No extraction or installer.
3. Open **FPS & network boost** from Home, PC Care or Internet. Open **Smart Optimize → Diagnose** for read-only checks. Start with measurements and restore changes after evaluating the results.

**Requirements:** Windows 10 or 11 x64; administrator approval for some operations. For FPS capture, obtain the official PresentMon console binary and name it `PresentMon.exe` beside RouteX. For authorized VPN routing, install official WireGuard and import trusted configs. No hosted relay infrastructure is included; a VPN is not a guaranteed speedup or kill switch.

See the consolidated [feature reference](manual/REFERENCE.md) and [Windows device validation checklist](manual/WINDOWS-TESTING.md).

## Build from source

Requirements: Go 1.23+, LLVM (`clang-cl`, `lld-link`, and for UI logic tests `clang++`), Python 3, and Bash on Linux. The native GUI uses the included minimal Win32 declarations and import-library definitions. No third-party Go modules are required.

**Linux cross-build (Windows x64 desktop)**

```bash
./build-cross.sh
```

**Windows x64** (LLVM, Go, Python available on PATH)

```bat
build-windows.cmd
```

The scripts produce one `RouteX.exe`. Run `python tools/package_release.py` to stage the executable and detached checksum in `dist/`. Relay administration utilities are separate source-only server tools; see `python tools/build_desktop.py --help` for the optional relay-tools build.

## Verification

```bash
(cd core && go test ./... && go vet ./...)
python3 native/tests/check_ui.py
./build-cross.sh
```

The native UI test exercises geometry, navigation and request dispatch with mock Win32 calls on Linux; it does not render actual Windows pixels. GitHub Actions runs these checks, cross-builds the single executable, and gates release creation on a Windows smoke test of that exact artifact. The Windows smoke test checks startup and selected read-only calls; it does not establish full device-level functionality, permissions, QoS enforcement, anti-cheat compatibility or measured gains. See [Windows testing checklist](manual/WINDOWS-TESTING.md).

## Troubleshooting an engine or feature error

- Close the previous RouteX window normally (including its notification-area icon), allowing recovery to finish, and then open the new executable. Do not delete saved recovery records or turn off Windows Security.
- If an operation fails, click **Error details** on the status bar, or open Diagnostics > Last error. Copy or screenshot the tool, code, message and hint. A Windows launch error identifies its startup stage and numeric error code. If the engine is offline, subsequent clicks no longer discard the original failure.
- Startup checks are serialized; automatic background polling waits for the initial checks. The embedded engine uses separate standard-error and JSON-response streams. Optional PresentMon and WireGuard requirements still apply.
- For CI, `python3 tools/test_pipe.py` tests the compiled Go engine over process pipes on Linux. `tools/windows_smoke.ps1` runs 18 read-only calls against the exact Windows executable in an isolated runner data directory. Windows-only mutation, external VPN, FPS and hardware tests are still separate manual release gates.

## Architecture

```text
RouteX.exe (native C++ / Win32)
    └── embedded Go engine (private pipe; temporary runtime file)
            ├── Windows process, power and network APIs
            ├── measured network diagnostics
            ├── optional PresentMon / WireGuard
            └── local recovery records for managed changes
```

## Startup recovery

RouteX now distinguishes the embedded engine from individual system checks. Failed optional status checks appear under **Review checks**, not as a permanent global error; **Retry checks** repeats the initial read-only checks. A successful check clears its own warning. For a real offline engine, **Retry engine** becomes available only after the previous engine and reader have stopped; the original error remains available under **Error details**. A specific previous-engine lock conflict is retried automatically at most twice, after the old engine exits. Other startup failures are not retried automatically. Initial checks show their progress. VPN and recovery warnings are not suppressed, and saved recovery records are never deleted by retrying.

## Releases

The main interface now activates controls on click release, supports Enter or Space on keyboard-focused controls, and cancels held presses when the page or control state changes. Drawing resources use a bounded cache to reduce repeated GDI object creation.

**v0.1.0-beta.15** is a development beta. See [versioned release notes](releases/v0.1.0-beta.15.md). On GitHub, use **Releases** in the repository sidebar and download `RouteX.exe`. The matching `.sha256` asset is optional verification metadata, not a runtime file. Do not download the automatic source-code archive to run RouteX.

The repository includes a tag-triggered workflow that builds, validates and uploads a **draft prerelease** for owner review. It does not overwrite published versions or publish automatically. Run `python tools/check_release.py` from the extracted source directory to validate the current version and get its exact Git tag commands before uploading. See [Publishing instructions](PUBLISHING.md) for the complete release checklist.

## GitHub Pages

The product website includes five responsive pages: overview, complete feature directory, download and release center, and setup/support documentation. The [Pages workflow](.github/workflows/pages.yml) creates the release catalog from actual published GitHub releases (including prereleases), generates the consolidated reference, and deploys the site. No owner or repository URL is hard-coded. Choose **Settings → Pages → Source → GitHub Actions** and run **Publish RouteX product website**. After publishing a release, re-run the website workflow if necessary. [Publishing instructions](PUBLISHING.md) describe first and future releases.

## Privacy and safety

RouteX is designed around local operation; optional diagnostics contact external endpoints, and imported VPN configurations may route traffic via a third-party provider. It does not inject into games, patch game memory, set real-time process priorities, or disable security software. Changes can affect heat, battery life, app responsiveness or connectivity. Restore before removing or updating the executable. Review [SECURITY.md](SECURITY.md) for responsible reporting.

## Project status and licensing

Development build. No benchmarks or third-party performance claims are supplied. A distribution license has not been selected; the repository owner should choose one and review rights to all included assets before public release. See [LICENSE-NOTICE.md](LICENSE-NOTICE.md).
