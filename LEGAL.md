# NetPilot Legal and Distribution Status

> Status: **Preview / not cleared for formal distribution**. This document records repository
> facts and release blockers; it is not legal advice.

## Project code

Unless otherwise noted, NetPilot-owned code and documentation are licensed under
`GPL-3.0-only`. The complete, unmodified license text is in `LICENSE`. Third-party and generated
material remains governed by its own notices and compatible licenses.

This license choice matches the current distribution architecture in which modified GPL-3.0
Mihomo code is compiled into the Go Mobile AAR/APK and desktop daemon. It does not by itself prove copyright
ownership, dependency completeness, privacy compliance, or readiness for public distribution.

## Third-party components

The Android build uses a locally patched Mihomo tree under `third_party/mihomo/`, whose included
license is GPL-3.0. The APK build also materializes checksum-pinned MetaCubeX geodata identified as
GPL-3.0-only by `geodata-lock.properties`. Go, Flutter, Android, protobuf, WorkManager, and other
dependencies have their own terms.

Do not assume that retaining a license file in the source tree alone closes distribution duties.
Audit the dependencies and assets of each APK/AAB, Ubuntu amd64 `.deb`, Windows x64 ZIP and Inno Setup installer. Desktop packages include a Flutter bundle and Go daemon. Ubuntu also packages a per-user TUN launcher, Polkit helper, policy and maintainer hooks. The Windows daemon embeds a Wintun prebuilt DLL, and the bundle carries MSVC runtime DLLs. Check their separate terms, provenance and redistribution rights against the actual package.
Known material components are recorded in `THIRD_PARTY_NOTICES.md`, and the required source-release
shape is defined in `SOURCE.md`.

## Privacy and data

Profiles, rules and runtime records are stored in Android app-private storage or the desktop user’s account. Actual traffic,
DNS, remote providers, path probes, and user-exported diagnostics may reach remote endpoints or
leave the device. Redaction reduces exposure but is not anonymization.

`PRIVACY.md` describes current Preview behavior. NetPilot’s distribution channel is GitHub Releases.
Maintainer contact information, a retention commitment, and the applicable privacy and user-rights
process are not yet declared complete.

## Release blockers

Before formal distribution, at minimum:

1. confirm copyright ownership and contributor authority for all NetPilot-owned material;
2. generate and review an SBOM for the exact artifact;
3. verify all copyright notices, license texts, corresponding source and installation
   information where applicable;
4. audit modified Mihomo, bundled geodata, transitive native/Go/Android/Flutter dependencies and
   build tools;
5. publish accurate privacy and support/contact information for GitHub Releases;
6. complete formal signing, upgrade and reproducible-build checks, physical Android acceptance, and native Linux and Windows installation, privilege and networking acceptance;
7. review product name, branding, export controls and target-market obligations with qualified
   counsel.

The executable checklist is in [docs/third-party-release-gate.md](docs/third-party-release-gate.md).
