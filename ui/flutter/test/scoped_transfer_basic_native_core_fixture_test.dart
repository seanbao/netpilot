import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/enhancement_target_cache_page.dart';
import 'package:netpilot/activity/scoped_target_result_panel.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_adapters.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/scoped_target_transfer_models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';

import 'support/control_v1_test_support.dart';
import 'support/captured_fixture_replay.dart';
import 'support/enhancement_cache_fixtures.dart' show CacheIntentStore;
import 'support/product_test_fonts.dart';

// Actual current Native OP162 captures, including original issuance, completed
// comparison and source-busy absence. Whole producer bytes remain unchanged.
// These host observations do not prove Android, application completion, a
// causal speed gain or that captured permission is currently usable.
const _folder =
    'android/app/src/test/resources/scoped_target_transfer_core_current';
const _unknownName = 'source-busy/source-busy-unknown';
const _positiveNames = [
  'normal/baseline-1',
  'normal/issued-original-trial',
  'normal/candidate-3',
  'normal/comparison-actual-hot-actor',
  _unknownName,
];

(pb.RequestEnvelope, pb.ResponseEnvelope) _pair(String name) {
  final parts = name.split('/');
  final directory = '$_folder/${parts.first}', stem = parts.last;
  final proof = jsonDecode(
          File('$directory/source-and-fixture-proof.json').readAsStringSync())
      as Map<String, dynamic>;
  expect(proof['schema_fingerprint'], capturedFixtureFingerprint);
  final hashes = proof['files_sha256'] as Map<String, dynamic>;
  Uint8List bytes(String side) {
    final filename = '$stem.$side.pb';
    final value = File('$directory/$filename').readAsBytesSync();
    expect(sha256.convert(value).toString(), hashes[filename],
        reason: 'Unmodified actual producer bytes: $name.$side.pb');
    return value;
  }

  final q = pb.RequestEnvelope.fromBuffer(bytes('request'));
  final r = pb.ResponseEnvelope.fromBuffer(bytes('response'));
  expect(q.protocolVersion, netPilotProtocolVersion);
  expect(r.protocolVersion, q.protocolVersion);
  verifyCapturedFixture('scoped_target_transfer_core_current', name, q, r);
  expect(q.schemaFingerprint, capturedFixtureFingerprint);
  expect(r.schemaFingerprint, q.schemaFingerprint);
  expect(q.requestId, 'scoped-f8-$stem');
  expect(r.requestId, q.requestId);
  expect(q.hasExecute(), true);
  expect(q.execute.hasReadRuntimeEnhancementTargetCache(), true);
  expect(q.hasMutationRef(), false);
  expect(r.hasExecute(), true);
  expect(r.execute.hasReadRuntimeEnhancementTargetCache(), true);
  expect(r.hasError(), false);
  expect(r.completedUnixMs, greaterThan(Int64.ZERO));
  expect(r.completedUnixMs, lessThan(q.deadlineUnixMs));
  return (q, r);
}

// Negotiation and the explicitly derived outer fingerprint are test scaffolding. Execution receives
// the complete explicitly derived envelope through production correlation;
// corruption is confined to an explicit negative control after SHA checking.
class _CapturedHost {
  _CapturedHost(this.name, {this.corrupt})
      : now = _pair(name).$2.completedUnixMs.toInt() - 1;
  final String name;
  final void Function(pb.ResponseEnvelope response)? corrupt;
  int now, negotiations = 0, executions = 0;
  late final client = NetPilotControlV1Client(
      nowMs: () => now,
      requestId: () => negotiations == 0
          ? 'scoped-basic-consumer-negotiation'
          : _pair(name).$1.requestId,
      hostBinding: ControlV1HostBinding(
          platform: common.Platform.PLATFORM_ANDROID,
          inlineProfileSourceName: 'actual-scoped-basic-consumer',
          negotiationTimeout: const Duration(seconds: 5),
          requiredOperations: const [
            common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
            common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
          ],
          optionalOperations: const [],
          exchange: exchange));

  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    final sent = pb.RequestEnvelope.fromBuffer(bytes);
    if (sent.hasNegotiate()) {
      negotiations++;
      expect(negotiations, 1);
      return pb.ResponseEnvelope(
          protocolVersion: netPilotProtocolVersion,
          schemaFingerprint: netPilotSchemaFingerprint,
          requestId: sent.requestId,
          completedUnixMs: Int64(now),
          negotiate: common.NegotiateResponse(
              selectedProtocolVersion: netPilotProtocolVersion,
              schemaFingerprint: netPilotSchemaFingerprint,
              platform: common.Platform.PLATFORM_ANDROID,
              coreVersion: 'fixture-transport',
              platformVersion: 'fixture-transport',
              diagnosticSchemaVersion: 11,
              features: ['binary_exchange'],
              limits: common.TransportLimits(
                  maxRequestBytes: 65536,
                  maxResponseBytes: 2097152,
                  maxInFlightRequests: 2,
                  defaultDeadlineMs: 5000),
              operations: sent.negotiate.requestedOperations.map((op) =>
                  common.OperationCapability(
                      operation: op,
                      owner: common.OperationOwner.OPERATION_OWNER_CORE,
                      enabled: true,
                      mutationRefRequired: false,
                      maxRequestBytes: 65536,
                      maxResponseBytes: 2097152,
                      tunnelArtifactHostExecutionCapability: op ==
                                  common.Operation
                                      .OPERATION_PREPARE_TUNNEL_ARTIFACT ||
                              op ==
                                  common.Operation
                                      .OPERATION_PREVIEW_PROFILE_ARTIFACT
                          ? testTunnelArtifactHostExecutionCapability()
                          : null)))).writeToBuffer();
    }
    final (q, _) = _pair(name);
    // Current stub envelope; the pinned captured ExecuteBody is unchanged.
    final r = loadCapturedFixture('scoped_target_transfer_core_current', name)
        .currentTransport()
        .$2;
    expect(sent.protocolVersion, q.protocolVersion);
    expect(sent.schemaFingerprint, netPilotSchemaFingerprint);
    expect(sent.requestId, q.requestId);
    expect(sent.execute, q.execute);
    expect(sent.hasMutationRef(), false);
    expect(sent.hasTraceContext(), q.hasTraceContext());
    executions++;
    expect(executions, 1);
    now = r.completedUnixMs.toInt();
    if (corrupt != null) {
      corrupt!(r);
      return r.writeToBuffer();
    }
    return r.writeToBuffer();
  }

  Future<EnhancementTargetCachePage> read() {
    final request = _pair(name).$1.execute.readRuntimeEnhancementTargetCache;
    expect(request.whichSelector(),
        pb.ReadRuntimeEnhancementTargetCacheRequest_Selector.first);
    return client.enhancementTargetCache.read(request.first.profileId,
        target: enhancementCacheTargetView(request.first.target),
        limit: request.first.pageSize);
  }
}

Future<(EnhancementTargetCachePage, ScopedTargetTransferRecordView)> _read(
    String name,
    {void Function(pb.ResponseEnvelope response)? corrupt}) async {
  final host = _CapturedHost(name, corrupt: corrupt);
  final page = await host.read();
  expect(host.negotiations, 1);
  expect(host.executions, 1);
  expect(page.facts.entries, hasLength(1));
  expect(page.facts.isFrozen, true);
  final record = ScopedTargetTransferRecordView(page.facts.entries.single);
  expect(record.facts.isFrozen, true);
  return (page, record);
}

// UI task scaffolding replays the unmodified whole captured read at its actual
// capture clock. It does not reconstruct a Current facet or native custody.
// Confirmed mutation is covered by the separate durable-clear page test; this
// adapter deliberately cannot manufacture a successful mutation response.
class _HistoryPagePort implements EnhancementTargetCacheClientPort {
  _HistoryPagePort(this.name, this.page);
  final String name;
  final EnhancementTargetCachePage page;
  int reads = 0, prepares = 0, sends = 0, queries = 0;

  @override
  Future<EnhancementTargetCachePage> read(String profileId,
      {TargetIdentityView? target,
      int? limit,
      CoreStateVersionView? minimumStateVersion}) async {
    expect(profileId, page.facts.profileId);
    expect(target, page.target);
    if (minimumStateVersion != null) {
      expect(
          controlV1StateVersionView(page.facts.sourceStateVersion)
              .covers(minimumStateVersion),
          true);
    }
    reads++;
    return (await _read(name)).$1;
  }

  @override
  Future<EnhancementTargetCachePage> next(EnhancementTargetCachePage page) =>
      throw StateError('This actual complete capture has no continuation');

  @override
  PreparedEnhancementTargetCacheMutation prepare(pb.ExecuteRequest command) {
    prepares++;
    throw StateError('An unconfirmed clear cannot prepare authority');
  }

  @override
  Future<pb.RuntimeEnhancementTargetCacheMutationResponse> sendPrepared(
      PreparedEnhancementTargetCacheMutation command,
      {required Future<void> Function() persistBeforeSend}) async {
    sends++;
    throw StateError('An unconfirmed clear cannot send a mutation');
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedEnhancementTargetCacheMutation command) async {
    queries++;
    throw StateError('An unconfirmed clear has no mutation receipt');
  }
}

void _corrupt(pb.ResponseEnvelope response, String bad) {
  final entry =
      response.execute.readRuntimeEnhancementTargetCache.entries.single;
  final v = entry.transfer;
  switch (bad) {
    case 'unknown_state':
      v.state = 'download_completed_faster';
    case 'false_readiness':
      final comparison = _pair('normal/candidate-3')
          .$2
          .execute
          .readRuntimeEnhancementTargetCache
          .entries
          .single;
      expect(comparison.recordId, entry.recordId);
      expect(comparison.source, entry.source);
      // Supplying the real same-source completed comparison's valid hash
      // cannot turn the earlier single baseline into two qualified cohorts.
      v.comparisonIdentitySha256 = comparison.transfer.comparisonIdentitySha256;
      v.state = 'comparison_ready';
      v.requestedDestinationRelation =
          comparison.transfer.requestedDestinationRelation;
    case 'mixed_row':
      // OP162 has no legacy detail row. Preserve the real same-source initial
      // comparison and its cohorts, but claim it is still collecting. This is
      // a contradictory current shape, not an obsolete envelope rejection.
      v.state = 'collecting';
    case 'duplicate_path':
      v.paths.add(v.paths.single.deepCopy());
    case 'rate_overflow':
      v.paths.single.upperBytesPerSecond = Int64(1 << 51);
    case 'missing_chain':
      v.paths.single.adapterChain.clear();
    case 'partial_segment':
      v.paths.single.minSampleDurationMs = Int64(100);
    case 'false_trial_count':
      // The genuine baseline has three qualified segments, all preceding
      // trial issuance. Calling them trial samples invents candidate use.
      v.paths.single.trialSampleCount = 3;
  }
}

void main() {
  setUpAll(loadProductTestFonts);
  for (final name in _positiveNames) {
    test('whole current basic transfer seed passes strict decoding: $name',
        () async {
      final (_, record) = await _read(name);
      expect(record.transfer!.historicalOnly, true);
      if (name == 'normal/issued-original-trial') {
        expect(record.transfer!.state, 'trial_issued');
        expect(record.transfer!.paths.single.sampleCount, 3);
        expect(record.transfer!.paths.single.trialSampleCount, 0);
        expect(record.remaining, isNull);
      }
      if (name == 'normal/candidate-3') {
        expect(record.transfer!.state, 'comparison_ready');
        expect(record.transfer!.comparisonIdentitySha256, isNotEmpty);
        expect(record.transfer!.paths, hasLength(2));
        expect(
            record.transfer!.paths
                .singleWhere((p) =>
                    p.candidateIdentity ==
                    record.transfer!.trial.candidateIdentity)
                .trialSampleCount,
            3);
      }
      if (name == _unknownName) {
        expect(record.sourceCurrent, isNull);
        expect(record.permissionCurrent, true);
        expect(record.receiptCurrent, isNull);
        expect(record.remaining, isNull);
        expect(record.used, isNull);
        expect(record.active, isNull);
        expect(record.budgetRetired, isNull);
      }
    });
  }
  for (final bad in [
    'unknown_state',
    'false_readiness',
    'mixed_row',
    'duplicate_path',
    'rate_overflow',
    'missing_chain',
    'partial_segment',
    'false_trial_count'
  ]) {
    test('rejects misleading current scoped transfer data: $bad', () async {
      final name = bad == 'mixed_row'
          ? 'normal/candidate-3'
          : 'normal/issued-original-trial';
      // The unchanged positive must pass before this individual semantic
      // corruption can demonstrate production rejection at the same header.
      await _read(name);
      await expectLater(
          _read(name, corrupt: (r) => _corrupt(r, bad)),
          throwsA(isA<NetPilotControlV1Exception>().having(
              (e) => e.message,
              'deep scoped semantic rejection',
              contains('scoped transfer source or result'))));
    });
  }
  for (final language in AppLanguage.values) {
    for (final scale in [1.0, 2.0]) {
      testWidgets(
          'scoped transfer panel ${language.name} scale $scale retains actual uncertainty and actions',
          (tester) async {
        tester.view.physicalSize = const Size(360, 900);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        final (page, record) = await _read(_unknownName);
        final port = _HistoryPagePort(_unknownName, page);
        final store = CacheIntentStore();
        final operations = TargetOperationCoordinator(
            store: store,
            clearClient: null,
            verificationClient: null,
            enhancementCacheClient: port);
        await operations.refresh();
        addTearDown(operations.dispose);
        await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                theme: NetPilotTheme.data(),
                home: Builder(
                    builder: (context) => MediaQuery(
                        data: MediaQuery.of(context)
                            .copyWith(textScaler: TextScaler.linear(scale)),
                        child: RepaintBoundary(
                            key: const Key('capture'),
                            child: EnhancementTargetCachePageWidget(
                                client: port,
                                operations: operations,
                                profileId: page.facts.profileId,
                                profileName: 'Captured configuration',
                                target: page.target,
                                isCurrent: () => true,
                                nowMs: () => page.receivedUnixMs)))))));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        expect(find.byType(ScopedTargetResultPanel), findsOneWidget);
        final audit = find.byKey(const Key('cache-history-mode'));
        await tester.ensureVisible(audit);
        await tester.pumpAndSettle();
        await tester.tap(audit);
        await tester.pumpAndSettle();
        expect(port.reads, 1);
        expect(find.textContaining(record.facts.paths.first.path.name),
            findsNothing);
        expect(
            find.textContaining(record
                .transfer!.paths.single.adapterChain.reversed
                .join(' → ')),
            findsNothing);
        expect(
            find.descendant(
                of: find.byType(ScopedTargetResultPanel),
                matching:
                    find.byKey(ValueKey('cache-clear:${record.facts.id}'))),
            findsNothing);
        expect(
            find.text(language == AppLanguage.zh
                ? '最近读取时的来源: 未确认'
                : 'Source at last read: Unconfirmed'),
            findsOneWidget);
        expect(
            find.text(language == AppLanguage.zh
                ? '最近读取时的授权: 有效'
                : 'Permission at last read: Valid'),
            findsOneWidget);
        expect(
            find.text(language == AppLanguage.zh
                ? '读取时的回执有效性: 未确认'
                : 'Receipt validity at last read: Unconfirmed'),
            findsNothing);
        expect(
            find.text(language == AppLanguage.zh
                ? '最近读取的剩余额度: 未确认'
                : 'Remaining allowance at last read: Unconfirmed'),
            findsOneWidget);
        expect(
            find.text(language == AppLanguage.zh
                ? '最近读取的剩余额度: 0'
                : 'Remaining allowance at last read: 0'),
            findsNothing);
        expect(
            find.text(language == AppLanguage.zh
                ? '已使用 / 活跃连接: 未确认 / 未确认'
                : 'Used / active connections: Unconfirmed / Unconfirmed'),
            findsOneWidget);
        expect(
            find.text(language == AppLanguage.zh
                ? '最近读取时原试用是否停止: 未确认'
                : 'Original trial retired at last read: Unconfirmed'),
            findsOneWidget);
        final dir = Platform.environment['NETPILOT_TRANSFER_SCREENSHOT_DIR'];
        if (scale == 1 && dir != null) {
          await tester.runAsync(() async {
            final boundary = tester.renderObject<RenderRepaintBoundary>(
                find.byKey(const Key('capture')));
            final image = await boundary.toImage(pixelRatio: 1);
            final bytes =
                await image.toByteData(format: ui.ImageByteFormat.png);
            final file = File('$dir/transfer-${language.name}.png');
            await file.parent.create(recursive: true);
            await file.writeAsBytes(bytes!.buffer.asUint8List());
            image.dispose();
          });
        }
        final details =
            find.byKey(ValueKey('scoped-transfer-details:${record.facts.id}'));
        expect(details, findsOneWidget);
        await tester.scrollUntilVisible(details, 300,
            scrollable: find.byType(Scrollable).first);
        await tester.ensureVisible(details);
        await tester.pumpAndSettle();
        expect(details.hitTestable(), findsOneWidget);
        await tester.tap(details);
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        expect(port.reads, 1, reason: 'Expanding history does not reread');
        expect(
            find.text(
                '${language == AppLanguage.zh ? '观察到的出口链' : 'Observed egress chain'}: ${record.transfer!.paths.single.adapterChain.reversed.join(' → ')}'),
            findsOneWidget);
        final identityTitle = language == AppLanguage.zh
            ? '路径身份（不是节点名称）'
            : 'Path identity (not node name)';
        final sourceTitle =
            language == AppLanguage.zh ? '技术细节' : 'Technical details';
        final sourceDetails = find.text(sourceTitle);
        await tester.scrollUntilVisible(sourceDetails, 300,
            scrollable: find.byType(Scrollable).first);
        await tester.ensureVisible(sourceDetails);
        await tester.pumpAndSettle();
        expect(sourceDetails.hitTestable(), findsOneWidget);
        await tester.tap(sourceDetails);
        await tester.pumpAndSettle();
        expect(
            find.text(language == AppLanguage.zh
                ? '读取时的回执有效性: 未确认'
                : 'Receipt validity at last read: Unconfirmed'),
            findsOneWidget);
        expect(
            find.text(
                '$identityTitle: ${record.facts.paths.first.candidateIdentity}'),
            findsNWidgets(record.facts.paths.length));
        expect(
            find.text('$identityTitle: ${record.facts.paths.first.path.name}'),
            findsNothing);
        final clear = find.byKey(ValueKey('cache-clear:${record.facts.id}'));
        expect(clear, findsOneWidget);
        await tester.scrollUntilVisible(clear, 300,
            scrollable: find.byType(Scrollable).first);
        await tester.ensureVisible(clear);
        await tester.pumpAndSettle();
        expect(clear.hitTestable(), findsOneWidget);
        expect(port.prepares, 0);
        expect(port.sends, 0);
        expect(store.creates, 0);
        await tester.tap(clear);
        await tester.pumpAndSettle();
        expect(port.reads, 2,
            reason: 'One clear click obtains one reviewed first-page read');
        expect(find.byKey(const Key('cache-confirm')), findsOneWidget);
        expect(
            find.text(language == AppLanguage.zh
                ? '清除这个目标的增强学习？'
                : 'Clear enhancement learning for this target?'),
            findsOneWidget);
        expect(
            find.descendant(
                of: find.byType(AlertDialog),
                matching: find.text(language == AppLanguage.zh
                    ? 'scope.example:80 · TCP · 任意地址族'
                    : 'scope.example:80 · TCP · Any IP family')),
            findsOneWidget);
        expect(port.prepares, 0);
        expect(port.sends, 0);
        expect(store.creates, 0);
        await tester.tap(find.widgetWithText(
            TextButton, language == AppLanguage.zh ? '取消' : 'Cancel'));
        await tester.pumpAndSettle();
        expect(find.byKey(const Key('cache-confirm')), findsNothing);
        expect(port.reads, 2);
        expect(port.prepares, 0);
        expect(port.sends, 0);
        expect(port.queries, 0);
        expect(store.creates, 0);
        final shown = tester.widget<ScopedTargetResultPanel>(
            find.byType(ScopedTargetResultPanel));
        expect(shown.record.facts, record.facts);
        expect(shown.readUnixMs, page.readUnixMs);
        expect(shown.record.sourceCurrent, isNull);
        expect(shown.record.permissionCurrent, true);
        expect(shown.record.remaining, isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }
  }
}
