# NetPilot Flutter app

> **Preview release**: test coverage is incomplete. The app is not intended for critical
> production networks.

This directory contains the shared Flutter UI, the Android VPN host and the Ubuntu amd64 and Windows x64 Desktop Preview runners.
GitHub Releases currently target Android only, with one signed standard ARM64 APK.
Desktop users can build from source. See the [distribution checklist](../../docs/third-party-release-gate.md).
Use Connect to start a session, Access to inspect a destination, and Setup to manage profiles.
Under **Setup → Smart routing**, choose where NetPilot may try another path. **Rule overrides** holds static rules, saved repairs and drafts.
An imported profile follows its original rules until the user grants permission to reroute.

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
- `ui/flutter/linux/` and `ui/flutter/windows/` own native windows, tray and startup integration. The `cmd/netpilot-desktopd/` daemon and `internal/desktophost/` coordinate local IPC, the proxy and optional TUN. macOS has no runner.
- Mihomo is the only Android production data-plane engine.
- A sample Profile is test-only and must be enabled explicitly through
  `enableDevelopmentSampleProfile`; production `main.dart` leaves it disabled.

Business operations use the typed `netpilot/control.v1` binary contract. Flutter must not duplicate
policy parameters or route ranking, and Android must not infer Core policy from platform state.

## Private physical-test input

Real YAML is not source code and is never included by default. A physical-device gate must provide
one ignored external file explicitly:

```bash
: "${ANDROID_SERIAL:?Set the disposable test device serial}"
NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml \
ANDROID_SERIAL="$ANDROID_SERIAL" \
make android-live-yaml-smoke-arm64 ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1
```

The live YAML gate is for a disposable test device: it deletes ALL data in
`app.netpilot.android` and `app.netpilot.android.test`, including profiles, settings, and history,
reinstalls APKs, force-stops apps, and changes notification/VPN permissions. Every direct invocation
requires `--allow-app-data-reset`; Make requires the command-line argument
`ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1`. Inherited environment values and recursive Make acknowledgements do not count. Make verifies the exact
assignment in its current process argv through Linux `/proc` and refuses if it cannot prove it;
the direct script also requires Linux, GNU `timeout` and util-linux `setsid --fork --wait`.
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

`make apk` produces an ARM64 Debug Preview APK for development. For the signed Android Preview,
run `make release-apk-arm64` from the repository root with external signing inputs. This target
sets the ARM64 build number, compresses native libraries and verifies the resulting APK.
The [verification contract](../../docs/verification-contract.md) describes the remaining acceptance work.

From the repository root, `make desktop-linux` builds the Ubuntu bundle and `make desktop-deb-linux` packages it. `make desktop-check-windows` cross-compiles the Go daemon and tests. Build the actual Windows x64 bundle and installer on Windows with `.\scripts\package_desktop_windows.ps1 -BuildInstaller`. Native installation, privilege prompts and physical Android traffic need separate acceptance.

## License and legal assets

NetPilot-owned code uses `GPL-3.0-only`. Flutter bundles the exact root `LICENSE`,
`THIRD_PARTY_NOTICES.md`, `SOURCE.md`, and `PRIVACY.md` copies declared under `assets/legal/`.
The Settings license entry opens Flutter's license page, including the NetPilot GPL text and known
third-party notices. Debug and Release APK contracts reject missing or changed legal assets.
