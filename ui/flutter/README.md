# NetPilot Flutter App

> **Status: Preview** — Shared cross-platform UI, Android VPN host, and Linux / Windows Desktop Preview runners.

This directory contains the Flutter user interface shared across Android, Ubuntu Linux (`amd64`), and Windows (`x64`), along with the native platform hosts:

- **Connect**: Live route map, throughput overview, group node selector, and primary session action.
- **Access**: Recent connection records, isolated target **Access Check**, temporary/persistent route repairs, and layered system diagnostics.
- **Setup**: Profile import/YAML editor, HTTPS subscriptions, backups & 5-version history, **Smart routing** permissions/presets, and **Rule overrides** / local drafts.

## Architecture Boundaries

- **Flutter (`lib/`)** owns UI navigation, visual route map rendering, form/rule drafts, and async operation coordination. It never duplicates routing algorithms or maintains a shadow copy of Core policy.
- **Go Core (`../../internal/`)** owns profile parsing, SQLite persistence, scoped routing permissions, `PathHealth`, compilation, and `RoutePlanSnapshot` generation.
- **Android Host (`android/`)** owns `VpnService`, external TUN lifecycle, underlay network & DNS sync, foreground notifications, Quick Settings tile, and durable recovery.
- **Desktop Runners (`linux/`, `windows/`)** manage native window lifecycle, system tray, and startup integration alongside `cmd/netpilot-desktopd/`.
- **Bridge Contract**: All business reads and mutations travel over the typed `netpilot/control.v1` Protobuf binary channel.

The UI intentionally uses a single cohesive NetPilot light terrain theme with semantic colors, icons, and text labels; language (Simplified Chinese / English) is configured in Settings.

## Common Commands

```bash
# Run static analysis, unit/widget tests, and visual golden checks
cd ui/flutter
flutter analyze
flutter test
flutter test test/product_visual_golden_test.dart

# From the repository root: build Android ARM64 Debug Preview APK
cd ../..
make apk

# Build signed Android ARM64 Release APK (requires external keystore env vars)
make release-signing-env
make release-apk-arm64

# Build Ubuntu Linux amd64 desktop bundle / .deb package
make desktop-linux
make desktop-deb-linux
```

On Windows `x64` (with Flutter and Visual Studio C++ build tools), run `.\scripts\package_desktop_windows.ps1 -BuildInstaller` from the repository root.

For physical-device Android smoke gates, pass an external ignored profile via `NETPILOT_PRIVATE_YAML=/abs/path/profile.yaml` on a dedicated test device; real proxy profiles must never be committed or bundled into production APKs.

## Bundled Legal Assets

NetPilot-owned source code is licensed under `GPL-3.0-only`. Flutter bundles exact copies of the root `LICENSE`, `THIRD_PARTY_NOTICES.md`, `SOURCE.md`, and `PRIVACY.md` under `assets/legal/` (verified during APK checks) and exposes them through the in-app open-source license screen in Settings.
