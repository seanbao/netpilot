import 'dart:convert';

import 'package:crypto/crypto.dart';

import '../app_operation_state.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/models.dart';
import '../diagnostics/tunnel_action_state.dart';
import '../profile/profile_workspace_state.dart';

enum RuntimeMutationOperation {
  upsertPolicy,
  upsertRule,
  deleteRule,
  clearDecisionCache,
  restoreDecisionCache,
  clearDiagnostics,
}

/// Immutable UI intent identity used to decide whether a pending logical Core
/// mutation may be explicitly resumed. Ordinary same-payload calls are new
/// intents once the previous workflow has completed.
class RuntimeMutationIntent {
  RuntimeMutationIntent({
    required this.operation,
    required this.profileId,
    required Object payload,
  }) : payloadDigest =
            sha256.convert(utf8.encode(jsonEncode(payload))).toString();

  final RuntimeMutationOperation operation;
  final String profileId;
  final String payloadDigest;

  @override
  bool operator ==(Object other) =>
      other is RuntimeMutationIntent &&
      operation == other.operation &&
      profileId == other.profileId &&
      payloadDigest == other.payloadDigest;

  @override
  int get hashCode => Object.hash(operation, profileId, payloadDigest);

  @override
  String toString() => '${operation.name}($profileId)';
}

sealed class RuntimeMutationRecoveryState {
  const RuntimeMutationRecoveryState(this.intent);

  final RuntimeMutationIntent intent;
}

final class RuntimeMutationInFlight extends RuntimeMutationRecoveryState {
  const RuntimeMutationInFlight(super.intent, {this.resumeHandle});

  final NetPilotMutationHandle? resumeHandle;
}

final class RuntimeMutationNeedsResume extends RuntimeMutationRecoveryState {
  const RuntimeMutationNeedsResume({
    required RuntimeMutationIntent intent,
    required this.handle,
    required this.cause,
  }) : super(intent);

  final NetPilotMutationHandle handle;
  final NetPilotMutationPendingException cause;
}

final class RuntimeCommittedNeedsHydration
    extends RuntimeMutationRecoveryState {
  const RuntimeCommittedNeedsHydration({
    required RuntimeMutationIntent intent,
    required this.commit,
    this.stage = 'committed',
    this.cause,
  }) : super(intent);

  final RuntimeMutationCommit commit;
  final String stage;
  final Object? cause;

  RuntimeCommittedNeedsHydration failedAt(String stage, Object cause) {
    return RuntimeCommittedNeedsHydration(
      intent: intent,
      commit: commit,
      stage: stage,
      cause: cause,
    );
  }
}

enum RuntimeMutationRecoveryClaimKind {
  newMutation,
  resumeMutation,
  hydrateCommitted,
}

class RuntimeMutationRecoveryClaim {
  const RuntimeMutationRecoveryClaim._({
    required this.kind,
    this.resumeHandle,
    this.committed,
  });

  const RuntimeMutationRecoveryClaim.newMutation()
      : this._(kind: RuntimeMutationRecoveryClaimKind.newMutation);

  const RuntimeMutationRecoveryClaim.resume(NetPilotMutationHandle handle)
      : this._(
          kind: RuntimeMutationRecoveryClaimKind.resumeMutation,
          resumeHandle: handle,
        );

  const RuntimeMutationRecoveryClaim.hydrate(
    RuntimeCommittedNeedsHydration committed,
  ) : this._(
          kind: RuntimeMutationRecoveryClaimKind.hydrateCommitted,
          committed: committed,
        );

  final RuntimeMutationRecoveryClaimKind kind;
  final NetPilotMutationHandle? resumeHandle;
  final RuntimeCommittedNeedsHydration? committed;

  bool get requiresMutation =>
      kind != RuntimeMutationRecoveryClaimKind.hydrateCommitted;
}

class RuntimeMutationRecoveryException implements Exception {
  const RuntimeMutationRecoveryException({
    required this.pending,
    required this.attempted,
    required this.cause,
  });

  final RuntimeMutationRecoveryState pending;
  final RuntimeMutationIntent attempted;
  final Object cause;

  @override
  String toString() =>
      'runtime mutation recovery for ${pending.intent} blocks $attempted: $cause';
}

class RuntimePostCommitHydrationException
    extends RuntimeMutationRecoveryException {
  RuntimePostCommitHydrationException({
    required RuntimeCommittedNeedsHydration pending,
    required super.cause,
  }) : super(pending: pending, attempted: pending.intent);

  RuntimeCommittedNeedsHydration get hydration =>
      pending as RuntimeCommittedNeedsHydration;
}

/// Process-local recovery state shared by all six runtime mutation workflows.
class RuntimeMutationRecoveryCoordinator {
  RuntimeMutationRecoveryState? _pending;

  RuntimeMutationRecoveryState? get pending => _pending;

  RuntimeMutationRecoveryClaim claim(RuntimeMutationIntent intent) {
    final pending = _pending;
    if (pending == null) {
      _pending = RuntimeMutationInFlight(intent);
      return const RuntimeMutationRecoveryClaim.newMutation();
    }
    if (pending.intent != intent) {
      throw RuntimeMutationRecoveryException(
        pending: pending,
        attempted: intent,
        cause: StateError('finish the pending runtime mutation first'),
      );
    }
    if (pending is RuntimeMutationNeedsResume) {
      _pending = RuntimeMutationInFlight(
        intent,
        resumeHandle: pending.handle,
      );
      return RuntimeMutationRecoveryClaim.resume(pending.handle);
    }
    if (pending is RuntimeCommittedNeedsHydration) {
      return RuntimeMutationRecoveryClaim.hydrate(pending);
    }
    throw RuntimeMutationRecoveryException(
      pending: pending,
      attempted: intent,
      cause: StateError('the same runtime mutation is already in flight'),
    );
  }

  void mutationNeedsResume(
    RuntimeMutationIntent intent,
    NetPilotMutationPendingException error,
  ) {
    final inFlight = _requireInFlight(intent);
    final handle = inFlight.resumeHandle ?? error.handle;
    final next = RuntimeMutationNeedsResume(
      intent: intent,
      handle: handle,
      cause: error,
    );
    _pending = next;
    if (inFlight.resumeHandle != null &&
        !_sameHandle(inFlight.resumeHandle!, error.handle)) {
      throw RuntimeMutationRecoveryException(
        pending: next,
        attempted: intent,
        cause: StateError('resumed mutation returned a different handle'),
      );
    }
  }

  RuntimeCommittedNeedsHydration mutationCommitted(
    RuntimeMutationIntent intent,
    RuntimeMutationCommit commit,
  ) {
    _requireInFlight(intent);
    final next = RuntimeCommittedNeedsHydration(
      intent: intent,
      commit: commit,
    );
    _pending = next;
    return next;
  }

  void mutationFailed(RuntimeMutationIntent intent) {
    _requireInFlight(intent);
    _pending = null;
  }

  Never hydrationFailed(
    RuntimeMutationIntent intent, {
    required String stage,
    required Object error,
    required StackTrace stackTrace,
  }) {
    final next = requireCommitted(intent).failedAt(stage, error);
    _pending = next;
    Error.throwWithStackTrace(
      RuntimePostCommitHydrationException(pending: next, cause: error),
      stackTrace,
    );
  }

  RuntimeCommittedNeedsHydration requireCommitted(
    RuntimeMutationIntent intent,
  ) {
    final pending = _pending;
    if (pending is! RuntimeCommittedNeedsHydration ||
        pending.intent != intent) {
      throw StateError('$intent does not own committed runtime hydration');
    }
    return pending;
  }

  void complete(RuntimeMutationIntent intent) {
    requireCommitted(intent);
    _pending = null;
  }

  RuntimeMutationInFlight _requireInFlight(RuntimeMutationIntent intent) {
    final pending = _pending;
    if (pending is! RuntimeMutationInFlight || pending.intent != intent) {
      throw StateError('$intent does not own in-flight runtime mutation');
    }
    return pending;
  }

  bool _sameHandle(
    NetPilotMutationHandle left,
    NetPilotMutationHandle right,
  ) =>
      left.logicalId == right.logicalId &&
      left.operation == right.operation &&
      left.payloadFingerprint == right.payloadFingerprint &&
      left.createdUnixMs == right.createdUnixMs &&
      left.expiresUnixMs == right.expiresUnixMs;
}

class RuntimeConfigMutationSaveUpdate {
  const RuntimeConfigMutationSaveUpdate({
    required this.workspace,
    required this.hydratedConfig,
    required this.uiUpdate,
    required this.committedVersion,
    required this.completeHydration,
  });

  factory RuntimeConfigMutationSaveUpdate.fromHydratedConfig({
    required ProfileWorkspaceSnapshot current,
    required RuntimeConfigView config,
    required CoreStateVersionView committedVersion,
    required void Function() completeHydration,
  }) {
    if (!runtimeMutationHydrationCoversWorkspace(
      current: current,
      config: config,
    )) {
      throw StateError(
        'runtime mutation hydration does not cover the current workspace',
      );
    }
    return RuntimeConfigMutationSaveUpdate(
      workspace: current.updateRuntimeConfig(config),
      hydratedConfig: config,
      uiUpdate: const RuntimeMutationUiUpdate.coreCommitted(),
      committedVersion: committedVersion,
      completeHydration: completeHydration,
    );
  }

  final ProfileWorkspaceSnapshot workspace;
  final RuntimeConfigView hydratedConfig;
  final RuntimeMutationUiUpdate uiUpdate;
  final CoreStateVersionView committedVersion;
  final void Function() completeHydration;

  bool get shouldDismissNotice => uiUpdate.shouldDismissNotice;

  RuntimeConfigMutationSaveUpdate? rebaseOnto(
    ProfileWorkspaceSnapshot current,
  ) {
    if (!runtimeMutationHydrationCoversWorkspace(
      current: current,
      config: hydratedConfig,
    )) {
      return null;
    }
    return RuntimeConfigMutationSaveUpdate(
      workspace: current.updateRuntimeConfig(hydratedConfig),
      hydratedConfig: hydratedConfig,
      uiUpdate: uiUpdate,
      committedVersion: committedVersion,
      completeHydration: completeHydration,
    );
  }
}

RuntimeConfigMutationSaveUpdate runtimeMutationPreserveOperationUpdate({
  required RuntimeConfigMutationSaveUpdate result,
}) {
  final uiUpdate = result.uiUpdate;
  return RuntimeConfigMutationSaveUpdate(
    workspace: result.workspace,
    hydratedConfig: result.hydratedConfig,
    uiUpdate: RuntimeMutationUiUpdate(
      reloadAttempted: uiUpdate.reloadAttempted,
      notice: null,
      tunnelAction: uiUpdate.tunnelAction,
    ),
    committedVersion: result.committedVersion,
    completeHydration: result.completeHydration,
  );
}

bool runtimeMutationHydrationCoversWorkspace({
  required ProfileWorkspaceSnapshot current,
  required RuntimeConfigView config,
}) {
  final profileId = current.profile?.id ?? '';
  if (profileId.isEmpty || config.profileId != profileId) {
    return false;
  }
  final catalog = current.catalog;
  if (catalog != null &&
      (catalog.activeProfileId != profileId ||
          !config.stateVersion.covers(catalog.stateVersion))) {
    return false;
  }
  final currentRuntimeConfig = current.runtimeConfig;
  if (currentRuntimeConfig != null &&
      ((currentRuntimeConfig.profileId.isNotEmpty &&
              currentRuntimeConfig.profileId != profileId) ||
          !config.stateVersion.covers(currentRuntimeConfig.stateVersion))) {
    return false;
  }
  return true;
}

class RuntimeMutationUiUpdate {
  const RuntimeMutationUiUpdate({
    required this.reloadAttempted,
    required this.notice,
    this.dismissNotice = false,
    this.tunnelAction,
  });

  const RuntimeMutationUiUpdate.coreCommitted()
      : reloadAttempted = false,
        notice = const UiMessage(UiMessageKind.runtimeApplyCommitted),
        dismissNotice = false,
        tunnelAction = null;

  factory RuntimeMutationUiUpdate.fromReload({
    required bool reloadAttempted,
    required bool reloadApplied,
    TunnelStatusView? tunnelStatus,
  }) {
    return RuntimeMutationUiUpdate(
      reloadAttempted: reloadAttempted,
      notice: runtimeMutationNotice(
        reloadAttempted: reloadAttempted,
        reloadApplied: reloadApplied,
      ),
      dismissNotice: reloadAttempted,
      tunnelAction:
          tunnelStatus == null ? null : tunnelStatusRefreshUpdate(tunnelStatus),
    );
  }

  factory RuntimeMutationUiUpdate.fromTunnelStatus(
    TunnelStatusView tunnelStatus,
  ) {
    return RuntimeMutationUiUpdate(
      reloadAttempted: false,
      notice: null,
      tunnelAction: tunnelStatusRefreshUpdate(tunnelStatus),
    );
  }

  factory RuntimeMutationUiUpdate.fromRuntimeReload({
    required RuntimeReloadView reload,
    TunnelStatusView? tunnelStatus,
  }) {
    return RuntimeMutationUiUpdate.fromReload(
      reloadAttempted: reload.reloadAttempted,
      reloadApplied: reload.reloadApplied,
      tunnelStatus: tunnelStatus,
    );
  }

  final bool reloadAttempted;
  final UiMessage? notice;
  final bool dismissNotice;
  final TunnelActionStateUpdate? tunnelAction;

  bool get shouldDismissNotice => notice != null && dismissNotice;
}

bool shouldRefreshTunnelStatusAfterRuntimeMutation({
  required bool reloadAttempted,
}) {
  return reloadAttempted;
}

UiMessage? runtimeMutationNotice({
  required bool reloadAttempted,
  required bool reloadApplied,
}) {
  if (!reloadAttempted) {
    return null;
  }
  return UiMessage(
    reloadApplied
        ? UiMessageKind.routingReloaded
        : UiMessageKind.routingReloadNotApplied,
  );
}
