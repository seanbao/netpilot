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
import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/scoped_target_transfer_models.dart';

import 'support/control_v1_test_support.dart';
import 'support/captured_fixture_replay.dart';
import 'support/product_test_fonts.dart';

// Whole unedited exchanges from the frozen Native nineteen-resource TLS
// producer. This is consumer evidence for that archived binary/source, not a
// rerun against final Geo source, Android/JNI, broad performance or full Goal.
// Public scalars never reconstruct private source/Flow/trial custody.
const _folder =
    'android/app/src/test/resources/scoped_transfer_repeated_review_current';
const _directions = ['proxy_to_direct', 'direct_to_proxy'];
const _reads = [
  'trial-issued',
  'trial-complete-0',
  'trial-complete-1',
  'trial-complete-2',
  'initial',
  'first-review-1',
  'first-review-2',
  'first-review-3',
  'seeded',
  'second-review-1',
  'second-review-2',
  'second-review-3',
  'adopted',
  'held-complete',
];
const _grants = [
  'public-independent-rule-preview',
  'public-independent-rule-confirm'
];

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
      'scoped_transfer_repeated_review_current', '$direction/$name', q, r);
  expect(q.schemaFingerprint, capturedFixtureFingerprint);
  expect(r.schemaFingerprint, q.schemaFingerprint);
  expect(q.requestId, 'scoped-repeated-$name');
  expect(r.requestId, q.requestId);
  expect(q.hasExecute(), true);
  expect(r.hasExecute(), true);
  expect(r.hasError(), false);
  expect(q.hasMutationRef(), name == _grants[1]);
  expect(r.completedUnixMs, greaterThan(Int64.ZERO));
  expect(r.completedUnixMs, lessThan(q.deadlineUnixMs));
  if (_reads.contains(name)) {
    expect(q.execute.hasReadRuntimeEnhancementTargetCache(), true);
    expect(r.execute.hasReadRuntimeEnhancementTargetCache(), true);
  }
  return (q, r);
}

// Negotiation and the explicitly derived outer fingerprint are test scaffolding. All reads and the public grant
// receipt retain captured bodies in explicitly derived transport envelopes.
class _CapturedHost {
  _CapturedHost(this.direction, this.names, {this.corrupt})
      : now = _pair(direction, names.first).$2.completedUnixMs.toInt() - 1;
  final String direction;
  final List<String> names;
  final void Function(pb.ResponseEnvelope response)? corrupt;
  int index = 0, negotiations = 0, now;
  bool persisted = false;
  final commands = <pb.RequestEnvelope>[];
  late final client = NetPilotControlV1Client(
      nowMs: () => now,
      requestId: () => negotiations == 0
          ? 'scoped-repeated-consumer-negotiation'
          : _pair(direction, names[index]).$1.requestId,
      hostBinding: ControlV1HostBinding(
          platform: common.Platform.PLATFORM_ANDROID,
          inlineProfileSourceName: 'actual-scoped-repeated-consumer',
          negotiationTimeout: const Duration(seconds: 5),
          requiredOperations: const [
            common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            common.Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
            common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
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
                      mutationRefRequired: op ==
                          common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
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
            'scoped_transfer_repeated_review_current', '$direction/$name')
        .currentTransport()
        .$2;
    expect(sent.protocolVersion, recorded.protocolVersion);
    expect(sent.schemaFingerprint, netPilotSchemaFingerprint);
    expect(sent.requestId, recorded.requestId);
    expect(sent.execute, recorded.execute);
    expect(sent.hasMutationRef(), recorded.hasMutationRef());
    expect(sent.hasTraceContext(), recorded.hasTraceContext());
    if (recorded.hasMutationRef()) {
      expect(persisted, true);
      expect(sent.mutationRef, recorded.mutationRef);
    }
    commands.add(sent.deepCopy()..freeze());
    now = response.completedUnixMs.toInt();
    index++;
    if (corrupt != null) {
      corrupt!(response);
      return response.writeToBuffer();
    }
    return response.writeToBuffer();
  }

  pb.RequestEnvelope nextRequest() {
    final (q, r) = _pair(direction, names[index]);
    now = r.completedUnixMs.toInt() - 1;
    return q;
  }

  Future<EnhancementTargetCachePage> read() {
    final request = nextRequest().execute.readRuntimeEnhancementTargetCache;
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
  expect(page.facts.entries, hasLength(1));
  return (page, ScopedTargetTransferRecordView(page.facts.entries.single));
}

void _sourceUnknown(pb.ResponseEnvelope response) {
  // Explicit absence control, distinct from the unchanged positive capture.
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

void _firstReviewCorruption(pb.ResponseEnvelope response, String bad) {
  final v = response
      .execute.readRuntimeEnhancementTargetCache.entries.single.transfer;
  final r = v.reviewPaths.single;
  switch (bad) {
    case 'no_review':
      v.reviewPaths.clear();
    case 'trial_review':
      r.trialSampleCount = 3;
    case 'old_review':
      r.firstObservedUnixMs = v.paths.first.firstObservedUnixMs;
    case 'wrong_node':
      r.adapterChain[0] = 'another-node';
    case 'healthy_review':
      r.lowerBytesPerSecond = r.upperBytesPerSecond = Int64(1 << 40);
    case 'false_ready':
      v.state = 'comparison_ready';
      v.requestedDestinationRelation = 'same';
    case 'duplicate_review':
      v.reviewPaths.add(r.deepCopy());
  }
}

void _continuationCorruption(pb.ResponseEnvelope response, String bad) {
  final entry =
      response.execute.readRuntimeEnhancementTargetCache.entries.single;
  final v = entry.transfer, c = v.reviewContinuation;
  final g = c.latest.singleWhere((g) => g.source == 'ordinary_review');
  switch (bad) {
    case 'generation':
      c.generation = 0;
    case 'zero_graph_generation':
      entry.paths.first.path.graphGeneration = Int64.ZERO;
    case 'source':
      g.source = 'initial_baseline';
    case 'trial_marker':
      g.path.trialSampleCount = 3;
    case 'wrong_node':
      g.path.adapterChain[0] = 'not-observed';
    case 'duplicate_path':
      c.latest[1] = c.latest[0].deepCopy();
    case 'renewed_until':
      c.validUntilUnixMs += Int64.ONE;
    case 'old_observation':
      g.path.firstObservedUnixMs = c.firstRetiredAtUnixMs;
    case 'empty_comparison':
      c.currentComparisonIdentitySha256 = '';
    case 'forged_relation':
      c.requestedDestinationRelation = 'changed';
    case 'future_withdrawal':
      c.lastWithdrawalAtUnixMs = v.validUntilUnixMs;
    case 'completed_pending':
      c.pending.add(g.path.deepCopy());
  }
}

Future<void> _render(
    WidgetTester tester, String direction, AppLanguage language, double scale,
    {bool unknown = false}) async {
  final (page, value) = await _read(direction, 'adopted',
      corrupt: unknown ? _sourceUnknown : null);
  tester.view.physicalSize = const Size(360, 900);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: Builder(
              builder: (context) => MediaQuery(
                  data: MediaQuery.of(context)
                      .copyWith(textScaler: TextScaler.linear(scale)),
                  child: Scaffold(
                      body: SingleChildScrollView(
                          child: ScopedTargetResultPanel(
                              record: value,
                              readUnixMs: page.readUnixMs,
                              nowUnixMs: page.readUnixMs))))))));
  await tester.pumpAndSettle();
  expect(tester.takeException(), isNull);
}

void main() {
  setUpAll(loadProductTestFonts);
  test('short closed TCP bulk requires plausible volume and does not relax UDP',
      () {
    final v = _pair('proxy_to_direct', 'initial')
        .$2
        .execute
        .readRuntimeEnhancementTargetCache
        .entries
        .single
        .transfer
        .deepCopy();
    final p = v.paths.first;
    p.minSampleDurationMs = Int64(2000);
    p.lowerBytesPerSecond = p.upperBytesPerSecond = Int64(4 << 20);
    validateScopedTransfer(v);
    final udp = pb.RuntimeEnhancementTargetTransferEvidence(
      state: 'collecting',
      historicalOnly: true,
      createdAtUnixMs: v.createdAtUnixMs,
      validUntilUnixMs: v.validUntilUnixMs,
      paths: [
        p.deepCopy()
          ..trialSampleCount = 0
          ..maxSampleDurationMs = Int64(3000)
      ],
    );
    final invalid = throwsA(isA<NetPilotControlV1Exception>());
    expect(() => validateScopedTransfer(udp, protocol: 'udp'), invalid);
    udp.paths.single.minSampleDurationMs = Int64(3000);
    validateScopedTransfer(udp, protocol: 'udp');
    p.minSampleDurationMs = Int64(1999);
    expect(() => validateScopedTransfer(v), invalid);
    p.minSampleDurationMs = Int64(2400);
    p.lowerBytesPerSecond = p.upperBytesPerSecond = Int64(100000);
    expect(() => validateScopedTransfer(v), invalid);
  });

  test('a slower path may recover against its own transfer pair', () {
    final v = _pair('proxy_to_direct', 'first-review-3')
        .$2
        .execute
        .readRuntimeEnhancementTargetCache
        .entries
        .single
        .transfer
        .deepCopy();
    final r = v.reviewPaths.single;
    final before =
        v.paths.singleWhere((p) => p.candidateIdentity == r.candidateIdentity);
    before.lowerBytesPerSecond = Int64(10000);
    before.upperBytesPerSecond = Int64(20000);
    r.lowerBytesPerSecond = Int64(50000000);
    r.upperBytesPerSecond = Int64(60000000);
    validateScopedTransfer(v);
    r.lowerBytesPerSecond = Int64(1000);
    expect(() => validateScopedTransfer(v),
        throwsA(isA<NetPilotControlV1Exception>()));
  });

  test(
      'all frozen nineteen-resource TLS envelopes and full bodies retain exact hashes',
      () {
    final manifest =
        jsonDecode(File('$_folder/provenance.json').readAsStringSync())
            as Map<String, dynamic>;
    expect(manifest['schema'], capturedFixtureFingerprint);
    expect(manifest['pairs'], 32);
    expect(manifest['pair_count'], 32);
    expect(manifest['payloads_unmodified'], true);
    final files = (manifest['files'] as List).cast<Map<String, dynamic>>();
    expect(files, hasLength(96));
    for (final file in files) {
      final bytes = File('$_folder/${file['name']}').readAsBytesSync();
      expect(bytes.length, file['bytes']);
      expect(sha256.convert(bytes).toString(), file['sha256']);
    }
    for (final direction in _directions) {
      for (final name in [..._grants, ..._reads]) {
        _pair(direction, name);
      }
      final proof = _proof(direction);
      expect(proof['schema_fingerprint'], capturedFixtureFingerprint);
      final server = (proof['actual_server_receipts'] as List)
          .cast<Map<String, dynamic>>();
      final client = (proof['actual_client_receipts'] as List)
          .cast<Map<String, dynamic>>();
      expect(server, hasLength(19));
      expect(client, hasLength(19));
      final ids = {
        'held-original',
        'first-adopted',
        'reverse-adopted',
        'second-reverse-adopted',
        'other-before-review',
        'other-after-first',
        'other-after-second',
        for (var n = 0; n < 3; n++) 'baseline-$n',
        for (var n = 0; n < 3; n++) 'trial-$n',
        for (var n = 1; n <= 3; n++) 'first-reversal-$n',
        for (var n = 1; n <= 3; n++) 'second-reversal-$n',
      };
      expect(client.map((r) => r['ID']).toSet(), ids);
      expect(server.map((r) => r['ID']).toSet(), ids);
      for (final c in client) {
        final s = server.singleWhere((r) => r['ID'] == c['ID']);
        for (final key in [
          'ID',
          'Host',
          'Path',
          'Origin',
          'SHA256',
          'Bytes',
          'TLSVersion'
        ]) {
          expect(s[key], c[key]);
        }
        final id = c['ID'] as String;
        final body = File('$_folder/$direction/$id.actual-client-body')
            .readAsBytesSync();
        final served = File('$_folder/$direction/$id.actual-server-body')
            .readAsBytesSync();
        expect(body, served);
        expect(body.length, c['Bytes']);
        expect(sha256.convert(body).toString(), c['SHA256']);
        expect(c['TLSVersion'], greaterThanOrEqualTo(771));
        expect(c['Origin'], '198.51.100.10:443');
        if (id.startsWith('other-')) {
          expect(body.length, 25);
          expect(c['Path'], 'Review');
          expect(c['Host'], 'proxy-only.example');
        } else if (id == 'held-original') {
          expect(body.length, 32);
          expect(c['Path'], proof['original_path']);
          expect(c['ElapsedMS'], greaterThan(200000));
        } else {
          expect(body.length, 1081344);
          final onOriginal = id.startsWith('baseline-') ||
              id.startsWith('second-reversal-') ||
              id == 'reverse-adopted';
          expect(c['Path'],
              proof[onOriginal ? 'original_path' : 'initial_fast_path']);
          expect(c['Host'], 'download.example');
        }
      }
      final captures = (proof['actual_source_captures'] as List)
          .cast<Map<String, dynamic>>();
      expect(captures, hasLength(6));
      expect(captures.map((c) => c['CaptureID']).toSet(), hasLength(6));
      for (final capture in captures) {
        expect(capture['ValidUntilUnixMS'] - capture['IssuedAtUnixMS'], 30000);
        for (final key in [
          'Publication',
          'CatalogCaptureID',
          'CatalogIdentitySHA256',
          'CollectionRevision'
        ]) {
          expect(capture[key], captures.first[key]);
        }
      }
      final policy = proof['actual_default_policy'] as Map<String, dynamic>;
      expect((policy['built_in'] as Map)['id'], 'smart-balanced-v1');
    }
  });

  for (final direction in _directions) {
    test(
        'frozen $direction actual Rule Preview and Confirm pass whole production client',
        () async {
      final host = _CapturedHost(direction, _grants);
      final preview = host.nextRequest().execute.previewEnhancementGrant;
      final review = await host.client.enhancementGrants.preview(preview);
      expect(
          review,
          _pair(direction, _grants[0])
              .$2
              .execute
              .previewEnhancementGrant
              .review);
      expect(review.scope.hasRule(), true);
      expect(review.scope.hasGroup(), false);
      expect(review.scope.rule.value, 'download.example');
      expect(review.permissions.proxyToDirect, direction == 'proxy_to_direct');
      expect(review.permissions.directToProxy, direction == 'direct_to_proxy');
      expect(review.permissions.activeProbe, false);
      expect(review.permissions.hedge, false);
      final q = host.nextRequest();
      final prepared = PreparedEnhancementGrantMutation(
          q.execute, NetPilotMutationHandle(q.mutationRef));
      final result = await host.client.enhancementGrants.send(prepared,
          persistBeforeSend: () async {
        host.persisted = true;
      });
      expect(result,
          _pair(direction, _grants[1]).$2.execute.confirmEnhancementGrant);
      expect(
          result.mutation.state, common.MutationState.MUTATION_STATE_COMMITTED);
      expect(host.index, 2);
      expect(host.negotiations, 1);
    });

    test(
        'frozen $direction initial three real trials and first retirement retain immutable cohorts',
        () async {
      final host = _CapturedHost(direction, _reads.sublist(0, 8));
      final values = <ScopedTargetTransferRecordView>[];
      for (final name in _reads.sublist(0, 8)) {
        final page = await host.read();
        expect(
            page.facts,
            _pair(direction, name)
                .$2
                .execute
                .readRuntimeEnhancementTargetCache);
        expect(page.facts.isFrozen, true);
        values.add(ScopedTargetTransferRecordView(page.facts.entries.single));
      }
      final issued = values[0], initial = values[4], retired = values[7];
      final trial = issued.transfer!.trial;
      final proof = _proof(direction)['original_trial'] as Map<String, dynamic>;
      expect(trial.identitySha256, proof['IdentitySHA256']);
      expect(trial.validUntilUnixMs.toInt(), proof['ValidUntilUnixMS']);
      expect(trial.maxNewConnections, 3);
      expect(trial.maxConcurrentConnections, 1);
      expect(trial.dialTimeoutMs, 1000);
      for (var n = 0; n < 3; n++) {
        final value = values[n + 1], v = value.transfer!;
        final candidate = v.paths
            .singleWhere((p) => p.candidateIdentity == trial.candidateIdentity);
        expect(candidate.sampleCount, n + 1);
        expect(candidate.trialSampleCount, n + 1);
        expect(value.used, n + 1);
        expect(value.remaining, 2 - n);
        expect(value.active, 0);
        expect(v.state, n == 2 ? 'comparison_ready' : 'trial_issued');
      }
      expect(initial.transfer!.paths, hasLength(2));
      expect(initial.transfer!.hasReviewContinuation(), false);
      for (var n = 1; n <= 3; n++) {
        final value = values[4 + n], v = value.transfer!;
        expect(v.paths, initial.transfer!.paths);
        expect(v.trial, trial);
        expect(v.createdAtUnixMs, initial.transfer!.createdAtUnixMs);
        expect(v.validUntilUnixMs, initial.transfer!.validUntilUnixMs);
        expect(v.state, n < 3 ? 'comparison_ready' : 'preference_retired');
      }
      final v = retired.transfer!, review = v.reviewPaths.single;
      expect(review.sampleCount, 3);
      expect(review.trialSampleCount, 0);
      expect(review.candidateIdentity, trial.candidateIdentity);
      expect(review.direction,
          direction == 'proxy_to_direct' ? 'direct' : 'proxy');
      expect(v.withdrawal.reasonCode, 'rate_advantage_lost');
      expect(v.hasReviewContinuation(), false);
      expect(retired.remaining, isNull);
      expect(retired.active, isNull);
      expect(retired.budgetRetired, isNull);
      expect(() => v.reviewPaths.clear(), throwsUnsupportedError);
      expect(host.index, 8);
    });

    test(
        'frozen $direction real seed, partial ordinary reviews, supersession and old held preserve history',
        () async {
      final (_, initial) = await _read(direction, 'initial');
      final host = _CapturedHost(direction, _reads.sublist(8));
      final values = <ScopedTargetTransferRecordView>[];
      for (final (name, generation, pending) in [
        ('seeded', 1, 0),
        ('second-review-1', 1, 1),
        ('second-review-2', 1, 2),
        ('second-review-3', 2, 0),
        ('adopted', 2, 0),
        ('held-complete', 2, 0),
      ]) {
        final page = await host.read();
        final value = ScopedTargetTransferRecordView(page.facts.entries.single),
            v = value.transfer!;
        expect(
            page.facts,
            _pair(direction, name)
                .$2
                .execute
                .readRuntimeEnhancementTargetCache);
        final c = v.reviewContinuation;
        expect(v.state, 'preference_retired');
        expect(v.paths, initial.transfer!.paths);
        expect(v.trial, initial.transfer!.trial);
        expect(v.validUntilUnixMs, initial.transfer!.validUntilUnixMs);
        expect(c.phase, 'comparison_ready');
        expect(c.generation, generation);
        expect(c.latest, hasLength(2));
        expect(
            c.latest.every(
                (g) => g.path.sampleCount == 3 && g.path.trialSampleCount == 0),
            true);
        expect(c.pending.fold<int>(0, (n, p) => n + p.sampleCount), pending);
        expect(c.validUntilUnixMs, v.validUntilUnixMs);
        expect(c.currentComparisonIdentitySha256, isNotEmpty);
        expect(value.remaining, isNull);
        expect(value.used, isNull);
        expect(value.active, isNull);
        expect(value.budgetRetired, isNull);
        expect(() => c.latest.clear(), throwsUnsupportedError);
        if (generation == 1) {
          expect(c.latest.map((g) => g.source).toSet(),
              {'initial_baseline', 'first_review'});
          expect(
              c.latest
                  .singleWhere((g) => g.source == 'initial_baseline')
                  .sealedGeneration,
              0);
        } else {
          expect(c.latest.map((g) => g.source).toSet(),
              {'first_review', 'ordinary_review'});
          expect(c.lastWithdrawalGeneration, 1);
          expect(
              c.lastWithdrawalIdentitySha256,
              values.first.transfer!.reviewContinuation
                  .currentComparisonIdentitySha256);
          expect(c.currentComparisonIdentitySha256,
              isNot(c.lastWithdrawalIdentitySha256));
        }
        values.add(value);
      }
      expect(values.last.transfer!.reviewContinuation,
          values[4].transfer!.reviewContinuation);
      final openHeld = values[4]
          .transfer!
          .adoptions
          .singleWhere((a) => a.stage == 'adapter_return');
      final closedHeld = values.last.transfer!.adoptions
          .singleWhere((a) => a.attemptId == openHeld.attemptId);
      expect(closedHeld.stage, 'transport_closed');
      expect(closedHeld.candidateIdentity, openHeld.candidateIdentity);
      expect(closedHeld.selection, openHeld.selection);
      expect(closedHeld.adapterChain, openHeld.adapterChain);
      expect(closedHeld.uploadBytes, greaterThan(Int64.ZERO));
      expect(closedHeld.downloadBytes, greaterThan(Int64.ZERO));
      // Completing the original held flow adds its true close fact. It must
      // not replace any other actual adoption or the latest sealed cohorts.
      final beforeOther = values[4]
          .transfer!
          .adoptions
          .where((a) => a.attemptId != openHeld.attemptId)
          .toList();
      final afterOther = values.last.transfer!.adoptions
          .where((a) => a.attemptId != openHeld.attemptId)
          .toList();
      expect(afterOther, beforeOther);
      expect(values.first.transfer!.comparisonIdentitySha256,
          isNot(initial.transfer!.comparisonIdentitySha256));
      expect(values[3].transfer!.comparisonIdentitySha256,
          isNot(values.first.transfer!.comparisonIdentitySha256));
      expect(values[4].transfer!.comparisonIdentitySha256,
          values[3].transfer!.comparisonIdentitySha256);
      final actual = values[4].transfer!.adoptions.last;
      expect(actual.selection.actualAttemptLane, 'rank_selected');
      expect(actual.selection.comparisonIdentitySha256,
          values[4].transfer!.comparisonIdentitySha256);
      // The wrapped actor comparison and inner continuation hash are different
      // domains. This consumer preserves both; equality cannot be invented.
      expect(
          actual.selection.comparisonIdentitySha256,
          isNot(values[4]
              .transfer!
              .reviewContinuation
              .currentComparisonIdentitySha256));
      expect(host.index, 6);
    });

    test(
        'frozen $direction uint64 graph retains original unsigned bits above JS precision',
        () async {
      final (page, _) = await _read(direction, 'initial');
      final json = jsonDecode(File('$_folder/$direction/initial.response.json')
          .readAsStringSync()) as Map<String, dynamic>;
      final rawPage = (json['execute']
          as Map)['read_runtime_enhancement_target_cache'] as Map;
      final rawPaths =
          ((rawPage['entries'] as List).single as Map)['paths'] as List;
      for (var n = 0; n < page.facts.entries.single.paths.length; n++) {
        final unsigned = page.facts.entries.single.paths[n].path.graphGeneration
            .toStringUnsigned();
        expect(unsigned,
            ((rawPaths[n] as Map)['path'] as Map)['graph_generation']);
        expect(BigInt.parse(unsigned), greaterThan(BigInt.one << 63));
      }
    });

    for (final bad in [
      'no_review',
      'trial_review',
      'old_review',
      'wrong_node',
      'healthy_review',
      'false_ready',
      'duplicate_review'
    ]) {
      test('current whole $direction rate review rejects $bad', () async {
        await expectLater(
            _read(direction, 'first-review-3',
                corrupt: (r) => _firstReviewCorruption(r, bad)),
            throwsA(isA<NetPilotControlV1Exception>()));
      });
    }
    for (final bad in [
      'generation',
      'zero_graph_generation',
      'source',
      'trial_marker',
      'wrong_node',
      'duplicate_path',
      'renewed_until',
      'old_observation',
      'empty_comparison',
      'forged_relation',
      'future_withdrawal',
      'completed_pending'
    ]) {
      test('current whole $direction continuation rejects $bad', () async {
        await expectLater(
            _read(direction, 'second-review-3',
                corrupt: (r) => _continuationCorruption(r, bad)),
            throwsA(isA<NetPilotControlV1Exception>()));
      });
    }

    for (final language in AppLanguage.values) {
      for (final scale in [1.0, 2.0]) {
        testWidgets(
            'current $direction review ${language.name} scale $scale shows latest and folds history',
            (tester) async {
          await _render(tester, direction, language, scale);
          expect(
              find.text(language == AppLanguage.zh
                  ? '已有新的可比较记录'
                  : 'New transfer records are ready to compare'),
              findsOneWidget);
          expect(
              find.text(language == AppLanguage.zh
                  ? '首次复核记录'
                  : 'First review records'),
              findsNothing);
          expect(
              find.text(language == AppLanguage.zh
                  ? '最近的路径记录'
                  : 'Latest path records'),
              findsNothing);
          expect(
              find.textContaining(language == AppLanguage.zh
                  ? '网站或下载成功证明'
                  : 'website access or download success'),
              findsOneWidget);
          final expansion = find.widgetWithText(
              ExpansionTile,
              language == AppLanguage.zh
                  ? '后续复核历史'
                  : 'Subsequent review history');
          await tester.ensureVisible(expansion);
          await tester.pumpAndSettle();
          await tester.tap(expansion);
          await tester.pumpAndSettle();
          expect(tester.takeException(), isNull);
          expect(
              find.text(language == AppLanguage.zh
                  ? '首次复核记录'
                  : 'First review records'),
              findsOneWidget);
          expect(
              find.text(language == AppLanguage.zh
                  ? '最近的路径记录'
                  : 'Latest path records'),
              findsOneWidget);
          final original = find.widgetWithText(ExpansionTile,
              language == AppLanguage.zh ? '查看传输片段' : 'View transfer segments');
          await tester.ensureVisible(original);
          await tester.pumpAndSettle();
          await tester.tap(original);
          await tester.pumpAndSettle();
          expect(
              find.text(language == AppLanguage.zh
                  ? '最初的比较记录'
                  : 'Original comparison records'),
              findsOneWidget);
          expect(tester.takeException(), isNull);
          await _render(tester, direction, language, scale, unknown: true);
          expect(
              find.text(language == AppLanguage.zh
                  ? '最近读取时的来源: 未确认'
                  : 'Source at last read: Unconfirmed'),
              findsOneWidget);
        });
      }
    }
  }
}
