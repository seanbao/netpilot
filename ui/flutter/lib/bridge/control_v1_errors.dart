import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import 'models.dart';

enum SubscriptionHttpFailure {
  auth('HTTP_AUTH'),
  notFound('HTTP_NOT_FOUND'),
  rateLimited('HTTP_RATE_LIMITED'),
  serverError('HTTP_SERVER_ERROR');

  const SubscriptionHttpFailure(this.wireName);
  final String wireName;

  static SubscriptionHttpFailure? fromMetadata(String? value) {
    for (final failure in values) {
      if (value == failure.wireName) return failure;
    }
    return null;
  }
}

class NetPilotControlV1Exception implements Exception {
  const NetPilotControlV1Exception(
    this.message, {
    this.code,
    this.origin,
    this.retryable = false,
    this.activityRequestBrokerCode,
    this.subscriptionHttpFailure,
  }) : fieldViolations = const {};

  NetPilotControlV1Exception.withFieldViolations(
    this.message, {
    this.code,
    this.origin,
    this.retryable = false,
    this.activityRequestBrokerCode,
    this.subscriptionHttpFailure,
    required Map<String, String> fieldViolations,
  }) : fieldViolations = Map<String, String>.unmodifiable(fieldViolations);

  final String message;
  final common.ErrorCode? code;
  final common.ErrorOrigin? origin;
  final bool retryable;

  /// Stable Host Activity failure code, preserved independently of display text.
  final String? activityRequestBrokerCode;
  final SubscriptionHttpFailure? subscriptionHttpFailure;
  final Map<String, String> fieldViolations;

  @override
  String toString() => message;
}

final class NotificationPermissionRequestCancelled
    extends NetPilotControlV1Exception {
  const NotificationPermissionRequestCancelled()
      : super('notification permission request was cancelled', retryable: true);
}

final class NotificationPermissionRequestTimedOut
    extends NetPilotControlV1Exception {
  const NotificationPermissionRequestTimedOut()
      : super('notification permission request expired',
            code: common.ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
            retryable: true);
}

/// Polling stopped while the picker was still pending. The host has not
/// confirmed expiry or cancellation of this request.
final class ProfileFilePickerTimedOut extends NetPilotControlV1Exception {
  const ProfileFilePickerTimedOut()
      : super('profile file request exceeded its bounded query budget',
            retryable: true);
}

/// A validated terminal OP211 receipt confirms that this picker expired.
final class ProfileFilePickerExpired extends NetPilotControlV1Exception {
  const ProfileFilePickerExpired()
      : super('profile file request ended as expired',
            code: common.ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
            origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST);
}

/// Stable reference for one logical mutation across request retries and
/// process recovery. The protobuf value is cloned on both input and output so
/// callers cannot mutate the identity retained by the client.
class NetPilotMutationHandle {
  NetPilotMutationHandle(common.MutationRef ref) : _ref = ref.clone();

  final common.MutationRef _ref;

  String get logicalId => _ref.logicalId;
  common.Operation get operation => _ref.operation;
  String get payloadFingerprint => _ref.payloadFingerprint;
  int get createdUnixMs => _ref.createdUnixMs.toInt();
  int get expiresUnixMs => _ref.expiresUnixMs.toInt();

  common.MutationRef toProto() => _ref.clone();
}

/// The transport lost a definitive terminal outcome. Retrying or querying
/// must reuse [handle]; creating a new logical mutation may duplicate effects.
class NetPilotMutationPendingException extends NetPilotControlV1Exception {
  const NetPilotMutationPendingException({
    required this.handle,
    required String message,
    bool retryable = true,
  }) : super(message, retryable: retryable);

  final NetPilotMutationHandle handle;
}

class NetPilotMutationStatus {
  const NetPilotMutationStatus({
    required this.handle,
    required this.state,
    required this.stateVersion,
    required this.terminalUnixMs,
  });

  final NetPilotMutationHandle handle;
  final common.MutationState state;
  final CoreStateVersionView? stateVersion;
  final int terminalUnixMs;

  bool get isTerminal =>
      state == common.MutationState.MUTATION_STATE_COMMITTED ||
      state == common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
      state == common.MutationState.MUTATION_STATE_OUTCOME_EVICTED ||
      state == common.MutationState.MUTATION_STATE_EXPIRED;
}

/// Compact, durable result returned by a Core runtime mutation.
///
/// Runtime configuration is deliberately not embedded here. Callers must
/// hydrate it with a separate typed read and correlate the returned profile
/// and state version before applying UI state.
class RuntimeMutationCommit {
  const RuntimeMutationCommit({
    required this.profileId,
    required this.handle,
    required this.stateVersion,
  });

  final String profileId;
  final NetPilotMutationHandle handle;
  final CoreStateVersionView stateVersion;
}

/// The durable selector intent and its control revision.
final class SelectorGroupSelectionCommit extends RuntimeMutationCommit {
  const SelectorGroupSelectionCommit({
    required super.profileId,
    required super.handle,
    required super.stateVersion,
    required this.controlRevision,
    required this.appliesToNewConnections,
    required this.closeExistingConnections,
  });

  final BigInt controlRevision;
  final bool appliesToNewConnections;
  final bool closeExistingConnections;
}

/// Durable result of one committed profile mutation.
///
/// The compact receipt is the causal fence for every authoritative profile
/// catalog read that follows the mutation. It deliberately carries no profile
/// content or catalog projection.
final class ProfileMutationCommit {
  factory ProfileMutationCommit({
    required String profileId,
    required NetPilotMutationHandle handle,
    required CoreStateVersionView stateVersion,
  }) {
    final logicalId = _profileMutationLogicalIdPattern.firstMatch(
      handle.logicalId,
    );
    final createdAt = int.tryParse(logicalId?.group(1) ?? '');
    final expiresAt = int.tryParse(logicalId?.group(2) ?? '');
    final nonce = logicalId?.group(3);
    if (profileId.isEmpty ||
        profileId.trim() != profileId ||
        profileId.length > 256 ||
        !_profileMutationOperations.contains(handle.operation) ||
        logicalId == null ||
        createdAt == null ||
        expiresAt == null ||
        nonce == _zeroProfileMutationNonce ||
        createdAt != handle.createdUnixMs ||
        expiresAt != handle.expiresUnixMs ||
        createdAt <= 0 ||
        expiresAt <= createdAt ||
        expiresAt - createdAt > _profileMutationRecoveryHorizonMs ||
        !_profileMutationPayloadFingerprintPattern.hasMatch(
          handle.payloadFingerprint,
        )) {
      throw const FormatException('Profile mutation commit is invalid');
    }
    return ProfileMutationCommit._(
      profileId: profileId,
      handle: handle,
      stateVersion: stateVersion,
    );
  }

  const ProfileMutationCommit._({
    required this.profileId,
    required this.handle,
    required this.stateVersion,
  });

  final String profileId;
  final NetPilotMutationHandle handle;
  final CoreStateVersionView stateVersion;
}

const _profileMutationRecoveryHorizonMs = 30 * 24 * 60 * 60 * 1000;
const _zeroProfileMutationNonce = '00000000000000000000000000000000';
final RegExp _profileMutationLogicalIdPattern =
    RegExp(r'^m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$');
final RegExp _profileMutationPayloadFingerprintPattern =
    RegExp(r'^sha256:[0-9a-f]{64}$');
const _profileMutationOperations = <common.Operation>{
  common.Operation.OPERATION_SAVE_PROFILE,
  common.Operation.OPERATION_ACTIVATE_PROFILE,
  common.Operation.OPERATION_RENAME_PROFILE,
  common.Operation.OPERATION_DELETE_PROFILE,
};

class NetPilotMutationRecoveryPage {
  NetPilotMutationRecoveryPage({
    required Iterable<NetPilotMutationStatus> mutations,
    required this.nextPageToken,
    required this.dedupeFloorUnixMs,
    required this.snapshotVersion,
    required this.snapshotUnixMs,
  }) : mutations = List<NetPilotMutationStatus>.unmodifiable(mutations);

  final List<NetPilotMutationStatus> mutations;
  final String nextPageToken;
  final int dedupeFloorUnixMs;
  final CoreStateVersionView snapshotVersion;
  final int snapshotUnixMs;
}
