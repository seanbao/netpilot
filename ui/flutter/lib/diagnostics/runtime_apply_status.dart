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
}) {
  final target = outcome.targetCoreStateVersion;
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

  CoreStateVersionView? get committedVersion => _committedVersion;

  void committed(CoreStateVersionView version) {
    final current = _committedVersion;
    if (current == null ||
        !current.sameLineage(version) ||
        version.generation > current.generation) {
      _committedVersion = version;
    }
  }

  RuntimeApplyPresentation observe(TunnelArtifactApplyView outcome) {
    final presentation = runtimeApplyPresentation(
      outcome: outcome,
      committedVersion: _committedVersion,
    );
    final committed = _committedVersion;
    final target = presentation.targetCoreStateVersion;
    if (presentation.isTerminal &&
        committed != null &&
        target != null &&
        target.covers(committed)) {
      _committedVersion = null;
    }
    return presentation;
  }
}
