# NetPilot

[中文](README.md) | [English](README_EN.md)

**See every route at a glance. Let smart routing work strictly within the exits you trust.**

NetPilot is an Android-first local VPN and proxy client built with **Flutter, Go Core, and an embedded Mihomo data plane** (with source builds available for Ubuntu Linux and Windows). Import your own Clash / Mihomo profile to visualize live connections on an interactive route map, understand why each destination took a specific exit, and—only where you explicitly grant permission—let NetPilot pick healthier paths for new connections based on real traffic performance on your current network.

> **Project Status (Preview)**: NetPilot is a personal open-source project shared with the community. It **does not sell or provide proxy nodes, subscriptions, or cloud accounts**. The project is currently in **Preview**: GitHub Releases provide a signed Android **ARM64 (`arm64-v8a`, Android 7.0 / API 24+) APK**. Please back up your profiles before upgrading and keep mission-critical networks on a proven setup.

<p align="center">
  <img src="ui/flutter/test/goldens/atlas_passport_landscape_home.png" width="72%" alt="Wide foldable layout showing the live route map, throughput sparklines, and recent connections">
  <img src="ui/flutter/test/goldens/atlas_slab_changed.png" width="23.4%" alt="Phone view comparing the original configured exit with the actual exit selected by NetPilot">
</p>

<p align="center">
  <em>Blue lines indicate proxy paths, green indicates direct paths, violet highlights routes optimized by NetPilot, and red dashed lines flag timeouts or issues. Tap any violet badge to compare the original exit with the actual exit side by side.</em>
</p>

[Why NetPilot?](#why-netpilot) · [Quick Start](#quick-start) · [Features](#feature-overview) · [Architecture](#architecture) · [Build from Source](#building-from-source) · [Privacy](PRIVACY.md)

---

## Why NetPilot?

Traditional rule-based proxy clients are powerful, yet everyday use often runs into recurring friction:

| Everyday Friction | How NetPilot Solves It |
| --- | --- |
| **Scrolling through raw connection logs**: Hard to tell at a glance which exit an app actually used or which connection stalled | **Interactive Live Route Map**: Traces `Device → Exit / Direct → Destination` visually, with one-tap filters for *Smart routes* and *Needs attention*, adapting seamlessly across phones, foldables, and wide screens |
| **Manual node benchmarking after switching Wi-Fi or cellular**: A group's default node slows down on a new network, forcing manual speed tests | **Traffic-Driven Smart Routing**: Tracks first-byte latency, post-TLS-handshake response time, and sustained download throughput per `current network × destination` to rank allowed exits for new connections |
| **Blind auto-switching breaking sensitive routes**: Global auto-selection can accidentally reroute region-locked services or internal gateways | **Original YAML Authority + Scoped Grants**: Unapproved traffic follows your imported YAML 100%; `REJECT` rules, LAN boundaries, and manual locks always win, while group switching and `Proxy ↔ DIRECT` require separate opt-in |
| **Waiting out full timeouts when a primary node hiccups** | **Bounded Pre-Payload Fallback**: Authorized new TCP connections can try up to 3 paths before sending application bytes (including cold TLS `ClientHello` racing); active application payloads are never replayed |
| **Hand-editing giant subscription YAMLs for quick fixes**: Fixing one broken domain means editing raw YAML that gets overwritten on refresh | **Non-Destructive Rule Overlays & Drafts**: Pin exits, define candidate sets, or save site repairs as a separate overlay preserved across subscription updates, backed by 5-version profile history |
| **"VPN says connected, but the site still fails"**: Unclear whether TUN, DNS, the proxy node, or the remote service is at fault | **Evidence-Driven Diagnostics**: Separates TUN/Mihomo health, `RoutePlan` state, candidate probes, and real bidirectional traffic, paired with an isolated **Access Check** tool |

---

## Key Highlights

### 1. Respects Your Original Profile Semantics

- **Zero silent overrides**: Newly imported YAML profiles and subscriptions behave exactly as written—fixed exits, manual selections, and native proxy groups work out of the box. Picking a strategy preset or restoring an older profile never silently grants rerouting permissions.
- **Granular opt-in**: Under **Setup → Smart routing**, choose which concrete rules (such as `MATCH` fallback, domain suffixes, or rule-sets), proxy groups, or exact destinations may use adaptive routing, with independent toggles for intra-group switching, `Proxy → DIRECT`, and `DIRECT → Proxy`.
- **No hardcoded vendor or region bias**: Scoring uses observed connection and transfer behavior on your active network rather than node names or regions. Choosing a group member or tapping *Select fastest* saves your group default across reconnects while keeping valid smart-routing permissions intact.

### 2. Zero-Interruption Route Updates

- Updating route preferences or path health does **not** tear down the Android TUN interface or trigger a full Mihomo reload.
- Go Core compiles fresh `PathHealth` observations and authorized candidates into an immutable `RoutePlanSnapshot` published straight to the data plane.
- Active downloads and long-lived sockets stay connected on their existing path. Turning off *Allow NetPilot routing* immediately clears the snapshot so subsequent connections follow pure YAML rules.

### 3. Safe, Bounded Handshake Racing & Fallback

- **Pre-payload TCP & TLS racing**: Within a bounded 6-second budget, authorized new TCP connections can try up to 3 qualified candidates **before any application data is transmitted**. Eligible cold TLS `ClientHello` handshakes can race across primary and backup paths; the first valid handshake wins and remaining sockets close cleanly—never replaying stateful login, payment, or upload requests.
- **Careful UDP & QUIC handling**: Ordinary UDP sessions stick to a single association. Only eligible unanswered QUIC `Initial` handshakes may retry sequentially (buffering at most 4 Initial datagrams / 8 KiB total, closing the previous socket first, and disabling retry whenever `0-RTT` is detected).

### 4. Layered Diagnostics & Isolated Access Check

- A running VPN service or a green latency probe does not guarantee that real application traffic can reach a service. NetPilot displays platform TUN/Mihomo state, `RoutePlan` reasoning, candidate probes, and actual connection byte counters separately.
- From **Access**, pick any recent destination or enter a `domain / IP / URL` to run an **Access Check**—sending no cookies or user credentials, with optional **pinned public IP** testing that preserves the original SNI and system TLS certificate verification.
- Once a working alternative is verified, apply a **5 / 15 / 30-minute temporary route** or review and save a **persistent target repair**.

### 5. 100% Local-First Privacy

- No NetPilot cloud account, no analytics SDK, no ad SDK, and no background telemetry service.
- Profiles, policies, rule overlays, and bounded runtime observations live strictly in Android app-private storage or your desktop user profile; everyday screens redact node secrets and subscription tokens.
- Diagnostic exports offer both redacted summaries and full context under your explicit control. See [PRIVACY.md](PRIVACY.md) for details.

---

## Quick Start

[Download the Android ARM64 APK](https://github.com/seanbao/netpilot/releases/latest) · Android 7.0 or later

GitHub builds use the NetPilot release certificate starting with v0.1.2. If you have a test build signed with the previous key, export each profile outside the app and check that you can read the backups before uninstalling. Uninstalling clears local app data.

<details>
<summary>Verify the APK signature</summary>

Run `apksigner verify --print-certs NetPilot.apk` with the downloaded file name. Check that verification succeeds and that the signing certificate's SHA-256 fingerprint matches the value below.

```text
a0416229fe7ebc62964bc74c516f8c34ba8c705997be535e595f0af1e5a8e101
```

</details>

1. **Import a profile**: Go to **Setup → Add profile** to import a Clash/Mihomo YAML file, paste or scan an HTTPS subscription (`clash://` and `netpilot://` supported), or restore a NetPilot backup. Review the preview and save.
2. **Connect & explore the map**: Tap **Connect** and approve Android's VPN prompt. Use a few apps or websites, then tap any branch on the live route map to inspect its matched rule, exit node, and traffic volume.
3. **Enable smart routing where you want it**: Tap **Choose rules** in the onboarding prompt (or visit **Setup → Smart routing**) to select which rules and exits NetPilot may optimize—or tap **Use original rules for now**.
4. **Troubleshoot slow or broken sites**: Open **Access**, search for the domain or address, and tap **Check access** to pinpoint the failure stage and apply a temporary or saved route repair.

---

## Feature Overview

| Area | Capabilities |
| --- | --- |
| **Profiles & History** | Import, edit, preview, and export raw YAML; pre-save impact review; unencrypted single-profile local backups; up to 5 retained versions per profile for quick rollback |
| **Subscriptions & QR** | `clash://` / `netpilot://` links, Android camera/gallery QR scanning, file/text share import, and subscription QR sharing; opt-in periodic checks for public HTTPS sources and manual checks for trusted LAN HTTPS sources (always previewed before applying) |
| **Smart Routing** | Versioned built-in presets (Balanced, Low Latency, Stability, etc.) and custom parameters; rule, group, and exact-target permissions; per-network health memory and automatic cooldown expiry |
| **Rule Overlays & Drafts** | Separate fixed-exit and candidate-exit overlays (up to 8,192 user rules across main and sub-rules), temporary/persistent target repairs, and revision-fenced local rule drafts |
| **Observability & Checks** | Pinch-to-zoom live route map, original-vs-actual exit comparison, session routing wins, user-initiated target checks, batch group probing, and summary/full diagnostic export |
| **LAN Proxy Sharing** | Share local HTTP / SOCKS5 proxy access on a trusted LAN with an instant connection QR code for peer devices |
| **Android Integration** | `VpnService` external TUN, foreground notification with quick Disconnect, Quick Settings tile, per-app VPN inclusion/exclusion, Android 10+ `UID` / `PROCESS-NAME` YAML routing for verifiable app owners, and system Always-on VPN support |
| **Bilingual Single-Theme UI** | Cohesive light terrain canvas with high-contrast semantic colors, icons, and text; switch English / Simplified Chinese in Settings; responsive layouts for phones, foldables, tablets, and desktop |

For a complete breakdown of capabilities and current limits, see [Product Capabilities](docs/product-capabilities.md).

---

## Supported Platforms

| Platform | Status & Capabilities |
| --- | --- |
| **Android** (Primary) | Android 7.0 (API 24)+. Signed `arm64-v8a` Preview APK published on GitHub Releases with full `VpnService` TUN, live route map, smart routing, per-app scope, and Quick Settings integration. |
| **Ubuntu Linux `amd64`** | Desktop Preview (build from source). Local HTTP/SOCKS5 proxy, GNOME/KDE system proxy, and system tray. The `.deb` package includes optional per-user Polkit authorization (`netpilot-tun-launch`) for TUN mode with live `systemd-resolved` DNS status. |
| **Windows `x64`** | Desktop Preview (build from source). Portable ZIP with local HTTP/SOCKS5 proxy, system proxy, and Win32 tray; Inno Setup installer for `Program Files` deployment supporting elevated Wintun TUN mode and `clash://` / `netpilot://` link registration. |
| **macOS** | No client currently available. |

---

## Architecture

NetPilot separates UI presentation, routing policy, platform lifecycle, and packet forwarding into four clean layers communicating over a typed `control.v1` Protobuf binary contract:

```text
Flutter UI (Shared Android / Linux / Windows workspace, route map, and drafts)
    │
    │  control.v1 (Typed Protobuf binary envelopes & durable mutation receipts)
    ▼
Go Core (Profile validation & SQLite · Scoped grants · PathHealth · RoutePlanSnapshot)
    │
    ▼
Platform Host
  ├─ Android Host: VpnService · External TUN · Underlay & DNS sync · Durable recovery
  └─ Desktop Daemon (netpilot-desktopd): Local IPC · HTTP/SOCKS5 · OS proxy · Polkit/Wintun TUN
    │
    ▼
Embedded Mihomo (Pinned v1.19.28 fork + NetPilot RoutePlan & connection observation patches)
```

For control flows, state ownership, and how an individual connection is matched and routed, see [Architecture & Routing Internals](docs/architecture.md).

### Repository Layout

| Path | Description |
| --- | --- |
| `cmd/netpilot/` | Development CLI for importing, validating, and compiling profiles |
| `cmd/netpilot-desktopd/`, `internal/desktophost/` | Linux & Windows desktop daemon, authenticated local IPC, proxy, TUN, and OS integration |
| `internal/` | Go Core packages: Clash/Mihomo importer, compiler, policy catalog, adaptive routing, and SQLite storage |
| `mobile/` | Go Mobile bridge (`control.v1` entry point and narrow Mihomo runtime adapter) |
| `ui/flutter/` | Shared Flutter application, Android native host (`ui/flutter/android/`), and Linux/Windows native runners |
| `contracts/` | `netpilot/v1` Protobuf schemas, descriptor fingerprints, and cross-language ProtoJSON fixtures |
| `third_party/mihomo/` | Version-pinned embedded Mihomo source tree with NetPilot data-plane patches (`NETPILOT_PATCH.md`) |
| `fixtures/` | Sanitized public YAML and contract test fixtures |
| `scripts/` | Toolchain setup, AAR/APK and desktop packaging, architecture boundary checks, and repository hygiene gates |
| `docs/` | [Documentation index](docs/README.md), [Architecture](docs/architecture.md), [Product capabilities](docs/product-capabilities.md), and Profile schema |

---

## Building from Source

### Pinned Toolchain

| Component | Version |
| --- | --- |
| Host Go | `1.25.5` |
| Android AAR Go | `1.26.8` (installed via `make android-go-toolchain`) |
| Flutter / Dart | `3.44.4` / `3.12.2` |
| JDK | `17` |
| Android SDK / Build-Tools / NDK | `API 36` / `36.0.0` / `29.0.14206865` |
| `protoc` | `3.20.1` |

On Linux, run `source scripts/env.sh` to load the pinned toolchain paths (set `FLUTTER_STORAGE_BASE_URL` or `NETPILOT_USE_CN_MIRROR=1` if you use a mirror).

### Common Commands

```bash
# 1. Build and run the development CLI (compiled output requires a private file path)
make build
bin/netpilot import fixtures/mihomo/basic.yaml
bin/netpilot compile fixtures/mihomo/basic.yaml --out /tmp/netpilot-basic.mihomo.yaml

# 2. Build the Android ARM64 Debug Preview APK
# Output: ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk
make apk

# 3. Build a signed Android ARM64 Release APK using external keystore credentials
make release-signing-env
make release-apk-arm64

# 4. Build the Ubuntu Linux amd64 desktop bundle and .deb package
make desktop-linux
make desktop-deb-linux

# 5. Run Go tests, script checks, or the full offline no-device verification gate
make test-go
make test-scripts
make verify-local
```

On a native Windows `x64` workstation with Flutter and Visual Studio C++ build tools installed, build the portable ZIP and `Program Files` installer with PowerShell:

```powershell
.\scripts\package_desktop_windows.ps1 -BuildInstaller
```

> **Physical-device testing note**: Never commit real proxy YAML files into the repository. Device smoke gates accept an external file via `NETPILOT_PRIVATE_YAML=/abs/path/profile.yaml` and should only be run against a dedicated disposable test device.

---

## Documentation & License

- **Technical Docs**: [Documentation Index](docs/README.md) · [Architecture & Routing Internals](docs/architecture.md) · [Product Capabilities](docs/product-capabilities.md) · [Flutter App Guide](ui/flutter/README.md)
- **Privacy & Source**: [Privacy Notice](PRIVACY.md) · [Corresponding Source Guide](SOURCE.md)
- **License**: NetPilot-owned source code and documentation are distributed under **[GPL-3.0-only](LICENSE)**. Embedded Mihomo and other third-party components remain governed by their respective licenses as documented in **[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)**. Use NetPilot only with profiles and networks you are authorized to access.
