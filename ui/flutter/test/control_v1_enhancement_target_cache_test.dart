import 'dart:async';
import 'dart:typed_data';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'support/enhancement_cache_fixtures.dart';
import 'support/control_v1_test_support.dart';

class BinaryCacheHost {
  int now = cacheNow;
  final requests = <pb.RequestEnvelope>[];
  pb.ReadRuntimeEnhancementTargetCacheResponse read = cacheRead();
  pb.QueryMutationResponse? query;
  bool dropCommit = false;
  pb.RuntimeEnhancementTargetCacheMutationResponse? committed;
  final operations = [
    common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
    common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
    common.Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
    common.Operation.OPERATION_QUERY_MUTATION,
    common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
    common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
  ];
  NetPilotControlV1Client client() => NetPilotControlV1Client(
      nowMs: () => now,
      hostBinding: ControlV1HostBinding(
          platform: common.Platform.PLATFORM_ANDROID,
          exchange: exchange,
          inlineProfileSourceName: 'test',
          negotiationTimeout: const Duration(seconds: 5),
          requiredOperations: operations,
          optionalOperations: []));
  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    final request = pb.RequestEnvelope.fromBuffer(bytes);
    final response = pb.ResponseEnvelope(
        protocolVersion: 1,
        schemaFingerprint: netPilotSchemaFingerprint,
        requestId: request.requestId,
        completedUnixMs: Int64(now),
        traceContext: request.hasTraceContext() ? request.traceContext : null);
    if (request.hasNegotiate()) {
      response.negotiate = common.NegotiateResponse(
          selectedProtocolVersion: 1,
          schemaFingerprint: netPilotSchemaFingerprint,
          platform: common.Platform.PLATFORM_ANDROID,
          coreVersion: 'test',
          platformVersion: 'test',
          diagnosticSchemaVersion: 11,
          features: ['binary_exchange'],
          limits: common.TransportLimits(
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152,
              maxInFlightRequests: 2,
              defaultDeadlineMs: 5000),
          operations: operations.map((op) => common.OperationCapability(
              operation: op,
              owner: common.OperationOwner.OPERATION_OWNER_CORE,
              enabled: true,
              mutationRefRequired: op.value == 163 || op.value == 164,
              tunnelArtifactHostExecutionCapability: op ==
                          common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT ||
                      op == common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
                  ? testTunnelArtifactHostExecutionCapability()
                  : null,
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152)));
    } else {
      requests.add(request.deepCopy());
      final command = request.execute;
      if (command.hasReadRuntimeEnhancementTargetCache()) {
        final result = read.deepCopy();
        final selector = command.readRuntimeEnhancementTargetCache;
        if (selector.hasFirst() &&
            selector.first.hasTarget() &&
            !result.hasSelectedTarget()) {
          result.selectedTarget = selector.first.target;
        }
        response.execute =
            pb.ExecuteResponse(readRuntimeEnhancementTargetCache: result);
      } else if (command.hasQueryMutation()) {
        expect(request.hasMutationRef(), false);
        response.execute = pb.ExecuteResponse(
            queryMutation: query ??
                pb.QueryMutationResponse(
                    receipt: committed!.mutation,
                    committedProfileId: committed!.result.profileId,
                    enhancementTargetCache: committed!.result));
      } else {
        expect(request.mutationRef.payloadFingerprint,
            enhancementCacheMutationFingerprint(command));
        final prepared = PreparedEnhancementTargetCacheMutation(
            command, NetPilotMutationHandle(request.mutationRef));
        committed = cacheCommit(prepared);
        if (dropCommit) {
          throw TimeoutException('first commit acknowledgement lost');
        }
        response.execute = prepared.isClear
            ? pb.ExecuteResponse(clearRuntimeEnhancementTargetCache: committed)
            : pb.ExecuteResponse(
                restoreRuntimeEnhancementTargetCache: committed);
      }
    }
    return response.writeToBuffer();
  }
}

void main() {
  test('first selector defaults to8 list2 detail and preserves minimum lineage',
      () async {
    final host = BinaryCacheHost();
    final client = host.client().enhancementTargetCache;
    await client.read('profile-a');
    expect(
        host.requests.last.execute.readRuntimeEnhancementTargetCache.first
            .pageSize,
        8);
    final minimum =
        CoreStateVersionView(lineage: cacheVersion().lineage, generation: 9);
    await client.read('profile-a',
        target: cacheTarget, minimumStateVersion: minimum);
    final first = host.requests.last.execute.readRuntimeEnhancementTargetCache;
    expect(first.whichSelector(),
        pb.ReadRuntimeEnhancementTargetCacheRequest_Selector.first);
    expect(first.first.pageSize, 2);
    expect(first.first.minimumStateVersion, cacheVersion());
    final before = host.requests.length;
    expect(() => client.read('profile-a', limit: 9),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(() => client.read('profile-a', target: cacheTarget, limit: 3),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.requests.length, before);
    await expectLater(
        client.read('profile-a',
            minimumStateVersion:
                CoreStateVersionView(lineage: 's1:${'b' * 32}', generation: 1)),
        throwsA(isA<NetPilotControlV1Exception>()));
    await expectLater(
        client.read('profile-a',
            minimumStateVersion:
                CoreStateVersionView(lineage: minimum.lineage, generation: 10)),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test(
      'negotiated binary read is immutable exact history, not native authority',
      () async {
    final host = BinaryCacheHost();
    final page = await host
        .client()
        .enhancementTargetCache
        .read('profile-a', target: cacheTarget);
    expect(page.facts.entries.single.target.port, 443);
    expect(page.facts.isFrozen, true);
    host.read.entries.clear();
    expect(page.facts.entries.length, 1);
    expect(
        host.requests.single.execute.readRuntimeEnhancementTargetCache.first
            .hasTarget(),
        true);
  });
  test('scoped address filter must match its returned address and rows',
      () async {
    final host = BinaryCacheHost();
    final client = host.client().enhancementTargetCache
        as EnhancementTargetCacheAddressClientPort;
    final address = (kind: cacheTarget.kind, value: cacheTarget.value, port: 0);
    await expectLater(client.listAddress('profile-a', address),
        throwsA(isA<NetPilotControlV1Exception>()));
    host.read.selectedAddress = pb.RuntimeTargetAddressFilter(
        kind: cacheTarget.kind, value: cacheTarget.value);
    final page = await client.listAddress('profile-a', address);
    final first =
        host.requests.last.execute.readRuntimeEnhancementTargetCache.first;
    expect(first.address, host.read.selectedAddress);
    expect(first.hasTarget(), isFalse);
    expect(page.address, address);
    host.read.entries.single.target.value = cacheOtherTarget.value;
    await expectLater(client.listAddress('profile-a', address),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test('continuation is token-only and preserves captured raw and read fences',
      () async {
    final host = BinaryCacheHost()..read = cacheRead(total: 2);
    final client = host.client().enhancementTargetCache;
    final first = await client.read('profile-a', limit: 1);
    host.read = cacheRead(
        entries: [cacheEntry('c', cacheOtherTarget)], total: 2, offset: 1);
    final next = await client.next(first);
    final request =
        host.requests.last.execute.readRuntimeEnhancementTargetCache;
    expect(request.whichSelector(),
        pb.ReadRuntimeEnhancementTargetCacheRequest_Selector.pageToken);
    expect(request.pageToken, first.facts.nextPageToken);
    expect(request.hasFirst(), false);
    expect(next.facts.snapshotId, first.facts.snapshotId);
    expect(next.facts.snapshotUnixMs, first.facts.snapshotUnixMs);
    expect(next.complete, true);
  });
  test(
      'TTL-visible page drift is rejected even while raw cache CAS is unchanged',
      () async {
    final host = BinaryCacheHost()..read = cacheRead(total: 2);
    final client = host.client().enhancementTargetCache;
    final first = await client.read('profile-a', limit: 1);
    host.read = cacheRead(entries: [cacheEntry('c')], total: 2, offset: 1)
      ..readRevision = cacheHash('f');
    await expectLater(
        client.next(first), throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.requests.length, 2);
  });
  test(
      'captured continuation after clear is inert original snapshot, not fresh health',
      () async {
    final host = BinaryCacheHost()..read = cacheRead(total: 2);
    final client = host.client().enhancementTargetCache;
    final first = await client.read('profile-a', limit: 1);
    await client.sendPrepared(client.prepare(cacheClear()),
        persistBeforeSend: () async {});
    host.now += 1000;
    host.read = cacheRead(
        entries: [cacheEntry('c', cacheOtherTarget)], total: 2, offset: 1);
    final next = await client.next(first);
    expect(next.readUnixMs, first.readUnixMs);
    expect(next.receivedUnixMs, host.now);
    expect(next.receivedUnixMs, greaterThan(next.readUnixMs));
    expect(next.facts.sourceStateVersion, first.facts.sourceStateVersion);
    expect(next.facts.cacheRevision, first.facts.cacheRevision);
    expect(next.facts.savedTargets, first.facts.savedTargets);
    expect(
        host.requests.last.execute.readRuntimeEnhancementTargetCache.pageToken,
        first.facts.nextPageToken);
    expect(
        host.requests
            .where((r) => r.execute.hasClearRuntimeEnhancementTargetCache())
            .length,
        1);
  });
  test('continuation rejects every snapshot ownership/scope/CAS substitution',
      () async {
    for (final mutate
        in <void Function(pb.ReadRuntimeEnhancementTargetCacheResponse)>[
      (p) => p.snapshotId = 'recps1_${'c' * 32}',
      (p) => p.snapshotUnixMs = Int64(cacheNow - 1),
      (p) => p.sourceStateVersion.generation = Int64(10),
      (p) => p.sourceStateVersion.lineage = 's1:${'b' * 32}',
      (p) => p.cacheRevision = cacheHash('f'),
      (p) => p.readRevision = cacheHash('f'),
      (p) => p.offset = 0,
      (p) => p.profileId = 'profile-b',
      (p) => p.clearSelectedTarget(),
      (p) => p.selectedTarget = enhancementCacheTarget(cacheOtherTarget),
      (p) => p.entries.single.id = cacheHash('b'),
      (p) => p.savedTargets.removeLast(),
      (p) => p.savedTargets[0] = enhancementCacheTarget(cacheOtherTarget),
      (p) => p.savedSnapshotId = cacheHash('f'),
      (p) => p.restoreValidUntilUnixMs += Int64.ONE,
    ]) {
      final host = BinaryCacheHost()..read = cacheRead(total: 2, saved: true);
      final client = host.client().enhancementTargetCache;
      final first =
          await client.read('profile-a', target: cacheTarget, limit: 1);
      host.read = cacheRead(
          entries: [cacheEntry('c')],
          total: 2,
          offset: 1,
          saved: true,
          selectedTarget: cacheTarget);
      mutate(host.read);
      await expectLater(
          client.next(first), throwsA(isA<NetPilotControlV1Exception>()));
      expect(host.requests.length, 2);
      expect(host.requests.last.hasMutationRef(), false);
    }
  });
  test(
      'expired frozen cursor cannot send, and response crossing TTL is rejected',
      () async {
    final host = BinaryCacheHost()..read = cacheRead(total: 2);
    final client = host.client().enhancementTargetCache;
    final first = await client.read('profile-a', limit: 1);
    host.now += enhancementCacheSnapshotTtlMs;
    await expectLater(
        client.next(first), throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.requests.length, 1);
    expect(first.readUnixMs, cacheNow);
  });
  test(
      'captured row and undo expiry do not invalidate an otherwise live continuation',
      () async {
    final host = BinaryCacheHost()..read = cacheRead(total: 2, saved: true);
    final client = host.client().enhancementTargetCache;
    final first = await client.read('profile-a', limit: 1);
    host.now += 61000;
    host.read =
        cacheRead(entries: [cacheEntry('c')], total: 2, offset: 1, saved: true);
    final next = await client.next(first);
    expect(next.readUnixMs, cacheNow);
    expect(next.facts.entries.single.validUntilUnixMs.toInt(),
        lessThan(next.receivedUnixMs));
    expect(next.facts.restoreValidUntilUnixMs.toInt(),
        lessThan(next.receivedUnixMs));
    expect(next.facts.savedSnapshotId, first.facts.savedSnapshotId);
    expect(next.receivedUnixMs, cacheNow + 61000);
    expect(host.requests.last.hasMutationRef(), false);
  });
  test('read response byte ceiling remains independent of pagination size',
      () async {
    final huge = cacheEntry();
    huge.paths.single.path.name = 'x' * (60 * 1024);
    final host = BinaryCacheHost()..read = cacheRead(entries: [huge]);
    await expectLater(host.client().enhancementTargetCache.read('profile-a'),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test('a third page cannot replay a row from the first captured page',
      () async {
    final host = BinaryCacheHost()..read = cacheRead(total: 3);
    final client = host.client().enhancementTargetCache;
    final first = await client.read('profile-a', limit: 1);
    host.read = cacheRead(entries: [cacheEntry('c')], total: 3, offset: 1);
    final second = await client.next(first);
    expect(second.seenEntryIds, {cacheHash('b'), cacheHash('c')});
    host.read = cacheRead(entries: [cacheEntry('b')], total: 3, offset: 2);
    await expectLater(
        client.next(second), throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.requests.length, 3);
    expect(host.requests.every((r) => !r.hasMutationRef()), true);
  });
  test('opaque uint64 counters accept high bits and max but reject zero',
      () async {
    for (final value in [Int64.MIN_VALUE, Int64(-1)]) {
      final row = cacheEntry();
      row.paths.single.path.graphGeneration = value;
      row.source.publication.nativeEpoch = value;
      final host = BinaryCacheHost()..read = cacheRead(entries: [row]);
      final page = await host.client().enhancementTargetCache.read('profile-a');
      expect(
          page.facts.entries.single.paths.single.path.graphGeneration, value);
      expect(page.facts.entries.single.source.publication.nativeEpoch, value);
    }
    for (final mutate in <void Function(pb.RuntimeEnhancementTargetCacheEntry)>[
      (r) => r.paths.single.path.graphGeneration = Int64.ZERO,
      (r) => r.source.publication.nativeEpoch = Int64.ZERO,
    ]) {
      final row = cacheEntry();
      mutate(row);
      final host = BinaryCacheHost()..read = cacheRead(entries: [row]);
      await expectLater(host.client().enhancementTargetCache.read('profile-a'),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  test(
      'clear first sends once; uncertainty recovers only original Query with compact field 7',
      () async {
    final host = BinaryCacheHost()..dropCommit = true;
    final client = host.client().enhancementTargetCache;
    final prepared = client.prepare(cacheClear());
    var persisted = false;
    await expectLater(
        client.sendPrepared(prepared, persistBeforeSend: () async {
          persisted = true;
        }),
        throwsA(isA<NetPilotMutationPendingException>()));
    expect(persisted, true);
    expect(host.requests.length, 1);
    final result = await client.query(prepared);
    expect(result.enhancementTargetCache.snapshotId, cacheHash('e'));
    expect(host.requests.last.execute.queryMutation.ref,
        prepared.handle.toProto());
    expect(
        host.requests
            .where((r) => r.execute.hasClearRuntimeEnhancementTargetCache())
            .length,
        1);
  });
  test('failed pre-send persistence sends no envelope or automatic query',
      () async {
    final host = BinaryCacheHost();
    final client = host.client().enhancementTargetCache;
    await expectLater(
        client.sendPrepared(client.prepare(cacheClear()),
            persistBeforeSend: () async {
          throw StateError('save failed');
        }),
        throwsStateError);
    expect(host.requests, isEmpty);
  });
  test('restore references only original snapshot; copied command is frozen',
      () async {
    final host = BinaryCacheHost();
    final client = host.client().enhancementTargetCache;
    final command = cacheRestore();
    final prepared = client.prepare(command);
    command.restoreRuntimeEnhancementTargetCache.snapshotId = cacheHash('f');
    final result =
        await client.sendPrepared(prepared, persistBeforeSend: () async {});
    expect(result.result.snapshotId, cacheHash('e'));
    expect(
        host.requests.single.execute.restoreRuntimeEnhancementTargetCache
            .snapshotId,
        cacheHash('e'));
  });
  test(
      'compact query rejects wrong Ref, wrong profile, unrelated outcome and missing cache result',
      () async {
    for (final mutation in <void Function(pb.QueryMutationResponse)>[
      (r) => r.receipt.ref.payloadFingerprint = cacheHash('f'),
      (r) => r.committedProfileId = 'other',
      (r) => r.enhancementTargetCache.profileId = 'other',
      (r) => r.targetClear = pb.RuntimeTargetClearResult(),
      (r) => r.clearEnhancementTargetCache(),
    ]) {
      final host = BinaryCacheHost();
      final client = host.client().enhancementTargetCache;
      final command = client.prepare(cacheClear());
      final commit = cacheCommit(command);
      host.query = pb.QueryMutationResponse(
          receipt: commit.mutation,
          committedProfileId: command.profileId,
          enhancementTargetCache: commit.result);
      mutation(host.query!);
      await expectLater(
          client.query(command), throwsA(isA<NetPilotControlV1Exception>()));
      expect(host.requests.single.execute.hasQueryMutation(), true);
    }
  });
  test('reject malformed or nonexact read metadata and saved scope', () async {
    for (final mutation
        in <void Function(pb.ReadRuntimeEnhancementTargetCacheResponse)>[
      (r) => r.profileId = 'other',
      (r) => r.clearSnapshotId(),
      (r) => r.snapshotId = 'recps1_bad',
      (r) => r.snapshotUnixMs = Int64(cacheNow + 1),
      (r) => r.snapshotUnixMs = Int64(cacheNow - enhancementCacheSnapshotTtlMs),
      (r) => r.offset = 1,
      (r) => r.complete = false,
      (r) => r.nextPageToken = 'recpc1_bad',
      (r) => r.selectedTarget = enhancementCacheTarget(cacheOtherTarget),
      (r) => r.readRevision = '',
      (r) => r.nextOffset = 2,
      (r) => r.totalEntries = 257,
      (r) => r.entries.single.target.port = 8443,
      (r) => r.entries.single.paths.single.summary.confidenceBps = 10001,
      (r) => r.entries.single.validUntilUnixMs = Int64.MAX_VALUE,
      (r) {
        r.entries.single.observedAtUnixMs = Int64(cacheNow - 1000);
        r.entries.single.paths.single.summary.lastObservedUnixMs =
            Int64(cacheNow - 1000);
        r.entries.single.validUntilUnixMs = Int64(cacheNow);
      },
      (r) => r.entries.single.paths.single.summary.lastObservedUnixMs =
          Int64.MAX_VALUE,
      (r) => r.entries.single.source.publication.clearNativeEpoch(),
      (r) => r.savedSnapshotId = cacheHash('e'),
      (r) {
        r.savedSnapshotId = cacheHash('e');
        r.restoreValidUntilUnixMs = Int64(cacheNow);
        r.savedTargets.add(enhancementCacheTarget(cacheTarget));
      },
      (r) {
        r.savedSnapshotId = cacheHash('e');
        r.restoreValidUntilUnixMs = Int64(cacheNow + 60000);
        r.savedTargets.addAll([
          enhancementCacheTarget(cacheTarget),
          enhancementCacheTarget(cacheTarget)
        ]);
      },
    ]) {
      final host = BinaryCacheHost();
      mutation(host.read);
      await expectLater(
          host
              .client()
              .enhancementTargetCache
              .read('profile-a', target: cacheTarget),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  test(
      'rule suffix, URL, unknown protocol or guessed zero port cannot manufacture endpoint',
      () {
    for (final target in [
      const TargetIdentityView(
          kind: 'domain',
          value: '*.example.test',
          port: 443,
          protocol: 'tcp',
          family: 'any'),
      const TargetIdentityView(
          kind: 'domain',
          value: 'https://example.test/private?q=secret',
          port: 443,
          protocol: 'tcp',
          family: 'any'),
      const TargetIdentityView(
          kind: 'domain',
          value: 'example.test',
          port: 0,
          protocol: 'tcp',
          family: 'any'),
      const TargetIdentityView(
          kind: 'domain',
          value: 'example.test',
          port: 443,
          protocol: '',
          family: 'any'),
    ]) {
      expect(() => enhancementCacheTarget(target),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
}
