# NetPilot Corresponding Source Guide

> Status: **Preview** open-source build and corresponding-source guide (`GPL-3.0-only`).

NetPilot-owned source code is licensed under `GPL-3.0-only` (see `LICENSE`), and compiled binaries embed a patched Mihomo tree (`third_party/mihomo/`, GPL-3.0) along with third-party dependencies listed in `THIRD_PARTY_NOTICES.md`. Anyone distributing an Android APK/AAB or desktop binary of NetPilot must provide corresponding source matching the exact distributed binary under the terms of the GPL.

## Corresponding Source Contents

A complete source distribution matching a binary build includes:

- `cmd/`, `internal/`, `mobile/`, and `ui/flutter/` application and host sources;
- `contracts/` Protobuf schemas, generated language bindings, and public fixtures (`fixtures/`);
- `third_party/mihomo/`, including all NetPilot patches (`NETPILOT_PATCH.md`) and tests;
- `Makefile`, Gradle wrapper files, packaging scripts (`scripts/`), and dependency lockfiles (`go.mod`, `go.sum`, `ui/flutter/pubspec.lock`, `geodata-lock.properties`);
- `LICENSE`, `THIRD_PARTY_NOTICES.md`, `PRIVACY.md`, and this `SOURCE.md` file.

Never include private proxy YAML files, signing keystores/passwords, local build caches, or user diagnostic exports in a source archive.

## Primary Build Entry Points

```bash
# Run offline host verification gates (Go, Flutter, Android JVM, contract & hygiene checks)
make verify-local

# Build signed Android ARM64 Preview APK (keystore supplied via external env vars)
make release-signing-env
make release-apk-arm64

# Build Ubuntu Linux amd64 .deb package
make desktop-deb-linux
```

On native Windows `x64`, run `.\scripts\package_desktop_windows.ps1 -BuildInstaller` to build the portable ZIP archive and the Inno Setup `Program Files` installer.

When publishing a binary on GitHub Releases, record the exact Git commit / tag (or matching source archive if working-tree modifications exist) and the artifact SHA-256 checksum in the release notes.

## Content-addressed Preview bundle

On a configured Linux build host (with Go, Flutter, JDK 17, Android SDK/NDK, and `protoc`), you can assemble an isolated ARM64 Debug Preview bundle together with its deterministic source snapshot, artifact manifest, and CycloneDX 1.6 SBOM:

```bash
make build-preview-bundle-arm64 ANDROID_PREVIEW_OUT=/tmp/netpilot-preview-candidate
```

If you already have a matching ARM64 Debug App APK, AAR, AndroidTest APK, and recorded v2 build evidence, you can package that exact candidate directly:

```bash
make preview-bundle-arm64 \
  ANDROID_PREVIEW_BUILD_EVIDENCE=/absolute/path/candidate-build-evidence.txt \
  ANDROID_PREVIEW_OUT=/tmp/netpilot-preview-candidate
```

The output directory must be fresh, absolute, and outside the repository. It bundles the App APK, AAR, deterministic repository source archive (`source.tar.gz`), `manifest.json`, and `sbom.cdx.json` while excluding signing secrets, private test fixtures, and AndroidTest APK bytes.
