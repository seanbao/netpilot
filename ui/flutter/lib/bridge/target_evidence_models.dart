import 'control_v1_errors.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'models.dart';
import 'package:fixnum/fixnum.dart';
export 'target_transfer_models.dart';
import 'target_transfer_models.dart';

/// Canonical Core identity. A display string alone is never a clear command.
class TargetIdentityView {
  const TargetIdentityView(
      {required this.kind,
      required this.value,
      required this.port,
      required this.protocol,
      required this.family});
  final String kind, value, protocol, family;
  final int port;
  @override
  bool operator ==(Object other) =>
      other is TargetIdentityView &&
      kind == other.kind &&
      value == other.value &&
      port == other.port &&
      protocol == other.protocol &&
      family == other.family;
  @override
  int get hashCode => Object.hash(kind, value, port, protocol, family);
}

/// A retained-record selector. A zero port matches every retained port.
typedef TargetAddressFilterView = ({String kind, String value, int port});

bool validTargetAddressFilter(TargetAddressFilterView address) =>
    {'domain', 'ipv4', 'ipv6'}.contains(address.kind) &&
    address.value.isNotEmpty &&
    address.value.length <= 253 &&
    address.value.trim() == address.value &&
    address.port >= 0 &&
    address.port <= 65535;

bool targetMatchesAddress(
        TargetIdentityView identity, TargetAddressFilterView address) =>
    identity.kind == address.kind &&
    identity.value == address.value &&
    (address.port == 0 || identity.port == address.port);

class TargetLearningScopeView {
  const TargetLearningScopeView(
      {required this.profileId,
      required this.profileContentSha256,
      required this.configurationRevision,
      required this.policySha256,
      required this.pathGraphSha256,
      required this.networkContextId,
      required this.dnsContextId,
      required this.identitySha256,
      required this.epoch,
      required this.observedAtUnixMs});
  final String profileId,
      profileContentSha256,
      configurationRevision,
      policySha256,
      pathGraphSha256,
      networkContextId,
      dnsContextId,
      identitySha256;
  final int epoch, observedAtUnixMs;
}

class TargetRetentionView {
  const TargetRetentionView(
      {required this.targetLimit,
      required this.targetPathLimit,
      required this.eventsPerTargetPathLimit,
      required this.rawEventLimit,
      required this.capacitySaturated,
      required this.historyTrimmed,
      required this.rawRetentionSaturated,
      required this.retainedScopeOnly});
  final int targetLimit,
      targetPathLimit,
      eventsPerTargetPathLimit,
      rawEventLimit;
  final bool capacitySaturated,
      historyTrimmed,
      rawRetentionSaturated,
      retainedScopeOnly;
}

class TargetSummaryView {
  const TargetSummaryView(
      {required this.target,
      required this.epoch,
      required this.issuedAtUnixMs,
      required this.lastUsedUnixMs,
      required this.retainedRecordCount,
      required this.retainedEventCount,
      this.recentResult,
      this.observationOnly = false});
  final TargetIdentityView target;
  final TargetRecentResultView? recentResult;
  final bool observationOnly;
  final int epoch,
      issuedAtUnixMs,
      lastUsedUnixMs,
      retainedRecordCount,
      retainedEventCount;
}

/// One retained observation at snapshot time. This is neither a currently
/// installed route nor confirmation that the whole destination works.
class TargetRecentResultView {
  const TargetRecentResultView({
    required this.pathType,
    required this.pathName,
    required this.pathGraphGeneration,
    required this.level,
    required this.verificationId,
    required this.source,
    required this.outcome,
    required this.failureCode,
    required this.observedAtUnixMs,
    required this.validUntilUnixMs,
    required this.sameTimeCount,
  });

  final String pathType,
      pathName,
      pathGraphGeneration,
      level,
      verificationId,
      source,
      outcome,
      failureCode;
  final int observedAtUnixMs, validUntilUnixMs, sameTimeCount;
}

class TargetLayerSummaryView {
  const TargetLayerSummaryView(
      {required this.state,
      required this.successCount,
      required this.failureCount,
      required this.unknownCount,
      required this.cancelledCount,
      required this.consecutiveFailures,
      required this.confidenceBps,
      required this.latencyP50Ms,
      required this.lastObservedUnixMs,
      required this.cooldownUntilUnixMs,
      required this.validUntilUnixMs});
  final String state;
  final int successCount,
      failureCount,
      unknownCount,
      cancelledCount,
      consecutiveFailures,
      confidenceBps,
      latencyP50Ms,
      lastObservedUnixMs,
      cooldownUntilUnixMs,
      validUntilUnixMs;
}

/// A layer-qualified observation; dial success never proves TLS/HTTP success.
class TargetObservationView {
  const TargetObservationView(
      {required this.hostSource,
      required this.hostConfidence,
      required this.dnsValidUntilUnixMs,
      required this.producerTargetEpoch,
      required this.planGeneration,
      required this.planIdentitySha256,
      required this.requestId,
      required this.attemptId,
      required this.artifactSha256,
      required this.source,
      required this.outcome,
      required this.failureCode,
      required this.confidenceBps,
      required this.startedAtUnixMs,
      required this.observedAtUnixMs,
      required this.validUntilUnixMs,
      required this.latencyMs,
      required this.coreAdmittedTargetEpoch,
      required this.coreAdmittedAtUnixMs});
  final String hostSource,
      hostConfidence,
      planIdentitySha256,
      requestId,
      attemptId,
      artifactSha256,
      source,
      outcome,
      failureCode;
  final int dnsValidUntilUnixMs,
      producerTargetEpoch,
      planGeneration,
      confidenceBps,
      startedAtUnixMs,
      observedAtUnixMs,
      validUntilUnixMs,
      latencyMs,
      coreAdmittedTargetEpoch,
      coreAdmittedAtUnixMs;
}

/// Nanoseconds remain decimal strings so web clients cannot round identities.
/// returned_connection records an adapter return, not remote application success.
class TargetRawEventView {
  TargetRawEventView(
      {required this.attemptId,
      required this.stage,
      required this.ownerEpoch,
      required this.scopeEpoch,
      required this.targetEpoch,
      required this.planId,
      required this.planGeneration,
      required this.ruleFingerprint,
      required this.originalAdapter,
      required this.candidateAdapter,
      required this.actualAdapter,
      required Iterable<String> chain,
      required this.disposition,
      required this.errorClass,
      required this.startedUnixNs,
      required this.observedUnixNs,
      required this.settledUnixNs,
      this.endedUnixNs = '0',
      this.dialOutcome = '',
      this.destinationIp = '',
      this.scopeIdentitySha256 = '',
      this.ruleSpace = '',
      this.ruleIndex,
      this.ruleIndexKnown = false,
      this.ruleType = '',
      this.ruleProviderName = '',
      this.ruleProviderRevision = '',
      this.resolutionKind = '',
      required this.hostnameSource,
      required this.hostnameConfidence,
      required this.cancelled,
      this.ordinaryObservation})
      : chain = List.unmodifiable(chain);
  final String attemptId,
      stage,
      ownerEpoch,
      planId,
      ruleFingerprint,
      originalAdapter,
      candidateAdapter,
      actualAdapter,
      disposition,
      errorClass,
      startedUnixNs,
      observedUnixNs,
      settledUnixNs,
      endedUnixNs,
      dialOutcome,
      destinationIp,
      scopeIdentitySha256,
      ruleSpace,
      ruleType,
      ruleProviderName,
      ruleProviderRevision,
      resolutionKind,
      hostnameSource,
      hostnameConfidence;
  final int scopeEpoch, targetEpoch, planGeneration;

  /// Position in the observed native rule table, never a YAML line number.
  /// Null when the producer did not know the position; zero is a real index.
  final int? ruleIndex;
  final List<String> chain;
  final bool cancelled, ruleIndexKnown;
  final OrdinaryTargetObservationView? ordinaryObservation;
}

/// Detached provenance of original behavior. No lease or route permission.
class OrdinaryTargetObservationView {
  const OrdinaryTargetObservationView(
      {required this.profileId,
      required this.profileContentSha256,
      required this.configurationRevision,
      required this.sourceSha256,
      required this.ownerEpoch,
      required this.artifactSha256,
      required this.dnsContextId,
      required this.issuedAtUnixMs,
      required this.validUntilUnixMs,
      required this.diagnosticUntilUnixMs,
      required this.inboundId,
      required this.peerIp,
      required this.peerPort,
      required this.sentBytes,
      required this.receivedBytes,
      required this.matchedDatagram,
      this.configurationSourceKind = '',
      this.configurationSourceName = '',
      this.subscriptionUrlSha256 = '',
      this.uid});
  final String profileId,
      profileContentSha256,
      configurationRevision,
      sourceSha256,
      ownerEpoch,
      artifactSha256,
      dnsContextId,
      inboundId,
      configurationSourceKind,
      configurationSourceName,
      subscriptionUrlSha256,
      peerIp,
      sentBytes,
      receivedBytes;
  final int issuedAtUnixMs, validUntilUnixMs, diagnosticUntilUnixMs, peerPort;
  final int? uid;
  final bool matchedDatagram;
}

class TargetEvidenceDetailView {
  const TargetEvidenceDetailView(
      {required this.pathType,
      required this.pathName,
      required this.pathGraphGeneration,
      required this.level,
      required this.verificationId,
      required this.summary,
      required this.discardedThroughUnixMs,
      this.observation,
      this.rawEvent,
      this.observationOnly = false});
  final String pathType, pathName, level, verificationId;
  final int pathGraphGeneration, discardedThroughUnixMs;
  final TargetLayerSummaryView summary;
  final TargetObservationView? observation;
  final TargetRawEventView? rawEvent;
  final bool observationOnly;
}

class TargetEvidenceItemView {
  const TargetEvidenceItemView(
      {required this.target,
      this.detail,
      this.transfer,
      this.observationOnly = false,
      this.observationSourceSha256 = '',
      this.ordinaryEvent});
  final TargetSummaryView target;
  final TargetEvidenceDetailView? detail;
  final TargetTransferEvidenceView? transfer;
  final bool observationOnly;
  final String observationSourceSha256;
  final TargetRawEventView? ordinaryEvent;
}

/// A single frozen page, not a lifetime total or an availability score.
class TargetTransferControlView {
  const TargetTransferControlView(
      {required this.revision, required this.paused});
  final Int64 revision;
  final bool paused;
  @override
  bool operator ==(Object other) =>
      other is TargetTransferControlView &&
      revision == other.revision &&
      paused == other.paused;
  @override
  int get hashCode => Object.hash(revision, paused);
}

class TargetEvidencePageView {
  TargetEvidencePageView(
      {required this.profileId,
      required this.sourceStateVersion,
      required this.configurationRevision,
      required this.scopeStatus,
      required this.currentNetworkVerified,
      required this.retention,
      required this.targetFound,
      required Iterable<TargetEvidenceItemView> items,
      required this.snapshotId,
      required this.snapshotUnixMs,
      required this.offset,
      required this.totalRetainedItems,
      required this.nextPageToken,
      required this.complete,
      this.scope,
      this.selectedTarget,
      this.selectedAddress,
      this.transferControl,
      this.observationOnly = false})
      : items = List.unmodifiable(items);
  final String profileId,
      configurationRevision,
      scopeStatus,
      snapshotId,
      nextPageToken;
  final CoreStateVersionView sourceStateVersion;
  final TargetLearningScopeView? scope;
  final TargetRetentionView retention;
  final TargetIdentityView? selectedTarget;
  final TargetAddressFilterView? selectedAddress;
  // Absence is unknown; it never authorizes an implicit resume or pause.
  final TargetTransferControlView? transferControl;
  final bool currentNetworkVerified, targetFound, complete;
  final bool observationOnly;
  final List<TargetEvidenceItemView> items;
  final int snapshotUnixMs, offset, totalRetainedItems;
}

/// Capture once from the selected page and retain unchanged during recovery.
class TargetClearCommandView {
  const TargetClearCommandView(
      {required this.profileId,
      required this.configurationRevision,
      required this.scopeIdentitySha256,
      required this.scopeEpoch,
      required this.target,
      required this.targetEpoch,
      this.observationOnly = false,
      this.observationSourceSha256 = '',
      this.expectedStateVersion});
  final String profileId, configurationRevision, scopeIdentitySha256;
  final int scopeEpoch, targetEpoch;
  final TargetIdentityView target;
  final bool observationOnly;
  final String observationSourceSha256;
  final CoreStateVersionView? expectedStateVersion;
}

class TargetClearResultView {
  const TargetClearResultView(
      {required this.configurationRevision,
      required this.scopeIdentitySha256,
      required this.scopeEpoch,
      required this.target,
      required this.previousTargetEpoch,
      required this.targetEpoch,
      required this.appliesToNewConnections,
      this.observationOnly = false,
      this.observationSourceSha256 = ''});
  final String configurationRevision, scopeIdentitySha256;
  final int scopeEpoch, previousTargetEpoch, targetEpoch;
  final TargetIdentityView target;
  final bool appliesToNewConnections;
  final bool observationOnly;
  final String observationSourceSha256;
}

class TargetClearCommitView {
  const TargetClearCommitView({required this.commit, required this.result});
  final RuntimeMutationCommit commit;
  final TargetClearResultView result;
}

class TargetClearStatusView {
  const TargetClearStatusView({required this.status, this.result});
  final NetPilotMutationStatus status;
  final TargetClearResultView? result;
}

abstract interface class TargetEvidenceClientPort {
  Future<TargetEvidencePageView> listTargets(String profileId,
      {int pageSize = 8, CoreStateVersionView? minimumStateVersion});
  Future<TargetEvidencePageView> targetDetails(
      String profileId, TargetIdentityView target,
      {int pageSize = 2, CoreStateVersionView? minimumStateVersion});
  Future<TargetEvidencePageView> nextPage(TargetEvidencePageView previousPage);
  Future<TargetClearCommitView> clearTarget(TargetClearCommandView command,
      {NetPilotMutationHandle? resumeHandle});
  Future<TargetClearStatusView> queryClear(
      TargetClearCommandView command, NetPilotMutationHandle handle);
}

abstract interface class TargetEvidenceAddressClientPort {
  Future<TargetEvidencePageView> listAddress(
      String profileId, TargetAddressFilterView address,
      {CoreStateVersionView? minimumStateVersion});
}

abstract interface class TargetEvidenceClientProvider {
  TargetEvidenceClientPort? get targetEvidenceClient;
}

/// Preparation does not transmit a mutation. The durable UI coordinator must
/// save this exact command/handle before sending, and query only after reload.
abstract interface class PreparedTargetClearClientPort {
  NetPilotMutationHandle prepareClear(TargetClearCommandView command);
  Future<TargetClearCommitView> sendPreparedClear(
      TargetClearCommandView command, NetPilotMutationHandle handle,
      {required Future<void> Function(
              TargetClearCommandView, NetPilotMutationHandle)
          persistBeforeSend});
}

/// Only a validated historical REJECTED_TERMINAL receipt uses this type.
class TargetClearRejectedException extends NetPilotControlV1Exception {
  TargetClearRejectedException(super.message,
      {required common.ErrorCode code,
      required common.ErrorOrigin origin,
      required super.fieldViolations})
      : super.withFieldViolations(code: code, origin: origin, retryable: false);
}
