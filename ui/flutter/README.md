# NetPilot Flutter / Android App

> **Preview release**: test coverage is incomplete. The app is not intended for critical
> production networks.

This directory contains the Flutter product UI and Android Host for NetPilot. Its product advantage
is progressive disclosure over one canonical behavior model. Connection, Access and Configuration
organize connection control, observed targets and profile maintenance. Policy parameters, grants,
rules and diagnostics open from the relevant task without creating another configuration authority.
The imported configuration controls routing by default; choosing a preset never grants rerouting.

The app uses one NetPilot brand theme with shared spacing, radius, touch-target, and semantic-state
tokens. It intentionally has no day/night, follow-system, dynamic-color, or manual theme switch.
A light canvas, white content surfaces, and navy controls carry across the app.
The route map and runtime status use distinct colors with icons and text. Language is changed only in
Settings. Compact layouts and large text disclose the same canonical state without introducing a
second product flow.

The Android launcher label stays `NetPilot`; Preview status remains explicit inside the app. The
launch window shows the same N-shaped route on dark blue before Flutter renders its first frame.

## Boundaries

- Flutter owns UI intent, draft state, operation ownership, navigation, and presentation.
- Go Core owns Profile, canonical policy, validation, persistence, compilation, and RoutePlan.
- Android Host owns VPN permission, `VpnService`, TUN, underlying network, durable recovery,
  notifications, and Quick Settings.
- Mihomo is the only Android production data-plane engine.
- A sample Profile is test-only and must be enabled explicitly through
  `enableDevelopmentSampleProfile`; production `main.dart` leaves it disabled.

Business operations use the typed `netpilot/control.v1` binary contract. Flutter must not duplicate
policy parameters or route ranking, and Android must not infer Core policy from platform state.

## Private physical-test input

Real YAML is not source code and is never included by default. A physical-device gate must provide
one ignored external file explicitly:

```bash
NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml \
ANDROID_SERIAL=<serial> \
make android-live-yaml-smoke-arm64 ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1
```

The live YAML gate is for a disposable test device: it deletes ALL data in
`app.netpilot.android` and `app.netpilot.android.test`, including profiles, settings, and history,
reinstalls APKs, force-stops apps, and changes notification/VPN permissions. Every direct invocation
requires `--allow-app-data-reset`; Make requires the command-line argument
`ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1`. Inherited environment values and recursive Make acknowledgements do not count. Make verifies the exact
assignment in its current process argv through Linux `/proc` and refuses if it cannot prove it;
on other platforms, invoke the direct script with its explicit flag.
`--skip-build` and `--already-reinstalled` still clear both apps. Stop permission alone does not
authorize this gate; the workflow preserving saved configuration/history remains separate.

The runtime suite also refuses before any work unless directly given `--allow-app-data-reset`, or
invoked through Make with `ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET=1` on its command
line. It forwards the flag to the live YAML child only after this invocation explicitly opts in.

Gradle stages that one file into generated androidTest assets only. A normal build stages no private
fixture, and the production APK must never contain it.

## Common commands

```bash
cd ui/flutter
flutter analyze
flutter test
flutter test test/product_visual_golden_test.dart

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
