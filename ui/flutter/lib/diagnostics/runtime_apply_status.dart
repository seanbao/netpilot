import '../bridge/models.dart';

enum RuntimeApplyPresentationState {
  idle,
  committed,
  notRequired,
  pending,
  applied,
  failed,
}

class RuntimeApplyPresentation {
  const RuntimeApplyPresentation({
    required this.state,
    required this.targetCoreStateVersion,
    required this.appliedCoreStateVersion,
    required this.error,
  });

  const RuntimeApplyPresentation.idle()
      : state = RuntimeApplyPresentationState.idle,
        targetCoreStateVersion = null,
        appliedCoreStateVersion = null,
        error = '';

  final RuntimeApplyPresentationState state;
  final CoreStateVersionView? targetCoreStateVersion;
  final CoreStateVersionView? appliedCoreStateVersion;
  final String error;

  bool get isVisible => state != RuntimeApplyPresentationState.idle;
  bool get shouldPoll =>
      state == RuntimeApplyPresentationState.committed ||
      state == RuntimeApplyPresentationState.pending;
  bool get isTerminal =>
      state == RuntimeApplyPresentationState.notRequired ||
      state == RuntimeApplyPresentationState.applied ||
      state == RuntimeApplyPresentationState.failed;
}

RuntimeApplyPresentation runtimeApplyPresentation({
  required TunnelArtifactApplyView outcome,
  CoreStateVersionView? committedVersion,
  bool inactiveTunnelConfirmedAfterCommit = false,
}) {
  final target = outcome.targetCoreStateVersion;
  if (committedVersion != null &&
      inactiveTunnelConfirmedAfterCommit &&
      outcome.state == TunnelArtifactApplyStateView.notRequired &&
      (target == null || committedVersion.covers(target))) {
    // Stop can retain a historical target without requiring a native apply.
    return RuntimeApplyPresentation(
      state: RuntimeApplyPresentationState.notRequired,
      targetCoreStateVersion: target,
      appliedCoreStateVersion: outcome.appliedCoreStateVersion,
      error: '',
    );
  }
  if (committedVersion != null &&
      (target == null || !target.covers(committedVersion))) {
    return RuntimeApplyPresentation(
      state: RuntimeApplyPresentationState.committed,
      targetCoreStateVersion: target,
      appliedCoreStateVersion: outcome.appliedCoreStateVersion,
      error: outcome.failure?.message ?? '',
    );
  }
  final state = switch (outcome.state) {
    TunnelArtifactApplyStateView.notRequired => target == null
        ? RuntimeApplyPresentationState.idle
        : RuntimeApplyPresentationState.notRequired,
    TunnelArtifactApplyStateView.pending =>
      RuntimeApplyPresentationState.pending,
    TunnelArtifactApplyStateView.applied =>
      RuntimeApplyPresentationState.applied,
    TunnelArtifactApplyStateView.failed => RuntimeApplyPresentationState.failed,
  };
  return RuntimeApplyPresentation(
    state: state,
    targetCoreStateVersion: target,
    appliedCoreStateVersion: outcome.appliedCoreStateVersion,
    error: outcome.failure?.message ?? '',
  );
}

/// Tracks only Flutter's newest confirmed Core receipt. Android's typed tunnel
/// status remains authoritative for the later native apply stage.
class RuntimeApplyTracker {
  CoreStateVersionView? _committedVersion;
  Object? _commitOwner;

  CoreStateVersionView? get committedVersion => _committedVersion;

  /// Captured when a Host read starts; a response from an earlier commit cannot settle this one.
  Object? get commitOwner => _commitOwner;

  void committed(CoreStateVersionView version) {
    _commitOwner = Object();
    final current = _committedVersion;
    if (current == null ||
        !current.sameLineage(version) ||
        version.generation > current.generation) {
      _committedVersion = version;
    }
  }

  RuntimeApplyPresentation observe(
    TunnelArtifactApplyView outcome, {
    TunnelStatusView? status,
    Object? readCommitOwner,
  }) {
    final inactiveAfterCommit = _committedVersion != null &&
        readCommitOwner != null &&
        identical(readCommitOwner, _commitOwner) &&
        status != null &&
        identical(status.lifecycle.artifactApply, outcome) &&
        _stableStoppedWithoutRuntime(status);
    final presentation = runtimeApplyPresentation(
      outcome: outcome,
      committedVersion: _committedVersion,
      inactiveTunnelConfirmedAfterCommit: inactiveAfterCommit,
    );
    final committed = _committedVersion;
    final target = presentation.targetCoreStateVersion;
    if (presentation.isTerminal &&
        committed != null &&
        ((target != null && target.covers(committed)) ||
            (inactiveAfterCommit &&
                presentation.state ==
                    RuntimeApplyPresentationState.notRequired))) {
      _committedVersion = null;
      _commitOwner = null;
    }
    return presentation;
  }
}

// Unknown resource bits and retained transitions cannot establish an inactive owner.
bool _stableStoppedWithoutRuntime(TunnelStatusView status) =>
    status.lifecycle.state == TunnelLifecycleStateView.stopped &&
    status.lifecycle.hostStateVersion != null &&
    status.lifecycle.session is! CorruptTunnelSessionIdentityView &&
    status.lifecycle.failure == null &&
    status.runtime.transition.phase == TunnelTransitionPhaseView.idle &&
    status.runtime.hostRuntimeActive == false &&
    status.runtime.ingressActive == false &&
    status.runtime.controlEndpointActive == false &&
    (status.runtime.nativeOwnerConfirmed == false ||
        // Android omits this owner-specific observation when no session exists.
        (status.runtime.nativeOwnerConfirmed == null &&
            status.lifecycle.session is AbsentTunnelSessionIdentityView)) &&
    status.runtime.controlEndpoint == null &&
    status.runtime.monitor == null;
