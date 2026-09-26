import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/module_root_license_entries.dart';

String originalAsset(String path) => utf8.decode(File(path).readAsBytesSync());
Map<String, dynamic> changedRecord(Map<String, dynamic> original) =>
    jsonDecode(jsonEncode(original)) as Map<String, dynamic>;

void main() {
  test(
      'one complete stream loads all exact known terms without rewriting bytes',
      () async {
    final requests = <String>[];
    final entries = await netPilotBundledLicenseEntries((path) async {
      requests.add(path);
      return originalAsset(path);
    }).toList();
    expect(entries, hasLength(18));
    expect(requests, netPilotBundledLicenseAssets.map((entry) => entry.path));
    expect(requests.toSet(), hasLength(18));
    for (var index = 0; index < entries.length; index++) {
      final spec = netPilotBundledLicenseAssets[index];
      final encoded = originalAsset(spec.path);
      final raw = utf8.encode(encoded);
      expect(raw.length, spec.bytes);
      expect(sha256.convert(raw).toString(), spec.sha256);
      final decoded = decodeBundledLicenseAsset(spec.path, encoded);
      if (spec.path == 'assets/legal/ANDROID_GO_NOTICES.json') {
        final data = jsonDecode(encoded) as Map<String, dynamic>;
        for (final notice in data['notices'] as List<dynamic>) {
          final text = notice['text'] as String;
          expect(
              sha256.convert(utf8.encode(text)).toString(), notice['sha256']);
          expect(decoded, contains(text));
          for (final label in notice['sources'] as List<dynamic>) {
            expect(decoded, contains(label));
          }
        }
      } else {
        final expected = spec.modulePackage != null ||
                spec.artifactRecord ||
                spec.originalRecordMetadata != null
            ? (jsonDecode(encoded)
                as Map<String, dynamic>)['original_text_utf8'] as String
            : encoded;
        expect(utf8.encode(decoded), utf8.encode(expected));
      }
      expect(entries[index].packages, spec.packages);
      expect(entries[index].paragraphs, isNotEmpty);
    }
    final packages = entries.expand((entry) => entry.packages).toSet();
    for (final name in <String>[
      'github.com/ncruces/go-sqlite3@v0.34.3',
      'github.com/ncruces/julianday@v1.0.0',
      'github.com/gofrs/uuid/v5@v5.4.0',
      'github.com/metacubex/quic-go@v0.59.1-0.20260606115121-0662b57ad5bf',
      ...netPilotModuleRootLicenseAssets.values,
    ]) {
      expect(packages, contains('$name (module root LICENSE declaration)'));
    }
    expect(packages.any((name) => name.contains('unknown')), isFalse);
  });

  test('three exact Square packages share complete standard Apache terms', () {
    final spec = netPilotBundledLicenseAssets.singleWhere(
        (entry) => entry.path == 'assets/legal/OKHTTP_LICENSE.txt');
    expect(
        spec.packages.where((name) => name.startsWith('com.squareup.')),
        <String>[
          'com.squareup.okhttp3:okhttp:4.12.0 (Apache declaration)',
          'com.squareup.okio:okio-jvm:3.6.0 (Apache declaration)',
          'com.squareup.okio:okio:3.6.0 (Apache declaration)',
        ]);
    expect(decodeBundledLicenseAsset(spec.path, originalAsset(spec.path)),
        originalAsset('assets/legal/OKIO_LICENSE.txt'));
  });

  test('plain MIT/Square text mutation or missing EOF is rejected', () {
    for (final name in <String>[
      'GO_SQLITE3_LICENSE.txt',
      'JULIANDAY_LICENSE.txt',
      'GOFRS_UUID_LICENSE.txt',
      'OKHTTP_LICENSE.txt',
    ]) {
      final asset = 'assets/legal/$name';
      final original = originalAsset(asset);
      for (final changed in <String>[
        '$original changed',
        original.substring(0, original.length - 1),
      ]) {
        expect(() => decodeBundledLicenseAsset(asset, changed),
            throwsFormatException);
      }
    }
    expect(() => decodeBundledLicenseAsset('assets/legal/foreign.txt', 'MIT'),
        throwsFormatException);
  });

  test('AndroidX retains exact original terms and both artifact bindings', () {
    final encoded =
        originalAsset('assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json');
    final original = jsonDecode(encoded) as Map<String, dynamic>;
    final text = decodeAndroidXArtifactLicenseRecord(encoded);
    expect(utf8.encode(text).length, 10175);
    expect(sha256.convert(utf8.encode(text)).toString(),
        '809fa1ed21450f59827d1e9aec720bbc4b687434fa22283c6cb5dd82a47ab9c0');
    expect(text, original['original_text_utf8']);
    for (final field in <String, Object>{
      'schema': 'foreign',
      'declared_expression': 'MIT',
      'legal_review': 'approved',
      'rights_or_compatibility_approval': true,
      'original_text_utf8': '$text changed',
      'original_text_size_bytes': 1,
      'original_text_sha256': List.filled(64, '0').join(),
    }.entries) {
      final changed = changedRecord(original)..[field.key] = field.value;
      expect(() => decodeAndroidXArtifactLicenseRecord(jsonEncode(changed)),
          throwsFormatException);
    }
    for (var index = 0; index < 2; index++) {
      for (final field in <String>[
        'purl',
        'artifact_sha256',
        'artifact_size_bytes',
        'original_archive_member',
      ]) {
        final changed = changedRecord(original);
        final binding = (changed['artifact_bindings'] as List)[index]
            as Map<String, dynamic>;
        binding[field] = field == 'artifact_size_bytes' ? 1 : 'foreign';
        expect(() => decodeAndroidXArtifactLicenseRecord(jsonEncode(changed)),
            throwsFormatException);
      }
    }
    final duplicate = changedRecord(original);
    (duplicate['artifact_bindings'] as List)
        .add((duplicate['artifact_bindings'] as List).first);
    expect(() => decodeAndroidXArtifactLicenseRecord(jsonEncode(duplicate)),
        throwsFormatException);
    expect(
        () => decodeBundledLicenseAsset(
            'assets/legal/ANDROIDX_WORK_ROOM_LICENSE.json',
            jsonEncode(original)),
        throwsFormatException);
  });

  test('each exact Go record rejects foreign identity, terms and approval', () {
    for (final entry in netPilotModuleRootLicenseAssets.entries) {
      final original =
          jsonDecode(originalAsset(entry.key)) as Map<String, dynamic>;
      expect(
          decodeModuleRootLicenseRecord(originalAsset(entry.key), entry.value),
          original['original_text_utf8']);
      for (final field in <String>[
        'name',
        'version',
        'bom-ref',
        'purl',
        'module_sum_kind',
        'module_sum',
      ]) {
        final changed = changedRecord(original);
        (changed['component'] as Map<String, dynamic>)[field] = 'foreign';
        expect(
            () =>
                decodeModuleRootLicenseRecord(jsonEncode(changed), entry.value),
            throwsFormatException);
      }
      for (final field in <String, Object>{
        'original_text_utf8': '${original['original_text_utf8']}changed',
        'original_text_size_bytes': 1,
        'original_text_sha256': List.filled(64, '0').join(),
        'legal_review': 'approved',
        'schema': 'unreviewed',
        'unexpected': 'field',
      }.entries) {
        final changed = changedRecord(original)..[field.key] = field.value;
        expect(
            () =>
                decodeModuleRootLicenseRecord(jsonEncode(changed), entry.value),
            throwsFormatException);
      }
      expect(
          () =>
              decodeModuleRootLicenseRecord(jsonEncode(original), 'foreign@v1'),
          throwsFormatException);
    }
  });

  test(
      'five new exact Maven chains use the same stream and reject changed identity',
      () async {
    const asset = 'assets/legal/ANDROIDX_FIVE_ARTIFACT_LICENSES.json';
    final encoded = originalAsset(asset);
    final original = jsonDecode(encoded) as Map<String, dynamic>;
    final spec = netPilotBundledLicenseAssets
        .singleWhere((entry) => entry.path == asset);
    expect(spec.packages, hasLength(5));
    expect(decodeBundledLicenseAsset(asset, encoded),
        original['original_text_utf8']);
    for (final key in <String>['purl', 'version']) {
      final changed = changedRecord(original);
      (changed['artifact_bindings'] as List<dynamic>).first[key] = 'adjacent';
      expect(() => decodeBundledLicenseAsset(asset, jsonEncode(changed)),
          throwsFormatException);
    }
    final entries =
        await netPilotBundledLicenseEntries((path) async => originalAsset(path))
            .toList();
    expect(entries.where((entry) => entry.packages.length == 5), hasLength(1));
  });

  test('exact direct POM declarations reuse the retained full Apache terms',
      () {
    final spec = netPilotBundledLicenseAssets.singleWhere(
        (entry) => entry.path == 'assets/legal/OKHTTP_LICENSE.txt');
    final declarations = spec.packages
        .where((name) => name.endsWith(' (direct publisher POM declaration)'))
        .toList();
    expect(declarations, hasLength(41));
    expect(declarations.toSet(), hasLength(41));
    expect(
        declarations,
        contains(
            'androidx.activity:activity:1.8.1 (direct publisher POM declaration)'));
    expect(
        declarations,
        contains(
            'org.jspecify:jspecify:1.0.0 (direct publisher POM declaration)'));
    expect(
        declarations.any(
            (name) => name.contains('androidx.annotation:annotation:1.9.1 ')),
        isFalse);
    expect(
        declarations.any(
            (name) => name.contains('com.google.guava:listenablefuture:1.0 ')),
        isFalse);
    expect(
        utf8.encode(
            decodeBundledLicenseAsset(spec.path, originalAsset(spec.path))),
        File('assets/legal/OKHTTP_LICENSE.txt').readAsBytesSync());
  });

  test('stream propagates missing assets instead of silently claiming coverage',
      () async {
    await expectLater(
        netPilotBundledLicenseEntries((path) async {
          if (path == 'assets/legal/GO_SQLITE3_LICENSE.txt') {
            throw const FileSystemException('synthetic missing original');
          }
          return originalAsset(path);
        }).toList(),
        throwsA(isA<FileSystemException>()));
  });
}
