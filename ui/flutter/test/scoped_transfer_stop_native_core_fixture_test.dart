import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/scoped_target_result_panel.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/scoped_target_transfer_models.dart';

import 'support/control_v1_test_support.dart';
import 'support/captured_fixture_replay.dart';
import 'support/product_test_fonts.dart';

// Current exact-rule independently authorized Native HTTP captures, imported
// byte-for-byte as whole envelopes. This controlled subset preserves STOP,
// held flows, direction and no-replay coverage; TLS, nineteen resource/review
// controls and Android/JNI remain separate, unproved requirements. Test reads
// do not rerun traffic, reconstruct private custody or grant any authority.
const _folder =
    'android/app/src/test/resources/scoped_transfer_direction_stop_current';
const _directions = ['proxy_to_direct', 'direct_to_proxy'];
const _names = ['before', 'stopped', 'held-complete', 'repeated-read'];

Map<String, dynamic> _proof(String direction) =>
    jsonDecode(File('$_folder/$direction/source-and-body-proof.json')
        .readAsStringSync()) as Map<String, dynamic>;

(pb.RequestEnvelope, pb.ResponseEnvelope) _pair(String direction, String name) {
  final q = pb.RequestEnvelope.fromBuffer(
      File('$_folder/$direction/$name.request.pb').readAsBytesSync());
  final r = pb.ResponseEnvelope.fromBuffer(
      File('$_folder/$direction/$name.response.pb').readAsBytesSync());
  expect(q.protocolVersion, netPilotProtocolVersion);
  expect(r.protocolVersion, q.protocolVersion);
  verifyCapturedFixture(
      'scoped_transfer_direction_stop_current', '$direction/$name', q, r);
  expect(q.schemaFingerprint, capturedFixtureFingerprint);
  expect(r.schemaFingerprint, q.schemaFingerprint);
  expect(q.requestId, 'scoped-direction-stop-$name');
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

// Negotiation and the explicitly derived outer fingerprint are test scaffolding. Production execution receives
// each pinned historical body in a derived envelope, never an extracted ExecuteResponse.
// The optional corruption callback is solely an explicit negative control.
class _CapturedHost {
  _CapturedHost(this.direction, this.names, {this.corrupt})
      : now = _pair(direction, names.first).$2.completedUnixMs.toInt() - 1;
  final String direction;
  final List<String> names;
  final void Function(pb.ResponseEnvelope response)? corrupt;
  int index = 0, negotiations = 0, now;
  final commands = <pb.RequestEnvelope>[];
  late final client = NetPilotControlV1Client(
      nowMs: () => now,
      requestId: () => negotiations == 0
          ? 'scoped-stop-consumer-negotiation'
          : _pair(direction, names[index]).$1.requestId,
      hostBinding: ControlV1HostBinding(
          platform: common.Platform.PLATFORM_ANDROID,
          inlineProfileSourceName: 'actual-scoped-stop-consumer',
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
    final name = names[index];
    final (recorded, _) = _pair(direction, name);
    // Current stub envelope; the pinned captured ExecuteBody is unchanged.
    final response = loadCapturedFixture(
            'scoped_transfer_direction_stop_current', '$direction/$name')
        .currentTransport()
        .$2;
    expect(sent.protocolVersion, recorded.protocolVersion);
    expect(sent.schemaFingerprint, netPilotSchemaFingerprint);
    expect(sent.requestId, recorded.requestId);
    expect(sent.execute, recorded.execute);
    expect(sent.hasMutationRef(), false);
    expect(sent.hasTraceContext(), recorded.hasTraceContext());
    commands.add(sent.deepCopy()..freeze());
    now = response.completedUnixMs.toInt();
    index++;
    if (corrupt != null) {
      corrupt!(response);
      return response.writeToBuffer();
    }
    return response.writeToBuffer();
  }

  Future<EnhancementTargetCachePage> read() {
    final (q, r) = _pair(direction, names[index]);
    // These separate first reads happened at their own actual capture times.
    // Replaying the capture does not make an earlier client clock current.
    now = r.completedUnixMs.toInt() - 1;
    final request = q.execute.readRuntimeEnhancementTargetCache;
    expect(request.whichSelector(),
        pb.ReadRuntimeEnhancementTargetCacheRequest_Selector.first);
    return client.enhancementTargetCache.read(request.first.profileId,
        target: enhancementCacheTargetView(request.first.target),
        limit: request.first.pageSize);
  }
}

Future<(EnhancementTargetCachePage, ScopedTargetTransferRecordView)> _read(
    String direction, String name,
    {void Function(pb.ResponseEnvelope response)? corrupt}) async {
  final host = _CapturedHost(direction, [name], corrupt: corrupt);
  final page = await host.read();
  expect(host.index, 1);
  expect(host.negotiations, 1);
  expect(page.facts.entries, hasLength(1));
  return (page, ScopedTargetTransferRecordView(page.facts.entries.single));
}

void _unknownSource(pb.ResponseEnvelope response) {
  // Explicit absence control; never replace an unknown value with false/zero.
  final entry =
      response.execute.readRuntimeEnhancementTargetCache.entries.single;
  entry.transfer.current.clearSourceCurrent();
  for (final prior in entry.setupPriors) {
    prior.clearSourceCurrent();
    if (prior.state == 'waiting_prior_current') {
      prior.state = 'observed_only';
      prior.clearEligibleForRank();
    }
  }
  for (final prior in entry.responseStartPriors) {
    prior.clearSourceCurrent();
    if (prior.state == 'waiting_prior_current') {
      prior.state = 'observed_only';
      prior.clearEligibleForRank();
    }
  }
}

void main() {
  setUpAll(loadProductTestFonts);
  test('eight actual whole STOP pairs and HTTP bodies retain imported hashes',
      () {
    final proof =
        jsonDecode(File('$_folder/provenance.json').readAsStringSync())
            as Map<String, dynamic>;
    expect(proof['schema'], capturedFixtureFingerprint);
    expect(proof['pairs'], 8);
    expect(proof['pair_count'], 8);
    expect(proof['payloads_unmodified'], true);
    final files = (proof['files'] as List).cast<Map<String, dynamic>>();
    expect(files.map((f) => f['name']).toSet(), hasLength(files.length));
    for (final file in files) {
      final bytes = File('$_folder/${file['name']}').readAsBytesSync();
      expect(bytes.length, file['bytes']);
      expect(sha256.convert(bytes).toString(), file['sha256']);
    }
    for (final direction in _directions) {
      for (final name in _names) {
        _pair(direction, name);
        for (final side in ['request', 'response']) {
          expect(files.where((f) => f['name'] == '$direction/$name.$side.pb'),
              hasLength(1));
        }
      }
      final actual = _proof(direction);
      expect(actual['direction'], direction);
      expect(actual['schema_fingerprint'], capturedFixtureFingerprint);
      final server =
          (actual['server_receipts'] as List).cast<Map<String, dynamic>>();
      final client =
          (actual['client_receipts'] as List).cast<Map<String, dynamic>>();
      expect(server, hasLength(9));
      expect(client, hasLength(9));
      expect(client.map((r) => r['ID']).toSet(), {
        'denied-original',
        'held-original',
        'baseline-1',
        'baseline-2',
        'baseline-3',
        'candidate-stop',
        'after-stop-1',
        'after-stop-2',
        'unrelated-proxy-only',
      });
      expect(server.map((r) => r['ID']).toSet(), hasLength(9));
      final baseline = direction == 'proxy_to_direct' ? 'Review' : 'DIRECT';
      for (final receipt in client) {
        expect(server.singleWhere((r) => r['ID'] == receipt['ID']), receipt);
        final body =
            File('$_folder/$direction/${receipt['ID']}.actual-client-body')
                .readAsBytesSync();
        expect(body.length, 294912);
        expect(body.length, receipt['Bytes']);
        expect(sha256.convert(body).toString(), receipt['SHA256']);
        expect(
            receipt['Path'],
            receipt['ID'] == 'candidate-stop'
                ? direction == 'proxy_to_direct'
                    ? 'DIRECT'
                    : 'Review'
                : receipt['ID'] == 'unrelated-proxy-only'
                    ? 'Review'
                    : baseline);
      }
    }
  });

  for (final direction in _directions) {
    test(
        'actual $direction STOP keeps original trial, held flow and no renewal',
        () async {
      final host = _CapturedHost(direction, _names);
      final values = <ScopedTargetTransferRecordView>[];
      final pages = <EnhancementTargetCachePage>[];
      for (final name in _names) {
        final page = await host.read();
        final value = ScopedTargetTransferRecordView(page.facts.entries.single);
        final raw =
            _pair(direction, name).$2.execute.readRuntimeEnhancementTargetCache;
        expect(page.facts, raw);
        expect(page.facts.isFrozen, true);
        expect(value.facts.isFrozen, true);
        expect(value.transfer!.historicalOnly, true);
        expect(value.remaining, isNull);
        expect(value.used, isNull);
        expect(value.active, isNull);
        expect(value.budgetRetired, isNull);
        values.add(value);
        pages.add(page);
      }
      final before = values[0],
          stopped = values[1],
          held = values[2],
          repeated = values[3];
      final original =
          _proof(direction)['original_trial'] as Map<String, dynamic>;
      final trial = before.transfer!.trial;
      expect(before.transfer!.state, 'trial_issued');
      expect(trial.identitySha256, original['IdentitySHA256']);
      expect(trial.baselineIdentity, original['BaselineIdentity']);
      expect(trial.candidateIdentity, original['CandidateIdentity']);
      expect(trial.issuedAtUnixMs.toInt(), original['IssuedAtUnixMS']);
      expect(trial.validUntilUnixMs.toInt(), original['ValidUntilUnixMS']);
      expect(trial.maxNewConnections, 3);
      expect(trial.maxConcurrentConnections, 1);
      expect(trial.dialTimeoutMs, 1000);
      final baseline = before.transfer!.paths.single;
      expect(baseline.candidateIdentity, trial.baselineIdentity);
      expect(baseline.direction,
          direction == 'proxy_to_direct' ? 'proxy' : 'direct');
      expect(baseline.sampleCount, 3);
      expect(baseline.trialSampleCount, 0);
      for (final value in [stopped, held, repeated]) {
        final transfer = value.transfer!;
        expect(transfer.state, 'trial_stopped');
        expect(transfer.trial, trial);
        expect(transfer.paths.single, baseline);
        expect(transfer.requestedDestinationRelation, isEmpty);
        expect(transfer.comparisonIdentitySha256, isEmpty);
        expect(transfer.reviewPaths, isEmpty);
        expect(transfer.hasReviewContinuation(), false);
        expect(transfer.withdrawal.reasonCode, 'early_progress_budget');
        expect(transfer.withdrawal.observedAtUnixMs,
            lessThan(trial.validUntilUnixMs));
        expect(value.source, before.source);
        expect(value.sourceCurrent, true);
        expect(value.permissionCurrent, true);
        expect(value.receiptCurrent, true);
        expect(value.budget, isNull);
      }
      // The direct held open has a target_tcp_connected private scalar, which
      // is not a public adoption stage. Correlate its eventual public close
      // with the producer's inert trace instead of inventing an opening row.
      final originalHeld =
          (_proof(direction)['actual_private_outcome_traces'] as List)
              .cast<Map<String, dynamic>>()
              .first;
      expect(originalHeld['candidate_identity'], trial.baselineIdentity);
      expect(originalHeld['kind'],
          isIn(['adapter_return', 'target_tcp_connected']));
      final completedHeld = held.transfer!.adoptions
          .singleWhere((a) => a.attemptId == originalHeld['attempt_id']);
      expect(completedHeld.stage, 'transport_closed');
      expect(completedHeld.candidateIdentity, trial.baselineIdentity);
      expect(completedHeld.adapterChain, originalHeld['adapter_chain']);
      expect(completedHeld.downloadBytes, greaterThan(Int64(294912)));
      final stopActor = stopped.transfer!.adoptions.singleWhere(
          (a) => a.selection.actualAttemptLane == 'trial_candidate');
      expect(stopActor.stage, 'transport_progress');
      expect(stopActor.downloadBytes, lessThan(Int64(64 * 1024)));
      final completedCandidate = held.transfer!.adoptions
          .singleWhere((a) => a.attemptId == stopActor.attemptId);
      expect(completedCandidate.stage, 'transport_closed');
      expect(completedCandidate.candidateIdentity, trial.candidateIdentity);
      expect(completedCandidate.adapterChain, stopActor.adapterChain);
      final later = held.transfer!.adoptions
          .where((a) => a.selection.rankBasis == 'transfer_trial_ended');
      expect(later, hasLength(2));
      expect(
          later.every((a) =>
              a.candidateIdentity == trial.baselineIdentity &&
              a.selection.actualAttemptLane == 'rank_selected'),
          true);
      expect(repeated.transfer!.adoptions, held.transfer!.adoptions);
      expect(pages[3].facts.cacheRevision, pages[2].facts.cacheRevision);
      expect(pages[3].facts.snapshotId, isNot(pages[2].facts.snapshotId));
      expect(host.index, 4);
      expect(host.negotiations, 1);
      expect(host.commands, hasLength(4));
    });

    for (final bad in ['missing_trial', 'missing_baseline', 'has_review']) {
      test('current whole $direction STOP rejects inconsistent $bad', () async {
        await expectLater(
            _read(direction, 'stopped', corrupt: (response) {
              final value = response.execute.readRuntimeEnhancementTargetCache
                  .entries.single.transfer;
              switch (bad) {
                case 'missing_trial':
                  value.clearTrial();
                case 'missing_baseline':
                  value.paths.single.sampleCount = 2;
                case 'has_review':
                  value.reviewPaths.add(value.paths.single.deepCopy());
              }
            }),
            throwsA(isA<NetPilotControlV1Exception>()));
      });
    }

    test(
        'explicit $direction source absence remains unknown through whole decoder',
        () async {
      final (_, value) =
          await _read(direction, 'stopped', corrupt: _unknownSource);
      expect(value.sourceCurrent, isNull);
      expect(value.current!.hasSourceCurrent(), false);
      expect(value.permissionCurrent, true);
      expect(value.receiptCurrent, true);
      expect(value.remaining, isNull);
      expect(value.used, isNull);
      expect(value.active, isNull);
      expect(value.budgetRetired, isNull);
      expect(value.transfer!.state, 'trial_stopped');
    });

    for (final language in AppLanguage.values) {
      testWidgets(
          'actual $direction STOP ${language.name} preserves stopped window and held flows',
          (tester) async {
        final (page, value) = await _read(direction, 'stopped');
        tester.view.physicalSize = const Size(360, 900);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                theme: NetPilotTheme.data(),
                home: Scaffold(
                    body: SingleChildScrollView(
                        child: ScopedTargetResultPanel(
                            record: value,
                            readUnixMs: page.readUnixMs,
                            nowUnixMs: page.readUnixMs))))));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        expect(
            find.text(language == AppLanguage.zh
                ? '这轮试用已停止'
                : 'This trial was stopped'),
            findsOneWidget);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '正在进行的连接不受影响'
                : 'Existing connections stay open'),
            findsOneWidget);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '有限试用未取得足够进展'
                : 'finite trial made insufficient progress'),
            findsOneWidget);
        final remaining =
            find.byKey(ValueKey('scoped-remaining:${value.facts.id}'));
        // A historical unknown may be stated, or the stopped allowance row
        // may be omitted. Original issuance must never become usable credits.
        expect(
            tester.widgetList<Text>(remaining).map((text) => text.data),
            everyElement(language == AppLanguage.zh
                ? '最近读取的剩余额度: 未确认'
                : 'Remaining allowance at last read: Unconfirmed'));
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '网站或下载成功证明'
                : 'website access or download success'),
            findsOneWidget);
        expect(
            find.text(language == AppLanguage.zh
                ? '已有合格的可比传输片段'
                : 'Qualified transfer segments can be compared'),
            findsNothing);
        expect(
            find.text(
                language == AppLanguage.zh ? '下载成功' : 'Download succeeded'),
            findsNothing);
        expect(find.byType(ElevatedButton), findsNothing);
        final (unknownPage, unknown) =
            await _read(direction, 'stopped', corrupt: _unknownSource);
        await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                theme: NetPilotTheme.data(),
                home: Scaffold(
                    body: SingleChildScrollView(
                        child: ScopedTargetResultPanel(
                            record: unknown,
                            readUnixMs: unknownPage.readUnixMs,
                            nowUnixMs: unknownPage.readUnixMs))))));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        expect(
            find.text(language == AppLanguage.zh
                ? '最近读取时的来源: 未确认'
                : 'Source at last read: Unconfirmed'),
            findsOneWidget);
        expect(unknown.remaining, isNull);
        expect(unknown.active, isNull);
      });
    }
  }
}
