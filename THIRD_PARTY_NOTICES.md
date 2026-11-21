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

## OkHttp

- Component: `com.squareup.okhttp3:okhttp:4.12.0`
- Copyright: `Copyright 2019 Square, Inc.`
- License: Apache License 2.0 (`Apache-2.0`)
- Source: [Square OkHttp, tag parent-4.12.0](https://github.com/square/okhttp/tree/parent-4.12.0)
- Upstream license: [LICENSE.txt](https://github.com/square/okhttp/blob/parent-4.12.0/LICENSE.txt)
- Local and packaged Flutter asset: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`
- Android APK entry: `assets/flutter_assets/assets/legal/OKHTTP_LICENSE.txt`

The Android subscription downloader uses the unmodified OkHttp dependency for HTTPS transport.
The version is declared in `ui/flutter/android/app/build.gradle.kts`.

## Okio

- Components: `com.squareup.okio:okio:3.6.0` and its JVM variant `com.squareup.okio:okio-jvm:3.6.0`
- Copyright: `Copyright 2013 Square, Inc.`
- License: Apache License 2.0 (`Apache-2.0`)
- Source: [Square Okio, tag parent-3.6.0](https://github.com/square/okio/tree/parent-3.6.0)
- Upstream license: [LICENSE.txt](https://github.com/square/okio/blob/parent-3.6.0/LICENSE.txt)
- Local and packaged Flutter asset: `ui/flutter/assets/legal/OKIO_LICENSE.txt`
- Android APK entry: `assets/flutter_assets/assets/legal/OKIO_LICENSE.txt`

OkHttp's published [4.12.0 dependency metadata](https://repo.maven.apache.org/maven2/com/squareup/okhttp3/okhttp/4.12.0/okhttp-4.12.0.pom)
declares Okio 3.6.0. This notice records that dependency and its unchanged upstream license;
the resolved Gradle graph must still be verified against the frozen distribution artifact.

## Go, Flutter, and Android dependencies

The exact dependency versions are defined by `go.mod`, `go.sum`, `ui/flutter/pubspec.lock`, and the
Gradle dependency graph. Flutter also generates package notices for its bundled dependencies.
Before formal distribution, NetPilot must generate a complete SBOM and verify every source,
binary, JAR, native library, Flutter package, and asset license against the frozen artifact.

## github.com/ncruces/go-sqlite3 v0.34.3

- Component: `github.com/ncruces/go-sqlite3@v0.34.3`
- Declared root license: MIT (`MIT`)
- Copyright: `Copyright (c) 2023 Nuno Cruces`
- Exact module content checksum: `h1:DYN5fylZd9C28Rgmo6ie8vbv1SB9/Ddy0kVBTEzM9nk=` (Go directory checksum, not a file SHA-256)
- Root LICENSE text: `ui/flutter/assets/legal/GO_SQLITE3_LICENSE.txt`
- Root LICENSE SHA-256: `8929c89a593807bf0c042272adc7301376a661050876bd702ebdd36cd7c55d2b`; bytes: 1068

The complete root LICENSE was matched to all members of this exact versioned module archive
using Go HashZip/Hash1 semantics and the native-buildinfo module checksum. This records only this
module root declaration. It does not assign a license to SQLite/C, go-sqlite3-wasm, extension or
transitive dependencies, or modified Mihomo. Legal review remains unknown; compatibility, complete
corresponding source/notices and formal-distribution readiness are separate unfinished reviews.

## github.com/ncruces/julianday v1.0.0

- Component: `github.com/ncruces/julianday@v1.0.0`
- Declared root license: MIT (`MIT`)
- Copyright: `Copyright (c) 2022 Nuno Cruces`
- Exact module content checksum: `h1:fH0OKwa7NWvniGQtxdJRxAgkBMolni2BjDHaWTxqt7M=` (Go directory checksum, not a file SHA-256)
- Root LICENSE text: `ui/flutter/assets/legal/JULIANDAY_LICENSE.txt`
- Root LICENSE SHA-256: `38ae43959daf953a393a585b2988672cb65a5a541aca0d0be5e72595a0a16883`; bytes: 1068

The complete root LICENSE was matched to all members of this exact versioned module archive
using Go HashZip/Hash1 semantics and the native-buildinfo module checksum. This records only this
module root declaration. It does not assign a license to SQLite/C, go-sqlite3-wasm, extension or
transitive dependencies, or modified Mihomo. Legal review remains unknown; compatibility, complete
corresponding source/notices and formal-distribution readiness are separate unfinished reviews.

## github.com/gofrs/uuid/v5 v5.4.0

- Component: `github.com/gofrs/uuid/v5@v5.4.0`
- Declared root license: MIT (`MIT`)
- Copyright: `Copyright (C) 2013-2018 by Maxim Bublis <b@codemonkey.ru>`
- Exact module content checksum: `h1:EfbpCTjqMuGyq5ZJwxqzn3Cbr2d0rUZU7v5ycAk/e/0=` (Go directory checksum, not a file SHA-256)
- Root LICENSE text: `ui/flutter/assets/legal/GOFRS_UUID_LICENSE.txt`
- Root LICENSE SHA-256: `92a328e1d5f3269b42e2ce32b4494eafdb3132f204a911c5c95cf3d8465490e4`; bytes: 1082

The complete root LICENSE was matched to all members of this exact versioned module archive
using Go HashZip/Hash1 semantics and the native-buildinfo module checksum. This records only this
module root declaration. It does not assign a license to SQLite/C, go-sqlite3-wasm, extension or
transitive dependencies, or modified Mihomo. Legal review remains unknown; compatibility, complete
corresponding source/notices and formal-distribution readiness are separate unfinished reviews.

## androidx.work:work-runtime:2.11.2

- Exact component PURL: `pkg:maven/androidx.work/work-runtime@2.11.2`
- Publisher POM declared license: Apache License, Version 2.0 (`Apache-2.0`)
- Direct original POM: `ui/flutter/assets/legal/MAVEN_WORK_RUNTIME_2.11.2.pom`
- POM SHA-256: `f0703497ea0c6cf4c3b242ef9baa6d8cc28c194563f95340e57f0eff4ae29ee4`; bytes: 5195
- Exact resolved artifact SHA-256: `7ed55d308f72d274bad72b224d568f70ae82b968de40aea31465688fb5c08d5c`; bytes: 1915957
- Artifact's original license entry: `META-INF/androidx/work/work-runtime/LICENSE.txt`
- Reversible byte-exact original terms record: `ui/flutter/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json`
- Standard Apache 2.0 reference text: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt` (shared text only, no Square attribution inherited)
- Original terms SHA-256: `809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0`; bytes: 10175

This records the exact version's single direct POM declaration and its own artifact license
terms. The record preserves the complete original UTF-8 text and its line endings; it does not normalize or rewrite the publisher bytes. It does not infer a license for transitive or embedded components. No copyright holder
is invented from the artifact name. Legal review, corresponding-source/notice completeness
and formal-distribution readiness remain unknown or incomplete.

## androidx.room:room-runtime-android:2.7.0

- Exact component PURL: `pkg:maven/androidx.room/room-runtime-android@2.7.0`
- Publisher POM declared license: Apache License, Version 2.0 (`Apache-2.0`)
- Direct original POM: `ui/flutter/assets/legal/MAVEN_ROOM_RUNTIME_ANDROID_2.7.0.pom`
- POM SHA-256: `f592f541a9c19e506ab2b033d589a6124887aff58156ceb747db4cae4f1e83b0`; bytes: 7516
- Exact resolved artifact SHA-256: `8310b9ba101646bd78f9dd65a5c8ae8c82171bcfa8341fc646893c9e8cc9a850`; bytes: 593135
- Artifact's original license entry: `META-INF/androidx/room/room-runtime/LICENSE.txt`
- Reversible byte-exact original terms record: `ui/flutter/assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json`
- Standard Apache 2.0 reference text: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt` (shared text only, no Square attribution inherited)
- Original terms SHA-256: `809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0`; bytes: 10175

This records the exact version's single direct POM declaration and its own artifact license
terms. The record preserves the complete original UTF-8 text and its line endings; it does not normalize or rewrite the publisher bytes. It does not infer a license for transitive or embedded components. No copyright holder
is invented from the artifact name. Legal review, corresponding-source/notice completeness
and formal-distribution readiness remain unknown or incomplete.

## github.com/RyuaNerin/go-krypto v1.3.0

- Exact component PURL: `pkg:golang/github.com/RyuaNerin/go-krypto@v1.3.0`
- Declared module-root license: `MIT`
- Original copyright line(s): `Copyright (c) 2020-2024 RyuaNerin`
- Exact native module directory checksum: `h1:smavTzSMAx8iuVlGb4pEwl9MD2qicqMzuXR2QWp2/Pg=` (Go h1 directory checksum, not file SHA-256)
- Original archive member: `github.com/RyuaNerin/go-krypto@v1.3.0/LICENSE`
- Original LICENSE SHA-256: `c2d2b9696b1303056e763bf9669bfdb956deb2d30dc5503ae9cdab8ee228e59f`; bytes: 1071
- Reversible original-text asset: `ui/flutter/assets/legal/GO_KRYPTO_LICENSE.json`

The complete original module archive was checked with Go HashZip/Hash1 semantics against
the exact native-buildinfo module checksum. The record preserves every original LICENSE byte,
including its line endings, and the App license page displays the decoded original text.
This is a declaration for this exact module root only. Embedded/transitive components,
corresponding source/notices, compatibility and legal review remain separate and unfinished.
No concluded license or release approval is asserted.

## github.com/andybalholm/brotli v1.1.1

- Exact component PURL: `pkg:golang/github.com/andybalholm/brotli@v1.1.1`
- Declared module-root license: `MIT`
- Original copyright line(s): `Copyright (c) 2009, 2010, 2013-2016 by the Brotli Authors.`
- Exact native module directory checksum: `h1:PR2pgnyFznKEugtsUo0xLdDop5SKXd5Qf5ysW+7XdTA=` (Go h1 directory checksum, not file SHA-256)
- Original archive member: `github.com/andybalholm/brotli@v1.1.1/LICENSE`
- Original LICENSE SHA-256: `3d180008e36922a4e8daec11c34c7af264fed5962d07924aea928c38e8663c94`; bytes: 1084
- Reversible original-text asset: `ui/flutter/assets/legal/BROTLI_LICENSE.json`

The complete original module archive was checked with Go HashZip/Hash1 semantics against
the exact native-buildinfo module checksum. The record preserves every original LICENSE byte,
including its line endings, and the App license page displays the decoded original text.
This is a declaration for this exact module root only. Embedded/transitive components,
corresponding source/notices, compatibility and legal review remain separate and unfinished.
No concluded license or release approval is asserted.

## github.com/ajg/form v1.7.1

- Exact component PURL: `pkg:golang/github.com/ajg/form@v1.7.1`
- Declared module-root license: `BSD-3-Clause`
- Original copyright line(s): `Copyright (c) 2014 Alvaro J. Genial. All rights reserved.; copyright notice, this list of conditions and the following disclaimer`
- Exact native module directory checksum: `h1:OsnBDzTkrWdrxvEnO68I72ZVGJGNaMwPhoAm0V+llgc=` (Go h1 directory checksum, not file SHA-256)
- Original archive member: `github.com/ajg/form@v1.7.1/LICENSE`
- Original LICENSE SHA-256: `a66b5c17a29c5b28713fc55662593eb22fab1332d0060bdae5ff8c890e821c67`; bytes: 1481
- Reversible original-text asset: `ui/flutter/assets/legal/AJG_FORM_LICENSE.json`

The complete original module archive was checked with Go HashZip/Hash1 semantics against
the exact native-buildinfo module checksum. The record preserves every original LICENSE byte,
including its line endings, and the App license page displays the decoded original text.
This is a declaration for this exact module root only. Embedded/transitive components,
corresponding source/notices, compatibility and legal review remain separate and unfinished.
No concluded license or release approval is asserted.

## github.com/bahlo/generic-list-go v0.2.0

- Exact component PURL: `pkg:golang/github.com/bahlo/generic-list-go@v0.2.0`
- Declared module-root license: `BSD-3-Clause`
- Original copyright line(s): `Copyright (c) 2009 The Go Authors. All rights reserved.; copyright notice, this list of conditions and the following disclaimer`
- Exact native module directory checksum: `h1:5sz/EEAK+ls5wF+NeqDpk5+iNdMDXrh3z3nPnH1Wvgk=` (Go h1 directory checksum, not file SHA-256)
- Original archive member: `github.com/bahlo/generic-list-go@v0.2.0/LICENSE`
- Original LICENSE SHA-256: `2d36597f7117c38b006835ae7f537487207d8ec407aa9d9980794b2030cbc067`; bytes: 1479
- Reversible original-text asset: `ui/flutter/assets/legal/GENERIC_LIST_GO_LICENSE.json`

The complete original module archive was checked with Go HashZip/Hash1 semantics against
the exact native-buildinfo module checksum. The record preserves every original LICENSE byte,
including its line endings, and the App license page displays the decoded original text.
This is a declaration for this exact module root only. Embedded/transitive components,
corresponding source/notices, compatibility and legal review remain separate and unfinished.
No concluded license or release approval is asserted.

## github.com/bodgit/plumbing v1.3.0

- Exact component PURL: `pkg:golang/github.com/bodgit/plumbing@v1.3.0`
- Declared module-root license: `BSD-3-Clause`
- Original copyright line(s): `Copyright (c) 2019, Matt Dainty`
- Exact native module directory checksum: `h1:pf9Itz1JOQgn7vEOE7v7nlEfBykYqvUYioC61TwWCFU=` (Go h1 directory checksum, not file SHA-256)
- Original archive member: `github.com/bodgit/plumbing@v1.3.0/LICENSE`
- Original LICENSE SHA-256: `5c74848524ad9ff97892be1d05418853eab0ea95e7f59545ba44153ef2017425`; bytes: 1512
- Reversible original-text asset: `ui/flutter/assets/legal/BODGIT_PLUMBING_LICENSE.json`

The complete original module archive was checked with Go HashZip/Hash1 semantics against
the exact native-buildinfo module checksum. The record preserves every original LICENSE byte,
including its line endings, and the App license page displays the decoded original text.
This is a declaration for this exact module root only. Embedded/transitive components,
corresponding source/notices, compatibility and legal review remain separate and unfinished.
No concluded license or release approval is asserted.

## github.com/bodgit/windows v1.0.1

- Exact component PURL: `pkg:golang/github.com/bodgit/windows@v1.0.1`
- Declared module-root license: `BSD-3-Clause`
- Original copyright line(s): `Copyright (c) 2020, Matt Dainty`
- Exact native module directory checksum: `h1:tF7K6KOluPYygXa3Z2594zxlkbKPAOvqr97etrGNIz4=` (Go h1 directory checksum, not file SHA-256)
- Original archive member: `github.com/bodgit/windows@v1.0.1/LICENSE`
- Original LICENSE SHA-256: `8e937a4f1e8d29fb77b8433044b21906774513e307153a53c68bd638c87a1b09`; bytes: 1512
- Reversible original-text asset: `ui/flutter/assets/legal/BODGIT_WINDOWS_LICENSE.json`

The complete original module archive was checked with Go HashZip/Hash1 semantics against
the exact native-buildinfo module checksum. The record preserves every original LICENSE byte,
including its line endings, and the App license page displays the decoded original text.
This is a declaration for this exact module root only. Embedded/transitive components,
corresponding source/notices, compatibility and legal review remain separate and unfinished.
No concluded license or release approval is asserted.

## androidx.annotation:annotation-jvm 1.9.1

- Exact component PURL: `pkg:maven/androidx.annotation/annotation-jvm@1.9.1`
- Direct publisher declaration: `Apache-2.0` (original direct GAV POM only)
- Exact artifact: `annotation-jvm-1.9.1.jar`; SHA-256: `1e343917ebf27ba96fe4dc52b1cad7fd32b738fbc6355bb6cd5b3b305d7212d0`; bytes: 60577
- Original POM asset: `ui/flutter/assets/legal/MAVEN_ANNOTATION_JVM_1.9.1.pom`; SHA-256: `89b99c218d60019316b50aab79816707bc21696c896a030e1b1ae038961bcb8e`; bytes: 1826
- Original artifact member: `META-INF/androidx/annotation/annotation/LICENSE.txt`
- Original terms: SHA-256 `809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0`; bytes: 10175
- Reversible shared terms and separate per-artifact source chains: `ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json`

This states only the exact publisher declaration and text present in this artifact. It does
not license embedded/transitive components or conclude compatibility, rights, regions,
corresponding-source/notices completeness or release readiness. No copyright holder is
invented from the component name; all original conditions/EOF are retained. Legal review
remains unknown. The earlier AndroidX work/room two-artifact record is unchanged.

## androidx.exifinterface:exifinterface 1.4.1

- Exact component PURL: `pkg:maven/androidx.exifinterface/exifinterface@1.4.1`
- Direct publisher declaration: `Apache-2.0` (original direct GAV POM only)
- Exact artifact: `exifinterface-1.4.1.aar`; SHA-256: `17e17a6b86bb54074d3a7ecfa695ab920eaff4cf667a8371ed82e377580cfcf6`; bytes: 75523
- Original POM asset: `ui/flutter/assets/legal/MAVEN_EXIFINTERFACE_1.4.1.pom`; SHA-256: `944e867584e20748613cc7610bd5fa10a968cc98cb59fdfdb863e9f0201df289`; bytes: 2004
- Original artifact member: `META-INF/androidx/exifinterface/exifinterface/LICENSE.txt`
- Original terms: SHA-256 `809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0`; bytes: 10175
- Reversible shared terms and separate per-artifact source chains: `ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json`

This states only the exact publisher declaration and text present in this artifact. It does
not license embedded/transitive components or conclude compatibility, rights, regions,
corresponding-source/notices completeness or release readiness. No copyright holder is
invented from the component name; all original conditions/EOF are retained. Legal review
remains unknown. The earlier AndroidX work/room two-artifact record is unchanged.

## androidx.room:room-common-jvm 2.7.0

- Exact component PURL: `pkg:maven/androidx.room/room-common-jvm@2.7.0`
- Direct publisher declaration: `Apache-2.0` (original direct GAV POM only)
- Exact artifact: `room-common-jvm-2.7.0.jar`; SHA-256: `b2a00b88c8b8d810d07ecbdf92fdff47db7f0ea884efe5c31cda7a526c9b1ae5`; bytes: 63047
- Original POM asset: `ui/flutter/assets/legal/MAVEN_ROOM_COMMON_JVM_2.7.0.pom`; SHA-256: `8ea01b5d78a7eee5697975ab5d0ef5b8aad1f9566dc915b1807858f6b9270be8`; bytes: 4795
- Original artifact member: `META-INF/androidx/room/room-common/LICENSE.txt`
- Original terms: SHA-256 `809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0`; bytes: 10175
- Reversible shared terms and separate per-artifact source chains: `ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json`

This states only the exact publisher declaration and text present in this artifact. It does
not license embedded/transitive components or conclude compatibility, rights, regions,
corresponding-source/notices completeness or release readiness. No copyright holder is
invented from the component name; all original conditions/EOF are retained. Legal review
remains unknown. The earlier AndroidX work/room two-artifact record is unchanged.

## androidx.sqlite:sqlite-android 2.5.0

- Exact component PURL: `pkg:maven/androidx.sqlite/sqlite-android@2.5.0`
- Direct publisher declaration: `Apache-2.0` (original direct GAV POM only)
- Exact artifact: `sqlite-release.aar`; SHA-256: `2b02be3aed8d2994021afe072185af94e29422ffe8066df88868efaca1161ef0`; bytes: 39449
- Original POM asset: `ui/flutter/assets/legal/MAVEN_SQLITE_ANDROID_2.5.0.pom`; SHA-256: `e5dc07ce1a335bcd127c3d04b594dd2a83f61887a5e933327373866cc4edbf30`; bytes: 3184
- Original artifact member: `META-INF/androidx/sqlite/sqlite/LICENSE.txt`
- Original terms: SHA-256 `809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0`; bytes: 10175
- Reversible shared terms and separate per-artifact source chains: `ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json`

This states only the exact publisher declaration and text present in this artifact. It does
not license embedded/transitive components or conclude compatibility, rights, regions,
corresponding-source/notices completeness or release readiness. No copyright holder is
invented from the component name; all original conditions/EOF are retained. Legal review
remains unknown. The earlier AndroidX work/room two-artifact record is unchanged.

## androidx.sqlite:sqlite-framework-android 2.5.0

- Exact component PURL: `pkg:maven/androidx.sqlite/sqlite-framework-android@2.5.0`
- Direct publisher declaration: `Apache-2.0` (original direct GAV POM only)
- Exact artifact: `sqlite-framework-release.aar`; SHA-256: `850de703d95b91f504774981a90fa829799cdfc9eab203692d24a0c40d7e71e7`; bytes: 50435
- Original POM asset: `ui/flutter/assets/legal/MAVEN_SQLITE_FRAMEWORK_ANDROID_2.5.0.pom`; SHA-256: `8d1f2657347e05d7145990bdc84d091a296a2ce1eccc007c25e71ebaef02ceec`; bytes: 3434
- Original artifact member: `META-INF/androidx/sqlite/sqlite-framework/LICENSE.txt`
- Original terms: SHA-256 `809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0`; bytes: 10175
- Reversible shared terms and separate per-artifact source chains: `ui/flutter/assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json`

This states only the exact publisher declaration and text present in this artifact. It does
not license embedded/transitive components or conclude compatibility, rights, regions,
corresponding-source/notices completeness or release readiness. No copyright holder is
invented from the component name; all original conditions/EOF are retained. Legal review
remains unknown. The earlier AndroidX work/room two-artifact record is unchanged.

## Additional exact direct Maven publisher declarations

These declarations use each component's own published GAV POM, linked to the separately
retained standard Apache-2.0 terms in `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`.
They do not assert an artifact LICENSE/NOTICE member or embedded/transitive coverage.
The shared source record is `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`.
Legal review remains unknown; corresponding-source/notices completeness, compatibility
and release approval remain separate and unfinished.

## androidx.activity:activity 1.8.1

- Exact component PURL: `pkg:maven/androidx.activity/activity@1.8.1`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `activity-1.8.1.aar`; SHA-256: `66bc2c13bd91fb8ea09e445b21f784d3e5d3a9ec9b180cd07e0e9208c2f939c6`; bytes: 169669
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.activity_activity_1.8.1.pom`; SHA-256: `c0ccbb0f6bd3f3a4fe338811dd8aee19b4919f4197613ee801bf33dd6dd702d7`; bytes: 4131
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.annotation:annotation-experimental 1.4.1

- Exact component PURL: `pkg:maven/androidx.annotation/annotation-experimental@1.4.1`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `annotation-experimental-1.4.1.aar`; SHA-256: `6bd4c7c7476f8260cd3bdbb81183583e93fc9f790c27dea7dc314181cbf87aa0`; bytes: 39841
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.annotation_annotation-experimental_1.4.1.pom`; SHA-256: `fe57b228417f4d7c677903dc61fb4a7cf993d603499de26d8d8113e477cc4f1b`; bytes: 2031
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.arch.core:core-common 2.2.0

- Exact component PURL: `pkg:maven/androidx.arch.core/core-common@2.2.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `core-common-2.2.0.jar`; SHA-256: `65308a06b1c00ee186cb9e19321383f043b993813f1522c47f4a3e3303bdba41`; bytes: 11657
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.arch.core_core-common_2.2.0.pom`; SHA-256: `1e17d4af8d6425be2a69f8af4d654a87e0456259a9eef1542869bcb023547e28`; bytes: 1704
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.arch.core:core-runtime 2.2.0

- Exact component PURL: `pkg:maven/androidx.arch.core/core-runtime@2.2.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `core-runtime-2.2.0.aar`; SHA-256: `a1be5e0caa2b07623862af6ae21b3ab0718123245184d0e30dea81b53f990a47`; bytes: 7577
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.arch.core_core-runtime_2.2.0.pom`; SHA-256: `0f953706598140d9d8735cdd5aeb1fa35933f4e2f31c0bf3eb81a053a4c8c1a5`; bytes: 1920
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.collection:collection-jvm 1.4.2

- Exact component PURL: `pkg:maven/androidx.collection/collection-jvm@1.4.2`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `collection-jvm-1.4.2.jar`; SHA-256: `984ce9bd780055eafb8a105aca3f514686bf7b1b6272ec7c645a98ce40fc7db4`; bytes: 775789
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.collection_collection-jvm_1.4.2.pom`; SHA-256: `adbb379e2b160f08e63e341ad04bbcc7033f6d868ec51ac11e4334642a4e39ef`; bytes: 2414
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.concurrent:concurrent-futures-ktx 1.1.0

- Exact component PURL: `pkg:maven/androidx.concurrent/concurrent-futures-ktx@1.1.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `concurrent-futures-ktx-1.1.0.jar`; SHA-256: `1968bf52039e38636aa6f114cd17d7256919d1e8997417716fef9d1da1f24d85`; bytes: 5605
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.concurrent_concurrent-futures-ktx_1.1.0.pom`; SHA-256: `c903f8f51e3f4ea5e7e1f0a6fe3be873c357221227d103d08d7fd042f4b7570c`; bytes: 2143
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.concurrent:concurrent-futures 1.1.0

- Exact component PURL: `pkg:maven/androidx.concurrent/concurrent-futures@1.1.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `concurrent-futures-1.1.0.jar`; SHA-256: `0ce067c514a0d1049d1bebdf709e344ed3266fe9744275682937cdcb13334e9e`; bytes: 25987
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.concurrent_concurrent-futures_1.1.0.pom`; SHA-256: `748a34eb5d13d19d187adecaea82667fded5f1b0b98a655e13ed2e4a8b3d8ae6`; bytes: 1888
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.core:core-ktx 1.13.1

- Exact component PURL: `pkg:maven/androidx.core/core-ktx@1.13.1`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `core-ktx-1.13.1.aar`; SHA-256: `19ba50d094c7368ede1b4ccf1195ceb83e35970736593f823e5af716f8d05d70`; bytes: 171581
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.core_core-ktx_1.13.1.pom`; SHA-256: `31cc345b8c6cdd2046dcf67872df8a8cb4f44ea0cade4df80002caa7e3b71809`; bytes: 2450
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.core:core 1.13.1

- Exact component PURL: `pkg:maven/androidx.core/core@1.13.1`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `core-1.13.1.aar`; SHA-256: `2c27de199535675005553066597a4b20fa1eea7c228ab4ef6b32b5fe39ca1f59`; bytes: 1270406
- Exact selected artifact: `core-1.13.1.aar`; SHA-256: `2c27de199535675005553066597a4b20fa1eea7c228ab4ef6b32b5fe39ca1f59`; bytes: 1270406
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.core_core_1.13.1.pom`; SHA-256: `527abfa5a8d6af748b37e1c0162d1633a2d5ea4387b0205a8b436b6214ba1cf6`; bytes: 3654
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.customview:customview 1.0.0

- Exact component PURL: `pkg:maven/androidx.customview/customview@1.0.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `customview-1.0.0.aar`; SHA-256: `20e5b8f6526a34595a604f56718da81167c0b40a7a94a57daa355663f2594df2`; bytes: 33238
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.customview_customview_1.0.0.pom`; SHA-256: `ce9e47b87184f5bd5e139e9becd5b26476d42d78c31bf2fdedc37acb41b9ad49`; bytes: 1795
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.fragment:fragment 1.7.1

- Exact component PURL: `pkg:maven/androidx.fragment/fragment@1.7.1`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `fragment-1.7.1.aar`; SHA-256: `7ddebe9d830a04963733dcb340cab4bac1e69dfca797a6d59aa7bc56282150af`; bytes: 381295
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.fragment_fragment_1.7.1.pom`; SHA-256: `18bbbd3a53f8c1f026be496a847d9607ae06da9cb0f85f47f702fd27e2bd3906`; bytes: 5439
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.interpolator:interpolator 1.0.0

- Exact component PURL: `pkg:maven/androidx.interpolator/interpolator@1.0.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `interpolator-1.0.0.aar`; SHA-256: `33193135a64fe21fa2c35eec6688f1a76e512606c0fc83dc1b689e37add7732a`; bytes: 7669
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.interpolator_interpolator_1.0.0.pom`; SHA-256: `0ddc07cc39699f48ecd9ec894b5830c0f09e22e82959294edf37217224c88b7b`; bytes: 1608
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.lifecycle:lifecycle-common-java8 2.7.0

- Exact component PURL: `pkg:maven/androidx.lifecycle/lifecycle-common-java8@2.7.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `lifecycle-common-java8-2.7.0.jar`; SHA-256: `c6deada2fac53b8ea6523dbda77597b128006674616f140f04df23264c6d1aa3`; bytes: 261
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-common-java8_2.7.0.pom`; SHA-256: `c29de269fca03230d0fb5ebf9c9560950b9f9bcd540ed7fcf85c08beca1afddb`; bytes: 5246
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.lifecycle:lifecycle-common 2.7.0

- Exact component PURL: `pkg:maven/androidx.lifecycle/lifecycle-common@2.7.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `lifecycle-common-2.7.0.jar`; SHA-256: `533ded8ee0645a18f6653da53fe1ec5a15430e7f36a737d45e410531f30f3318`; bytes: 56617
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-common_2.7.0.pom`; SHA-256: `8a7c2448917f84fa6793dfe8563b49c96562d6e86eed19c642ef300d5cd16bc0`; bytes: 5939
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.lifecycle:lifecycle-livedata-core-ktx 2.7.0

- Exact component PURL: `pkg:maven/androidx.lifecycle/lifecycle-livedata-core-ktx@2.7.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `lifecycle-livedata-core-ktx-2.7.0.aar`; SHA-256: `a97f4c2191ebdd32f99ac229597bd1a92446b01cd1a088d13494cc05cabf0def`; bytes: 20190
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata-core-ktx_2.7.0.pom`; SHA-256: `67502b56b0695b2c2a1c8ff2b93ebd23b6c3d0c214f1ea3b96211eca98960fc4`; bytes: 5316
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.lifecycle:lifecycle-livedata-core 2.7.0

- Exact component PURL: `pkg:maven/androidx.lifecycle/lifecycle-livedata-core@2.7.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `lifecycle-livedata-core-2.7.0.aar`; SHA-256: `af8e11b87e030d6e3107ed39adcf01fa10d6259eb15c43cba6e7b4e3ffaedf27`; bytes: 11311
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata-core_2.7.0.pom`; SHA-256: `d8e8a0ccedc798db560c637df432159cb05ec3ad18f9b8f6648f59bd4580acd6`; bytes: 5651
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.lifecycle:lifecycle-livedata 2.7.0

- Exact component PURL: `pkg:maven/androidx.lifecycle/lifecycle-livedata@2.7.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `lifecycle-livedata-2.7.0.aar`; SHA-256: `9affa24c6160dc8cadaac9422d4f714e5009537d0243afc4bc74b5b7cf0de4ad`; bytes: 57786
- Exact selected artifact: `lifecycle-livedata-2.7.0.aar`; SHA-256: `9affa24c6160dc8cadaac9422d4f714e5009537d0243afc4bc74b5b7cf0de4ad`; bytes: 57786
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-livedata_2.7.0.pom`; SHA-256: `69885fd126b6866da760421636cb31cbf0fc5195f9962f45b9775c2d18496fc8`; bytes: 6091
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.lifecycle:lifecycle-process 2.7.0

- Exact component PURL: `pkg:maven/androidx.lifecycle/lifecycle-process@2.7.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `lifecycle-process-2.7.0.aar`; SHA-256: `6fb33d9473a4933da9d98a0b12b606127e80681bd9b90309ccd2c2230863b939`; bytes: 16079
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-process_2.7.0.pom`; SHA-256: `7b07a80cb709396b69b071ea1a9177846ed699b4b44bebb1f9bad8bbbf21a23d`; bytes: 5664
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.lifecycle:lifecycle-runtime 2.7.0

- Exact component PURL: `pkg:maven/androidx.lifecycle/lifecycle-runtime@2.7.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `lifecycle-runtime-2.7.0.aar`; SHA-256: `81c6fb1dbb6a3cd7dc827d7b08e1c8142ed3a400a3422441108480e22f8937c4`; bytes: 21940
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-runtime_2.7.0.pom`; SHA-256: `fec5849eef5069ae19f0c6270d76421485f461f1025c90277b05ddd713c7e365`; bytes: 6038
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.lifecycle:lifecycle-service 2.7.0

- Exact component PURL: `pkg:maven/androidx.lifecycle/lifecycle-service@2.7.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `lifecycle-service-2.7.0.aar`; SHA-256: `e31bd0e92bd0b31b360448ca5a5b80fc1f63507bb4ee8e9bd300437449d1789b`; bytes: 6103
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-service_2.7.0.pom`; SHA-256: `0d4b166e5e33ce701ba163347d15538d4306d06d94f437767fb605a8c647df4a`; bytes: 5275
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.lifecycle:lifecycle-viewmodel-savedstate 2.7.0

- Exact component PURL: `pkg:maven/androidx.lifecycle/lifecycle-viewmodel-savedstate@2.7.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `lifecycle-viewmodel-savedstate-2.7.0.aar`; SHA-256: `57c578862e219e360c6957ff0bca6f169707b1e5582d4fa593e284f7f63e33f6`; bytes: 39363
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-viewmodel-savedstate_2.7.0.pom`; SHA-256: `df0107a734b53080a2847bfabbf8e127958b765f6d5a0d5e028281af3964623f`; bytes: 6300
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.lifecycle:lifecycle-viewmodel 2.7.0

- Exact component PURL: `pkg:maven/androidx.lifecycle/lifecycle-viewmodel@2.7.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `lifecycle-viewmodel-2.7.0.aar`; SHA-256: `4e1d92e289920cd7b50e3671b9191bd413407349cda6f602b0285464f41c1c82`; bytes: 39819
- Exact selected artifact: `lifecycle-viewmodel-2.7.0.aar`; SHA-256: `4e1d92e289920cd7b50e3671b9191bd413407349cda6f602b0285464f41c1c82`; bytes: 39819
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.lifecycle_lifecycle-viewmodel_2.7.0.pom`; SHA-256: `700f289173adcd0c6144da0c692c4e40b0a83af5a1392c544da982f4aabbd48e`; bytes: 5248
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.loader:loader 1.0.0

- Exact component PURL: `pkg:maven/androidx.loader/loader@1.0.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `loader-1.0.0.aar`; SHA-256: `11f735cb3b55c458d470bed9e25254375b518b4b1bad6926783a7026db0f5025`; bytes: 33445
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.loader_loader_1.0.0.pom`; SHA-256: `c978d550808b47434aa49a63164110a50b55b0bcc6160a93a2e37d5110df8c5e`; bytes: 2207
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.profileinstaller:profileinstaller 1.3.1

- Exact component PURL: `pkg:maven/androidx.profileinstaller/profileinstaller@1.3.1`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `profileinstaller-1.3.1.aar`; SHA-256: `d0e402ec31f24028a1dc7eb6a0a3f9d9635c1459392cd734396343b73d673948`; bytes: 47619
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.profileinstaller_profileinstaller_1.3.1.pom`; SHA-256: `08263eb70a814a7cb26d11d3a83825f84c29f3e4b59f9134724e0e02e2bbd768`; bytes: 2418
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.savedstate:savedstate 1.2.1

- Exact component PURL: `pkg:maven/androidx.savedstate/savedstate@1.2.1`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `savedstate-1.2.1.aar`; SHA-256: `21a7d4bcf6bdb94ad7b9283801529300b4fbb8808ca4f191e0cdce6fd8e4705a`; bytes: 20217
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.savedstate_savedstate_1.2.1.pom`; SHA-256: `0d33bc285df1e12f22780f1624a6f0b38ea2a6181b0955ec6641caf620c50cbf`; bytes: 2549
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.startup:startup-runtime 1.1.1

- Exact component PURL: `pkg:maven/androidx.startup/startup-runtime@1.1.1`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `startup-runtime-1.1.1.aar`; SHA-256: `e0a6329a371262fe4c450372b70fdaf33b769ef6917094723787cfce896b1dd3`; bytes: 19371
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.startup_startup-runtime_1.1.1.pom`; SHA-256: `f4114b5c6859bb1bc3caf281cb6d6f25998fa7f7292c64ceaea74a93210e746b`; bytes: 1949
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.tracing:tracing-ktx 1.2.0

- Exact component PURL: `pkg:maven/androidx.tracing/tracing-ktx@1.2.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `tracing-ktx-1.2.0.aar`; SHA-256: `c33f9cbd931e6190ca38aa09bf8a7a8a19391d4b0fb7a7605a6b59f2d42580d1`; bytes: 6007
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.tracing_tracing-ktx_1.2.0.pom`; SHA-256: `8958b5a0153c1a82cb133703d3d11155898738280a354e92ca1817d7ca6f4cb7`; bytes: 2200
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.tracing:tracing 1.2.0

- Exact component PURL: `pkg:maven/androidx.tracing/tracing@1.2.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `tracing-1.2.0.aar`; SHA-256: `6faa90390d1fdbf0adb9a99bf99de67b94c6c6f35aea9510593a9d17973736a2`; bytes: 6060
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.tracing_tracing_1.2.0.pom`; SHA-256: `f34bec4eb58871d31002901377108aaa1ebfe77fa6d882b8b86200b158e26ea1`; bytes: 1968
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.versionedparcelable:versionedparcelable 1.1.1

- Exact component PURL: `pkg:maven/androidx.versionedparcelable/versionedparcelable@1.1.1`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `versionedparcelable-1.1.1.aar`; SHA-256: `57e8d93260d18d5b9007c9eed3c64ad159de90c8609ebfc74a347cbd514535a4`; bytes: 31061
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.versionedparcelable_versionedparcelable_1.1.1.pom`; SHA-256: `5f51e65873ca612de3838fa90d2ee95b8d040efd31b9c390a19bf94d615cdb2f`; bytes: 1643
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.viewpager:viewpager 1.0.0

- Exact component PURL: `pkg:maven/androidx.viewpager/viewpager@1.0.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `viewpager-1.0.0.aar`; SHA-256: `147af4e14a1984010d8f155e5e19d781f03c1d70dfed02a8e0d18428b8fc8682`; bytes: 53513
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.viewpager_viewpager_1.0.0.pom`; SHA-256: `1f72f836339d03c6eb013f65075e76ca87075a577578eb4f95f74a3a5d253128`; bytes: 1997
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.window.extensions.core:core 1.0.0

- Exact component PURL: `pkg:maven/androidx.window.extensions.core/core@1.0.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `core-1.0.0.aar`; SHA-256: `3100854b2dc0de5c4d88b47e1c5db30801770c821dca28189443b7624f4008ae`; bytes: 3737
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.window.extensions.core_core_1.0.0.pom`; SHA-256: `ec7573c61c1f9f510f6e5bcad2683b4dcb401fee75426c0f57b41490836791c8`; bytes: 1997
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.window:window-java 1.2.0

- Exact component PURL: `pkg:maven/androidx.window/window-java@1.2.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `window-java-1.2.0.aar`; SHA-256: `e3defb5ee3857757505d7ad66275dc3a0b014169301b89d6e4eec03b0e45bcab`; bytes: 11547
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.window_window-java_1.2.0.pom`; SHA-256: `73570afdc9db596396a92beefe4de5d22afac7eab112c4ab30737bb7f884a1fd`; bytes: 3305
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## androidx.window:window 1.2.0

- Exact component PURL: `pkg:maven/androidx.window/window@1.2.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `window-1.2.0.aar`; SHA-256: `a834c217d973112777533daf1281dab33bd778fadd2d66bebc39b5fe81a890ac`; bytes: 347924
- Original POM asset: `ui/flutter/assets/legal/MAVEN_androidx.window_window_1.2.0.pom`; SHA-256: `280c00e2495e1d5749b1c0ab59fc728a2964ccb33f5e11880857ee2efe4ec15b`; bytes: 3753
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## com.getkeepsafe.relinker:relinker 1.4.5

- Exact component PURL: `pkg:maven/com.getkeepsafe.relinker/relinker@1.4.5`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `relinker-1.4.5.aar`; SHA-256: `b03b4d113a9fef79400ae854c17757c2915725e6ffd1d61116eadaeb5613374a`; bytes: 27284
- Original POM asset: `ui/flutter/assets/legal/MAVEN_com.getkeepsafe.relinker_relinker_1.4.5.pom`; SHA-256: `099e4e007b80700c25190b81ac7b256f42b04f1e829dbd0673f0c415e9613426`; bytes: 1615
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## org.jetbrains.kotlin:kotlin-stdlib-jdk7 1.9.10

- Exact component PURL: `pkg:maven/org.jetbrains.kotlin/kotlin-stdlib-jdk7@1.9.10`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `kotlin-stdlib-jdk7-1.9.10.jar`; SHA-256: `ac6361bf9ad1ed382c2103d9712c47cdec166232b4903ed596e8876b0681c9b7`; bytes: 959
- Original POM asset: `ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib-jdk7_1.9.10.pom`; SHA-256: `c7fa67c7961320b89d85a3ca59a2e18c2c65850845595dcae4b46af6945edcd5`; bytes: 1389
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## org.jetbrains.kotlin:kotlin-stdlib-jdk8 1.9.10

- Exact component PURL: `pkg:maven/org.jetbrains.kotlin/kotlin-stdlib-jdk8@1.9.10`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `kotlin-stdlib-jdk8-1.9.10.jar`; SHA-256: `a4c74d94d64ce1abe53760fe0389dd941f6fc558d0dab35e47c085a11ec80f28`; bytes: 965
- Original POM asset: `ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib-jdk8_1.9.10.pom`; SHA-256: `5f4b94dd3065a7764c37fa15de2ad6d81f40d59f8cb33f17d181c6384fb7a72e`; bytes: 1581
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## org.jetbrains.kotlin:kotlin-stdlib 2.3.20

- Exact component PURL: `pkg:maven/org.jetbrains.kotlin/kotlin-stdlib@2.3.20`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `kotlin-stdlib-2.3.20.jar`; SHA-256: `0ae12504a5040ebaf37703908483420d1a5624dd1d93f357665f8c77c848a01e`; bytes: 1804720
- Original POM asset: `ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlin_kotlin-stdlib_2.3.20.pom`; SHA-256: `c83c02d9a7e2e954730491c33c2f1dc03c27662e27b566ec2b44d2d018639b98`; bytes: 2301
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## org.jetbrains.kotlinx:kotlinx-coroutines-android 1.9.0

- Exact component PURL: `pkg:maven/org.jetbrains.kotlinx/kotlinx-coroutines-android@1.9.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `kotlinx-coroutines-android-1.9.0.jar`; SHA-256: `bd783acd2f9738845d58380f46f45b5cde95d0cb03027d56725338b26bfc4d72`; bytes: 19247
- Original POM asset: `ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlinx_kotlinx-coroutines-android_1.9.0.pom`; SHA-256: `be86020cd5b93b8a68ca43185a049b9b0baa345fd1be1fdaa014fdaef92d6e7c`; bytes: 2220
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## org.jetbrains.kotlinx:kotlinx-coroutines-core-jvm 1.9.0

- Exact component PURL: `pkg:maven/org.jetbrains.kotlinx/kotlinx-coroutines-core-jvm@1.9.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `kotlinx-coroutines-core-jvm-1.9.0.jar`; SHA-256: `ad89c2892235e670f222d819cb3d81188143cb19a05b59df9889ae4269f5c70a`; bytes: 1463587
- Original POM asset: `ui/flutter/assets/legal/MAVEN_org.jetbrains.kotlinx_kotlinx-coroutines-core-jvm_1.9.0.pom`; SHA-256: `19c4889941b3aa098bd57cc64f02f9adacc654d571a12a956de4b5bb148c6499`; bytes: 2195
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## org.jetbrains:annotations 23.0.0

- Exact component PURL: `pkg:maven/org.jetbrains/annotations@23.0.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `annotations-23.0.0.jar`; SHA-256: `7b0f19724082cbfcbc66e5abea2b9bc92cf08a1ea11e191933ed43801eb3cd05`; bytes: 29371
- Original POM asset: `ui/flutter/assets/legal/MAVEN_org.jetbrains_annotations_23.0.0.pom`; SHA-256: `c9490f655132328df2cfbcfdf743f53fc3916d6c1d10437175a6ca6e3a67771c`; bytes: 1354
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## org.jspecify:jspecify 1.0.0

- Exact component PURL: `pkg:maven/org.jspecify/jspecify@1.0.0`
- Direct publisher declaration: `Apache-2.0` (own direct GAV POM only)
- Exact selected artifact: `jspecify-1.0.0.jar`; SHA-256: `1fad6e6be7557781e4d33729d49ae1cdc8fdda6fe477bb0cc68ce351eafdfbab`; bytes: 3819
- Original POM asset: `ui/flutter/assets/legal/MAVEN_org.jspecify_jspecify_1.0.0.pom`; SHA-256: `cdab929a3b95211f43d2090c5e2d0dfe8465960e378bc32b35841dab324433a6`; bytes: 1511
- Standard terms: `ui/flutter/assets/legal/OKHTTP_LICENSE.txt`; shared exact POM/artifact source binding: `ui/flutter/assets/legal/MAVEN_DIRECT_PUBLISHER_DECLARATIONS.json`

## github.com/metacubex/quic-go

Mihomo links the MetaCubeX quic-go fork at `v0.59.1-0.20260606115121-0662b57ad5bf`.
The Go module checksum is `h1:WvIp5pF+LLZwg0I6555eMVlKFrLrqQqPKob6XW6niyo=`.
Its root MIT license credits the quic-go authors and Google, Inc.
The APK includes the complete module license in `ui/flutter/assets/legal/QUIC_GO_LICENSE.txt`.

The APK also includes the vendored MIT notices for the Mihomo transports described above in
`ui/flutter/assets/legal/MIHOMO_FAKETCP_LICENSE.txt` and `ui/flutter/assets/legal/MIHOMO_KCPTUN_LICENSE.txt`.

## Android native and Flutter notices

`ui/flutter/assets/legal/ANDROID_GO_NOTICES.json` contains the original notice texts for the
Go runtime and the modules linked into the Android bridge. Each text lists its versioned source
paths. Help displays these notices. Run `python3 scripts/android_native_notices.py <aar> --check-sources`
to compare them with the pinned source archives and repository replacements.

Flutter packages ship their notices in `assets/flutter_assets/NOTICES.Z`. The Flutter SDK
notice covers `flutter_localizations`. The engine contributes its individual component notices
from `sky_engine/LICENSE` to that same archive.

## Desktop Preview distributions

The Ubuntu amd64 package and Windows x64 archive/installer include the NetPilot desktop daemon linked with the modified Mihomo and sing-tun sources, together with a Flutter runner, engine and assets. Ubuntu also includes NetPilot’s Polkit helper, per-user TUN launcher and package hooks. Bind their sources and the actual bundled libraries to each package inventory.

### Wintun 0.14.1 signed prebuilt binaries

The embedded sing-tun tree carries four upstream `wintun.dll` files under `third_party/mihomo/third_party/sing-tun/internal/wintun/`. The Windows x64 Go wrapper embeds the amd64 file into the daemon. WireGuard LLC’s **Prebuilt Binaries License** covers the exact signed DLLs. The Windows package carries the upstream terms in `licenses/wintun-0.14.1.txt`. The vendored copy is `internal/wintun/prebuilt-binaries-license.txt` in the sing-tun tree. Upstream ZIP SHA-256 is `07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51`. [Wintun distribution](https://www.wintun.net/) · [Prebuilt Binaries License](https://git.zx2c4.com/wintun/tree/prebuilt-binaries-license.txt)

| DLL directory | SHA-256 of the tracked DLL |
| --- | --- |
| `amd64` | `e5da8447dc2c320edc0fc52fa01885c103de8c118481f683643cacc3220dafce` |
| `x86` | `d694fa46ab4cfebcb2632d094c7aa97278eef2f8052438621766d863ae98a931` |
| `arm64` | `f7ba89005544be9d85231a9e0d5f23b2d15b3311667e2dad0debd344918a3f80` |
| `arm` | `daad267411ecdc70a0535e274d2c3e9da3d0084bdac7662cb8424dd4a031b4d9` |

### Microsoft Visual C++ runtime

The Windows packager copies x64 CRT DLLs from the build toolchain’s redistributable directory. It requires `msvcp140.dll`, `vcruntime140.dll` and `vcruntime140_1.dll` and may copy additional DLLs from that CRT directory. Record every shipped file’s version and hash and check the applicable Visual Studio license and REDIST list for the candidate. [Microsoft redistribution guidance](https://learn.microsoft.com/en-us/cpp/windows/redistributing-visual-cpp-files)
