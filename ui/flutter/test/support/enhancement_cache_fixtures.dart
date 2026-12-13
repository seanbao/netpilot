import 'dart:async';
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';

const cacheNow = 1800000000000;
String cacheHash([String c = 'a']) => 'sha256:${c * 64}';
const cacheTarget = TargetIdentityView(
    kind: 'domain',
    value: 'files.example.test',
    port: 443,
    protocol: 'tcp',
    family: 'any');
const cacheOtherTarget = TargetIdentityView(
    kind: 'domain',
    value: 'other.example.test',
    port: 8443,
    protocol: 'udp',
    family: 'ipv6');
common.StateVersion cacheVersion() =>
    common.StateVersion(lineage: 's1:${'a' * 32}', generation: Int64(9));

pb.RuntimeEnhancementTargetTransferEvidence sampledTransfer(
    {String basis = 'short_connection_exploration',
    bool originalProxy = false}) {
  final selected = originalProxy ? 'actual-root/original-branch' : 'DIRECT';
  return pb.RuntimeEnhancementTargetTransferEvidence(
      state: 'no_qualified_samples',
      historicalOnly: true,
      createdAtUnixMs: Int64(cacheNow - 3000),
      validUntilUnixMs: Int64(cacheNow + 60000),
      adoptions: [
        pb.RuntimeEnhancementTargetTransferAdoption(
            attemptId: 'sample-1',
            observedAtUnixMs: Int64(cacheNow),
            candidateIdentity: selected,
            stage: 'transport_closed',
            adapterChain:
                originalProxy ? ['Node 1', 'Original Proxy'] : ['DIRECT'],
            uploadBytes: Int64(223),
            downloadBytes: Int64(876),
            selection: pb.RuntimeEnhancementTargetSelectionFacts(
                rankBasis: basis,
                selectedCandidateIdentity: selected,
                actualAttemptLane: 'rank_selected'))
      ]);
}

pb.RuntimeEnhancementTargetCacheEntry cacheEntry(
        [String id = 'b', TargetIdentityView endpoint = cacheTarget]) =>
    pb.RuntimeEnhancementTargetCacheEntry(
        id: cacheHash(id),
        recordId: 'egr1:${'a' * 32}',
        target: enhancementCacheTarget(endpoint),
        observedAtUnixMs: Int64(cacheNow),
        validUntilUnixMs: Int64(cacheNow + 60000),
        source: cacheSource(),
        paths: [
          pb.RuntimeEnhancementTargetCachePathSummary(
              path: pb.RuntimeTargetPath(
                  type: 'proxy_group',
                  name: 'Original Proxy',
                  graphGeneration: Int64(7)),
              level: 'dial',
              identityKind: 'scoped_branch',
              candidateIdentity: 'actual-root/original-branch',
              retainedEventCount: 1,
              summary: pb.RuntimeTargetLayerSummary(
                  state: 'unconfirmed',
                  unknownCount: 1,
                  lastObservedUnixMs: Int64(cacheNow),
                  validUntilUnixMs: Int64(cacheNow + 60000)))
        ]);
pb.RuntimeEnhancementTargetCacheSource cacheSource(
        {String network = 'network-a', String record = 'a'}) =>
    pb.RuntimeEnhancementTargetCacheSource(
        configurationRevision: cacheHash(),
        catalogIdentitySha256: cacheHash(),
        recordSha256: cacheHash(record),
        scopeSha256: cacheHash(),
        ruleSpace: 'main',
        bindingOrdinal: 0,
        ruleFingerprint: cacheHash(),
        originalAdapter: 'Original Proxy',
        networkContextId: network,
        dnsContextId: 'dns-a',
        publication: pb.RuntimeEnhancementTargetCachePublication(
            ownerEpoch: 'rm1:${'a' * 32}:1',
            artifactSha256: cacheHash(),
            nativeEpoch: Int64(7),
            ruleRevision: cacheHash(),
            proxyRevision: cacheHash()));
pb.ReadRuntimeEnhancementTargetCacheResponse cacheRead(
    {Iterable<pb.RuntimeEnhancementTargetCacheEntry>? entries,
    int? total,
    int offset = 0,
    TargetIdentityView? selectedTarget,
    int snapshotUnixMs = cacheNow,
    String? snapshotId,
    bool saved = false}) {
  final rows = (entries ?? [cacheEntry()]).toList();
  final count = total ?? offset + rows.length;
  final complete = offset + rows.length == count;
  return pb.ReadRuntimeEnhancementTargetCacheResponse(
      profileId: 'profile-a',
      sourceStateVersion: cacheVersion(),
      cacheRevision: cacheHash(),
      readRevision: cacheHash('d'),
      entries: rows,
      snapshotId: snapshotId ?? 'recps1_${'a' * 32}',
      snapshotUnixMs: Int64(snapshotUnixMs),
      selectedTarget: selectedTarget == null
          ? null
          : enhancementCacheTarget(selectedTarget),
      offset: offset,
      complete: complete,
      nextPageToken: complete ? '' : 'recpc1_${'b' * 32}',
      nextOffset: offset + rows.length,
      totalEntries: count,
      savedSnapshotId: saved ? cacheHash('e') : '',
      restoreValidUntilUnixMs: saved ? Int64(cacheNow + 60000) : Int64.ZERO,
      savedTargets: saved
          ? [
              enhancementCacheTarget(cacheTarget),
              enhancementCacheTarget(cacheOtherTarget)
            ]
          : []);
}

pb.ExecuteRequest cacheClear({TargetIdentityView? target = cacheTarget}) =>
    pb.ExecuteRequest(
        clearRuntimeEnhancementTargetCache:
            pb.ClearRuntimeEnhancementTargetCacheRequest(
                profileId: 'profile-a',
                expectedCacheRevision: cacheHash(),
                target: target == null ? null : enhancementCacheTarget(target),
                all: target == null
                    ? pb.ClearAllEnhancementTargetCache()
                    : null));
pb.ExecuteRequest cacheRestore() => pb.ExecuteRequest(
    restoreRuntimeEnhancementTargetCache:
        pb.RestoreRuntimeEnhancementTargetCacheRequest(
            profileId: 'profile-a',
            expectedCacheRevision: cacheHash(),
            snapshotId: cacheHash('e')));
NetPilotMutationHandle cacheHandle(
        common.Operation operation, String fingerprint) =>
    NetPilotMutationHandle(common.MutationRef(
        logicalId: 'm1:$cacheNow:${cacheNow + 60000}:${'a' * 32}',
        operation: operation,
        payloadFingerprint: fingerprint,
        createdUnixMs: Int64(cacheNow),
        expiresUnixMs: Int64(cacheNow + 60000)));
pb.RuntimeEnhancementTargetCacheMutationResponse cacheCommit(
        PreparedEnhancementTargetCacheMutation command) =>
    pb.RuntimeEnhancementTargetCacheMutationResponse(
        mutation: common.MutationReceipt(
            ref: command.handle.toProto(),
            state: common.MutationState.MUTATION_STATE_COMMITTED,
            stateVersion: cacheVersion(),
            terminalUnixMs: Int64(cacheNow)),
        result: pb.RuntimeEnhancementTargetCacheMutationResult(
            profileId: command.profileId,
            snapshotId: cacheHash('e'),
            affectedTargets: 1));

class CacheIntentStore implements TargetOperationIntentClientPort {
  TargetOperationIntentSnapshotView snapshot =
      TargetOperationIntentSnapshotView(
          pb.TargetOperationIntentSnapshot(revision: 'pti1_empty'));
  bool failAfterCreate = false;
  int creates = 0, deletes = 0;
  void Function()? afterCreate;
  @override
  Future<TargetOperationIntentSnapshotView> read() async => snapshot;
  @override
  Future<TargetOperationIntentSnapshotView> create(
      String expectedRevision, PendingTargetOperationView intent) async {
    if (expectedRevision != snapshot.revision || snapshot.intent != null) {
      throw StateError('slot conflict');
    }
    creates++;
    snapshot = TargetOperationIntentSnapshotView(
        pb.TargetOperationIntentSnapshot(
            revision: 'pti1_${'b' * 32}', intent: intent.facts));
    afterCreate?.call();
    if (failAfterCreate) throw TimeoutException('save acknowledgement lost');
    return snapshot;
  }

  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected) async {
    if (expected.facts != snapshot.facts) throw StateError('slot conflict');
    deletes++;
    snapshot = TargetOperationIntentSnapshotView(
        pb.TargetOperationIntentSnapshot(revision: 'pti1_${'c' * 32}'));
    return snapshot;
  }
}

class CacheFixtureClient implements EnhancementTargetCacheClientPort {
  pb.ReadRuntimeEnhancementTargetCacheResponse response = cacheRead();
  Object? readError, sendError, queryError;
  int reads = 0, sends = 0, queries = 0, prepares = 0;
  int affectedTargets = 1;
  final readTargets = <TargetIdentityView?>[];
  Future<pb.ReadRuntimeEnhancementTargetCacheResponse> Function(int)? onRead;
  int Function() nowMs = () => cacheNow;
  void Function(PreparedEnhancementTargetCacheMutation)? beforeSend;
  final prepared = <PreparedEnhancementTargetCacheMutation>[];
  common.MutationState queryState =
      common.MutationState.MUTATION_STATE_COMMITTED;
  @override
  Future<EnhancementTargetCachePage> read(String profileId,
      {TargetIdentityView? target,
      int? limit,
      CoreStateVersionView? minimumStateVersion}) async {
    reads++;
    readTargets.add(target);
    if (readError != null) throw readError!;
    final value = (onRead == null ? response : await onRead!(reads)).deepCopy();
    if (target == null) {
      value.clearSelectedTarget();
    } else {
      value.selectedTarget = enhancementCacheTarget(target);
    }
    return EnhancementTargetCachePage(value,
        target: target,
        limit: limit ?? (target == null ? 8 : 2),
        receivedUnixMs: nowMs());
  }

  @override
  Future<EnhancementTargetCachePage> next(
      EnhancementTargetCachePage page) async {
    reads++;
    if (readError != null) throw readError!;
    return EnhancementTargetCachePage(response,
        target: page.target,
        limit: page.limit,
        receivedUnixMs: nowMs(),
        previousEntryIds: page.seenEntryIds);
  }

  @override
  PreparedEnhancementTargetCacheMutation prepare(pb.ExecuteRequest command) {
    prepares++;
    final result = PreparedEnhancementTargetCacheMutation(
        command,
        cacheHandle(enhancementCacheOperation(command),
            enhancementCacheMutationFingerprint(command)));
    prepared.add(result);
    return result;
  }

  @override
  Future<pb.RuntimeEnhancementTargetCacheMutationResponse> sendPrepared(
      PreparedEnhancementTargetCacheMutation command,
      {required Future<void> Function() persistBeforeSend}) async {
    await persistBeforeSend();
    beforeSend?.call(command);
    sends++;
    if (sendError != null) throw sendError!;
    return cacheCommit(command)..result.affectedTargets = affectedTargets;
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedEnhancementTargetCacheMutation command) async {
    queries++;
    if (queryError != null) throw queryError!;
    final result = cacheCommit(command);
    result.mutation.state = queryState;
    if (queryState == common.MutationState.MUTATION_STATE_NOT_FOUND) {
      result.mutation.clearStateVersion();
      result.mutation.terminalUnixMs = Int64.ZERO;
    }
    return pb.QueryMutationResponse(
        receipt: result.mutation,
        committedProfileId:
            queryState == common.MutationState.MUTATION_STATE_COMMITTED
                ? command.profileId
                : null,
        enhancementTargetCache:
            queryState == common.MutationState.MUTATION_STATE_COMMITTED
                ? result.result
                : null);
  }
}
