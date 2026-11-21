import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:flutter/foundation.dart';

/// Bundled exact declarations only; corresponding source and review stay separate.
class BundledLicenseAsset {
  const BundledLicenseAsset(this.path, this.packages, this.sha256, this.bytes,
      {this.modulePackage,
      this.artifactRecord = false,
      this.originalRecordMetadata});
  final String path;
  final List<String> packages;
  final String sha256;
  final int bytes;
  final String? modulePackage;
  final bool artifactRecord;
  final String? originalRecordMetadata;
}

const netPilotModuleRootLicenseAssets = <String, String>{
  'assets/legal/GO_KRYPTO_LICENSE.json':
      'github.com/RyuaNerin/go-krypto@v1.3.0',
  'assets/legal/BROTLI_LICENSE.json': 'github.com/andybalholm/brotli@v1.1.1',
  'assets/legal/AJG_FORM_LICENSE.json': 'github.com/ajg/form@v1.7.1',
  'assets/legal/GENERIC_LIST_GO_LICENSE.json':
      'github.com/bahlo/generic-list-go@v0.2.0',
  'assets/legal/BODGIT_PLUMBING_LICENSE.json':
      'github.com/bodgit/plumbing@v1.3.0',
  'assets/legal/BODGIT_WINDOWS_LICENSE.json':
      'github.com/bodgit/windows@v1.0.1',
};

const netPilotBundledLicenseAssets = <BundledLicenseAsset>[
  BundledLicenseAsset(
      'assets/legal/LICENSE.txt',
      <String>['NetPilot'],
      '3972dc9744f6499f0f9b2dbf76696f2ae7ad8af9b23dde66d6af86c9dfb36986',
      35149),
  BundledLicenseAsset(
      'assets/legal/THIRD_PARTY_NOTICES.md',
      <String>['NetPilot third-party notices'],
      '27700aa96d7fb8e8461e53599f2adac326e3591d189276f7b7b1079309536bf7',
      55781),
  BundledLicenseAsset(
      'assets/legal/ANDROID_GO_NOTICES.json',
      <String>['Android Go runtime and linked module notices'],
      '9e7d0d52b221259513d74906adccda99a47edf7ec5cb989cd3397707ddfff09b',
      426461),
  BundledLicenseAsset(
      'assets/legal/QUIC_GO_LICENSE.txt',
      <String>[
        'github.com/metacubex/quic-go@v0.59.1-0.20260606115121-0662b57ad5bf (module root LICENSE declaration)'
      ],
      '77d0b7b53e8abb84cf4dd3f9945a7fdf27044240d2e8023966a721a9a46fe96e',
      1091),
  BundledLicenseAsset(
      'assets/legal/MIHOMO_FAKETCP_LICENSE.txt',
      <String>['Mihomo faketcp (tcpraw-derived)'],
      '0f892a0c3a910e7c59ba0dfe4178f64bc4d64a2f476d5ce1a3906d65631ad517',
      1128),
  BundledLicenseAsset(
      'assets/legal/MIHOMO_KCPTUN_LICENSE.txt',
      <String>['Mihomo kcptun-derived code'],
      '0013dccd233c44fdf6878ed92e23b230be685b5477cef0e821ad113b7e583783',
      1071),
  BundledLicenseAsset(
      'assets/legal/GO_SQLITE3_LICENSE.txt',
      <String>[
        'github.com/ncruces/go-sqlite3@v0.34.3 (module root LICENSE declaration)'
      ],
      '8929c89a593807bf0c042272adc7301376a661050876bd702ebdd36cd7c55d2b',
      1068),
  BundledLicenseAsset(
      'assets/legal/JULIANDAY_LICENSE.txt',
      <String>[
        'github.com/ncruces/julianday@v1.0.0 (module root LICENSE declaration)'
      ],
      '38ae43959daf953a393a585b2988672cb65a5a541aca0d0be5e72595a0a16883',
      1068),
  BundledLicenseAsset(
      'assets/legal/GOFRS_UUID_LICENSE.txt',
      <String>[
        'github.com/gofrs/uuid/v5@v5.4.0 (module root LICENSE declaration)'
      ],
      '92a328e1d5f3269b42e2ce32b4494eafdb3132f204a911c5c95cf3d8465490e4',
      1082),
  BundledLicenseAsset(
      'assets/legal/OKHTTP_LICENSE.txt',
      <String>[
        'com.squareup.okhttp3:okhttp:4.12.0 (Apache declaration)',
        'com.squareup.okio:okio-jvm:3.6.0 (Apache declaration)',
        'com.squareup.okio:okio:3.6.0 (Apache declaration)',
        'androidx.activity:activity:1.8.1 (direct publisher POM declaration)',
        'androidx.annotation:annotation-experimental:1.4.1 (direct publisher POM declaration)',
        'androidx.arch.core:core-common:2.2.0 (direct publisher POM declaration)',
        'androidx.arch.core:core-runtime:2.2.0 (direct publisher POM declaration)',
        'androidx.collection:collection-jvm:1.4.2 (direct publisher POM declaration)',
        'androidx.concurrent:concurrent-futures-ktx:1.1.0 (direct publisher POM declaration)',
        'androidx.concurrent:concurrent-futures:1.1.0 (direct publisher POM declaration)',
        'androidx.core:core-ktx:1.13.1 (direct publisher POM declaration)',
        'androidx.core:core:1.13.1 (direct publisher POM declaration)',
        'androidx.customview:customview:1.0.0 (direct publisher POM declaration)',
        'androidx.fragment:fragment:1.7.1 (direct publisher POM declaration)',
        'androidx.interpolator:interpolator:1.0.0 (direct publisher POM declaration)',
        'androidx.lifecycle:lifecycle-common-java8:2.7.0 (direct publisher POM declaration)',
        'androidx.lifecycle:lifecycle-common:2.7.0 (direct publisher POM declaration)',
        'androidx.lifecycle:lifecycle-livedata-core-ktx:2.7.0 (direct publisher POM declaration)',
        'androidx.lifecycle:lifecycle-livedata-core:2.7.0 (direct publisher POM declaration)',
        'androidx.lifecycle:lifecycle-livedata:2.7.0 (direct publisher POM declaration)',
        'androidx.lifecycle:lifecycle-process:2.7.0 (direct publisher POM declaration)',
        'androidx.lifecycle:lifecycle-runtime:2.7.0 (direct publisher POM declaration)',
        'androidx.lifecycle:lifecycle-service:2.7.0 (direct publisher POM declaration)',
        'androidx.lifecycle:lifecycle-viewmodel-savedstate:2.7.0 (direct publisher POM declaration)',
        'androidx.lifecycle:lifecycle-viewmodel:2.7.0 (direct publisher POM declaration)',
        'androidx.loader:loader:1.0.0 (direct publisher POM declaration)',
        'androidx.profileinstaller:profileinstaller:1.3.1 (direct publisher POM declaration)',
        'androidx.savedstate:savedstate:1.2.1 (direct publisher POM declaration)',
        'androidx.startup:startup-runtime:1.1.1 (direct publisher POM declaration)',
        'androidx.tracing:tracing-ktx:1.2.0 (direct publisher POM declaration)',
        'androidx.tracing:tracing:1.2.0 (direct publisher POM declaration)',
        'androidx.versionedparcelable:versionedparcelable:1.1.1 (direct publisher POM declaration)',
        'androidx.viewpager:viewpager:1.0.0 (direct publisher POM declaration)',
        'androidx.window.extensions.core:core:1.0.0 (direct publisher POM declaration)',
        'androidx.window:window-java:1.2.0 (direct publisher POM declaration)',
        'androidx.window:window:1.2.0 (direct publisher POM declaration)',
        'com.getkeepsafe.relinker:relinker:1.4.5 (direct publisher POM declaration)',
        'org.jetbrains.kotlin:kotlin-stdlib-jdk7:1.9.10 (direct publisher POM declaration)',
        'org.jetbrains.kotlin:kotlin-stdlib-jdk8:1.9.10 (direct publisher POM declaration)',
        'org.jetbrains.kotlin:kotlin-stdlib:2.3.20 (direct publisher POM declaration)',
        'org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0 (direct publisher POM declaration)',
        'org.jetbrains.kotlinx:kotlinx-coroutines-core-jvm:1.9.0 (direct publisher POM declaration)',
        'org.jetbrains:annotations:23.0.0 (direct publisher POM declaration)',
        'org.jspecify:jspecify:1.0.0 (direct publisher POM declaration)'
      ],
      'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
      11358),
  BundledLicenseAsset(
      'assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json',
      <String>[
        'androidx.work:work-runtime:2.11.2 (artifact LICENSE declaration)',
        'androidx.room:room-runtime-android:2.7.0 (artifact LICENSE declaration)'
      ],
      '4ee854ecaf2912094ebec750438ee0d6fe41983394573ed947e1e6dbf7a4a571',
      11422,
      artifactRecord: true),
  BundledLicenseAsset(
      'assets/legal/GO_KRYPTO_LICENSE.json',
      <String>[
        'github.com/RyuaNerin/go-krypto@v1.3.0 (module root LICENSE declaration)'
      ],
      '4d5f03483a3dd0a7e91b56fee48d05f5a55ff564e6ad3d65cc51f5d1c86b099f',
      1986,
      modulePackage: 'github.com/RyuaNerin/go-krypto@v1.3.0'),
  BundledLicenseAsset(
      'assets/legal/BROTLI_LICENSE.json',
      <String>[
        'github.com/andybalholm/brotli@v1.1.1 (module root LICENSE declaration)'
      ],
      'acb88c9503d96187f1ebb574b21b302fa6249942dae6f95a76a4fe520f725edf',
      1993,
      modulePackage: 'github.com/andybalholm/brotli@v1.1.1'),
  BundledLicenseAsset(
      'assets/legal/AJG_FORM_LICENSE.json',
      <String>['github.com/ajg/form@v1.7.1 (module root LICENSE declaration)'],
      '645fc6714c73da26dc71720ac5fbd7ddc5b5e40f37ab99f721cc3c1d4653ecdc',
      2365,
      modulePackage: 'github.com/ajg/form@v1.7.1'),
  BundledLicenseAsset(
      'assets/legal/GENERIC_LIST_GO_LICENSE.json',
      <String>[
        'github.com/bahlo/generic-list-go@v0.2.0 (module root LICENSE declaration)'
      ],
      'c56f30ac6c7ede4014b50c43b4328c5f50e97b3b53aef1310eb9d6782a2f1bb9',
      2415,
      modulePackage: 'github.com/bahlo/generic-list-go@v0.2.0'),
  BundledLicenseAsset(
      'assets/legal/BODGIT_PLUMBING_LICENSE.json',
      <String>[
        'github.com/bodgit/plumbing@v1.3.0 (module root LICENSE declaration)'
      ],
      '9fa2a3311c243f382b3c1e49aa5e6fea44ecc5b1fd6bd74c2a64d494a8ca4fdb',
      2427,
      modulePackage: 'github.com/bodgit/plumbing@v1.3.0'),
  BundledLicenseAsset(
      'assets/legal/BODGIT_WINDOWS_LICENSE.json',
      <String>[
        'github.com/bodgit/windows@v1.0.1 (module root LICENSE declaration)'
      ],
      'e7c318151e6599da1792563bfb3af1a09df18c1612250b387ea587696cd5b58c',
      2423,
      modulePackage: 'github.com/bodgit/windows@v1.0.1'),
  BundledLicenseAsset(
      'assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json',
      <String>[
        'androidx.annotation:annotation-jvm:1.9.1 (artifact LICENSE declaration)',
        'androidx.exifinterface:exifinterface:1.4.1 (artifact LICENSE declaration)',
        'androidx.room:room-common-jvm:2.7.0 (artifact LICENSE declaration)',
        'androidx.sqlite:sqlite-android:2.5.0 (artifact LICENSE declaration)',
        'androidx.sqlite:sqlite-framework-android:2.5.0 (artifact LICENSE declaration)'
      ],
      'ee758c0336e9729bbfd12e2fbf7dcd8d1745c06090fad58b1f8d029b1846f3f6',
      16761,
      originalRecordMetadata: _androidXFiveArtifactMetadata),
];

const _moduleRootMetadata = <String, String>{
  'github.com/RyuaNerin/go-krypto@v1.3.0':
      '{"schema":"netpilot.exact-go-module-root-license.v1","component":{"name":"github.com/RyuaNerin/go-krypto","version":"v1.3.0","bom-ref":"go:github.com/RyuaNerin/go-krypto@v1.3.0","purl":"pkg:golang/github.com/RyuaNerin/go-krypto@v1.3.0","module_sum_kind":"go-directory-checksum-not-file-sha256","module_sum":"h1:smavTzSMAx8iuVlGb4pEwl9MD2qicqMzuXR2QWp2/Pg="},"declared_expression":"MIT","original_license_member":"github.com/RyuaNerin/go-krypto@v1.3.0/LICENSE","original_text_sha256":"c2d2b9696b1303056e763bf9669bfdb956deb2d30dc5503ae9cdab8ee228e59f","original_text_size_bytes":1071,"scope":"Exact versioned module root LICENSE only. Embedded files, dependencies, corresponding source and legal review remain separate.","legal_review":"unknown","rights_or_compatibility_approval":false}',
  'github.com/andybalholm/brotli@v1.1.1':
      '{"schema":"netpilot.exact-go-module-root-license.v1","component":{"name":"github.com/andybalholm/brotli","version":"v1.1.1","bom-ref":"go:github.com/andybalholm/brotli@v1.1.1","purl":"pkg:golang/github.com/andybalholm/brotli@v1.1.1","module_sum_kind":"go-directory-checksum-not-file-sha256","module_sum":"h1:PR2pgnyFznKEugtsUo0xLdDop5SKXd5Qf5ysW+7XdTA="},"declared_expression":"MIT","original_license_member":"github.com/andybalholm/brotli@v1.1.1/LICENSE","original_text_sha256":"3d180008e36922a4e8daec11c34c7af264fed5962d07924aea928c38e8663c94","original_text_size_bytes":1084,"scope":"Exact versioned module root LICENSE only. Embedded files, dependencies, corresponding source and legal review remain separate.","legal_review":"unknown","rights_or_compatibility_approval":false}',
  'github.com/ajg/form@v1.7.1':
      '{"schema":"netpilot.exact-go-module-root-license.v1","component":{"name":"github.com/ajg/form","version":"v1.7.1","bom-ref":"go:github.com/ajg/form@v1.7.1","purl":"pkg:golang/github.com/ajg/form@v1.7.1","module_sum_kind":"go-directory-checksum-not-file-sha256","module_sum":"h1:OsnBDzTkrWdrxvEnO68I72ZVGJGNaMwPhoAm0V+llgc="},"declared_expression":"BSD-3-Clause","original_license_member":"github.com/ajg/form@v1.7.1/LICENSE","original_text_sha256":"a66b5c17a29c5b28713fc55662593eb22fab1332d0060bdae5ff8c890e821c67","original_text_size_bytes":1481,"scope":"Exact versioned module root LICENSE only. Embedded files, dependencies, corresponding source and legal review remain separate.","legal_review":"unknown","rights_or_compatibility_approval":false}',
  'github.com/bahlo/generic-list-go@v0.2.0':
      '{"schema":"netpilot.exact-go-module-root-license.v1","component":{"name":"github.com/bahlo/generic-list-go","version":"v0.2.0","bom-ref":"go:github.com/bahlo/generic-list-go@v0.2.0","purl":"pkg:golang/github.com/bahlo/generic-list-go@v0.2.0","module_sum_kind":"go-directory-checksum-not-file-sha256","module_sum":"h1:5sz/EEAK+ls5wF+NeqDpk5+iNdMDXrh3z3nPnH1Wvgk="},"declared_expression":"BSD-3-Clause","original_license_member":"github.com/bahlo/generic-list-go@v0.2.0/LICENSE","original_text_sha256":"2d36597f7117c38b006835ae7f537487207d8ec407aa9d9980794b2030cbc067","original_text_size_bytes":1479,"scope":"Exact versioned module root LICENSE only. Embedded files, dependencies, corresponding source and legal review remain separate.","legal_review":"unknown","rights_or_compatibility_approval":false}',
  'github.com/bodgit/plumbing@v1.3.0':
      '{"schema":"netpilot.exact-go-module-root-license.v1","component":{"name":"github.com/bodgit/plumbing","version":"v1.3.0","bom-ref":"go:github.com/bodgit/plumbing@v1.3.0","purl":"pkg:golang/github.com/bodgit/plumbing@v1.3.0","module_sum_kind":"go-directory-checksum-not-file-sha256","module_sum":"h1:pf9Itz1JOQgn7vEOE7v7nlEfBykYqvUYioC61TwWCFU="},"declared_expression":"BSD-3-Clause","original_license_member":"github.com/bodgit/plumbing@v1.3.0/LICENSE","original_text_sha256":"5c74848524ad9ff97892be1d05418853eab0ea95e7f59545ba44153ef2017425","original_text_size_bytes":1512,"scope":"Exact versioned module root LICENSE only. Embedded files, dependencies, corresponding source and legal review remain separate.","legal_review":"unknown","rights_or_compatibility_approval":false}',
  'github.com/bodgit/windows@v1.0.1':
      '{"schema":"netpilot.exact-go-module-root-license.v1","component":{"name":"github.com/bodgit/windows","version":"v1.0.1","bom-ref":"go:github.com/bodgit/windows@v1.0.1","purl":"pkg:golang/github.com/bodgit/windows@v1.0.1","module_sum_kind":"go-directory-checksum-not-file-sha256","module_sum":"h1:tF7K6KOluPYygXa3Z2594zxlkbKPAOvqr97etrGNIz4="},"declared_expression":"BSD-3-Clause","original_license_member":"github.com/bodgit/windows@v1.0.1/LICENSE","original_text_sha256":"8e937a4f1e8d29fb77b8433044b21906774513e307153a53c68bd638c87a1b09","original_text_size_bytes":1512,"scope":"Exact versioned module root LICENSE only. Embedded files, dependencies, corresponding source and legal review remain separate.","legal_review":"unknown","rights_or_compatibility_approval":false}',
};

const _androidXArtifactMetadata =
    '{"schema":"netpilot.exact-artifact-license-text.v1","declared_expression":"Apache-2.0","declaration_origin":"two exact direct publisher POM statements; no transitive inheritance","original_text_sha256":"809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0","original_text_size_bytes":10175,"artifact_bindings":[{"purl":"pkg:maven/androidx.work/work-runtime@2.11.2","artifact_sha256":"7ed55d308f72d274bad72b224d568f70ae82b968de40aea31465688fb5c08d5c","artifact_size_bytes":1915957,"original_archive_member":"META-INF/androidx/work/work-runtime/LICENSE.txt"},{"purl":"pkg:maven/androidx.room/room-runtime-android@2.7.0","artifact_sha256":"8310b9ba101646bd78f9dd65a5c8ae8c82171bcfa8341fc646893c9e8cc9a850","artifact_size_bytes":593135,"original_archive_member":"META-INF/androidx/room/room-runtime/LICENSE.txt"}],"legal_review":"unknown","rights_or_compatibility_approval":false}';

bool _sameJson(Object? actual, Object? expected) {
  if (actual is Map && expected is Map) {
    return actual.length == expected.length &&
        expected.keys.every((key) =>
            actual.containsKey(key) && _sameJson(actual[key], expected[key]));
  }
  if (actual is List && expected is List) {
    return actual.length == expected.length &&
        List<bool>.generate(actual.length,
                (index) => _sameJson(actual[index], expected[index]))
            .every((same) => same);
  }
  return actual == expected;
}

const _androidXFiveArtifactMetadata =
    "{\"schema\":\"netpilot.exact-maven-five-artifact-licenses.v1\",\"declared_expression\":\"Apache-2.0\",\"original_text_sha256\":\"809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0\",\"original_text_size_bytes\":10175,\"artifact_bindings\":[{\"group\":\"androidx.annotation\",\"name\":\"annotation-jvm\",\"version\":\"1.9.1\",\"bom-ref\":\"maven:androidx.annotation:annotation-jvm:1.9.1\",\"purl\":\"pkg:maven/androidx.annotation/annotation-jvm@1.9.1\",\"artifact\":{\"name\":\"annotation-jvm-1.9.1.jar\",\"sha256\":\"1e343917ebf27ba96fe4dc52b1cad7fd32b738fbc6355bb6cd5b3b305d7212d0\",\"size\":60577},\"direct_publisher_pom\":{\"path\":\"ui/flutter/assets/legal/MAVEN_ANNOTATION_JVM_1.9.1.pom\",\"sha256\":\"89b99c218d60019316b50aab79816707bc21696c896a030e1b1ae038961bcb8e\",\"size_bytes\":1826,\"direct_license_statements\":[{\"distribution\":\"repo\",\"name\":\"The Apache Software License, Version 2.0\",\"url\":\"http://www.apache.org/licenses/LICENSE-2.0.txt\"}]},\"original_archive_member_chain\":[\"META-INF/androidx/annotation/annotation/LICENSE.txt\"],\"original_terms_sha256\":\"809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0\",\"original_terms_size_bytes\":10175},{\"group\":\"androidx.exifinterface\",\"name\":\"exifinterface\",\"version\":\"1.4.1\",\"bom-ref\":\"maven:androidx.exifinterface:exifinterface:1.4.1\",\"purl\":\"pkg:maven/androidx.exifinterface/exifinterface@1.4.1\",\"artifact\":{\"name\":\"exifinterface-1.4.1.aar\",\"sha256\":\"17e17a6b86bb54074d3a7ecfa695ab920eaff4cf667a8371ed82e377580cfcf6\",\"size\":75523},\"direct_publisher_pom\":{\"path\":\"ui/flutter/assets/legal/MAVEN_EXIFINTERFACE_1.4.1.pom\",\"sha256\":\"944e867584e20748613cc7610bd5fa10a968cc98cb59fdfdb863e9f0201df289\",\"size_bytes\":2004,\"direct_license_statements\":[{\"distribution\":\"repo\",\"name\":\"The Apache Software License, Version 2.0\",\"url\":\"http://www.apache.org/licenses/LICENSE-2.0.txt\"}]},\"original_archive_member_chain\":[\"META-INF/androidx/exifinterface/exifinterface/LICENSE.txt\"],\"original_terms_sha256\":\"809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0\",\"original_terms_size_bytes\":10175},{\"group\":\"androidx.room\",\"name\":\"room-common-jvm\",\"version\":\"2.7.0\",\"bom-ref\":\"maven:androidx.room:room-common-jvm:2.7.0\",\"purl\":\"pkg:maven/androidx.room/room-common-jvm@2.7.0\",\"artifact\":{\"name\":\"room-common-jvm-2.7.0.jar\",\"sha256\":\"b2a00b88c8b8d810d07ecbdf92fdff47db7f0ea884efe5c31cda7a526c9b1ae5\",\"size\":63047},\"direct_publisher_pom\":{\"path\":\"ui/flutter/assets/legal/MAVEN_ROOM_COMMON_JVM_2.7.0.pom\",\"sha256\":\"8ea01b5d78a7eee5697975ab5d0ef5b8aad1f9566dc915b1807858f6b9270be8\",\"size_bytes\":4795,\"direct_license_statements\":[{\"distribution\":\"repo\",\"name\":\"The Apache Software License, Version 2.0\",\"url\":\"http://www.apache.org/licenses/LICENSE-2.0.txt\"}]},\"original_archive_member_chain\":[\"META-INF/androidx/room/room-common/LICENSE.txt\"],\"original_terms_sha256\":\"809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0\",\"original_terms_size_bytes\":10175},{\"group\":\"androidx.sqlite\",\"name\":\"sqlite-android\",\"version\":\"2.5.0\",\"bom-ref\":\"maven:androidx.sqlite:sqlite-android:2.5.0\",\"purl\":\"pkg:maven/androidx.sqlite/sqlite-android@2.5.0\",\"artifact\":{\"name\":\"sqlite-release.aar\",\"sha256\":\"2b02be3aed8d2994021afe072185af94e29422ffe8066df88868efaca1161ef0\",\"size\":39449},\"direct_publisher_pom\":{\"path\":\"ui/flutter/assets/legal/MAVEN_SQLITE_ANDROID_2.5.0.pom\",\"sha256\":\"e5dc07ce1a335bcd127c3d04b594dd2a83f61887a5e933327373866cc4edbf30\",\"size_bytes\":3184,\"direct_license_statements\":[{\"distribution\":\"repo\",\"name\":\"The Apache Software License, Version 2.0\",\"url\":\"http://www.apache.org/licenses/LICENSE-2.0.txt\"}]},\"original_archive_member_chain\":[\"META-INF/androidx/sqlite/sqlite/LICENSE.txt\"],\"original_terms_sha256\":\"809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0\",\"original_terms_size_bytes\":10175},{\"group\":\"androidx.sqlite\",\"name\":\"sqlite-framework-android\",\"version\":\"2.5.0\",\"bom-ref\":\"maven:androidx.sqlite:sqlite-framework-android:2.5.0\",\"purl\":\"pkg:maven/androidx.sqlite/sqlite-framework-android@2.5.0\",\"artifact\":{\"name\":\"sqlite-framework-release.aar\",\"sha256\":\"850de703d95b91f504774981a90fa829799cdfc9eab203692d24a0c40d7e71e7\",\"size\":50435},\"direct_publisher_pom\":{\"path\":\"ui/flutter/assets/legal/MAVEN_SQLITE_FRAMEWORK_ANDROID_2.5.0.pom\",\"sha256\":\"8d1f2657347e05d7145990bdc84d091a296a2ce1eccc007c25e71ebaef02ceec\",\"size_bytes\":3434,\"direct_license_statements\":[{\"distribution\":\"repo\",\"name\":\"The Apache Software License, Version 2.0\",\"url\":\"http://www.apache.org/licenses/LICENSE-2.0.txt\"}]},\"original_archive_member_chain\":[\"META-INF/androidx/sqlite/sqlite-framework/LICENSE.txt\"],\"original_terms_sha256\":\"809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0\",\"original_terms_size_bytes\":10175}],\"scope\":\"Only exact direct publisher POM statements and own artifact LICENSE members for the five listed artifacts; embedded/transitive/corresponding-source/notice completeness and legal compatibility remain separate.\",\"legal_review\":\"unknown\",\"rights_or_compatibility_approval\":false,\"embedded_or_transitive_coverage_claimed\":false}";

String _checkedText(String text, String expectedSha256, int expectedBytes,
    {int maxBytes = 64 * 1024}) {
  final bytes = utf8.encode(text);
  if (bytes.isEmpty ||
      bytes.length > maxBytes ||
      bytes.length != expectedBytes ||
      sha256.convert(bytes).toString() != expectedSha256) {
    throw const FormatException('Bundled original license bytes changed');
  }
  return text;
}

String _decodeOriginalRecord(String encoded, String expectedMetadata) {
  if (utf8.encode(encoded).length > 64 * 1024) {
    throw const FormatException('Bundled license record too large');
  }
  final value = jsonDecode(encoded);
  final expected = jsonDecode(expectedMetadata) as Map<String, dynamic>;
  if (value is! Map<String, dynamic> ||
      value['original_text_utf8'] is! String) {
    throw const FormatException('Invalid bundled original license record');
  }
  final metadata = <String, dynamic>{...value}..remove('original_text_utf8');
  if (!_sameJson(metadata, expected)) {
    throw const FormatException(
        'Foreign bundled license identity or declaration');
  }
  return _checkedText(
      value['original_text_utf8'] as String,
      expected['original_text_sha256'] as String,
      expected['original_text_size_bytes'] as int);
}

String decodeModuleRootLicenseRecord(String encoded, String expectedPackage) {
  final metadata = _moduleRootMetadata[expectedPackage];
  if (metadata == null) {
    throw const FormatException('Unknown bundled module-root identity');
  }
  return _decodeOriginalRecord(encoded, metadata);
}

String decodeAndroidXArtifactLicenseRecord(String encoded) =>
    _decodeOriginalRecord(encoded, _androidXArtifactMetadata);

String decodeBundledLicenseAsset(String asset, String encoded) {
  final matching =
      netPilotBundledLicenseAssets.where((entry) => entry.path == asset);
  if (matching.length != 1) {
    throw const FormatException('Unknown bundled license asset');
  }
  final entry = matching.single;
  if (asset == 'assets/legal/ANDROID_GO_NOTICES.json') {
    _checkedText(encoded, entry.sha256, entry.bytes, maxBytes: entry.bytes);
    final data = jsonDecode(encoded) as Map<String, dynamic>;
    return (data['notices'] as List<dynamic>).map((notice) {
      final sources = (notice['sources'] as List<dynamic>).join('\n');
      return '$sources\n\n${notice['text']}';
    }).join('\n\n');
  }
  _checkedText(encoded, entry.sha256, entry.bytes);
  if (entry.modulePackage != null) {
    return decodeModuleRootLicenseRecord(encoded, entry.modulePackage!);
  }
  if (entry.originalRecordMetadata != null) {
    return _decodeOriginalRecord(encoded, entry.originalRecordMetadata!);
  }
  if (entry.artifactRecord) {
    return decodeAndroidXArtifactLicenseRecord(encoded);
  }
  return encoded;
}

Stream<LicenseEntry> netPilotBundledLicenseEntries(
    Future<String> Function(String) loadString) async* {
  for (final entry in netPilotBundledLicenseAssets) {
    final encoded = await loadString(entry.path);
    yield LicenseEntryWithLineBreaks(
        entry.packages, decodeBundledLicenseAsset(entry.path, encoded));
  }
}
