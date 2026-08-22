import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/scoped_target_transfer_models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';

import 'support/control_v1_test_support.dart';
import 'support/captured_fixture_replay.dart';

// Whole, unedited exchanges from the actual independent Rule/Group and
// no-grant ordinary Native producer. The retained TUN/closed origins are host
// fixtures; these captured facts do not prove Android, a causal performance
// gain, two-direction stops, repeated resources, or live execution authority.
const _folder =
    'android/app/src/test/resources/scoped_transfer_page_final_current';
const _names = [
  'page-first',
  'page-next',
  'clear',
  'page-next-after-clear',
  'empty-after-clear',
  'ordinary-dial',
];

Map<String, dynamic> _proof([String name = 'provenance']) =>
    jsonDecode(File('$_folder/$name.json').readAsStringSync())
        as Map<String, dynamic>;

(pb.RequestEnvelope, pb.ResponseEnvelope) _pair(String name) {
  final q = pb.RequestEnvelope.fromBuffer(
      File('$_folder/$name.request.pb').readAsBytesSync());
  final r = pb.ResponseEnvelope.fromBuffer(
      File('$_folder/$name.response.pb').readAsBytesSync());
  expect(q.protocolVersion, netPilotProtocolVersion);
  expect(r.protocolVersion, netPilotProtocolVersion);
  verifyCapturedFixture('scoped_transfer_page_final_current', name, q, r);
  expect(q.schemaFingerprint, capturedFixtureFingerprint);
  expect(r.schemaFingerprint, q.schemaFingerprint);
  expect(r.requestId, q.requestId);
  expect(q.requestId, 'actual-scope-page-$name');
  expect(q.hasExecute(), true);
  expect(r.hasExecute(), true);
  expect(r.hasError(), false);
  expect(q.hasMutationRef(), name == 'clear');
  expect(r.completedUnixMs, greaterThan(Int64.ZERO));
  expect(r.completedUnixMs, lessThan(q.deadlineUnixMs));
  return (q, r);
}

// Negotiation and the explicitly derived outer fingerprint are test scaffolding. Every execution returns the
// pinned original ExecuteBody through the production envelope decoder.
class _CapturedHost {
  _CapturedHost(this.names, {this.corrupt})
      : now = _pair(names.first).$2.completedUnixMs.toInt() - 1;
  final List<String> names;
  final void Function(String name, pb.ResponseEnvelope response)? corrupt;
  int index = 0, negotiations = 0, now;
  bool persisted = false;
  final commands = <pb.RequestEnvelope>[];
  late final client = NetPilotControlV1Client(
      nowMs: () => now,
      requestId: () => negotiations == 0
          ? 'scoped-page-consumer-negotiation'
          : _pair(names[index]).$1.requestId,
      hostBinding: ControlV1HostBinding(
          platform: common.Platform.PLATFORM_ANDROID,
          inlineProfileSourceName: 'actual-scoped-page-consumer',
          negotiationTimeout: const Duration(seconds: 5),
          requiredOperations: const [
            common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            common.Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE,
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
                          common.Operation
                              .OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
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
    final (recorded, _) = _pair(name);
    // Current stub envelope; the pinned captured ExecuteBody is unchanged.
    final response =
        loadCapturedFixture('scoped_transfer_page_final_current', name)
            .currentTransport()
            .$2;
    expect(sent.protocolVersion, recorded.protocolVersion);
    expect(sent.schemaFingerprint, netPilotSchemaFingerprint);
    expect(sent.requestId, recorded.requestId);
    expect(sent.execute, recorded.execute);
    expect(sent.hasMutationRef(), recorded.hasMutationRef());
    if (recorded.hasMutationRef()) {
      expect(persisted, true);
      expect(sent.mutationRef, recorded.mutationRef);
    }
    expect(sent.hasTraceContext(), recorded.hasTraceContext());
    commands.add(sent.deepCopy()..freeze());
    now = response.completedUnixMs.toInt();
    index++;
    if (corrupt != null) {
      corrupt!(name, response);
      return response.writeToBuffer();
    }
    return response.writeToBuffer();
  }

  Future<EnhancementTargetCachePage> first() {
    final q = _pair(names[index]).$1.execute.readRuntimeEnhancementTargetCache;
    expect(q.whichSelector(),
        pb.ReadRuntimeEnhancementTargetCacheRequest_Selector.first);
    return client.enhancementTargetCache.read(q.first.profileId,
        target: enhancementCacheTargetView(q.first.target),
        limit: q.first.pageSize);
  }

  Future<TargetEvidencePageView> ordinary() {
    final q =
        _pair(names[index]).$1.execute.readRuntimeTargetEvidence.firstPage;
    return client.targetEvidenceClient!.targetDetails(
        q.profileId, enhancementCacheTargetView(q.target),
        pageSize: q.pageSize);
  }
}

void main() {
  test('six whole actual exchanges retain producer byte hashes and correlation',
      () {
    final proof = _proof(), original = _proof('original-producer-provenance');
    expect(proof['schema'], capturedFixtureFingerprint);
    expect(original['schema'], capturedFixtureFingerprint);
    expect(proof['pairs'], _names.length);
    expect(proof['pair_count'], _names.length);
    expect(proof['payloads_unmodified'], true);
    for (final key in [
      'original_trial',
      'retired_rule_record_id',
      'current_at_page_group_record_id',
      'scope_profile_id',
      'ordinary_profile_id',
      'actual_body_sha256',
    ]) {
      expect(proof[key], original[key]);
    }
    expect(proof['actual_slow_connections'], 4);
    expect(proof['actual_slow_requests'], 4);
    expect(proof['actual_fast_connections'], 0);
    expect(proof['actual_fast_requests'], 0);
    final files = (proof['files'] as List).cast<Map<String, dynamic>>();
    final producer = {
      for (final f in (original['files'] as List).cast<Map<String, dynamic>>())
        f['name']: f,
    };
    expect(files, hasLength(_names.length * 2));
    expect(files.map((f) => f['name']).toSet(), producer.keys.toSet());
    for (final name in _names) {
      _pair(name);
      for (final side in ['request', 'response']) {
        final filename = '$name.$side.pb';
        final entry = files.singleWhere((f) => f['name'] == filename);
        final bytes = File('$_folder/$filename').readAsBytesSync();
        expect(entry, producer[filename]);
        expect(bytes.length, entry['bytes']);
        expect(sha256.convert(bytes).toString(), entry['sha256']);
      }
    }
  });

  test(
      'actual scope-unit pages freeze independent Rule Group and clear history',
      () async {
    final host = _CapturedHost(_names.sublist(0, 5));
    final cache = host.client.enhancementTargetCache;
    final first = await host.first();
    expect(first.facts.entries, hasLength(1));
    expect(first.offset, 0);
    expect(first.facts.nextOffset, 1);
    expect(first.facts.totalEntries, 2);
    expect(first.complete, false);
    expect(first.facts.nextPageToken, isNotEmpty);
    expect(first.limit, 1);
    expect(first.facts.isFrozen, true);
    final next = await cache.next(first);
    expect(next.facts.entries, hasLength(1));
    expect(next.offset, 1);
    expect(next.facts.nextOffset, 2);
    expect(next.complete, true);
    expect(next.facts.nextPageToken, isEmpty);
    expect(next.continues(first), true);
    expect(next.seenEntryIds, hasLength(2));
    final token = host.commands[1].execute.readRuntimeEnhancementTargetCache;
    expect(token.whichSelector(),
        pb.ReadRuntimeEnhancementTargetCacheRequest_Selector.pageToken);
    expect(token.hasFirst(), false);
    expect(token.pageToken, first.facts.nextPageToken);
    for (final page in [first, next]) {
      expect(page.facts.snapshotId, first.facts.snapshotId);
      expect(page.facts.snapshotUnixMs, first.facts.snapshotUnixMs);
      expect(page.facts.sourceStateVersion, first.facts.sourceStateVersion);
      expect(page.facts.cacheRevision, first.facts.cacheRevision);
      expect(page.facts.readRevision, first.facts.readRevision);
      expect(page.facts.selectedTarget, first.facts.selectedTarget);
      expect(page.facts.totalEntries, 2);
    }
    final proof = _proof();
    expect(first.facts.profileId, proof['scope_profile_id']);
    final rows = [...first.facts.entries, ...next.facts.entries];
    expect(rows.map((r) => r.id).toSet(), hasLength(2));
    expect(rows.map((r) => r.recordId).toSet(), {
      proof['retired_rule_record_id'],
      proof['current_at_page_group_record_id'],
    });
    expect(rows.map((r) => r.source.recordSha256).toSet(), hasLength(2));
    expect(rows.map((r) => r.source.scopeSha256).toSet(), hasLength(2));
    final rule = ScopedTargetTransferRecordView(
        rows.singleWhere((r) => r.recordId == proof['retired_rule_record_id']));
    final group = ScopedTargetTransferRecordView(rows.singleWhere(
        (r) => r.recordId == proof['current_at_page_group_record_id']));
    for (final record in [rule, group]) {
      expect(record.facts.target, first.facts.selectedTarget);
      expect(record.facts.isFrozen, true);
      expect(record.transfer!.historicalOnly, true);
      final path = record.transfer!.paths.single;
      expect(path.identityKind, 'scoped_branch');
      expect(path.candidateIdentity, isNotEmpty);
      expect(path.direction, 'proxy');
      expect(path.consistentIdentity, true);
      expect(path.trialSampleCount, 0);
      expect(path.minSampleDurationMs, greaterThanOrEqualTo(Int64(6000)));
      expect(path.maxSampleDurationMs,
          greaterThanOrEqualTo(path.minSampleDurationMs));
      expect(path.lowerBytesPerSecond, greaterThan(Int64.ZERO));
      expect(path.upperBytesPerSecond,
          greaterThanOrEqualTo(path.lowerBytesPerSecond));
      expect(path.adapterChain, ['local-proxy', 'Inner', 'Review']);
      expect(path.requestedAddress, '198.51.100.10');
      expect(record.source.publication.nativeEpoch, greaterThan(Int64.ZERO));
      expect(record.current!.observedAtUnixMs, first.facts.snapshotUnixMs);
      expect(record.current!.hasTrial(), false);
      expect(record.remaining, isNull);
      expect(record.used, isNull);
      expect(record.active, isNull);
      expect(record.budgetRetired, isNull);
    }
    expect(rule.transfer!.paths.single.sampleCount, 3);
    expect(group.transfer!.paths.single.sampleCount, 1);
    expect(rule.permissionCurrent, false);
    expect(group.permissionCurrent, true);
    expect(group.sourceCurrent, isNull);
    expect(group.current!.hasSourceCurrent(), false);
    expect(group.current!.hasReceiptCustodyCurrent(), false);
    expect(group.receiptCurrent, isNull);
    expect(group.transfer!.hasTrial(), false);
    final trial = rule.transfer!.trial;
    final original = proof['original_trial'] as Map<String, dynamic>;
    expect(trial.identitySha256, original['IdentitySHA256']);
    expect(trial.baselineIdentity, original['BaselineIdentity']);
    expect(trial.candidateIdentity, original['CandidateIdentity']);
    expect(trial.issuedAtUnixMs.toInt(), original['IssuedAtUnixMS']);
    expect(trial.validUntilUnixMs.toInt(), original['ValidUntilUnixMS']);
    expect(trial.maxNewConnections, 3);
    expect(trial.maxConcurrentConnections, 1);
    expect(trial.dialTimeoutMs, 1000);
    expect(trial.identitySha256, isNot(trial.decisionTrialIdentitySha256));
    final (clearRequest, clearResponse) = _pair('clear');
    expect(clearRequest.execute.clearRuntimeEnhancementTargetCache.profileId,
        first.facts.profileId);
    expect(
        clearRequest
            .execute.clearRuntimeEnhancementTargetCache.expectedCacheRevision,
        first.facts.cacheRevision);
    final prepared = PreparedEnhancementTargetCacheMutation(
        clearRequest.execute, NetPilotMutationHandle(clearRequest.mutationRef));
    final clear = await cache.sendPrepared(prepared,
        persistBeforeSend: () async => host.persisted = true);
    expect(clear, clearResponse.execute.clearRuntimeEnhancementTargetCache);
    expect(clear.mutation.state, common.MutationState.MUTATION_STATE_COMMITTED);
    expect(clear.result.affectedTargets, 1);
    final repeated = await cache.next(first);
    expect(repeated.facts, next.facts);
    final retained = [...first.facts.entries, ...repeated.facts.entries];
    expect(
        retained
            .singleWhere((r) => r.recordId == proof['retired_rule_record_id'])
            .transfer
            .trial,
        trial);
    expect(
        retained.singleWhere(
            (r) => r.recordId == proof['current_at_page_group_record_id']),
        group.facts);
    expect(host.commands[3].execute, host.commands[1].execute);
    final empty = await host.first();
    expect(empty.facts.entries, isEmpty);
    expect(empty.facts.totalEntries, 0);
    expect(empty.offset, 0);
    expect(empty.facts.nextOffset, 0);
    expect(empty.complete, true);
    expect(empty.facts.nextPageToken, isEmpty);
    expect(empty.facts.snapshotId, isNot(first.facts.snapshotId));
    expect(empty.facts.cacheRevision, isNot(first.facts.cacheRevision));
    expect(empty.facts.readRevision, isNot(first.facts.readRevision));
    expect(empty.facts.sourceStateVersion.lineage,
        first.facts.sourceStateVersion.lineage);
    expect(empty.facts.sourceStateVersion.generation,
        greaterThan(first.facts.sourceStateVersion.generation));
    expect(first.facts.entries.single, rows.first);
    expect(host.index, 5);
  });

  test(
      'actual independent ordinary source decodes two raw-only TCP observations',
      () async {
    final host = _CapturedHost(['ordinary-dial']);
    final page = await host.ordinary();
    final raw = _pair('ordinary-dial').$2.execute.readRuntimeTargetEvidence;
    expect(page.profileId, _proof()['ordinary_profile_id']);
    expect(page.profileId, isNot(_proof()['scope_profile_id']));
    expect(page.items, hasLength(2));
    expect(page.totalRetainedItems, 2);
    expect(page.offset, 0);
    expect(page.complete, true);
    expect(page.nextPageToken, isEmpty);
    expect(page.observationOnly, true);
    expect(page.scope, isNull);
    expect(page.scopeStatus, 'native_observation');
    expect(page.currentNetworkVerified, false);
    expect(page.selectedTarget!.value, 'ordinary.example');
    expect(page.items.map((r) => r.ordinaryEvent!.stage).toSet(),
        {'completed', 'settled'});
    expect(page.items.map((r) => r.ordinaryEvent!.attemptId).toSet(),
        hasLength(1));
    for (var i = 0; i < page.items.length; i++) {
      final item = page.items[i], sourceItem = raw.items[i];
      final event = item.ordinaryEvent!, native = sourceItem.detail.rawEvent;
      expect(item.observationOnly, true);
      expect(item.target.observationOnly, true);
      expect(item.target.target, page.selectedTarget);
      expect(item.target.epoch, 0);
      expect(item.target.recentResult, isNull);
      expect(item.observationSourceSha256, sourceItem.observationSourceSha256);
      expect(item.detail, isNull);
      expect(item.transfer, isNull);
      expect(sourceItem.hasTransfer(), false);
      expect(sourceItem.target.hasRecentResult(), false);
      expect(sourceItem.detail.hasObservation(), false);
      expect(sourceItem.detail.hasSummary(), false);
      expect(sourceItem.detail.hasPath(), false);
      expect(sourceItem.detail.level, isEmpty);
      expect(event.scopeEpoch, 0);
      expect(event.targetEpoch, 0);
      expect(event.planGeneration, 0);
      expect(event.planId, isEmpty);
      expect(event.scopeIdentitySha256, isEmpty);
      expect(native.routeSelectionKind, isEmpty);
      expect(native.transferTrialIdentitySha256, isEmpty);
      expect(native.temporaryRecordId, isEmpty);
      expect(native.persistentRecordId, isEmpty);
      expect(event.originalAdapter, 'DIRECT');
      expect(event.actualAdapter, 'DIRECT');
      expect(event.chain, ['DIRECT']);
      expect(event.destinationIp, '127.0.0.1');
      expect(event.hostnameSource, 'explicit');
      expect(event.hostnameConfidence, 'observed');
      expect(event.startedUnixNs, native.startedUnixNs.toStringUnsigned());
      expect(event.observedUnixNs, native.observedUnixNs.toStringUnsigned());
      expect(BigInt.parse(event.startedUnixNs), greaterThan(BigInt.one << 53));
      final source = native.ordinaryObservation.source;
      expect(event.ordinaryObservation!.sourceSha256, source.identitySha256);
      expect(event.ordinaryObservation!.profileId, page.profileId);
      expect(event.ordinaryObservation!.matchedDatagram, false);
      expect(event.ordinaryObservation!.uid, isNull);
      expect(source.publication.nativeEpoch, native.nativeEpoch);
      expect(source.publication.ruleRevision, native.ruleRevision);
      expect(source.publication.proxyRevision, native.proxyRevision);
      expect(source.publication.nativeEpoch, greaterThan(Int64.ZERO));
    }
    final completed = page.items
        .singleWhere((r) => r.ordinaryEvent!.stage == 'completed')
        .ordinaryEvent!;
    expect(completed.dialOutcome, 'returned_connection');
    expect(host.index, 1);
  });

  for (final bad in ['publication', 'scope_hash']) {
    test('actual scoped source missing $bad fails production decoder',
        () async {
      final host = _CapturedHost(['page-first'], corrupt: (_, response) {
        final source = response
            .execute.readRuntimeEnhancementTargetCache.entries.single.source;
        if (bad == 'publication') {
          source.clearPublication();
        } else {
          source.scopeSha256 = source.recordSha256.substring(0, 15);
        }
      });
      await expectLater(
          host.first(), throwsA(isA<NetPilotControlV1Exception>()));
      expect(host.index, 1);
    });
  }
  for (final bad in ['snapshot', 'source_version', 'offset', 'read_revision']) {
    test('actual continuation $bad mismatch fails frozen page validation',
        () async {
      final host =
          _CapturedHost(['page-first', 'page-next'], corrupt: (name, response) {
        if (name != 'page-next') return;
        final page = response.execute.readRuntimeEnhancementTargetCache;
        switch (bad) {
          case 'snapshot':
            page.snapshotId = 'recps1_${'A' * 32}';
          case 'source_version':
            page.sourceStateVersion.generation += Int64.ONE;
          case 'offset':
            page.offset = 0;
          case 'read_revision':
            page.readRevision = 'sha256:${'b' * 64}';
        }
      });
      final first = await host.first();
      await expectLater(host.client.enhancementTargetCache.next(first),
          throwsA(isA<NetPilotControlV1Exception>()));
      expect(host.index, 2);
    });
  }
  test('actual whole response with foreign request ID fails strict correlation',
      () async {
    final host = _CapturedHost(['page-first'],
        corrupt: (_, response) => response.requestId = 'foreign-read');
    await expectLater(
        host.first(),
        throwsA(isA<NetPilotControlV1Exception>().having(
            (e) => e.message,
            'whole envelope rejection',
            'host response envelope failed strict correlation validation')));
  });
  for (final bad in ['legacy_epoch', 'legacy_level', 'scope_selection']) {
    test('actual ordinary $bad cannot borrow legacy or scoped authority',
        () async {
      final host = _CapturedHost(['ordinary-dial'], corrupt: (_, response) {
        final row = response.execute.readRuntimeTargetEvidence.items.first;
        switch (bad) {
          case 'legacy_epoch':
            row.target.epoch = Int64.ONE;
          case 'legacy_level':
            row.detail.level = 'dial';
          case 'scope_selection':
            row.detail.rawEvent.routeSelectionKind = 'rank_selected';
        }
      });
      await expectLater(
          host.ordinary(), throwsA(isA<NetPilotControlV1Exception>()));
      expect(host.index, 1);
    });
  }
}
