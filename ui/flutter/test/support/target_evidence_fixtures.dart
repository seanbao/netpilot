import 'dart:async';
import 'dart:convert';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/activity/target_operation_coordinator.dart';

const targetFixtureHash =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const targetFixtureIdentity = TargetIdentityView(
    kind: 'domain',
    value: 'example.test',
    port: 443,
    protocol: 'tcp',
    family: 'any');
const targetFixtureOther = TargetIdentityView(
    kind: 'ipv6',
    value: '2001:db8::1',
    port: 8443,
    protocol: 'udp',
    family: 'ipv6');
final targetFixtureVersion = CoreStateVersionView(
    lineage: 's1:11111111111111111111111111111111', generation: 2);
final targetFixtureCommittedVersion = CoreStateVersionView(
    lineage: 's1:11111111111111111111111111111111', generation: 3);
final targetFixtureHandle = NetPilotMutationHandle(common.MutationRef(
    logicalId: 'm1:1000:2000:11111111111111111111111111111111',
    operation: common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
    payloadFingerprint: targetFixtureHash,
    createdUnixMs: Int64(1000),
    expiresUnixMs: Int64(2000)));
ProfileView targetFixtureProfile([String id = 'profile-a']) =>
    ProfileView.fromJson({
      'id': id,
      'source_name': '$id.yaml',
      'content_sha256': targetFixtureHash
    });

TargetSummaryView targetFixtureSummary(TargetIdentityView target,
        {int epoch = 1}) =>
    TargetSummaryView(
        target: target,
        epoch: epoch,
        issuedAtUnixMs: 1788830000000,
        lastUsedUnixMs: 1788830060000,
        retainedRecordCount: 1,
        retainedEventCount: 2);

TargetEvidenceDetailView targetFixtureDetail(
        {String level = 'dial',
        String outcome = 'success',
        int time = 1788830000000,
        String adapter = 'DIRECT',
        String originalAdapter = 'approved-original',
        String destinationIp = '',
        String dialOutcome = '',
        String scopeIdentity = '',
        bool cancelled = false,
        bool historical = false,
        String attempt = 'attempt-1'}) =>
    TargetEvidenceDetailView(
      pathType: adapter == 'DIRECT' ? 'direct' : 'proxy',
      pathName: adapter == 'DIRECT' ? '' : adapter,
      pathGraphGeneration: 1,
      level: level,
      verificationId: level == 'dial' ? '' : 'check-specified-resource',
      discardedThroughUnixMs: 0,
      summary: TargetLayerSummaryView(
          state: historical
              ? 'unconfirmed'
              : outcome == 'failure'
                  ? 'degraded'
                  : 'available',
          successCount: !historical && outcome == 'success' ? 1 : 0,
          failureCount: !historical && outcome == 'failure' ? 1 : 0,
          unknownCount: 0,
          cancelledCount: 0,
          consecutiveFailures: !historical && outcome == 'failure' ? 1 : 0,
          confidenceBps: historical ? 0 : 8000,
          latencyP50Ms: historical ? 0 : 12,
          lastObservedUnixMs: historical ? 0 : time,
          cooldownUntilUnixMs: 0,
          validUntilUnixMs: historical ? 0 : 1999999999999),
      observation: historical
          ? null
          : TargetObservationView(
              hostSource: 'sniff',
              hostConfidence: 'observed',
              dnsValidUntilUnixMs: 0,
              producerTargetEpoch: 1,
              planGeneration: 1,
              planIdentitySha256: targetFixtureHash,
              requestId: attempt,
              attemptId: attempt,
              artifactSha256: targetFixtureHash,
              source: level == 'dial' ? 'passive' : 'active_probe',
              outcome: outcome,
              failureCode: outcome == 'failure' ? 'certificate_error' : '',
              confidenceBps: 8000,
              startedAtUnixMs: time - 12,
              observedAtUnixMs: time,
              validUntilUnixMs: 1999999999999,
              latencyMs: 12,
              coreAdmittedTargetEpoch: 1,
              coreAdmittedAtUnixMs: time),
      rawEvent: level != 'dial'
          ? null
          : TargetRawEventView(
              attemptId: attempt,
              stage: 'settled',
              ownerEpoch: 'owner-a',
              scopeEpoch: 7,
              targetEpoch: 1,
              planId: targetFixtureHash,
              planGeneration: 1,
              ruleFingerprint: 'MATCH,approved',
              originalAdapter: originalAdapter,
              destinationIp: destinationIp,
              dialOutcome: dialOutcome,
              scopeIdentitySha256: scopeIdentity,
              candidateAdapter: adapter,
              actualAdapter: adapter,
              chain: [adapter],
              disposition: 'winner',
              errorClass: '',
              startedUnixNs: '${(time - 12) * 1000000}',
              observedUnixNs: '${time * 1000000}',
              settledUnixNs: '${time * 1000000}',
              hostnameSource: 'sniff',
              hostnameConfidence: 'observed',
              cancelled: cancelled),
    );

TargetEvidencePageView targetFixturePage(
    {ProfileView? profile,
    bool details = false,
    List<TargetEvidenceItemView>? items,
    String snapshot = 'snapshot-a',
    int snapshotUnixMs = 1788830090000,
    String revision = targetFixtureHash,
    String scopeStatus = 'retained',
    TargetRetentionView? retention,
    bool complete = true,
    int offset = 0,
    int? total,
    bool found = true,
    bool committed = false,
    TargetAddressFilterView? address,
    TargetIdentityView selected = targetFixtureIdentity}) {
  final owner = profile ?? targetFixtureProfile();
  final rows = items ??
      [
        TargetEvidenceItemView(
            target: targetFixtureSummary(selected),
            detail: details ? targetFixtureDetail() : null)
      ];
  return TargetEvidencePageView(
      profileId: owner.id,
      sourceStateVersion:
          committed ? targetFixtureCommittedVersion : targetFixtureVersion,
      configurationRevision: revision,
      scope: TargetLearningScopeView(
          profileId: owner.id,
          profileContentSha256: owner.contentSha256,
          configurationRevision: revision,
          policySha256: targetFixtureHash,
          pathGraphSha256: targetFixtureHash,
          networkContextId: 'network-a',
          dnsContextId: 'dns-a',
          identitySha256: targetFixtureHash,
          epoch: 7,
          observedAtUnixMs: 1788830000000),
      scopeStatus: scopeStatus,
      currentNetworkVerified: scopeStatus == 'current',
      retention: retention ??
          const TargetRetentionView(
              targetLimit: 256,
              targetPathLimit: 256,
              eventsPerTargetPathLimit: 8,
              rawEventLimit: 128,
              capacitySaturated: false,
              historyTrimmed: false,
              rawRetentionSaturated: false,
              retainedScopeOnly: true),
      selectedTarget: details ? selected : null,
      selectedAddress: address,
      targetFound: details && found,
      items: rows,
      snapshotId: snapshot,
      snapshotUnixMs: snapshotUnixMs,
      offset: offset,
      totalRetainedItems: total ?? rows.length,
      nextPageToken: complete ? '' : 'cursor-next',
      complete: complete);
}

class TargetEvidenceFixtureClient
    implements TargetEvidenceClientPort, PreparedTargetClearClientPort {
  TargetEvidenceFixtureClient({ProfileView? profile})
      : profile = profile ?? targetFixtureProfile();
  ProfileView profile;
  late final targetOperations = TargetOperationCoordinator(
      store: TargetIntentFixtureStore(),
      clearClient: this,
      verificationClient: null)
    ..snapshot = TargetOperationIntentSnapshotView(
        pb.TargetOperationIntentSnapshot(revision: 'pti1_empty'))
    ..initialized = true;
  int listReads = 0, detailReads = 0;
  bool pendingClear = false, applied = false, failReadAfterClear = false;
  Object? listError, nextError, queryError;
  Completer<TargetEvidencePageView>? listWait, detailsWait;
  TargetEvidencePageView? firstList, firstDetails, continuation;
  common.MutationState queryState =
      common.MutationState.MUTATION_STATE_COMMITTED;
  final clearCalls = <(TargetClearCommandView, NetPilotMutationHandle?)>[];
  final queryCalls = <(TargetClearCommandView, NetPilotMutationHandle)>[];
  final nextCalls = <TargetEvidencePageView>[];
  final detailMinimumVersions = <CoreStateVersionView?>[];

  @override
  Future<TargetEvidencePageView> listTargets(String profileId,
      {int pageSize = 8, CoreStateVersionView? minimumStateVersion}) async {
    listReads++;
    if (listWait != null) return listWait!.future;
    if (listError != null) throw listError!;
    return firstList ?? targetFixturePage(profile: profile, committed: applied);
  }

  @override
  Future<TargetEvidencePageView> targetDetails(
      String profileId, TargetIdentityView target,
      {int pageSize = 2, CoreStateVersionView? minimumStateVersion}) async {
    detailReads++;
    detailMinimumVersions.add(minimumStateVersion);
    if (detailsWait != null) return detailsWait!.future;
    if (applied && failReadAfterClear) throw StateError('read unavailable');
    return applied
        ? targetFixturePage(
            profile: profile,
            details: true,
            selected: target,
            items: [],
            committed: true)
        : firstDetails ??
            targetFixturePage(
                profile: profile, details: true, selected: target);
  }

  @override
  Future<TargetEvidencePageView> nextPage(
      TargetEvidencePageView previousPage) async {
    nextCalls.add(previousPage);
    if (nextError != null) throw nextError!;
    return continuation!;
  }

  TargetClearResultView result(TargetClearCommandView command) =>
      TargetClearResultView(
          configurationRevision: command.configurationRevision,
          scopeIdentitySha256: command.scopeIdentitySha256,
          scopeEpoch: command.scopeEpoch,
          target: command.target,
          previousTargetEpoch: command.targetEpoch,
          targetEpoch: command.targetEpoch + 1,
          appliesToNewConnections: true);
  @override
  NetPilotMutationHandle prepareClear(TargetClearCommandView c) {
    final fingerprint = 'sha256:${sha256.convert(utf8.encode(jsonEncode({
          'expected_configuration_revision': c.configurationRevision,
          'expected_scope_epoch': c.scopeEpoch,
          'expected_scope_identity_sha256': c.scopeIdentitySha256,
          'expected_target_epoch': c.targetEpoch,
          'profile_id': c.profileId,
          'target': {
            'family': c.target.family,
            'kind': c.target.kind,
            'port': c.target.port,
            'protocol': c.target.protocol,
            'value': c.target.value
          }
        })))}';
    return NetPilotMutationHandle(
        targetFixtureHandle.toProto()..payloadFingerprint = fingerprint);
  }

  @override
  Future<TargetClearCommitView> sendPreparedClear(
      TargetClearCommandView command, NetPilotMutationHandle handle,
      {required Future<void> Function(
              TargetClearCommandView, NetPilotMutationHandle)
          persistBeforeSend}) async {
    await persistBeforeSend(command, handle);
    return clearTarget(command, resumeHandle: handle);
  }

  @override
  Future<TargetClearCommitView> clearTarget(TargetClearCommandView command,
      {NetPilotMutationHandle? resumeHandle}) async {
    clearCalls.add((command, resumeHandle));
    if (pendingClear) {
      throw NetPilotMutationPendingException(
          handle: resumeHandle ?? targetFixtureHandle, message: 'pending');
    }
    applied = true;
    return TargetClearCommitView(
        commit: RuntimeMutationCommit(
            profileId: command.profileId,
            handle: resumeHandle ?? targetFixtureHandle,
            stateVersion: targetFixtureCommittedVersion),
        result: result(command));
  }

  @override
  Future<TargetClearStatusView> queryClear(
      TargetClearCommandView command, NetPilotMutationHandle handle) async {
    queryCalls.add((command, handle));
    if (queryError != null) throw queryError!;
    final committed =
        queryState == common.MutationState.MUTATION_STATE_COMMITTED;
    applied = committed;
    return TargetClearStatusView(
        status: NetPilotMutationStatus(
            handle: handle,
            state: queryState,
            stateVersion: committed ? targetFixtureCommittedVersion : null,
            terminalUnixMs: committed ? 1788830090000 : 0),
        result: committed ? result(command) : null);
  }
}

class TargetIntentFixtureStore implements TargetOperationIntentClientPort {
  TargetOperationIntentSnapshotView value = TargetOperationIntentSnapshotView(
      pb.TargetOperationIntentSnapshot(revision: 'pti1_empty'));
  int generation = 0;
  @override
  Future<TargetOperationIntentSnapshotView> read() async => value;
  @override
  Future<TargetOperationIntentSnapshotView> create(
      String revision, PendingTargetOperationView intent) async {
    if (value.revision != revision || value.intent != null) {
      throw StateError('pending intent conflict');
    }
    value = TargetOperationIntentSnapshotView(pb.TargetOperationIntentSnapshot(
        revision: 'pti1_${(++generation).toRadixString(16).padLeft(32, '0')}',
        intent: intent.facts));
    return value;
  }

  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected) async {
    if (value.revision != expected.revision ||
        value.intent?.contentSha256 != expected.intent?.contentSha256) {
      throw StateError('pending delete conflict');
    }
    value = TargetOperationIntentSnapshotView(pb.TargetOperationIntentSnapshot(
        revision: 'pti1_${(++generation).toRadixString(16).padLeft(32, '0')}'));
    return value;
  }
}
