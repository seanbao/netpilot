import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/scoped_target_result_panel.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/scoped_target_transfer_models.dart';

import 'support/enhancement_cache_fixtures.dart';
import 'support/product_test_fonts.dart';

// Synthetic detached read facts exercise parsing/display, not Native custody.
const _candidate = 'actual-root/original-branch';
pb.RuntimeEnhancementTargetCacheEntry _entry() {
  final value = cacheEntry();
  value.paths.add(pb.RuntimeEnhancementTargetCachePathSummary(
      path: value.paths.single.path.deepCopy(),
      level: 'bidirectional',
      identityKind: 'scoped_branch',
      candidateIdentity: _candidate,
      retainedEventCount: 3,
      summary: pb.RuntimeTargetLayerSummary(
          state: 'available',
          successCount: 3,
          lastObservedUnixMs: Int64(cacheNow - 1),
          validUntilUnixMs: Int64(cacheNow + 60000))));
  value.setupPriors.add(pb.RuntimeEnhancementProxySetupPrior(
      identityKind: 'scoped_branch',
      candidateIdentity: _candidate,
      protocol: 'socks5_connect',
      requestedAddress: 'files.example.test:443',
      sampleCount: 3,
      waitingP50Ms: 42,
      firstObservedUnixMs: Int64(cacheNow - 3000),
      lastObservedUnixMs: Int64(cacheNow - 1),
      validUntilUnixMs: Int64(cacheNow + 30000),
      state: 'waiting_prior_current',
      sourceCurrent: true,
      permissionCurrent: true,
      eligibleForRank: true));
  return value;
}

Future<EnhancementTargetCachePage> _read(
    pb.RuntimeEnhancementTargetCacheEntry entry) async {
  var calls = 0;
  final client = ControlV1EnhancementTargetCacheClient(
      (operation, command, result,
          {mutation = false,
          timeout,
          resumeHandle,
          profileContentLease,
          validateMutationResult}) async {
    calls++;
    expect(operation,
        common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE);
    expect(command.readRuntimeEnhancementTargetCache.hasFirst(), true);
    expect(result, pb.ExecuteResponse_Result.readRuntimeEnhancementTargetCache);
    expect(mutation, false);
    expect(resumeHandle, isNull);
    return pb.ExecuteResponse(
        readRuntimeEnhancementTargetCache: cacheRead(entries: [entry]));
  },
      prepareHandle: (_, __) => throw StateError('Read cannot mint permission'),
      nowMs: () => cacheNow);
  final page = await client.read('profile-a');
  expect(calls, 1);
  return page;
}

pb.RuntimeEnhancementTargetCacheEntry _historicalChainEntry(bool? rootCurrent) {
  final entry = _entry();
  entry.setupPriors.single
    ..state = 'historical'
    ..sourceCurrent = false
    ..eligibleForRank = false;
  entry.transfer = pb.RuntimeEnhancementTargetTransferEvidence(
      state: 'collecting',
      historicalOnly: true,
      createdAtUnixMs: Int64(cacheNow - 3000),
      validUntilUnixMs: Int64(cacheNow + 30000),
      current: pb.RuntimeEnhancementTargetTransferCurrent(
          observedAtUnixMs: Int64(cacheNow),
          sourceCurrent: rootCurrent,
          permissionCurrent: true));
  return entry;
}

void main() {
  setUpAll(loadProductTestFonts);
  // Opt-in current producer bytes, never a rewritten header or a replacement
  // for a historical formal family. A configured missing/invalid pair fails.
  final fixtureFolder =
      Platform.environment['NETPILOT_PROXY_SETUP_FIXTURE_DIR'];
  if (fixtureFolder != null) {
    test(
        'unaltered real Native public setup-prior PB passes strict Dart reader',
        () async {
      final requestBytes = File('$fixtureFolder/proxy-setup-current.request.pb')
          .readAsBytesSync();
      final responseBytes =
          File('$fixtureFolder/proxy-setup-current.response.pb')
              .readAsBytesSync();
      final request = pb.RequestEnvelope.fromBuffer(requestBytes);
      final response = pb.ResponseEnvelope.fromBuffer(responseBytes);
      expect(request.protocolVersion, netPilotProtocolVersion);
      expect(response.protocolVersion, netPilotProtocolVersion);
      expect(request.schemaFingerprint, netPilotSchemaFingerprint);
      expect(response.schemaFingerprint, netPilotSchemaFingerprint);
      expect(response.requestId, request.requestId);
      expect(request.requestId, isNotEmpty);
      expect(request.hasMutationRef(), false);
      expect(request.hasExecute(), true);
      expect(response.hasError(), false);
      expect(response.hasExecute(), true);
      expect(request.execute.hasReadRuntimeEnhancementTargetCache(), true);
      expect(response.execute.hasReadRuntimeEnhancementTargetCache(), true);
      final selector = request.execute.readRuntimeEnhancementTargetCache;
      expect(selector.hasFirst(), true);
      var calls = 0;
      final client = ControlV1EnhancementTargetCacheClient(
          (operation, command, result,
              {mutation = false,
              timeout,
              resumeHandle,
              profileContentLease,
              validateMutationResult}) async {
        calls++;
        expect(operation,
            common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE);
        expect(command, request.execute);
        expect(mutation, false);
        expect(resumeHandle, isNull);
        return response.execute;
      },
          prepareHandle: (_, __) => throw StateError('Read is not authority'),
          nowMs: () => response.completedUnixMs.toInt());
      final first = selector.first;
      final page = await client.read(first.profileId,
          target: first.hasTarget()
              ? enhancementCacheTargetView(first.target)
              : null,
          limit: first.pageSize);
      expect(calls, 1);
      final entry = page.facts.entries.single;
      final prior =
          validateScopedProxySetupPriors(entry, snapshotUnixMs: page.readUnixMs)
              .single;
      expect(prior.facts.protocol, 'socks5_connect');
      expect(prior.facts.sampleCount, 3);
      expect(prior.facts.state, 'waiting_prior_current');
      expect(prior.eligibleForRank, true);
      expect(prior.sourceCurrent, true);
      expect(prior.permissionCurrent, true);
      expect(prior.facts.isFrozen, true);
      expect(
          entry.paths
              .where(
                  (p) => p.candidateIdentity == prior.facts.candidateIdentity)
              .map((p) => p.level),
          containsAll(['dial', 'bidirectional']));
      // Exact producer fingerprints are emitted into the bounded gate log.
      // Reading this fixture does not rerun Native or prove Android delivery.
      // ignore: avoid_print
      print('actual request sha256:${sha256.convert(requestBytes)}; '
          'response sha256:${sha256.convert(responseBytes)}');
    });
  }
  test(
      'captured setup prior is copied frozen and never upgrades missing facets',
      () async {
    final entry = _entry();
    final prior = entry.setupPriors.single;
    prior
      ..state = 'observed_only'
      ..clearSourceCurrent()
      ..clearPermissionCurrent()
      ..clearEligibleForRank();
    final page = await _read(entry);
    final views = validateScopedProxySetupPriors(page.facts.entries.single,
        snapshotUnixMs: page.readUnixMs);
    final view = views.single;
    expect(view.sourceCurrent, isNull);
    expect(view.permissionCurrent, isNull);
    expect(view.eligibleForRank, isNull);
    expect(view.facts.isFrozen, true);
    prior.waitingP50Ms = 999;
    entry.setupPriors.clear();
    expect(view.facts.waitingP50Ms, 42);
    expect(page.facts.entries.single.setupPriors.single.waitingP50Ms, 42);
    expect(() => view.facts.waitingP50Ms = 1, throwsUnsupportedError);
    expect(() => views.clear(), throwsUnsupportedError);
    // A later display/read of a frozen page cannot renew its original deadline.
    expect(view.facts.validUntilUnixMs, Int64(cacheNow + 30000));
  });
  test(
      'private custody can deny despite sufficient public waiting prerequisites',
      () async {
    final entry = _entry();
    entry.setupPriors.single
      ..state = 'observed_only'
      ..eligibleForRank = false;
    final page = await _read(entry);
    final prior = validateScopedProxySetupPriors(page.facts.entries.single,
            snapshotUnixMs: page.readUnixMs)
        .single;
    expect(prior.sourceCurrent, true);
    expect(prior.permissionCurrent, true);
    expect(prior.eligibleForRank, false);
  });
  test(
      'one ACK remains observed only and cannot manufacture bidirectional data',
      () async {
    final entry = _entry();
    entry.paths.removeLast();
    entry.setupPriors.single
      ..sampleCount = 1
      ..state = 'observed_only'
      ..clearSourceCurrent()
      ..clearPermissionCurrent()
      ..eligibleForRank = false;
    final page = await _read(entry);
    expect(page.facts.entries.single.paths.single.level, 'dial');
    expect(page.facts.entries.single.paths.single.summary.successCount, 0);
    expect(page.facts.entries.single.setupPriors.single.state, 'observed_only');
  });
  test('known revocation and expiry are explicit historical false, not unknown',
      () async {
    for (final expired in [false, true]) {
      final entry = _entry();
      final prior = entry.setupPriors.single;
      prior
        ..state = 'historical'
        ..eligibleForRank = false;
      if (expired) {
        prior
          ..lastObservedUnixMs = Int64(cacheNow - 2000)
          ..validUntilUnixMs = Int64(cacheNow - 1);
      } else {
        prior.sourceCurrent = false;
      }
      final page = await _read(entry);
      expect(page.facts.entries.single.setupPriors.single.validUntilUnixMs,
          prior.validUntilUnixMs);
    }
  });
  final invalid =
      <String, void Function(pb.RuntimeEnhancementTargetCacheEntry)>{
    'wrong identity kind': (e) => e.setupPriors.single.identityKind = 'node',
    'orphan candidate': (e) => e.setupPriors.single.candidateIdentity = 'other',
    'display name is not identity': (e) =>
        e.setupPriors.single.candidateIdentity = e.paths.first.path.name,
    'same candidate cannot join a different actual path': (e) =>
        e.paths.last.path.name = 'other actual branch',
    'same candidate cannot join a different native generation': (e) =>
        e.paths.last.path.graphGeneration = Int64(8),
    'direct cannot have proxy setup': (e) {
      for (final p in e.paths) {
        p.path
          ..type = 'direct'
          ..name = '';
      }
    },
    'duplicate candidate': (e) =>
        e.setupPriors.add(e.setupPriors.single.deepCopy()),
    'nine candidates exceed bound': (e) {
      for (var i = 1; i <= 8; i++) {
        e.setupPriors.add(
            e.setupPriors.first.deepCopy()..candidateIdentity = 'other-$i');
      }
    },
    'stage not proxy ACK': (e) => e.setupPriors.single.protocol = 'tcp',
    'UDP is not CONNECT': (e) => e.target.protocol = 'udp',
    'zero samples': (e) => e.setupPriors.single.sampleCount = 0,
    'seventeen samples': (e) => e.setupPriors.single.sampleCount = 17,
    'zero waiting': (e) => e.setupPriors.single.waitingP50Ms = 0,
    'waiting above budget': (e) => e.setupPriors.single.waitingP50Ms = 120001,
    'unknown state': (e) => e.setupPriors.single.state = 'tcp_connected',
    'missing first time': (e) =>
        e.setupPriors.single.firstObservedUnixMs = Int64.ZERO,
    'negative time': (e) =>
        e.setupPriors.single.firstObservedUnixMs = Int64(-1),
    'inverted clocks': (e) =>
        e.setupPriors.single.firstObservedUnixMs = Int64(cacheNow),
    'future observation': (e) =>
        e.setupPriors.single.lastObservedUnixMs = Int64(cacheNow + 1),
    'unrepresentable deadline': (e) =>
        e.setupPriors.single.validUntilUnixMs = Int64(8640000000000001),
    'deadline at last observation': (e) => e.setupPriors.single
        .validUntilUnixMs = e.setupPriors.single.lastObservedUnixMs,
    'wrong target port': (e) =>
        e.setupPriors.single.requestedAddress = 'files.example.test:8443',
    'other target host': (e) =>
        e.setupPriors.single.requestedAddress = 'other.example.test:443',
    'URL instead of address': (e) => e.setupPriors.single.requestedAddress =
        'https://files.example.test:443',
    'address over byte bound': (e) =>
        e.setupPriors.single.requestedAddress = '${'a' * 321}:443',
    'control character': (e) =>
        e.setupPriors.single.requestedAddress = 'files.example.test:443\n',
    'local address': (e) =>
        e.setupPriors.single.requestedAddress = '127.0.0.1:443',
    'private address': (e) =>
        e.setupPriors.single.requestedAddress = '10.0.0.1:443',
    'IPv6 local address': (e) =>
        e.setupPriors.single.requestedAddress = '[fe80::1]:443',
    'IPv6 zone': (e) =>
        e.setupPriors.single.requestedAddress = '[2606:4700::1%eth0]:443',
    'two samples cannot rank': (e) => e.setupPriors.single.sampleCount = 2,
    'no bidirectional cannot rank': (e) => e.paths.removeLast(),
    'two bidirectional samples cannot rank': (e) =>
        e.paths.last.summary.successCount = 2,
    'other candidate bidi cannot qualify': (e) =>
        e.paths.last.candidateIdentity = 'other',
    'expired independent bidi cannot rank': (e) =>
        e.paths.last.summary.validUntilUnixMs = Int64(cacheNow),
    'cooling independent bidi cannot rank': (e) =>
        e.paths.last.summary.cooldownUntilUnixMs = Int64(cacheNow + 1),
    'source unknown cannot rank': (e) =>
        e.setupPriors.single.clearSourceCurrent(),
    'permission unknown cannot rank': (e) =>
        e.setupPriors.single.clearPermissionCurrent(),
    'false source cannot rank': (e) =>
        e.setupPriors.single.sourceCurrent = false,
    'false permission cannot rank': (e) =>
        e.setupPriors.single.permissionCurrent = false,
    'waiting state cannot be false': (e) =>
        e.setupPriors.single.eligibleForRank = false,
    'waiting state cannot be absent': (e) =>
        e.setupPriors.single.clearEligibleForRank(),
    'expired prior cannot be current': (e) {
      e.setupPriors.single
        ..lastObservedUnixMs = Int64(cacheNow - 2000)
        ..validUntilUnixMs = Int64(cacheNow);
    },
    'historical without retirement': (e) {
      e.setupPriors.single
        ..state = 'historical'
        ..eligibleForRank = false;
    },
    'historical cannot claim eligibility': (e) {
      e.setupPriors.single
        ..state = 'historical'
        ..sourceCurrent = false;
    },
    'known insufficiency cannot be unknown': (e) {
      e.setupPriors.single
        ..state = 'observed_only'
        ..sampleCount = 2
        ..clearEligibleForRank();
    },
    'unknown source is not known false': (e) {
      e.setupPriors.single
        ..state = 'observed_only'
        ..clearSourceCurrent()
        ..eligibleForRank = false;
    },
    'observed only cannot elevate to true': (e) =>
        e.setupPriors.single.state = 'observed_only',
  };
  for (final scenario in invalid.entries) {
    test('strict read rejects setup prior: ${scenario.key}', () async {
      final entry = _entry();
      scenario.value(entry);
      await expectLater(
          _read(entry), throwsA(isA<NetPilotControlV1Exception>()));
    });
  }
  test('HTTP/SOCKS and global requested IPv4/IPv6 retain endpoint identity',
      () async {
    for (final address in [
      'files.example.test:443',
      'FILES.EXAMPLE.TEST.:443',
      '1.1.1.1:443',
      '[2606:4700::1111]:443',
    ]) {
      final entry = _entry();
      entry.setupPriors.single
        ..protocol = 'http_connect'
        ..sampleCount = 16
        ..waitingP50Ms = 120000
        ..requestedAddress = address;
      final page = await _read(entry);
      expect(page.facts.entries.single.setupPriors.single.requestedAddress,
          address);
    }
  });
  test('same IP target cannot substitute a different global requested IP',
      () async {
    final entry = _entry();
    entry.target
      ..kind = 'ipv4'
      ..value = '1.1.1.1'
      ..family = 'ipv4';
    entry.setupPriors.single.requestedAddress = '1.1.1.1:443';
    await _read(entry);
    entry.setupPriors.single.requestedAddress = '8.8.8.8:443';
    await expectLater(_read(entry), throwsA(isA<NetPilotControlV1Exception>()));
  });
  test('eight independent candidate identities are bounded detached prior rows',
      () async {
    final entry = _entry();
    for (var i = 1; i < 8; i++) {
      final identity = 'actual-root/branch-$i';
      entry.setupPriors.add(
          entry.setupPriors.first.deepCopy()..candidateIdentity = identity);
      entry.paths.add(entry.paths[1].deepCopy()..candidateIdentity = identity);
    }
    final page = await _read(entry);
    expect(
        validateScopedProxySetupPriors(page.facts.entries.single,
            snapshotUnixMs: page.readUnixMs),
        hasLength(8));
  });
  test('setup current facets cannot contradict same-entry transfer current',
      () async {
    final entry = _entry();
    entry.transfer = pb.RuntimeEnhancementTargetTransferEvidence(
        state: 'collecting',
        historicalOnly: true,
        createdAtUnixMs: Int64(cacheNow - 3000),
        validUntilUnixMs: Int64(cacheNow + 30000),
        current: pb.RuntimeEnhancementTargetTransferCurrent(
            observedAtUnixMs: Int64(cacheNow),
            sourceCurrent: true,
            permissionCurrent: true));
    await _read(entry);
    entry.transfer.current.clearSourceCurrent();
    await expectLater(_read(entry), throwsA(isA<NetPilotControlV1Exception>()));
    entry.transfer.current
      ..sourceCurrent = true
      ..permissionCurrent = false;
    await expectLater(_read(entry), throwsA(isA<NetPilotControlV1Exception>()));
  });
  test('sample-chain historical false narrows live or unknown overall source',
      () async {
    for (final rootCurrent in [true, null]) {
      final page = await _read(_historicalChainEntry(rootCurrent));
      final entry = page.facts.entries.single;
      final prior =
          validateScopedProxySetupPriors(entry, snapshotUnixMs: page.readUnixMs)
              .single;
      expect(prior.facts.state, 'historical');
      expect(prior.sourceCurrent, false);
      expect(prior.permissionCurrent, true);
      expect(prior.eligibleForRank, false);
      expect(entry.transfer.current.hasSourceCurrent(), rootCurrent != null);
      expect(prior.facts.validUntilUnixMs, Int64(cacheNow + 30000));
    }
  });
  for (final language in AppLanguage.values) {
    testWidgets(
        'historical sample-chain ${language.name} never inherits live overall source',
        (tester) async {
      final page = await _read(_historicalChainEntry(true));
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: SingleChildScrollView(
                      child: ScopedTargetResultPanel(
                          record: ScopedTargetTransferRecordView(
                              page.facts.entries.single),
                          readUnixMs: page.readUnixMs,
                          capturedSnapshot: true,
                          nowUnixMs: cacheNow))))));
      await tester.pumpAndSettle();
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '最近读取时的来源: 有效'
              : 'Source at last read: Valid'),
          findsOneWidget);
      await tester.tap(find.text(
          language == AppLanguage.zh ? '记录来源与范围' : 'Record source and scope'));
      await tester.pumpAndSettle();
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '采集时样本链来源 / 授权: 无效 / 有效'
              : 'Captured sample-chain source / permission: Not valid / Valid'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '采集时不能作为后续新连接的等待参考'
              : 'At capture, not eligible as a waiting reference'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '这份等待记录仅作历史'
              : 'This waiting record is historical only'),
          findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
  for (final language in AppLanguage.values) {
    for (final unknown in [false, true]) {
      testWidgets(
          'setup waiting ${language.name} unknown=$unknown is technical only, not success',
          (tester) async {
        final entry = _entry();
        if (unknown) {
          entry.setupPriors.single
            ..state = 'observed_only'
            ..clearSourceCurrent()
            ..clearPermissionCurrent()
            ..clearEligibleForRank();
        }
        final page = await _read(entry);
        await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                home: Scaffold(
                    body: SingleChildScrollView(
                        child: ScopedTargetResultPanel(
                            record: ScopedTargetTransferRecordView(
                                page.facts.entries.single),
                            readUnixMs: page.readUnixMs,
                            capturedSnapshot: true,
                            nowUnixMs: cacheNow + 30001))))));
        await tester.pumpAndSettle();
        final title =
            language == AppLanguage.zh ? '代理通道等待' : 'Proxy command waiting';
        expect(find.text(title), findsNothing);
        await tester.tap(find.text(language == AppLanguage.zh
            ? '记录来源与范围'
            : 'Record source and scope'));
        await tester.pumpAndSettle();
        expect(find.text(title), findsOneWidget);
        expect(find.textContaining('P50 42 ms'), findsOneWidget);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? 'ACK 不等于目标 TCP'
                : 'ACK does not establish target TCP'),
            findsOneWidget);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? (unknown ? '资格未知' : '后续新连接的等待参考；不代表')
                : (unknown
                    ? 'reference was unknown'
                    : 'not proof of a route change or target success')),
            findsOneWidget);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '不恢复原授权或期限'
                : 'does not restore permission'),
            findsOneWidget);
        expect(find.byType(Chip), findsNothing);
        expect(tester.takeException(), isNull);
      });
    }
  }
}
