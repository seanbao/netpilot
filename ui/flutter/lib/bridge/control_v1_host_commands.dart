import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import 'control_v1_errors.dart';
import 'models.dart';

final class HostCommandTerminalErrorView {
  HostCommandTerminalErrorView({
    required this.code,
    required this.origin,
    required this.message,
    required Map<String, String> fieldViolations,
  }) : fieldViolations = Map<String, String>.unmodifiable(fieldViolations);

  final common.ErrorCode code;
  final common.ErrorOrigin origin;
  final String message;
  final Map<String, String> fieldViolations;
}

/// One durable platform-host command observation.
///
/// [hostStateVersion] is only comparable with other Host versions. It must
/// never be compared with a Core `StateVersion`.
final class HostCommandReceiptView {
  const HostCommandReceiptView({
    required this.handle,
    required this.state,
    required this.phase,
    required this.replayed,
    required this.targetTunnel,
    required this.updatedAt,
    required this.terminalAt,
    required this.terminalError,
    required this.hostStateVersion,
  });

  final NetPilotMutationHandle handle;
  final common.MutationState state;
  final HostCommandPhaseView phase;
  final bool replayed;
  final TunnelSessionCursorView? targetTunnel;
  final int updatedAt;
  final int terminalAt;
  final HostCommandTerminalErrorView? terminalError;
  final HostStateVersionView hostStateVersion;

  bool get isTerminal => switch (state) {
        common.MutationState.MUTATION_STATE_COMMITTED ||
        common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
        common.MutationState.MUTATION_STATE_OUTCOME_EVICTED ||
        common.MutationState.MUTATION_STATE_EXPIRED =>
          true,
        _ => false,
      };
}

/// Returns whether [current] preserves an already-terminal durable outcome.
///
/// Once the Host publishes a durable terminal command, its state, terminal
/// timestamp, and structured error are immutable. The only projections are a
/// canonical expiry and the monotonic observation time of a synthetic evicted
/// result. Non-terminal [prior] receipts have no terminal outcome to preserve.
bool hostCommandPreservesTerminalOutcome(
  HostCommandReceiptView current,
  HostCommandReceiptView prior,
) =>
    !prior.isTerminal ||
    _isCanonicalExpiryProjection(current, prior) ||
    _isOutcomeEvictedObservationAdvance(current, prior) ||
    current.state == prior.state &&
        current.terminalAt == prior.terminalAt &&
        _sameHostCommandTerminalError(
          current.terminalError,
          prior.terminalError,
        );

/// Returns whether a command's tunnel binding follows its documented
/// operation-specific path.
///
/// Every operation except StartTunnel keeps one immutable compare-and-set
/// target. StartTunnel begins with that baseline and may advance exactly once,
/// in a newer Host snapshot, to the newly allocated successor session.
bool hostCommandTargetProgresses(
  HostCommandReceiptView current,
  HostCommandReceiptView prior,
) {
  final startCommand =
      prior.handle.operation == common.Operation.OPERATION_START_TUNNEL &&
          current.handle.operation == common.Operation.OPERATION_START_TUNNEL;
  if (current.targetTunnel == prior.targetTunnel) {
    if (startCommand &&
        prior.phase == HostCommandPhaseView.preparing &&
        (current.phase == HostCommandPhaseView.waitingExternal ||
            current.phase == HostCommandPhaseView.dispatched ||
            current.state == common.MutationState.MUTATION_STATE_COMMITTED)) {
      return false;
    }
    return current.targetTunnel == null ||
        current.targetTunnel!.updatedAt <= current.updatedAt;
  }
  if (_isIdentityOnlyTerminalAfterRetention(current, prior)) {
    return true;
  }
  return startCommand &&
      prior.phase == HostCommandPhaseView.preparing &&
      current.phase != HostCommandPhaseView.preparing &&
      current.hostStateVersion != prior.hostStateVersion &&
      current.hostStateVersion.covers(prior.hostStateVersion) &&
      current.updatedAt > prior.updatedAt &&
      current.targetTunnel != null &&
      current.targetTunnel!.updatedAt <= current.updatedAt &&
      _isSuccessorTunnelCursor(
        current.targetTunnel,
        prior.targetTunnel,
      );
}

bool _isIdentityOnlyTerminalAfterRetention(
  HostCommandReceiptView current,
  HostCommandReceiptView prior,
) =>
    !prior.isTerminal &&
    current.hostStateVersion != prior.hostStateVersion &&
    current.hostStateVersion.covers(prior.hostStateVersion) &&
    current.targetTunnel == null &&
    current.phase == HostCommandPhaseView.settled &&
    current.terminalError == null &&
    current.updatedAt == current.terminalAt &&
    current.updatedAt >= prior.updatedAt &&
    (current.state == common.MutationState.MUTATION_STATE_OUTCOME_EVICTED &&
            current.updatedAt >= current.handle.createdUnixMs &&
            current.updatedAt < current.handle.expiresUnixMs ||
        current.state == common.MutationState.MUTATION_STATE_EXPIRED &&
            current.updatedAt == current.handle.expiresUnixMs);

/// Validates a StartTunnel receipt against the request's immutable admission
/// baseline, including an exact replay observed after successor allocation.
bool hostCommandTargetsStartAdmissionBaseline(
  HostCommandReceiptView command,
  TunnelSessionCursorView? baseline,
) {
  final target = command.targetTunnel;
  if (command.handle.operation != common.Operation.OPERATION_START_TUNNEL ||
      target != null && target.updatedAt > command.updatedAt) {
    return false;
  }
  final successor = _isSuccessorTunnelCursor(target, baseline);
  return switch (command.phase) {
    HostCommandPhaseView.preparing => target == baseline,
    HostCommandPhaseView.waitingExternal ||
    HostCommandPhaseView.dispatched =>
      successor,
    HostCommandPhaseView.settled =>
      command.state == common.MutationState.MUTATION_STATE_COMMITTED
          ? successor
          : target == baseline || successor,
  };
}

/// Same-version observations must remain stable except for the replay marker,
/// canonical clock-derived expiry, and a synthetic evicted observation time.
bool hostCommandPreservesSameVersionProjection(
  HostCommandReceiptView current,
  HostCommandReceiptView prior,
) {
  if (current.hostStateVersion != prior.hostStateVersion) {
    return true;
  }
  if (_sameHostCommandHandle(current.handle, prior.handle) &&
      current.state == prior.state &&
      current.phase == prior.phase &&
      current.targetTunnel == prior.targetTunnel &&
      current.updatedAt == prior.updatedAt &&
      current.terminalAt == prior.terminalAt &&
      _sameHostCommandTerminalError(
        current.terminalError,
        prior.terminalError,
      )) {
    return true;
  }
  return _isCanonicalExpiryProjection(current, prior) ||
      _isOutcomeEvictedObservationAdvance(current, prior);
}

bool _isCanonicalExpiryProjection(
  HostCommandReceiptView current,
  HostCommandReceiptView prior,
) {
  if (!_sameHostCommandHandle(current.handle, prior.handle) ||
      !current.hostStateVersion.covers(prior.hostStateVersion) ||
      current.state != common.MutationState.MUTATION_STATE_EXPIRED ||
      prior.state == common.MutationState.MUTATION_STATE_EXPIRED ||
      current.phase != HostCommandPhaseView.settled ||
      current.targetTunnel != prior.targetTunnel ||
      current.terminalError != null ||
      current.updatedAt != current.terminalAt ||
      current.updatedAt < prior.updatedAt) {
    return false;
  }
  if (prior.state == common.MutationState.MUTATION_STATE_OUTCOME_EVICTED) {
    return current.terminalAt == current.handle.expiresUnixMs;
  }
  return !prior.isTerminal &&
      current.terminalAt == current.handle.expiresUnixMs;
}

bool _isOutcomeEvictedObservationAdvance(
  HostCommandReceiptView current,
  HostCommandReceiptView prior,
) =>
    _sameHostCommandHandle(current.handle, prior.handle) &&
    current.hostStateVersion.covers(prior.hostStateVersion) &&
    current.state == common.MutationState.MUTATION_STATE_OUTCOME_EVICTED &&
    prior.state == common.MutationState.MUTATION_STATE_OUTCOME_EVICTED &&
    current.phase == HostCommandPhaseView.settled &&
    prior.phase == HostCommandPhaseView.settled &&
    current.targetTunnel == null &&
    prior.targetTunnel == null &&
    current.terminalError == null &&
    prior.terminalError == null &&
    current.updatedAt == current.terminalAt &&
    prior.updatedAt == prior.terminalAt &&
    current.updatedAt >= prior.updatedAt &&
    current.updatedAt >= current.handle.createdUnixMs &&
    current.updatedAt < current.handle.expiresUnixMs;

bool _isSuccessorTunnelCursor(
  TunnelSessionCursorView? successor,
  TunnelSessionCursorView? baseline,
) {
  if (successor == null || successor.revision != 1) {
    return false;
  }
  if (baseline == null) {
    return successor.generation == 1 && successor.updatedAt > 0;
  }
  return baseline.generation < 0x7fffffffffffffff &&
      successor.opaqueId != baseline.opaqueId &&
      successor.generation == baseline.generation + 1 &&
      successor.updatedAt > baseline.updatedAt;
}

bool _sameHostCommandHandle(
  NetPilotMutationHandle left,
  NetPilotMutationHandle right,
) =>
    left.logicalId == right.logicalId &&
    left.operation == right.operation &&
    left.payloadFingerprint == right.payloadFingerprint &&
    left.createdUnixMs == right.createdUnixMs &&
    left.expiresUnixMs == right.expiresUnixMs;

bool _sameHostCommandTerminalError(
  HostCommandTerminalErrorView? left,
  HostCommandTerminalErrorView? right,
) =>
    identical(left, right) ||
    left != null &&
        right != null &&
        left.code == right.code &&
        left.origin == right.origin &&
        left.message == right.message &&
        _sameStringMap(left.fieldViolations, right.fieldViolations);

bool _sameStringMap(Map<String, String> left, Map<String, String> right) =>
    left.length == right.length &&
    left.entries.every((entry) => right[entry.key] == entry.value);

final class UpdateUiPreferencesCommit {
  const UpdateUiPreferencesCommit({
    required this.preferences,
    required this.command,
  });

  final UiPreferencesView preferences;
  final HostCommandReceiptView command;
}

final class ApplyTunnelPreferencesCommit {
  const ApplyTunnelPreferencesCommit({
    required this.preferences,
    required this.command,
    required this.tunnel,
  });

  final UiPreferencesView preferences;
  final HostCommandReceiptView command;
  final HostTunnelSnapshotView tunnel;
}

final class HostTunnelCommandCommit {
  const HostTunnelCommandCommit({
    required this.command,
    required this.tunnel,
  });

  final HostCommandReceiptView command;
  final HostTunnelSnapshotView tunnel;
}

final class RecoverTunnelSessionCommit {
  const RecoverTunnelSessionCommit({
    required this.command,
    required this.tunnel,
    required this.evidence,
  });

  final HostCommandReceiptView command;
  final HostTunnelSnapshotView tunnel;
  final TunnelSessionRecoveryEvidenceView? evidence;
}

final class HostCommandRecoveryPage {
  HostCommandRecoveryPage({
    required Iterable<HostCommandReceiptView> commands,
    required this.nextPageToken,
    required this.dedupeFloorUnixMs,
    required this.snapshotVersion,
    required this.snapshotUnixMs,
  }) : commands = List<HostCommandReceiptView>.unmodifiable(commands);

  final List<HostCommandReceiptView> commands;
  final String nextPageToken;
  final int dedupeFloorUnixMs;
  final HostStateVersionView snapshotVersion;
  final int snapshotUnixMs;
}
