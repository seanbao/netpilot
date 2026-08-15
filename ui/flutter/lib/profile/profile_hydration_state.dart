import '../bridge/models.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'profile_action_state.dart';
import 'profile_workspace_state.dart';

enum ProfileHydrationPhase {
  catalog,
  detail,
  content,
  runtime,
  unknown,
}

enum ProfileHydrationStatus {
  catalogLoading,
  noActiveProfile,
  hydrating,
  ready,
  failed,
}

final class ProfileHydrationTarget {
  const ProfileHydrationTarget({
    required this.profileId,
    required this.sourceName,
    required this.engine,
    required this.configHash,
    required this.importedAt,
    required this.updatedAt,
    required this.expectedContentSha256,
    required this.expectedContentSizeBytes,
    required this.nodeCount,
    required this.proxyGroupCount,
    required this.ruleCount,
    required this.warningCount,
    required this.catalogStateVersion,
  });

  factory ProfileHydrationTarget.fromSummary({
    required ProfileSummaryView summary,
    required CoreStateVersionView catalogStateVersion,
  }) {
    return ProfileHydrationTarget(
      profileId: summary.id,
      sourceName: summary.sourceName,
      engine: summary.engine,
      configHash: summary.configHash,
      importedAt: summary.importedAt,
      updatedAt: summary.updatedAt,
      expectedContentSha256: summary.contentSha256,
      expectedContentSizeBytes: summary.contentSizeBytes,
      nodeCount: summary.nodeCount,
      proxyGroupCount: summary.proxyGroupCount,
      ruleCount: summary.ruleCount,
      warningCount: summary.warningCount,
      catalogStateVersion: catalogStateVersion,
    );
  }

  final String profileId;
  final String sourceName;
  final String engine;
  final String configHash;
  final int importedAt;
  final int updatedAt;
  final String expectedContentSha256;
  final int expectedContentSizeBytes;
  final int nodeCount;
  final int proxyGroupCount;
  final int ruleCount;
  final int warningCount;
  final CoreStateVersionView catalogStateVersion;

  bool matches({
    required ProfileSummaryView summary,
    required CoreStateVersionView catalogStateVersion,
  }) {
    return profileId == summary.id &&
        sourceName == summary.sourceName &&
        engine == summary.engine &&
        configHash == summary.configHash &&
        importedAt == summary.importedAt &&
        updatedAt == summary.updatedAt &&
        expectedContentSha256 == summary.contentSha256 &&
        expectedContentSizeBytes == summary.contentSizeBytes &&
        nodeCount == summary.nodeCount &&
        proxyGroupCount == summary.proxyGroupCount &&
        ruleCount == summary.ruleCount &&
        warningCount == summary.warningCount &&
        this.catalogStateVersion == catalogStateVersion;
  }

  @override
  bool operator ==(Object other) {
    return other is ProfileHydrationTarget &&
        other.profileId == profileId &&
        other.sourceName == sourceName &&
        other.engine == engine &&
        other.configHash == configHash &&
        other.importedAt == importedAt &&
        other.updatedAt == updatedAt &&
        other.expectedContentSha256 == expectedContentSha256 &&
        other.expectedContentSizeBytes == expectedContentSizeBytes &&
        other.nodeCount == nodeCount &&
        other.proxyGroupCount == proxyGroupCount &&
        other.ruleCount == ruleCount &&
        other.warningCount == warningCount &&
        other.catalogStateVersion == catalogStateVersion;
  }

  @override
  int get hashCode => Object.hash(
        profileId,
        sourceName,
        engine,
        configHash,
        importedAt,
        updatedAt,
        expectedContentSha256,
        expectedContentSizeBytes,
        nodeCount,
        proxyGroupCount,
        ruleCount,
        warningCount,
        catalogStateVersion,
      );
}

final class ProfileHydrationRetryTicket {
  const ProfileHydrationRetryTicket({
    required this.target,
    required this.attempt,
  }) : assert(attempt > 0);

  final ProfileHydrationTarget target;
  final int attempt;

  ProfileHydrationRetryTicket nextAttempt(int nextAttempt) {
    return ProfileHydrationRetryTicket(
      target: target,
      attempt: nextAttempt,
    );
  }

  @override
  bool operator ==(Object other) {
    return other is ProfileHydrationRetryTicket &&
        other.target == target &&
        other.attempt == attempt;
  }

  @override
  int get hashCode => Object.hash(target, attempt);
}

bool profileHydrationTargetMatchesWorkspace({
  required ProfileHydrationTarget target,
  required ProfileWorkspaceSnapshot workspace,
}) {
  if (workspace.catalogStateVersion != target.catalogStateVersion ||
      workspace.catalogActiveProfileId != target.profileId) {
    return false;
  }
  final hydratedProfileId = workspace.profile?.id;
  if (hydratedProfileId != null && hydratedProfileId != target.profileId) {
    return false;
  }
  for (final summary in workspace.profiles) {
    if (summary.id == target.profileId) {
      return target.matches(
        summary: summary,
        catalogStateVersion: workspace.catalogStateVersion!,
      );
    }
  }
  return false;
}

final class ProfileHydrationFailure implements Exception {
  const ProfileHydrationFailure({
    required this.phase,
    required this.cause,
    required this.stackTrace,
    this.target,
  });

  final ProfileHydrationPhase phase;
  final Object cause;
  final StackTrace stackTrace;
  final ProfileHydrationTarget? target;

  bool get retryable {
    if (target == null ||
        phase == ProfileHydrationPhase.catalog ||
        phase == ProfileHydrationPhase.unknown) {
      return false;
    }
    final error = cause;
    if (error is NetPilotControlV1Exception) {
      return error.retryable &&
          error.code != common.ErrorCode.ERROR_CODE_CONFLICT;
    }
    return true;
  }

  @override
  String toString() {
    final profileId = target?.profileId;
    final scope = profileId == null ? phase.name : '${phase.name}:$profileId';
    return 'ProfileHydrationFailure($scope): $cause';
  }
}

enum ProfileHydrationOutcomeKind {
  noActiveProfile,
  ready,
  failed,
}

final class ProfileHydrationOutcome {
  const ProfileHydrationOutcome._({
    required this.kind,
    this.target,
    this.update,
    this.failure,
  });

  const ProfileHydrationOutcome.noActiveProfile()
      : this._(kind: ProfileHydrationOutcomeKind.noActiveProfile);

  const ProfileHydrationOutcome.ready({
    required ProfileActionStateUpdate update,
    ProfileHydrationTarget? target,
  }) : this._(
          kind: ProfileHydrationOutcomeKind.ready,
          target: target,
          update: update,
        );

  factory ProfileHydrationOutcome.failed(ProfileHydrationFailure failure) {
    return ProfileHydrationOutcome._(
      kind: ProfileHydrationOutcomeKind.failed,
      target: failure.target,
      failure: failure,
    );
  }

  final ProfileHydrationOutcomeKind kind;
  final ProfileHydrationTarget? target;
  final ProfileActionStateUpdate? update;
  final ProfileHydrationFailure? failure;
}

final class ProfileHydrationState {
  const ProfileHydrationState._({
    required this.status,
    required this.phase,
    required this.attempt,
    this.catalogStateVersion,
    this.ticket,
    this.failure,
  });

  const ProfileHydrationState.catalogLoading({required int attempt})
      : this._(
          status: ProfileHydrationStatus.catalogLoading,
          phase: ProfileHydrationPhase.catalog,
          attempt: attempt,
        );

  const ProfileHydrationState.noActiveProfile({
    required int attempt,
    CoreStateVersionView? catalogStateVersion,
  }) : this._(
          status: ProfileHydrationStatus.noActiveProfile,
          phase: ProfileHydrationPhase.catalog,
          attempt: attempt,
          catalogStateVersion: catalogStateVersion,
        );

  factory ProfileHydrationState.hydrating({
    required ProfileHydrationRetryTicket ticket,
    ProfileHydrationPhase phase = ProfileHydrationPhase.detail,
  }) {
    return ProfileHydrationState._(
      status: ProfileHydrationStatus.hydrating,
      phase: phase,
      attempt: ticket.attempt,
      catalogStateVersion: ticket.target.catalogStateVersion,
      ticket: ticket,
    );
  }

  factory ProfileHydrationState.ready({
    required ProfileHydrationRetryTicket ticket,
  }) {
    return ProfileHydrationState._(
      status: ProfileHydrationStatus.ready,
      phase: ProfileHydrationPhase.runtime,
      attempt: ticket.attempt,
      catalogStateVersion: ticket.target.catalogStateVersion,
      ticket: ticket,
    );
  }

  factory ProfileHydrationState.failed({
    required int attempt,
    required ProfileHydrationFailure failure,
    ProfileHydrationRetryTicket? ticket,
  }) {
    return ProfileHydrationState._(
      status: ProfileHydrationStatus.failed,
      phase: failure.phase,
      attempt: attempt,
      catalogStateVersion: ticket?.target.catalogStateVersion,
      ticket: ticket,
      failure: failure,
    );
  }

  final ProfileHydrationStatus status;
  final ProfileHydrationPhase phase;
  final int attempt;
  final CoreStateVersionView? catalogStateVersion;
  final ProfileHydrationRetryTicket? ticket;
  final ProfileHydrationFailure? failure;

  bool get canRetry => ticket != null && failure?.retryable == true;
}
