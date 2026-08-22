# NetPilot

[中文](README.md) | [English](README_EN.md)

> **NetPilot's primary purpose**: preserve existing Clash/mihomo rule boundaries while selecting
> the best known authorized path for each connection that is eligible for adaptation. If the
> primary path cannot connect, NetPilot performs bounded fallback only before application bytes
> are sent.

Put simply, NetPilot does not provide nodes. It answers “given several available paths, which one
should this new connection use now?” and exposes the reason, fallback, and actual result.

## Pain points it addresses

| Example pain point | How NetPilot responds |
| --- | --- |
| An enterprise profile contains direct access, a headquarters gateway, and two branch gateways. After switching Wi-Fi, the user still has to benchmark and change the proxy group manually. | NetPilot combines current network context, recent connections, and path health to build a RoutePlan for eligible new connections. |
| The primary gateway temporarily fails. Applications wait for a timeout until the user changes a node or restarts the VPN. | NetPilot performs bounded fallback before application bytes are sent. Ranking changes do not rebuild the TUN or fully reload Mihomo. |
| Android reports that the VPN is running, but an enterprise domain is unreachable and the user cannot tell whether TUN, DNS, Mihomo, the path, or the remote service is responsible. | NetPilot separates VPN/TUN/Mihomo state, candidate probes, and real connection evidence, then presents a next diagnostic action. |
| A YAML profile already contains many precise rules. The user wants to optimize only final fallback or selected services without letting an “intelligent mode” rewrite all traffic. | NetPilot preserves imported rule order and boundaries. By default it adapts only `MATCH`/`FINAL`/unmatched traffic; explicit candidate rules extend that scope. |

> **Preview release**: NetPilot is not a stable production release, and test coverage is not yet
> comprehensive. Do not use it on critical production networks. Back up profiles before upgrading
> and verify network availability with real application traffic.

NetPilot is an Android-first, local network path manager and VPN app. It imports an existing
Clash/mihomo YAML profile, preserves nodes, proxy groups, and static rules, and creates explainable,
reversible route plans for new connections within explicit rule boundaries.

NetPilot does not provide nodes, a subscription marketplace, or a proxy service, and it does not
replace Mihomo. Mihomo executes traffic; NetPilot supplies the product UI, policy model, path
health, Android lifecycle, runtime feedback, and diagnostics.

## Core advantages

### Preserve the original profile semantics

Specific static rules continue to follow the imported YAML by default. Adaptive routing applies
only to final fallback, unknown traffic, or rules that the user explicitly authorizes. It does not
silently turn every rule into an automatic choice.

### One source of truth for simple and advanced use

Ordinary users import a profile, choose a policy, connect, and check health on Home. Advanced users
can inspect the profile, paths, rules, RoutePlan, artifact, and diagnostics. Both experiences use
the same Profile, Core policy, and Tunnel Authority.

### Explainable route selection

A RoutePlan includes the primary path, fallbacks, reason, evidence, network context, and expiry.
The UI distinguishes desired policy, applied state, and actual connection results.

### Update paths without interrupting the VPN

Path-health and ranking changes publish a lightweight RoutePlanSnapshot. They do not rebuild the
TUN or fully reload Mihomo for every sample. Health evidence influences routing only within the
current policy TTL. Failure cooldowns end relative to the actual failure time; refreshing does not
extend them. Expired evidence needs new observation, and selection stays within authorized paths.

Turning off “Allow NetPilot routing” clears the installed RoutePlanSnapshot, so subsequent
connections follow imported YAML only. Advanced policy details show how YAML, explicit rules,
RoutePlan, and apply timing relate.

### Bounded fallback

TCP may try a bounded set of alternatives only before application bytes are sent. It never switches
paths and replays bytes after transmission. UDP retains one association and is not duplicated.

### Evidence-oriented diagnostics

NetPilot presents VPN, TUN, Mihomo, candidate probes, and real connections separately. A Running
service does not prove that a business service is reachable, and a successful candidate probe does
not prove browser, Android routing, TUN, or DNS availability.

## Typical scenarios

### You have an enterprise or self-managed profile but do not want to learn every rule first

Preview the YAML, choose a built-in policy such as Smart Balanced, Low Latency, or Stable, and
connect from Home. Detailed configuration and diagnostics remain available in Advanced.

### Quality changes between authorized gateways

When the Profile already provides multiple paths, NetPilot can combine candidate probes and actual
connection results to update the order used by later connections. Candidate selection never leaves
the paths authorized by the profile and matching rule.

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
| Profiles | System picker, pure preview, naming, duplicate reuse, save, switch, rename, and delete |
| Configuration | Preserve core Mihomo DNS, node, group, rule, proxy-provider, and rule-provider semantics |
| Policies | Versioned built-ins, advanced custom policies, Profile compatibility, and explicit apply state |
| Rules | Fixed paths, candidate paths, source explanation, recent changes, and rollback actions |
| Routing | CanonicalPolicySpec, RuleConstraint, PathHealth, RoutePlanSnapshot, and bounded TCP fallback |
| Android | `VpnService`, external TUN, foreground service, notification Stop, Quick Settings, and recovery |
| Diagnostics | Runtime overview, probes, near-real-time connections, filtering, suggestions, and exports |
| Product experience | One brand theme, semantic status feedback, language in Settings, compact-screen and large-text support |
| Privacy | App-private storage, sensitive-output protection, external private test input, and APK checks |
| Localization | Chinese and English UI |

See [Product capabilities](docs/product-capabilities.md) and the
[current capability audit](docs/current-capability-audit.md) for the detailed status.

## Product experience

The UI always uses one NetPilot brand theme. It does not offer day/night, follow-system, or manual
theme switching. Olive establishes hierarchy; lime marks healthy runtime state and selection,
while warm-white and low-contrast neutrals carry ordinary surfaces without large black containers.
Color, iconography, and text jointly communicate runtime state; language is changed only in
Settings so one global preference does not have duplicate entry points. Development tests may
explicitly inject a sample Profile, but the production entry point never presents a fake default
configuration.

### Home

- current Profile;
- current policy;
- a plain-language RoutePlan summary;
- one health conclusion;
- one primary action: Connect, Cancel connection, Disconnect, or Recover; an existing connection can
  still be stopped, cancelled, or recovered while profile loading is incomplete or has failed.

The strategy picker updates while open and offers an in-place retry if loading fails. Confirming a
strategy remains bound to the profile and policy that the user reviewed.

### Advanced workspace

- **Configuration**: Profiles, raw YAML, import, and compiled preview;
- **Policy and paths**: built-in/custom policy, candidates, path health, and RoutePlan;
- **Rules**: imported rules, fixed/candidate overlays, sources, and changes;
- **Diagnostics**: runtime resources, connections, probes, filtering, export, and cleanup.

Rule creation and editing remain bound to the profile and state that the user reviewed. If that
state changes before submission, the editor explains why saving was blocked and keeps the input in
the open dialog. Closing the dialog discards that unsaved input; it does not create a saved draft.

### Settings

- UI language;
- Android Quick Settings guidance;
- data and privacy boundaries;
- diagnostic-data information;
- Preview status and version information.

## Not currently provided

- nodes, a subscription marketplace, a proxy service, or a cloud account;
- subscription URL storage, scheduled updates, update previews, or rollback;
- cross-device synchronization or long-term cloud history;
- Always-on, kill switch, or reliable per-app/UID routing;
- macOS, Linux, or Windows products;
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
| One-device evidence | One source, artifact, device, and run window | Other APIs, OEMs, networks, or Release |

Coverage still needs to expand across:

- same-artifact L4a data-plane and L4b user journeys for the current candidate;
- Android APIs, OEMs, cellular, network switching, Doze, reboot, and upgrades;
- IPv6, Private DNS, QUIC, complex providers, and large real profiles;
- long-running stability, memory, file descriptors, threads, CPU, battery, and thermal behavior;
- formal signing, reproducible builds, privacy policy, store declarations, SBOM, and notices.

Source implementation, passing host tests, a buildable Debug APK, and one-device evidence are
different evidence levels. None alone means “formally released” or “production ready.” See the
[verification contract](docs/verification-contract.md).

## Architecture

```text
Flutter UI
  user intent, drafts, and progressive presentation
        |
        | typed control.v1
        v
Go Core
  Profile, Policy, RuleConstraint, PathHealth, RoutePlan, compilation, persistence
        |
        v
Android Host
  permission, VpnService, TUN, underlay, notifications, recovery
        |
        v
Mihomo
  rule matching, connection establishment, traffic execution, observation
```

See [Architecture](docs/architecture.md) and [Current implementation](docs/current-design.md).

## Repository layout

| Path | Contents |
| --- | --- |
| `cmd/netpilot/` | Development and regression CLI |
| `internal/` | Go Core, import, compilation, policy, routing, and persistence |
| `mobile/` | Go Mobile control.v1 and narrow Mihomo adapters |
| `ui/flutter/` | Flutter UI, Android Host, and APK project |
| `contracts/` | Protobuf contracts and cross-language fixtures |
| `fixtures/` | Public sanitized test inputs |
| `scripts/` | Build, verification, device gates, and repository hygiene |
| `docs/` | Current product, architecture, verification, and release documents |
| `third_party/mihomo/` | Version-pinned embedded Mihomo fork with required NetPilot patches; compiled into the AAR/APK |

## Development environment

Primary toolchain:

- Linux;
- Go 1.25;
- Flutter 3.44;
- JDK 17;
- Android SDK, NDK, and the Gradle Wrapper;
- protobuf compiler 3.20.

`scripts/env.sh` loads the pinned local toolchain. Verify tool versions and Android SDK paths on a
different machine before building.

## Common commands

### Host verification

```bash
make verify-local
```

This is a strict no-device L0–L2 gate. It does not validate a physical Android data plane.

### ARM64 Debug Preview APK

```bash
make apk
```

Output:

```text
ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk
```

This is a Debug Preview, not a formal Release.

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
NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml \
ANDROID_SERIAL=<serial> \
make android-live-yaml-smoke-arm64
```

- the file must be outside the repository or covered by `.gitignore`;
- without the variable, the androidTest APK contains no private fixture;
- the production App APK must never contain a private fixture;
- logs record only byte counts and hashes, never profile contents;
- the device file, host fixture, Test APK, and App APK must share one evidence chain.

Device gates may install APKs, clear App/Test data, change VPN access, or trigger system dialogs.
Read the target script help and select the device explicitly before running them.

## Data and privacy

- Profiles, policies, rules, and runtime records are stored in App-private storage by default.
- Ordinary screens omit node secrets and subscription credentials.
- Traffic, DNS, provider downloads, and path probes reach endpoints selected by the profile or user.
- User-exported diagnostic files may leave the device.
- Summary diagnostics reduce sensitivity; full diagnostics may contain connection context.
- Redaction is not anonymization.

See [Feedback and diagnostic logs](docs/product-feedback-debugging.md).

## Formal release and legal status

A formal Release requires external signing material:

```bash
make release-signing-env
make release-apk
```

NetPilot-owned code and documentation use `GPL-3.0-only`; third-party material remains under its
respective license. See:

- [GPL-3.0-only license text](LICENSE)
- [Third-party notices](THIRD_PARTY_NOTICES.md)
- [Corresponding-source instructions](SOURCE.md)
- [Preview privacy notice](PRIVACY.md)
- [Contribution terms](CONTRIBUTING.md)

The project license is selected, but the formal privacy policy, complete SBOM, copyright-ownership
review, store declarations, and formal release matrix remain independently open. See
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
