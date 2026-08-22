# NetPilot Flutter / Android App

> **Preview release**: test coverage is incomplete. The app is not intended for critical
> production networks.

This directory contains the Flutter product UI and Android Host for NetPilot. Its product advantage
is progressive disclosure over one canonical behavior model: the Home screen keeps import,
policy, connection, and health simple, while Advanced exposes Profile, routing, rules, RoutePlan,
and diagnostics without creating a second configuration authority.

## Boundaries

- Flutter owns UI intent, draft state, operation ownership, navigation, and presentation.
- Go Core owns Profile, canonical policy, validation, persistence, compilation, and RoutePlan.
- Android Host owns VPN permission, `VpnService`, TUN, underlying network, durable recovery,
  notifications, and Quick Settings.
- Mihomo is the only Android production data-plane engine.

Business operations use the typed `netpilot/control.v1` binary contract. Flutter must not duplicate
policy parameters or route ranking, and Android must not infer Core policy from platform state.

## Private physical-test input

Real YAML is not source code and is never included by default. A physical-device gate must provide
one ignored external file explicitly:

```bash
NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml \
ANDROID_SERIAL=<serial> \
make android-live-yaml-smoke-arm64
```

Gradle stages that one file into generated androidTest assets only. A normal build stages no private
fixture, and the production APK must never contain it.

## Common commands

```bash
cd ui/flutter
flutter analyze
flutter test

cd ../..
make verify-local
make apk
```

`make apk` produces an ARM64 Debug Preview APK. Formal Release signing and distribution remain
separate blocked gates; see the repository README and `docs/verification-contract.md`.

## License and legal assets

NetPilot-owned code uses `GPL-3.0-only`. Flutter bundles the exact root `LICENSE`,
`THIRD_PARTY_NOTICES.md`, `SOURCE.md`, and `PRIVACY.md` copies declared under `assets/legal/`.
The Settings license entry opens Flutter's license page, including the NetPilot GPL text and known
third-party notices. Debug and Release APK contracts reject missing or changed legal assets.
