# NetPilot Corresponding Source

> Status: Preview source-distribution contract; no formal Release is currently declared.

NetPilot-owned code uses `GPL-3.0-only`. Distributors of an Android APK/AAB or desktop binary must provide corresponding source for the exact NetPilot object code they distribute. Separately licensed binaries also have their own distribution terms.

## Required release identity

Record the entries that apply to each candidate and platform:

- NetPilot source revision or content-addressed source manifest;
- Go Mobile AAR ABI, variant, size, and SHA-256;
- App APK/AAB and AndroidTest APK size and SHA-256;
- protobuf descriptor and source fingerprints;
- Flutter, Go, JDK, Android SDK/NDK, Gradle, and protoc versions;
- Mihomo upstream version/commit/module sum and NetPilot patch contract;
- geodata revision, sizes, hashes, and license;
- desktop OS, architecture, daemon and Flutter bundle file hashes, package or installer SHA-256, packaging tool versions and linked or copied runtime libraries;

- build command, timestamps, and exit status.

## Corresponding-source contents

Include the inputs used to build and install the candidate:

- `cmd/`, `internal/`, `mobile/`, and `ui/flutter/` source;
- `contracts/`, generated bindings, and public fixtures;
- `third_party/mihomo/`, including all NetPilot modifications and tests;
- `Makefile`, Gradle wrapper, build scripts, module/package lock files, and configuration needed to
  reproduce the object code;
- `LICENSE`, `LEGAL.md`, this file, and `THIRD_PARTY_NOTICES.md`;
- license/source metadata for bundled geodata and other distributed assets.

For Ubuntu, include `cmd/netpilot-desktopd/`, `internal/desktophost/`, the Flutter Linux runner, the TUN launcher, Polkit helper and policy, and the `.deb` packaging and maintainer hooks. For Windows, include the Flutter Windows runner, daemon, portable ZIP packager and Inno Setup installer script. Identify the Flutter engine, Wintun prebuilt DLL and MSVC runtime files by version, origin, license and hash. Inventory system-supplied dependencies separately from files copied into a bundle.

Do not include private YAML, user profiles, signing keys, passwords, diagnostic exports, test
databases, local build caches, or device evidence containing user data.

## Preferred distribution method

Publish an immutable source archive or source tag beside each APK/AAB, desktop archive or installer and provide a prominent link
from the download page and the App legal screen. The source location must remain available for the
period required by the applicable GPL distribution method.

Bind each candidate’s artifact hashes to the exact reviewed revision that produced it. If the build includes working-tree changes, publish a content-addressed source manifest and matching source archive that include those changes. Record the dependency and toolchain inputs alongside the artifacts.

## Build entry points

```bash
make verify-local
make release-signing-env
make release-apk-arm64
make desktop-deb-linux
```

On native Windows x64, `.\scripts\package_desktop_windows.ps1 -BuildInstaller` builds the portable ZIP and an installer from that archive. Desktop signing, installation, upgrades and TUN behavior require separate acceptance for each candidate.

`make verify-local` is a host L0-L2 gate and does not establish physical-device or formal-release
acceptance. Release signing credentials are external secrets and must never be included in the
corresponding-source archive.

## Content-addressed Preview bundle

The host target builds the ARM64 Debug Preview bundle on Linux.

```bash
make build-preview-bundle-arm64 ANDROID_PREVIEW_OUT=/tmp/netpilot-preview-new-candidate
```

This target freezes the repository's source inputs in an isolated workspace, prepares Flutter
with the locked package graph, and assembles the ARM64 App and AndroidTest APKs with the same AAR.
It verifies the APK and records build evidence before packaging. The build needs the configured
Android, Flutter, Go and NDK tooling and access to any dependencies absent from local caches.
No Android device or private test fixture is required.

The packaging target takes an existing ARM64 Debug App/AAR/AndroidTest candidate and its recorded build evidence.

```bash
make preview-bundle-arm64 \
  ANDROID_PREVIEW_BUILD_EVIDENCE=/absolute/path/candidate-build-evidence.txt \
  ANDROID_PREVIEW_OUT=/tmp/netpilot-preview-new-candidate
```

The collector currently runs on Linux with the configured Android/Flutter/Go/NDK toolchains.
The output directory must be new, absolute, and outside the repository. This command exports the
resolved Debug runtime graph and verifies the existing build evidence against the current source,
App APK, AAR, and AndroidTest APK. It does not refresh stale evidence. The bundle contains the App
APK, AAR, a deterministic repository source snapshot, an artifact/source manifest, and a CycloneDX
1.6 SBOM. AndroidTest APK bytes, private device evidence, signing material, and build caches are not
distributed in the bundle.

The repository source snapshot includes the build inputs, public tests, documentation, license
texts, and workflow configuration. Its complete file manifest is distinct from the existing v2
build-input fingerprint; neither identity replaces or relabels the other. Go module identities are
read from the actual native library, Flutter packages are selected from the compiled kernel inputs,
and Android runtime dependencies come from Gradle's resolved graph. The APK kernel must match
the compiled inputs. Native libraries must match either their exact original bytes or the exact
output of the configured NDK's `llvm-strip --strip-unneeded`; the tool and both byte identities
are recorded. A different binary cannot pass by sharing a library name or build ID.

This is a **Preview inventory and repository snapshot**, with incomplete dependency/source and
license review explicitly recorded in the SBOM. External module/package sources, SDK distribution
obligations, per-asset provenance, complete notices, and the legal suitability of the chosen source
offer still require review. Generating the bundle alone does not establish GPL compliance, a full
corresponding-source distribution, reproducible object code, or formal Release acceptance.
