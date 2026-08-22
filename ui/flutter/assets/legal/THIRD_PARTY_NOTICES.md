# NetPilot Third-Party Notices

> Status: Preview inventory; formal-release SBOM verification remains open.

This file records third-party components that are material to the NetPilot Android distribution.
It is not yet a complete machine-generated SBOM. A formal release must regenerate and verify the
inventory against the exact APK/AAB.

## NetPilot

Unless otherwise noted, NetPilot-owned code and documentation are licensed under
`GPL-3.0-only`. The complete license text is in `LICENSE`.

## Mihomo

- Component: `github.com/metacubex/mihomo`
- Version: `v1.19.28`
- Upstream commit: `cbd11db1e13a75d8e680e0fe7742c95be4cba2be`
- Module sum: `h1:hRiy/RKZsfXJtj0JnULnMJ1sAvqW9SkUREzjU2JFamU=`
- License: GNU General Public License v3.0
- Source: `third_party/mihomo/`
- License text: `third_party/mihomo/LICENSE`
- NetPilot modifications: `third_party/mihomo/NETPILOT_PATCH.md`

Mihomo is compiled into the Go Mobile AAR and Android APK. Its source and NetPilot modifications
are therefore part of the corresponding-source package for an APK release.

## MetaCubeX geodata

The Android APK bundles checksum-pinned `GeoSite.dat`, `GeoIP.dat`, and `geoip.metadb` from
`MetaCubeX/meta-rules-dat`.

- Revision: `b3f4895d92c121dd4332e486bbe4817d8a293792`
- License: `GPL-3.0-only`
- Source and checksums: `ui/flutter/android/app/src/main/assets/mihomo/geodata-lock.properties`
- Packaged license name: `assets/mihomo/meta-rules-dat-LICENSE.txt`

## tcpraw-derived faketcp code

- Upstream: `https://github.com/xtaci/tcpraw`
- Copyright: `Copyright (c) 2019 xtaci`
- License: MIT
- Local notice: `third_party/mihomo/transport/hysteria/conns/faketcp/LICENSE`
- Status: incorporated with modifications by the Mihomo source tree

## kcptun-derived code

- License: MIT
- Local notice: `third_party/mihomo/transport/kcptun/LICENSE.md`

## Go, Flutter, and Android dependencies

The exact dependency versions are defined by `go.mod`, `go.sum`, `ui/flutter/pubspec.lock`, and the
Gradle dependency graph. Flutter also generates package notices for its bundled dependencies.
Before formal distribution, NetPilot must generate a complete SBOM and verify every source,
binary, JAR, native library, Flutter package, and asset license against the frozen artifact.
