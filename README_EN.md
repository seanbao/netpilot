# NetPilot

[中文](README.md) | [English](README_EN.md)

**See which path each connection takes. Let NetPilot choose among the exits you trust.**

NetPilot is an Android-first VPN client. Import a Clash/mihomo profile and follow connections from
your device to their destinations. New connections follow your rules by default. Once you grant
permission, NetPilot can use recent results for that destination on the current network to choose
among the exits you allowed. You supply the nodes and subscription.

**Android Preview** · The only installer attached to GitHub Releases is a signed **ARM64
(`arm64-v8a`) APK** for Android 7.0 (API 24) or later. Check the file's SHA-256 against the release
notes before installing. The app is in Preview and test coverage is not yet comprehensive. Back up
your profile before upgrading and keep critical networks on a verified setup.

<p align="center">
  <img src="ui/flutter/test/goldens/atlas_passport_landscape_home.png" width="72%" alt="Wide foldable with a route map, live traffic and recent destinations">
  <img src="ui/flutter/test/goldens/atlas_slab_changed.png" width="23.4%" alt="Phone comparing the original exit with the exit used">
</p>

*Sample connections rendered by the Flutter UI tests. Violet marks an exit change. Tap the badge to compare paths.*

[First connection](#your-first-connection) · [Privacy](PRIVACY.md) · [Corresponding source](SOURCE.md) · [Capabilities and limits](docs/current-capability-audit.md)

## Your first connection

1. Choose **Setup → Add profile**. Import YAML, an HTTPS subscription or a NetPilot backup, review the preview and save.
2. Tap **Connect** and approve Android's VPN request. Open a site or app and tap its path on the map to inspect the rule and exit.
3. Tap **Choose rules** to review which rules and exits can use smart routing, or tap **Use original rules for now**. Choosing a group default keeps smart routing active within existing permissions. Use a fixed rule when you need a specific exit.
4. If a request fails, search **Access** for the domain, IP or URL. Open a record and tap **Check access**, or choose **Check this address** if there is no match. Review the host and port, tap **Start check**, then retry in the original app.

## Platforms

| Platform | What you can use |
| --- | --- |
| Android | Primary VPN client with `VpnService` and an external TUN. Choose which apps enter the VPN. On Android 10+, YAML `UID` and `PROCESS-NAME` rules can select an exit when Android can verify the connection owner. System Always-on VPN and Android-managed lockdown are integrated. Reboot and lockdown still need physical-device acceptance. |
| Ubuntu Linux amd64 · build from source | Local HTTP/SOCKS5 proxy, GNOME/KDE system proxy, tray and close-to-tray. The `.deb` provides the optional per-user Polkit grant for `netpilot-tun-launch`. TUN mode reports live `systemd-resolved` DNS status. |
| Windows x64 · build from source | Local HTTP/SOCKS5 proxy, system proxy and Win32 tray in a portable ZIP. The Inno Setup installer places the bundle in Program Files for elevated Wintun TUN mode. The app can register `clash://` and `netpilot://` links. |
| macOS | No client is currently available. |

Host tests exercise the code. Package checks inspect the built files. Native installation, OS integration, privilege prompts and real traffic need acceptance on the target OS with that exact package.

## Pain points NetPilot addresses

| Example pain point | How NetPilot responds |
| --- | --- |
| An enterprise profile contains direct access, a headquarters gateway, and two branch gateways. After switching Wi-Fi, the user still has to benchmark and change the proxy group manually. | For new connections, NetPilot starts with the profile’s preferred path and uses recent results on the current network to choose among the alternatives you allowed. |
| The primary gateway temporarily fails. Applications wait for a timeout until the user changes a node or restarts the VPN. | For an authorized TCP connection, NetPilot can try a limited number of alternatives before sending application data. Changing the order keeps the TUN running. |
| Android reports that the VPN is running, but an enterprise domain is unreachable and the user cannot tell whether TUN, DNS, Mihomo, the path, or the remote service is responsible. | NetPilot separates VPN/TUN/Mihomo state, candidate probes, and real connection evidence, then presents a next diagnostic action. |
| A YAML or subscription rule covers a destination, but its selected outbound cannot serve it. | Without permission, preserve the original outbound and offer diagnostics. Explicitly granted concrete rules or final fallback may improve within actual group constraints and separate cross-boundary permissions; rejection, locks and local boundaries remain enforced. |

## Core advantages

### Preserve the original profile semantics

A new profile follows its original rules. Fixed exits, manual selections and automatic groups keep working as configured. To let NetPilot try another exit, review the rule, destination or group and confirm the allowed paths. Rejection rules, local-network boundaries and your locks take precedence. Choosing a preset or importing an older profile never grants new permissions.

Picking a member or the fastest node sets the group default across reconnects. NetPilot can still use another group member or a direct path when your existing permissions allow it. Resetting the default restores the profile's choice and keeps those permissions.

### Connect, Access and Setup share the same settings

Use Connect to manage the connection, Access to review a visit and Setup to maintain the profile. Changes you confirm in one view are visible in the others.

### Explainable route selection

A RoutePlan includes the primary path, fallbacks, reason, evidence, network context, and expiry.
The UI distinguishes desired policy, applied state, and actual connection results.

### Update paths without interrupting the VPN

Path-health and ranking changes publish a new route plan. They do not rebuild the
TUN or fully reload Mihomo for every sample. Health evidence influences routing only within the
current policy TTL. Failure cooldowns end relative to the actual failure time; refreshing does not
extend them. Expired evidence needs new observation, and selection stays within authorized paths.

Turning off “Allow NetPilot routing” clears the active route plan, so subsequent
connections follow imported YAML only. Advanced policy details show how YAML, explicit rules,
RoutePlan, and apply timing relate.

### Bounded fallback

TCP tries a bounded set of alternatives before sending application bytes. Eligible TLS ClientHello handshakes can race, and only the winning path carries application data. Ordinary UDP keeps one association. For an eligible QUIC Initial, NetPilot may buffer up to four Initial datagrams (8 KiB total) and retry sequentially after closing the previous socket. Seeing 0-RTT disables that retry.

### Evidence-oriented diagnostics

NetPilot presents VPN, TUN, Mihomo, candidate probes, and real connections separately. A Running
service does not prove that a business service is reachable, and a successful candidate probe does
not prove browser, Android routing, TUN, or DNS availability.

## Typical scenarios

### You have an enterprise or self-managed profile but do not want to learn every rule first

After the first connection, you can choose which rules may adjust their path. The default rule and earlier domain, domain-suffix or rule-set matches can be reviewed together. Dedicated exits keep their original behavior unless explicitly selected. Rule-mode profiles containing only nodes start with a local direct default and offer individual backup exits. The source YAML is preserved.

Home reports saved scopes and recorded path changes. **Troubleshoot a recent visit** opens the destination, its matched rule and configured exit. Wide windows show the list and detail together. Subscription refreshes retain daily permissions when their rule scope and outbound dependencies can be verified as equivalent.

### Quality changes between authorized gateways

When the Profile already provides multiple paths, NetPilot can combine candidate probes and actual
connection results to update the order used by later connections. Candidate selection never leaves
the paths authorized by the profile and matching rule.

For example, a single `MATCH` rule can send several sites to the same proxy group. You can allow a
direct path while keeping the selected proxy member. Switching members requires separate permission.
NetPilot compares authorized paths for each destination on the current network. Vendor and region
do not affect the score. The original proxy can win. When direct is the only authorized alternative, a new connection
may sample it after a timed, small two-way exchange closes normally on the original proxy. Comparing first-byte latency requires
multiple independent samples. When both paths have enough single-request TLS samples, it can also compare the
wait for the service to respond after the handshake.
Once independent downloads provide enough throughput measurements, later connections can use
the faster exit. A download already in progress keeps its connection.

### Headquarters should be direct while branch services use enterprise gateways

Advanced rules can pin headquarters domains or networks to `DIRECT` and define candidate gateways
for branch services. These rules remain a separate overlay instead of requiring repeated edits to
the entire YAML file.

### The VPN is running but an internal service is still unreachable

Diagnostics inspect runtime resources, RoutePlan, path probes, and actual connections in order,
then provide a next action. Users may export summary or full diagnostics, or clear retained local
diagnostic data before reproducing an issue.

Supported scenarios focus on authorized enterprise networks, remote work, labs, self-managed
devices and services, branch connectivity, and multi-gateway troubleshooting. Users must have
lawful authorization for the profile and target network.

## Capability overview

| Area | Current capability |
| --- | --- |
| Profiles | Import YAML or a backup, review before saving, switch profiles, review changes to a profile and export its raw YAML. YAML and backups can contain credentials. |
| Subscriptions | Open `clash://` or `netpilot://` subscription links, use the copied-link suggestion in an empty form, or share a subscription QR. The QR contains the full URL and may expose an access token. Android also supports camera/gallery scanning and file or text shares. |
| LAN sharing | Enable HTTP/SOCKS5 sharing on a trusted LAN. Other devices can scan the connection QR for the local proxy address and port. |
| Smart routing | **Setup → Smart routing** manages rerouting permissions, safety boundaries and preferences. Confirm the rules, groups or exact destinations that may use alternatives. |
| Rule overrides | Create fixed or candidate rules, review saved repairs and resume drafts. Explicit overrides can match before the original YAML. |
| Paths and access | Search selector members, probe a batch and filter to reachable results. Review a recent visit or start an address check. Session routing wins show observed path choices for the current session. |
| Android VPN | Foreground service, notification Disconnect, Quick Settings, recovery and per-app VPN scope. Public HTTPS subscriptions support opt-in periodic checks. Trusted LAN sources require a manual check. Review changes before applying them. |
| Diagnostics and preferences | Inspect connection records and probes, export a diagnostic summary, and choose English or Chinese in Settings. |

See [Product capabilities](docs/product-capabilities.md) and the
[current capability audit](docs/current-capability-audit.md) for the detailed status.

## Product experience

The UI always uses one NetPilot brand theme. It does not offer day/night, follow-system, or manual
theme switching. A light canvas, white surfaces, and blue actions carry across
the workspace. On the home map, blue shows proxy paths and green shows direct paths. Icons flag problems and rate drops. The mark traces a white N
on dark blue, with a sky-blue dot marking the route’s endpoint.
Color, iconography, and text jointly communicate runtime state; language is changed only in
Settings so one global preference does not have duplicate entry points. Development tests may
explicitly inject a sample Profile, but the production entry point never presents a fake default
configuration.

### Connect

Tap a path to see the observed exit, byte counts and routing evidence. Tap a violet branch’s badge to compare the original and actual exits. Filter by Smart routes or connections to check, then pinch out to open the full map. On narrow screens, follow the lines upward from your device. When space allows, wide layouts use a left-to-right map with details on the right. Resizing preserves the selected connection.

- current Profile;
- current policy;
- a plain-language RoutePlan summary;
- one health conclusion;
- one primary action: Connect, Cancel connection, Disconnect, or Recover; an existing connection can
  still be stopped, cancelled, or recovered while profile loading is incomplete or has failed.

The current policy summary opens the parameter page. Its preset picker updates while open and offers
an in-place retry if loading fails. Confirming a strategy remains bound to the reviewed profile and policy.

### Access

- recent targets, paths, failure stages and traceable evidence;
- user-started target checks; reading a page sends no probe;
- reviewed temporary routes, saved repairs and exact-target grants;
- diagnostic resources, candidate probes, exports and cleanup when needed.

### Setup

- Manage saved profiles, raw YAML, subscriptions, backups and versions.
- Open **Smart routing** to review grants, routing preferences and safety boundaries. On Android, app VPN scope controls which apps enter the tunnel.
- Open **Rule overrides** for static rules, saved repairs and rule drafts.

Secondary pages return to their source; choosing a primary destination only changes navigation.
Connection controls remain independent of editing, loading and review, keeping Cancel, Disconnect
or Recover reachable. Saved settings, applied state and actual access results remain distinct.

To switch saved profiles while connected, select another entry under **Setup → Saved profiles** and confirm. NetPilot checks the destination profile before stopping the current VPN and connecting again. If a newer connection action intervenes or the outcome is uncertain, check the displayed connection status before retrying.

Save an unfinished rule edit as a draft. Open **Setup → Local drafts** to read, copy, or discard it. To resume editing, return to **Rule overrides** in the original profile, restore the draft, review changes and available exits, and submit to apply the rule.

Confirming a new subscription saves its profile and source together. Open **Updates, backups and history** to enable background checks for the current public HTTPS source. For a LAN subscription, select **This URL is on a trusted local network**, then check manually while connected to trusted Wi-Fi or Ethernet. The server must return the profile directly and present an HTTPS certificate Android trusts. The same screen provides backup, restore, and up to five recent versions.
App VPN inclusion/exclusion is in routing settings. Restore and updates require a preview
and confirmation; YAML updates preserve user policies and overlays. Backups are unencrypted and
contain YAML credentials, policies, rules, and app scope. They exclude subscription URLs, UI
preferences, runtime records, and other profiles. Changing app scope re-establishes the VPN.

On Android 10 and above, use YAML rules such as `PROCESS-NAME,com.example.browser,BROWSER-EXIT` or `UID` to route an app to a specific outlet. Android must verify a unique package to match it by name. Connections that require an unverifiable owner are blocked. Preview identifies rules that depend on desktop process paths.

### Settings

- UI language;
- Android Quick Settings guidance;
- data and privacy boundaries;
- diagnostic-data information;
- Preview status and version information.

The Android 10+ source integrates with system Always-on VPN. A system start checks and connects the current saved profile. Android's **Block connections without VPN** setting manages lockdown. Turn off **Always-on VPN** in Android VPN settings before disconnecting or switching profiles. Reboot recovery and lockdown still require physical-device acceptance.

## Not currently provided

- nodes, a subscription marketplace, a proxy service, or a cloud account;
- automatic application of subscription changes;
- cross-device synchronization or long-term cloud history;
- a second Android data-plane engine.

The Android production data plane uses Mihomo only.

## Preview status and test boundaries

NetPilot has host quality gates, static contracts, Go/Flutter/Android unit and integration tests,
and Android artifact checks. These checks do not prove reliability on every device, network, and
profile.

| Evidence | What it proves | What it does not prove |
| --- | --- | --- |
| Source/static checks | Structure, schema, formatting, and compilation boundaries | Runtime behavior |
| Unit/component tests | Module semantics and error boundaries | Android system and real networks |
| Host integration | Go, Flutter, Android JVM, and contract integration | Physical TUN, DNS, and traffic |
| APK/AAR checks | Signature type, ABI, manifest, resources, and hashes | Installed behavior |
| Desktop packages | Contents of the Ubuntu package or Windows archive/installer | Native installation, system proxy, elevation, DNS and traffic |
| One-device evidence | One source, artifact, device, and run window | Other APIs, OEMs, networks, or Release |

Coverage still needs to expand across:

- real traffic through the candidate APK (L4a) and the complete user journey on that same APK (L4b);
- Android APIs, OEMs, cellular, network switching, Doze, reboot, and upgrades;
- IPv6, Private DNS, QUIC, complex providers, and large real profiles;
- long-running stability, memory, file descriptors, threads, CPU, battery, and thermal behavior;
- formal signing, reproducible builds, GitHub Releases distribution and privacy disclosures, SBOM, and notices.

Source implementation, passing host tests, a buildable Debug APK, and one-device evidence are
different evidence levels. None alone means “formally released” or “production ready.” See the
[verification contract](docs/verification-contract.md).

## Architecture

The Flutter UI sends typed `control.v1` requests. On Android the host owns `VpnService`, TUN, notifications and recovery and calls Go through the mobile bridge. On Linux and Windows the native runners start `cmd/netpilot-desktopd/`. Its `internal/desktophost/` coordinator runs the local proxy, manages system integration and hosts the same Go Core and Mihomo data plane.

Core compiles `CanonicalPolicySpec` and `RuleConstraint`, combines recent `PathHealth` with authorized exits, and publishes a `RoutePlanSnapshot`. Mihomo matches the imported rules, opens the selected path and reports connection observations.

See [Architecture](docs/architecture.md) and [Current implementation](docs/current-design.md).

## Repository layout

| Path | Contents |
| --- | --- |
| `cmd/netpilot/` | Development and regression CLI |
| `internal/` | Go Core, import, compilation, policy, routing, and persistence |
| `mobile/` | Go Mobile control.v1 and narrow Mihomo adapters |
| `cmd/netpilot-desktopd/`, `internal/desktophost/` | Desktop daemon, local IPC, proxy, TUN and OS integration |
| `ui/flutter/` | Shared Flutter UI, Android host and APK project |
| `ui/flutter/linux/`, `ui/flutter/windows/` | Native desktop runners, window, tray and launcher integration |
| `contracts/` | Protobuf contracts and cross-language fixtures |
| `fixtures/` | Public sanitized test inputs |
| `scripts/` | Build, verification, device gates, and repository hygiene |
| `docs/` | Current product, architecture, verification, and release documents |
| `third_party/mihomo/` | Version-pinned embedded Mihomo fork with required NetPilot patches; compiled into the Android AAR/APK and desktop daemon |

## Development environment

| Component | Pinned version |
| --- | --- |
| Host Go | 1.25.5 |
| Android AAR Go | 1.26.8, installed separately by `make android-go-toolchain` |
| Flutter / Dart | 3.44.4 / 3.12.2 |
| JDK | 17 |
| Android SDK platform / build-tools / NDK | API 36 / 36.0.0 / 29.0.14206865 |
| protoc | 3.20.1 |

On Linux, `source scripts/env.sh` loads the project tools. Flutter uses its normal download service by default. Set `FLUTTER_STORAGE_BASE_URL` for your own mirror or opt in with `NETPILOT_USE_CN_MIRROR=1`.

For `make verify-local` use a Linux host with working bubblewrap namespaces, GNU Make, Clang and D-Bus (`dbus-daemon`). Install Flutter, JDK 17 and the Android SDK (including platform-tools, emulator, command-line tools and NDK) under `~/.local/share/netpilot-toolchains/{flutter,jdk-17,android-sdk}`. Bootstrap the separate Android Go compiler first. Supply host Go and protoc under `/usr/local` or `/usr` and the pinned `gomobile`/`gobind` tools in `~/go/bin`. Set `sdk.dir` and `flutter.sdk` to the canonical absolute paths in `ui/flutter/android/local.properties`. Prepare Go, pub, Flutter, Gradle and pinned geodata caches before entering the offline gate.

## Common commands

### Host verification

```bash
make verify-local
```

This is a strict no-device L0–L2 gate. It does not validate a physical Android data plane.

### Desktop Preview builds

On Ubuntu amd64, `make desktop-linux` builds the bundle and `make desktop-deb-linux` builds and inspects the `.deb`. On a native Windows x64 Flutter/Visual Studio host, run `.\scripts\package_desktop_windows.ps1 -BuildInstaller` to create the portable ZIP and Program Files installer. `make desktop-check-windows` cross-compiles the Go daemon and host tests on Linux. Native Windows build and installation are separate checks.

### ARM64 Debug Preview APK

```bash
make apk
```

Output:

```text
ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk
```

This is a Debug Preview, not a formal Release.

Build the ARM64 Preview bundle with its source snapshot, artifact inventory, and SBOM on a build host.

```bash
make build-preview-bundle-arm64 ANDROID_PREVIEW_OUT=/tmp/netpilot-preview-new-candidate
```

To package an existing matching App, AAR, test APK, and build record, use
`make preview-bundle-arm64`. [Corresponding Source](SOURCE.md#content-addressed-preview-bundle)

### CLI

```bash
make build
bin/netpilot import fixtures/mihomo/basic.yaml
bin/netpilot compile fixtures/mihomo/basic.yaml --out /tmp/netpilot-basic.mihomo.yaml
```

Compiled configuration may contain node credentials. The CLI requires a private output file by
default and prevents accidental terminal output.

### Repository hygiene

```bash
python3 scripts/check_repository_hygiene.py
```

This gate checks the document inventory, Preview wording, private inputs, generated outputs, and
directory boundaries.

## Physical testing and private YAML

Real YAML is not source code. A physical-device gate must receive one absolute path explicitly:

```bash
: "${ANDROID_SERIAL:?Set the disposable test device serial}"
NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml \
ANDROID_SERIAL="$ANDROID_SERIAL" \
make android-live-yaml-smoke-arm64 ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1
```

- the file must be outside the repository or covered by `.gitignore`;
- without the variable, the androidTest APK contains no private fixture;
- the production App APK must never contain a private fixture;
- logs record only byte counts and hashes, never profile contents;
- the device file, host fixture, Test APK, and App APK must share one evidence chain.

The live YAML gate is for a disposable test device: it deletes ALL data in
`app.netpilot.android` and `app.netpilot.android.test`, including profiles, settings, and history,
reinstalls APKs, force-stops apps, and changes notification/VPN permissions. Every direct invocation
requires `--allow-app-data-reset`; Make requires the command-line argument
`ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1`. Inherited environment values and recursive Make acknowledgements do not count. Make verifies the exact
assignment in its current process argv through Linux `/proc` and refuses if it cannot prove it;
both Make and the direct script require a Linux host with GNU `timeout` and util-linux `setsid --fork --wait`.
`--skip-build` and `--already-reinstalled` still clear both apps. Stop permission alone does not
authorize this gate; the workflow preserving saved configuration/history remains separate.

The runtime suite also refuses before any work unless directly given `--allow-app-data-reset`, or
invoked through Make with `ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET=1` on its command
line. It forwards the flag to the live YAML child only after this invocation explicitly opts in.
Read the target script help and select the device explicitly before running.

## Data and privacy

- Profiles, policies, rules, and runtime records are stored in Android app-private storage or the desktop user’s account.
- Ordinary screens omit node secrets and subscription credentials.
- Traffic, DNS, provider downloads, and path probes reach endpoints selected by the profile or user.
- User-exported diagnostic files may leave the device.
- Summary diagnostics reduce sensitivity; full diagnostics may contain connection context.
- Redaction is not anonymization.

See [Feedback and diagnostic logs](docs/product-feedback-debugging.md).

## Formal release and legal status

The Android Preview uses the standard ARM64 Release build with external signing credentials.
Keep the keystore and credentials outside the repository.

```bash
make release-signing-env
make release-apk-arm64
```

Attach only `ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk` (renaming is fine).
Put the checksum and an immutable link to the matching source in the release notes. Keep Debug,
test APKs, AARs, desktop packages and build evidence out of the attachment list.
See the [Android distribution checklist](docs/third-party-release-gate.md).

NetPilot-owned code and documentation use `GPL-3.0-only`; third-party material remains under its
respective license. See:

- [GPL-3.0-only license text](LICENSE)
- [Third-party notices](THIRD_PARTY_NOTICES.md)
- [Corresponding-source instructions](SOURCE.md)
- [Preview privacy notice](PRIVACY.md)
- [Contribution terms](CONTRIBUTING.md)

The project license is selected. Accurate
privacy and support information, a complete SBOM, copyright-ownership review, and the formal
release matrix still need to be completed independently. See
[LEGAL.md](LEGAL.md) and the [third-party release gate](docs/third-party-release-gate.md).

## Documentation

Start with the [documentation index](docs/README.md):

- [Product PRD](docs/product-v2-prd.md)
- [Product capabilities](docs/product-capabilities.md)
- [Current capability and release audit](docs/current-capability-audit.md)
- [Architecture](docs/architecture.md)
- [Current implementation](docs/current-design.md)
- [Verification contract](docs/verification-contract.md)
- [Roadmap](docs/roadmap.md)
