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
import 'support/route_review_capture.dart';

// Synthetic detached diagnostics exercise reading/display, not Native custody.
const _candidate = 'actual-root/original-branch';
pb.RuntimeEnhancementTargetCacheEntry _entry({bool direct = false}) {
  final entry = cacheEntry();
  if (direct) {
    entry.paths.single.path
      ..type = 'direct'
      ..name = '';
  }
  entry.paths.add(pb.RuntimeEnhancementTargetCachePathSummary(
      path: entry.paths.single.path.deepCopy(),
      identityKind: 'scoped_branch',
      candidateIdentity: _candidate,
      level: 'bidirectional',
      retainedEventCount: 3,
      summary: pb.RuntimeTargetLayerSummary(
          state: 'available',
          successCount: 3,
          lastObservedUnixMs: Int64(cacheNow - 1),
          validUntilUnixMs: Int64(cacheNow + 60000))));
  entry.responseStartPriors.add(pb.RuntimeEnhancementResponseStartPrior(
      identityKind: 'scoped_branch',
      candidateIdentity: _candidate,
      measurementKind: 'dial_to_first_down',
      sampleCount: 3,
      waitingP50Ms: 86,
      firstObservedUnixMs: Int64(cacheNow - 3000),
      lastObservedUnixMs: Int64(cacheNow - 1),
      validUntilUnixMs: Int64(cacheNow + 30000),
      state: 'waiting_prior_current',
      sourceCurrent: true,
      permissionCurrent: true,
      eligibleForRank: true));
  return entry;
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
      prepareHandle: (_, __) =>
          throw StateError('A captured read cannot mint permission'),
      nowMs: () => cacheNow);
  final page = await client.read('profile-a');
  expect(calls, 1);
  return page;
}

void _overallCurrent(pb.RuntimeEnhancementTargetCacheEntry entry, bool? source,
    bool? permission) {
  entry.transfer = pb.RuntimeEnhancementTargetTransferEvidence(
      state: 'collecting',
      historicalOnly: true,
      createdAtUnixMs: Int64(cacheNow - 3000),
      validUntilUnixMs: Int64(cacheNow + 30000),
      current: pb.RuntimeEnhancementTargetTransferCurrent(
          observedAtUnixMs: Int64(cacheNow),
          sourceCurrent: source,
          permissionCurrent: permission));
}

void main() {
  setUpAll(loadProductTestFonts);
  // Exact current producer pair only when explicitly provided; no search for
  // historical bytes, rewritten headers or fallback to synthetic authority.
  final fixtureFolder =
      Platform.environment['NETPILOT_RESPONSE_START_FIXTURE_DIR'];
  if (fixtureFolder != null) {
    test('original full Native/OP162 response-start PB passes strict consumer',
        () async {
      final requestBytes =
          File('$fixtureFolder/response-start-current.request.pb')
              .readAsBytesSync();
      final responseBytes =
          File('$fixtureFolder/response-start-current.response.pb')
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
      expect(request.execute.hasReadRuntimeEnhancementTargetCache(), true);
      expect(response.hasError(), false);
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
        expect(result,
            pb.ExecuteResponse_Result.readRuntimeEnhancementTargetCache);
        expect(mutation, false);
        expect(resumeHandle, isNull);
        return response.execute;
      },
          prepareHandle: (_, __) =>
              throw StateError('A read cannot mint authority'),
          nowMs: () => response.completedUnixMs.toInt());
      final first = selector.first;
      final page = await client.read(first.profileId,
          target: first.hasTarget()
              ? enhancementCacheTargetView(first.target)
              : null,
          limit: first.pageSize);
      expect(calls, 1);
      final entry = page.facts.entries.single;
      final prior = validateScopedResponseStartPriors(entry,
              snapshotUnixMs: page.readUnixMs)
          .single;
      expect(prior.facts.measurementKind, 'dial_to_first_down');
      expect(prior.facts.sampleCount, 3);
      expect(prior.facts.state, 'waiting_prior_current');
      expect(prior.sourceCurrent, true);
      expect(prior.permissionCurrent, true);
      expect(prior.eligibleForRank, true);
      expect(prior.facts.isFrozen, true);
      // The same full new-schema response retains original independent ACK
      // facts. Never substitute old-schema proxy-only bytes for this consumer.
      final ack =
          validateScopedProxySetupPriors(entry, snapshotUnixMs: page.readUnixMs)
              .single;
      expect(ack.facts.protocol, 'socks5_connect');
      expect(ack.facts.sampleCount, 3);
      expect(ack.facts.candidateIdentity, prior.facts.candidateIdentity);
      expect(ack.eligibleForRank, true);
      // ignore: avoid_print
      print(
          'actual request sha256:${sha256.convert(requestBytes)}; response sha256:${sha256.convert(responseBytes)}');
    });
  }
  test(
      'DIRECT and proxy response waiting need no proxy ACK and do not make target dial successful',
      () async {
    for (final direct in [false, true]) {
      final page = await _read(_entry(direct: direct));
      final entry = page.facts.entries.single;
      expect(entry.setupPriors, isEmpty);
      expect(entry.paths.first.summary.successCount, 0);
      expect(entry.paths.first.summary.state, 'unconfirmed');
      final prior = validateScopedResponseStartPriors(entry,
              snapshotUnixMs: page.readUnixMs)
          .single;
      expect(prior.facts.measurementKind, 'dial_to_first_down');
      expect(prior.eligibleForRank, true);
      expect(prior.facts.isFrozen, true);
    }
  });
  test('two timing phases retain their own candidate, count and median',
      () async {
    final entry = _entry();
    entry.responseStartPriors.add(entry.responseStartPriors.single.deepCopy()
      ..measurementKind = 'short_exchange_waiting'
      ..waitingP50Ms = 176);
    final page = await _read(entry);
    final priors = validateScopedResponseStartPriors(page.facts.entries.single,
        snapshotUnixMs: page.readUnixMs);
    expect(priors.map((p) => p.facts.waitingP50Ms), [86, 176]);
    entry.responseStartPriors.add(entry.responseStartPriors.last.deepCopy());
    await expectLater(_read(entry), throwsA(isA<NetPilotControlV1Exception>()));
  });
  test(
      'response waiting is detached frozen and missing eligibility stays unknown',
      () async {
    final entry = _entry();
    entry.responseStartPriors.single
      ..state = 'observed_only'
      ..clearSourceCurrent()
      ..clearPermissionCurrent()
      ..clearEligibleForRank();
    final page = await _read(entry);
    final priors = validateScopedResponseStartPriors(page.facts.entries.single,
        snapshotUnixMs: page.readUnixMs);
    final view = priors.single;
    expect(view.sourceCurrent, isNull);
    expect(view.permissionCurrent, isNull);
    expect(view.eligibleForRank, isNull);
    entry.responseStartPriors.single.waitingP50Ms = 999;
    expect(view.facts.waitingP50Ms, 86);
    expect(() => view.facts.waitingP50Ms = 1, throwsUnsupportedError);
    expect(() => priors.clear(), throwsUnsupportedError);
    expect(view.facts.validUntilUnixMs, Int64(cacheNow + 30000));
  });
  test(
      'private Core eligibility can deny despite sufficient public prerequisites',
      () async {
    final entry = _entry();
    entry.responseStartPriors.single
      ..state = 'observed_only'
      ..eligibleForRank = false;
    await _read(entry);
  });
  test('proxy ACK cannot replace response-start waiting or elevate eligibility',
      () async {
    final entry = _entry();
    entry.responseStartPriors.single
      ..state = 'observed_only'
      ..eligibleForRank = false;
    entry.setupPriors.add(pb.RuntimeEnhancementProxySetupPrior(
        identityKind: 'scoped_branch',
        candidateIdentity: _candidate,
        protocol: 'socks5_connect',
        requestedAddress: 'files.example.test:443',
        sampleCount: 3,
        waitingP50Ms: 12,
        firstObservedUnixMs: Int64(cacheNow - 3000),
        lastObservedUnixMs: Int64(cacheNow - 1),
        validUntilUnixMs: Int64(cacheNow + 30000),
        state: 'waiting_prior_current',
        sourceCurrent: true,
        permissionCurrent: true,
        eligibleForRank: true));
    final page = await _read(entry);
    final response = validateScopedResponseStartPriors(
            page.facts.entries.single,
            snapshotUnixMs: page.readUnixMs)
        .single;
    final ack = validateScopedProxySetupPriors(page.facts.entries.single,
            snapshotUnixMs: page.readUnixMs)
        .single;
    expect(response.facts.waitingP50Ms, 86);
    expect(response.eligibleForRank, false);
    expect(ack.facts.waitingP50Ms, 12);
    expect(ack.eligibleForRank, true);
  });
  test(
      'one response without independent bidi is observed only, never enough to rank',
      () async {
    final entry = _entry();
    entry.paths.removeLast();
    entry.responseStartPriors.single
      ..sampleCount = 1
      ..state = 'observed_only'
      ..eligibleForRank = false;
    final page = await _read(entry);
    expect(page.facts.entries.single.paths.single.level, 'dial');
  });
  test(
      'sample-chain false only narrows live/unknown overall source with same grant',
      () async {
    for (final source in [true, null]) {
      final entry = _entry();
      _overallCurrent(entry, source, true);
      entry.responseStartPriors.single
        ..sourceCurrent = false
        ..state = 'historical'
        ..eligibleForRank = false;
      final page = await _read(entry);
      final prior = validateScopedResponseStartPriors(page.facts.entries.single,
              snapshotUnixMs: page.readUnixMs)
          .single;
      expect(prior.sourceCurrent, false);
      expect(prior.permissionCurrent, true);
      expect(prior.eligibleForRank, false);
    }
  });
  test('expired original time is historical and not rewritten by a fresh read',
      () async {
    final entry = _entry();
    entry.responseStartPriors.single
      ..lastObservedUnixMs = Int64(cacheNow - 2000)
      ..validUntilUnixMs = Int64(cacheNow - 1)
      ..state = 'historical'
      ..eligibleForRank = false;
    final page = await _read(entry);
    expect(
        page.facts.entries.single.responseStartPriors.single.validUntilUnixMs,
        Int64(cacheNow - 1));
  });
  test(
      'eight exact candidate rows and maximum sample/waiting bounds remain valid',
      () async {
    final entry = _entry();
    entry.responseStartPriors.single
      ..sampleCount = 16
      ..waitingP50Ms = 120000;
    for (var i = 1; i < 8; i++) {
      final candidate = 'actual-root/branch-$i';
      entry.responseStartPriors.add(entry.responseStartPriors.first.deepCopy()
        ..candidateIdentity = candidate);
      entry.paths.add(entry.paths[1].deepCopy()..candidateIdentity = candidate);
    }
    final page = await _read(entry);
    expect(
        validateScopedResponseStartPriors(page.facts.entries.single,
            snapshotUnixMs: page.readUnixMs),
        hasLength(8));
  });
  for (final (width, scale, lang) in [
    (320, 1.55, AppLanguage.en),
    (394, 1.0, AppLanguage.zh),
    (841, 1.1, AppLanguage.zh),
  ]) {
    testWidgets('captured medians stay on one comparable stage at $width',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = Size(width.toDouble(), 740);
      addTearDown(tester.view.reset);
      final entry = _entry();
      final direct = entry.paths.last.deepCopy()..candidateIdentity = 'DIRECT';
      direct.path
        ..type = 'direct'
        ..name = '';
      entry.paths.add(direct);
      entry.responseStartPriors.add(entry.responseStartPriors.first.deepCopy()
        ..candidateIdentity = 'DIRECT'
        ..waitingP50Ms = 120
        ..sampleCount = 6);
      for (final p in [...entry.responseStartPriors]) {
        entry.responseStartPriors.add(p.deepCopy()
          ..measurementKind = 'short_exchange_waiting'
          ..waitingP50Ms = (p.candidateIdentity == 'DIRECT' ? 210 : 489));
      }
      Future<void> render() async {
        final page = await _read(entry);
        await tester.pumpWidget(AppStringsScope(
            language: lang,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                theme: width == 320 ? ThemeData.dark() : ThemeData.light(),
                home: Builder(
                    builder: (c) => MediaQuery(
                        data: MediaQuery.of(c)
                            .copyWith(textScaler: TextScaler.linear(scale)),
                        child: RepaintBoundary(
                            key: routeReviewBoundary,
                            child: Scaffold(
                                body: SingleChildScrollView(
                                    padding: const EdgeInsets.all(14),
                                    child: ScopedTargetResultPanel(
                                        record: ScopedTargetTransferRecordView(
                                            page.facts.entries.single),
                                        readUnixMs: page.readUnixMs,
                                        capturedSnapshot: true,
                                        nowUnixMs: cacheNow,
                                        summarizeConfirmedOutcome:
                                            true)))))))));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
      }

      await render();
      final chart = find.byKey(const Key('route-timing-comparison'));
      final tab = find.byKey(const ValueKey('timing-stage-read'));
      expect(chart, findsOneWidget);
      expect(
          find.descendant(of: chart, matching: find.textContaining('489 ms')),
          findsOneWidget);
      expect(find.descendant(of: chart, matching: find.textContaining('86 ms')),
          findsNothing);
      await tester.ensureVisible(tab);
      await tester.pumpAndSettle();
      await captureRouteReview(tester, 'comparison-$width');
      await tester.tap(tab);
      await tester.pumpAndSettle();
      expect(
          find.descendant(of: chart, matching: find.textContaining('489 ms')),
          findsNothing);
      expect(
          find.descendant(
              of: chart, matching: find.textContaining('120 ms · 6')),
          findsOneWidget);
      expect(
          find.descendant(
              of: chart,
              matching: find
                  .textContaining(lang == AppLanguage.zh ? '握手' : 'handshake')),
          findsOneWidget);
      expect(tester.takeException(), isNull);
      await captureRouteReview(tester, 'first-read-$width');
      direct.path.graphGeneration = Int64(8);
      await render();
      expect(chart, findsNothing);
      direct.path.graphGeneration = Int64(7);
      // Only one path is eligible at each phase. Never join one path's
      // earlier handshake and another's short exchange to infer a gain.
      entry.responseStartPriors.removeWhere((p) =>
          p.candidateIdentity == 'DIRECT' &&
          p.measurementKind == 'short_exchange_waiting');
      entry.responseStartPriors.first
        ..eligibleForRank = false
        ..state = 'observed_only';
      await render();
      expect(chart, findsNothing);
    });
  }
  final invalid =
      <String, void Function(pb.RuntimeEnhancementTargetCacheEntry)>{
    'wrong identity kind': (e) =>
        e.responseStartPriors.single.identityKind = 'node',
    'orphan candidate': (e) =>
        e.responseStartPriors.single.candidateIdentity = 'other',
    'display name not actual identity': (e) => e
        .responseStartPriors.single.candidateIdentity = e.paths.first.path.name,
    'same candidate different actual path': (e) =>
        e.paths.last.path.name = 'other branch',
    'same candidate different generation': (e) =>
        e.paths.last.path.graphGeneration = Int64(8),
    'zero generation': (e) {
      for (final p in e.paths) {
        p.path.graphGeneration = Int64.ZERO;
      }
    },
    'duplicate candidate': (e) =>
        e.responseStartPriors.add(e.responseStartPriors.single.deepCopy()),
    'nine candidates': (e) {
      for (var i = 1; i <= 8; i++) {
        e.responseStartPriors.add(e.responseStartPriors.first.deepCopy()
          ..candidateIdentity = 'other-$i');
      }
    },
    'proxy ACK not response start': (e) =>
        e.responseStartPriors.single.measurementKind = 'socks5_connect',
    'network RTT not response start': (e) =>
        e.responseStartPriors.single.measurementKind = 'tcp_rtt',
    'UDP unsupported': (e) => e.target.protocol = 'udp',
    'zero samples': (e) => e.responseStartPriors.single.sampleCount = 0,
    'seventeen samples': (e) => e.responseStartPriors.single.sampleCount = 17,
    'zero waiting': (e) => e.responseStartPriors.single.waitingP50Ms = 0,
    'waiting above budget': (e) =>
        e.responseStartPriors.single.waitingP50Ms = 120001,
    'unknown state': (e) =>
        e.responseStartPriors.single.state = 'response_succeeded',
    'missing first observation': (e) =>
        e.responseStartPriors.single.firstObservedUnixMs = Int64.ZERO,
    'negative time': (e) =>
        e.responseStartPriors.single.firstObservedUnixMs = Int64(-1),
    'inverted observations': (e) =>
        e.responseStartPriors.single.firstObservedUnixMs = Int64(cacheNow),
    'future last observation': (e) =>
        e.responseStartPriors.single.lastObservedUnixMs = Int64(cacheNow + 1),
    'unrepresentable deadline': (e) =>
        e.responseStartPriors.single.validUntilUnixMs = Int64(8640000000000001),
    'deadline at last observation': (e) => e.responseStartPriors.single
        .validUntilUnixMs = e.responseStartPriors.single.lastObservedUnixMs,
    'two samples cannot rank': (e) =>
        e.responseStartPriors.single.sampleCount = 2,
    'no independent bidi': (e) => e.paths.removeLast(),
    'two independent bidi': (e) => e.paths.last.summary.successCount = 2,
    'other candidate bidi': (e) => e.paths.last.candidateIdentity = 'other',
    'independent bidi expired': (e) =>
        e.paths.last.summary.validUntilUnixMs = Int64(cacheNow),
    'independent bidi cooling': (e) =>
        e.paths.last.summary.cooldownUntilUnixMs = Int64(cacheNow + 1),
    'unknown source cannot rank': (e) =>
        e.responseStartPriors.single.clearSourceCurrent(),
    'unknown permission cannot rank': (e) =>
        e.responseStartPriors.single.clearPermissionCurrent(),
    'false source cannot rank': (e) =>
        e.responseStartPriors.single.sourceCurrent = false,
    'false permission cannot rank': (e) =>
        e.responseStartPriors.single.permissionCurrent = false,
    'waiting current cannot be false': (e) =>
        e.responseStartPriors.single.eligibleForRank = false,
    'waiting current cannot be absent': (e) =>
        e.responseStartPriors.single.clearEligibleForRank(),
    'expired prior cannot rank': (e) {
      e.responseStartPriors.single
        ..lastObservedUnixMs = Int64(cacheNow - 2000)
        ..validUntilUnixMs = Int64(cacheNow);
    },
    'unretired historical': (e) {
      e.responseStartPriors.single
        ..state = 'historical'
        ..eligibleForRank = false;
    },
    'historical cannot be true': (e) {
      e.responseStartPriors.single
        ..sourceCurrent = false
        ..state = 'historical';
    },
    'known insufficient is not unknown': (e) {
      e.responseStartPriors.single
        ..state = 'observed_only'
        ..sampleCount = 1
        ..clearEligibleForRank();
    },
    'unknown source is not explicit false': (e) {
      e.responseStartPriors.single
        ..state = 'observed_only'
        ..clearSourceCurrent()
        ..eligibleForRank = false;
    },
    'observed only cannot be true': (e) =>
        e.responseStartPriors.single.state = 'observed_only',
    'positive source cannot broaden unknown overall': (e) =>
        _overallCurrent(e, null, true),
    'grant permission presence must match': (e) =>
        _overallCurrent(e, true, null),
    'grant permission value must match': (e) => _overallCurrent(e, true, false),
  };
  for (final scenario in invalid.entries) {
    test('strict response-start reader rejects ${scenario.key}', () async {
      final entry = _entry();
      scenario.value(entry);
      await expectLater(
          _read(entry), throwsA(isA<NetPilotControlV1Exception>()));
    });
  }
  for (final language in AppLanguage.values) {
    for (final state in ['current', 'unknown', 'historical']) {
      testWidgets(
          'response-start ${language.name} $state is technical detail, not network RTT/success',
          (tester) async {
        final entry = _entry();
        final prior = entry.responseStartPriors.single;
        if (state == 'unknown') {
          prior
            ..state = 'observed_only'
            ..clearSourceCurrent()
            ..clearPermissionCurrent()
            ..clearEligibleForRank();
        } else if (state == 'historical') {
          _overallCurrent(entry, true, true);
          prior
            ..state = 'historical'
            ..sourceCurrent = false
            ..eligibleForRank = false;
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
                            nowUnixMs: cacheNow))))));
        await tester.pumpAndSettle();
        final title = language == AppLanguage.zh
            ? '首次下行等待（含客户端调度/消费）'
            : 'First downstream waiting (includes client scheduling/consumption)';
        expect(find.text(title), findsNothing);
        expect(
            find.text(language == AppLanguage.zh
                ? '代理通道等待'
                : 'Proxy command waiting'),
            findsNothing);
        await tester.tap(find
            .text(language == AppLanguage.zh ? '技术细节' : 'Technical details'));
        await tester.pumpAndSettle();
        expect(find.text(title), findsOneWidget);
        expect(find.textContaining('P50 86 ms'), findsOneWidget);
        expect(
            find.textContaining(
                language == AppLanguage.zh ? '不是网络 RTT' : 'not network RTT'),
            findsOneWidget);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '独立于代理命令 ACK'
                : 'separate from proxy command ACK'),
            findsOneWidget);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '不代表目标 TCP、TLS、HTTP'
                : 'not network RTT or proof of target TCP, TLS, HTTP'),
            findsOneWidget);
        if (state == 'unknown') {
          expect(
              find.textContaining(language == AppLanguage.zh
                  ? '等待参考资格未知'
                  : 'reference was unknown'),
              findsOneWidget);
        } else if (state == 'historical') {
          expect(
              find.textContaining(language == AppLanguage.zh
                  ? '记录仅作历史'
                  : 'record is historical only'),
              findsOneWidget);
          expect(
              find.textContaining(language == AppLanguage.zh
                  ? '采集时不能作为后续新连接'
                  : 'At capture, not eligible'),
              findsOneWidget);
        } else {
          expect(
              find.textContaining(language == AppLanguage.zh
                  ? '采集时可作为后续新连接'
                  : 'At capture, eligible'),
              findsOneWidget);
        }
        expect(find.byType(Chip), findsNothing);
        expect(tester.takeException(), isNull);
      });
    }
  }
}
