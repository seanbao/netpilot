import 'dart:convert';

import 'package:crypto/crypto.dart';

import '../bridge/control_v1_errors.dart';
import '../bridge/models.dart';

enum ProfileMutationOperation {
  save,
  activate,
  rename,
  delete,
}

/// Immutable identity of one user-requested profile mutation.
///
/// Save content is represented by a digest so a pending recovery does not
/// retain an additional plaintext copy of the profile configuration.
class ProfileMutationIntent {
  const ProfileMutationIntent._({
    required this.operation,
    required this.profileId,
    required this.sourceName,
    required this.contentDigest,
    required this.nextTabIndex,
    required this.catalogOwner,
  });

  factory ProfileMutationIntent.save({
    required String content,
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    required int? nextTabIndex,
    RoutingPolicyReconcileDecisionView? routingPolicyReconcile,
  }) {
    return ProfileMutationIntent._save(
      contentIdentity: <Object?>['inline', content],
      sourceName: sourceName,
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      nextTabIndex: nextTabIndex,
      routingPolicyReconcile: routingPolicyReconcile,
    );
  }

  factory ProfileMutationIntent.saveStaged({
    required ProfileContentDescriptorView contentDescriptor,
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    required int? nextTabIndex,
  }) {
    return ProfileMutationIntent._save(
      contentIdentity: <Object?>[
        'staged',
        contentDescriptor.contentSizeBytes,
        contentDescriptor.contentSha256,
      ],
      sourceName: sourceName,
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      nextTabIndex: nextTabIndex,
      routingPolicyReconcile: null,
    );
  }

  factory ProfileMutationIntent._save({
    required List<Object?> contentIdentity,
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    required int? nextTabIndex,
    required RoutingPolicyReconcileDecisionView? routingPolicyReconcile,
  }) {
    final normalizedProfileId = profileId?.trim() ?? '';
    final digest = sha256.convert(
      utf8.encode(
        jsonEncode(
          <Object?>[
            normalizedProfileId,
            sourceName,
            contentIdentity,
            expectedProfileContentSha256,
            nextTabIndex,
            routingPolicyReconcile?.identity,
          ],
        ),
      ),
    );
    return ProfileMutationIntent._(
      operation: ProfileMutationOperation.save,
      profileId: normalizedProfileId,
      sourceName: sourceName,
      contentDigest: digest.toString(),
      nextTabIndex: nextTabIndex,
      catalogOwner: null,
    );
  }

  const ProfileMutationIntent.activate(String profileId)
      : this._(
          operation: ProfileMutationOperation.activate,
          profileId: profileId,
          sourceName: '',
          contentDigest: '',
          nextTabIndex: null,
          catalogOwner: null,
        );

  factory ProfileMutationIntent.rename(
    ProfileCatalogMutationOwnerView owner,
    String sourceName,
  ) =>
      ProfileMutationIntent._(
        operation: ProfileMutationOperation.rename,
        profileId: owner.summary.id,
        sourceName: sourceName,
        contentDigest: '',
        nextTabIndex: null,
        catalogOwner: owner,
      );

  factory ProfileMutationIntent.delete(
    ProfileCatalogMutationOwnerView owner,
  ) =>
      ProfileMutationIntent._(
        operation: ProfileMutationOperation.delete,
        profileId: owner.summary.id,
        sourceName: '',
        contentDigest: '',
        nextTabIndex: null,
        catalogOwner: owner,
      );

  final ProfileMutationOperation operation;
  final String profileId;
  final String sourceName;
  final String contentDigest;
  final int? nextTabIndex;
  final ProfileCatalogMutationOwnerView? catalogOwner;

  @override
  bool operator ==(Object other) =>
      other is ProfileMutationIntent &&
      operation == other.operation &&
      profileId == other.profileId &&
      sourceName == other.sourceName &&
      contentDigest == other.contentDigest &&
      nextTabIndex == other.nextTabIndex &&
      catalogOwner == other.catalogOwner;

  @override
  int get hashCode => Object.hash(
        operation,
        profileId,
        sourceName,
        contentDigest,
        nextTabIndex,
        catalogOwner,
      );

  @override
  String toString() {
    final target = profileId.isEmpty ? sourceName : profileId;
    return '${operation.name}($target)';
  }
}

sealed class ProfileMutationRecoveryState {
  const ProfileMutationRecoveryState(this.intent);

  final ProfileMutationIntent intent;
}

final class ProfileMutationInFlight extends ProfileMutationRecoveryState {
  const ProfileMutationInFlight(
    super.intent, {
    this.resumeHandle,
  });

  final NetPilotMutationHandle? resumeHandle;
}

final class ProfileMutationNeedsResume extends ProfileMutationRecoveryState {
  const ProfileMutationNeedsResume({
    required ProfileMutationIntent intent,
    required this.handle,
    required this.cause,
  }) : super(intent);

  final NetPilotMutationHandle handle;
  final NetPilotMutationPendingException cause;
}

/// The mutation receipt is COMMITTED. Only authoritative reads and local
/// state application may be retried from this state.
final class CommittedNeedsHydration extends ProfileMutationRecoveryState {
  const CommittedNeedsHydration({
    required ProfileMutationIntent intent,
    required this.commit,
    this.stage = 'committed',
    this.cause,
  }) : super(intent);

  final ProfileMutationCommit commit;
  String get profileId => commit.profileId;
  final String stage;
  final Object? cause;

  CommittedNeedsHydration failedAt(String nextStage, Object error) {
    return CommittedNeedsHydration(
      intent: intent,
      commit: commit,
      stage: nextStage,
      cause: error,
    );
  }
}

enum ProfileMutationRecoveryClaimKind {
  newMutation,
  resumeMutation,
  hydrateCommitted,
}

class ProfileMutationRecoveryClaim {
  const ProfileMutationRecoveryClaim._({
    required this.kind,
    this.resumeHandle,
    this.committed,
  });

  const ProfileMutationRecoveryClaim.newMutation()
      : this._(kind: ProfileMutationRecoveryClaimKind.newMutation);

  const ProfileMutationRecoveryClaim.resume(NetPilotMutationHandle handle)
      : this._(
          kind: ProfileMutationRecoveryClaimKind.resumeMutation,
          resumeHandle: handle,
        );

  const ProfileMutationRecoveryClaim.hydrate(
    CommittedNeedsHydration state,
  ) : this._(
          kind: ProfileMutationRecoveryClaimKind.hydrateCommitted,
          committed: state,
        );

  final ProfileMutationRecoveryClaimKind kind;
  final NetPilotMutationHandle? resumeHandle;
  final CommittedNeedsHydration? committed;

  bool get requiresMutation =>
      kind != ProfileMutationRecoveryClaimKind.hydrateCommitted;
}

/// A fail-closed error raised when recovery for one mutation prevents a new
/// intent from replacing it, or when committed hydration fails.
class ProfileMutationRecoveryException implements Exception {
  const ProfileMutationRecoveryException({
    required this.pending,
    required this.attempted,
    required this.cause,
  });

  final ProfileMutationRecoveryState pending;
  final ProfileMutationIntent attempted;
  final Object cause;

  @override
  String toString() =>
      'profile mutation recovery for ${pending.intent} blocks $attempted: $cause';
}

/// Uniform typed failure for every post-COMMIT read/assert/apply stage.
class ProfilePostCommitHydrationException
    extends ProfileMutationRecoveryException {
  ProfilePostCommitHydrationException({
    required CommittedNeedsHydration pending,
    required super.cause,
  }) : super(
          pending: pending,
          attempted: pending.intent,
        );

  CommittedNeedsHydration get hydration => pending as CommittedNeedsHydration;

  String get profileId => hydration.profileId;
  String get stage => hydration.stage;

  @override
  String toString() =>
      'profile $profileId was committed but $stage hydration failed: $cause';
}

/// Process-local state machine shared by all profile mutation workflows.
///
/// State transitions are synchronous so two async UI actions cannot both
/// claim permission to issue a mutation before either reaches its first await.
class ProfileMutationRecoveryCoordinator {
  ProfileMutationRecoveryState? _pending;

  ProfileMutationRecoveryState? get pending => _pending;

  ProfileMutationRecoveryClaim claim(ProfileMutationIntent intent) {
    final pending = _pending;
    if (pending == null) {
      _pending = ProfileMutationInFlight(intent);
      return const ProfileMutationRecoveryClaim.newMutation();
    }
    if (pending.intent != intent) {
      throw ProfileMutationRecoveryException(
        pending: pending,
        attempted: intent,
        cause: StateError(
          'finish pending ${pending.intent} recovery before starting $intent',
        ),
      );
    }
    if (pending is ProfileMutationNeedsResume) {
      _pending = ProfileMutationInFlight(
        intent,
        resumeHandle: pending.handle,
      );
      return ProfileMutationRecoveryClaim.resume(pending.handle);
    }
    if (pending is CommittedNeedsHydration) {
      return ProfileMutationRecoveryClaim.hydrate(pending);
    }
    throw ProfileMutationRecoveryException(
      pending: pending,
      attempted: intent,
      cause: StateError('the same mutation is already in flight'),
    );
  }

  void mutationNeedsResume(
    ProfileMutationIntent intent,
    NetPilotMutationPendingException error,
  ) {
    final inFlight = _requireInFlight(intent);
    final priorHandle = inFlight.resumeHandle;
    final next = ProfileMutationNeedsResume(
      intent: intent,
      handle: priorHandle ?? error.handle,
      cause: error,
    );
    _pending = next;
    if (priorHandle != null && !_sameHandle(priorHandle, error.handle)) {
      throw ProfileMutationRecoveryException(
        pending: next,
        attempted: intent,
        cause: StateError(
          'resumed mutation returned a different recovery handle',
        ),
      );
    }
  }

  CommittedNeedsHydration mutationCommitted(
    ProfileMutationIntent intent,
    ProfileMutationCommit commit,
  ) {
    _requireInFlight(intent);
    final committed = CommittedNeedsHydration(
      intent: intent,
      commit: commit,
    );
    _pending = committed;
    return committed;
  }

  void mutationFailed(ProfileMutationIntent intent) {
    _requireInFlight(intent);
    _pending = null;
  }

  Never hydrationFailed(
    ProfileMutationIntent intent, {
    required String stage,
    required Object error,
    required StackTrace stackTrace,
  }) {
    final committed = requireCommitted(intent).failedAt(stage, error);
    _pending = committed;
    Error.throwWithStackTrace(
      ProfilePostCommitHydrationException(
        pending: committed,
        cause: error,
      ),
      stackTrace,
    );
  }

  CommittedNeedsHydration requireCommitted(ProfileMutationIntent intent) {
    final pending = _pending;
    if (pending is! CommittedNeedsHydration || pending.intent != intent) {
      throw StateError('$intent does not own committed hydration state');
    }
    return pending;
  }

  void complete(ProfileMutationIntent intent) {
    requireCommitted(intent);
    _pending = null;
  }

  ProfileMutationInFlight _requireInFlight(ProfileMutationIntent intent) {
    final pending = _pending;
    if (pending is! ProfileMutationInFlight || pending.intent != intent) {
      throw StateError('$intent does not own in-flight mutation state');
    }
    return pending;
  }

  bool _sameHandle(
    NetPilotMutationHandle left,
    NetPilotMutationHandle right,
  ) {
    return left.logicalId == right.logicalId &&
        left.operation == right.operation &&
        left.payloadFingerprint == right.payloadFingerprint &&
        left.createdUnixMs == right.createdUnixMs &&
        left.expiresUnixMs == right.expiresUnixMs;
  }
}
