import '../bridge/models.dart';
import '../bridge/control_v1_path_probe_adapter.dart';
import '../profile/profile_workspace_state.dart';
import 'path_probe_state.dart';
import 'runtime_session_scope.dart';

typedef PathProbeWorkspaceProvider = ProfileWorkspaceSnapshot Function();
typedef PathProbeTunnelStatusProvider = TunnelStatusView Function();

typedef PathProbeRunner = Future<PathProbeResultView> Function(
  String profileId, {
  required String url,
  required int timeoutMs,
  required String expected,
  required bool recordSamples,
  required int maxPaths,
});

typedef PathProbeRuntimeConfigLoader = Future<RuntimeConfigView> Function(
  String profileId, {
  bool preview,
});

class PathProbeCoordinator {
  const PathProbeCoordinator({
    required PathProbeWorkspaceProvider current,
    required PathProbeTunnelStatusProvider currentTunnelStatus,
    required PathProbeRunner probePaths,
    required PathProbeRuntimeConfigLoader loadRuntimeConfig,
  })  : _current = current,
        _currentTunnelStatus = currentTunnelStatus,
        _probePaths = probePaths,
        _loadRuntimeConfig = loadRuntimeConfig;

  final PathProbeWorkspaceProvider _current;
  final PathProbeTunnelStatusProvider _currentTunnelStatus;
  final PathProbeRunner _probePaths;
  final PathProbeRuntimeConfigLoader _loadRuntimeConfig;

  PathProbeRequestPlan manualRequestPlan({
    required RuntimeConfigView? runtimeConfig,
    required String probeUrl,
    required int startedAtMicros,
  }) {
    return manualPathProbeRequestPlan(
      runtimeConfig: runtimeConfig,
      probeUrl: probeUrl,
      startedAtMicros: startedAtMicros,
    );
  }

  PathProbeRequestPlan startupSelfTestRequestPlan({
    required RuntimeConfigView? runtimeConfig,
    required String probeUrl,
    required int maxPaths,
  }) {
    return startupSelfTestProbeRequestPlan(
      runtimeConfig: runtimeConfig,
      probeUrl: probeUrl,
      maxPaths: maxPaths,
    );
  }

  Future<PathProbeApplyUpdate> run({
    required ProfileView profile,
    required PathProbeRequestPlan plan,
  }) async {
    final start = _current();
    final startRuntimeConfig = start.runtimeConfig;
    final startOwner = _currentOwner(profile.id);
    if (!_workspaceMatchesProbeProfile(start, profile.id) ||
        startRuntimeConfig == null ||
        startOwner == null) {
      return discardPathProbeUpdate;
    }
    final startStateVersion = startRuntimeConfig.stateVersion;
    final result = await _probePaths(
      profile.id,
      url: plan.url,
      timeoutMs: plan.timeoutMs,
      expected: plan.expected,
      recordSamples: plan.recordSamples,
      maxPaths: plan.maxPaths ?? controlV1PathProbeDefaultMaxPaths,
    );
    final runtimeConfig = await _loadRuntimeConfig(profile.id, preview: true);
    final current = _current();
    if (!_pathProbeResultMatchesProfile(result, profile.id) ||
        !runtimeEvidenceProvenanceMatchesOwner(
          result.provenance,
          startOwner,
        ) ||
        _currentOwner(profile.id) != startOwner ||
        !_runtimeConfigMatchesProfile(runtimeConfig, profile.id) ||
        !_pathProbeVersionTransitionAllowed(
          start: startRuntimeConfig,
          loaded: runtimeConfig,
          recordSamples: plan.recordSamples,
          result: result,
        ) ||
        !_workspaceCanAcceptProbeResult(
          current: current,
          profileId: profile.id,
          start: startStateVersion,
          loaded: runtimeConfig,
        )) {
      return discardPathProbeUpdate;
    }
    return pathProbeApplyUpdate(
      profileId: profile.id,
      startStateVersion: startStateVersion,
      result: result,
      runtimeConfig: runtimeConfig,
      expectedOwner: startOwner,
    );
  }

  ProfileWorkspaceSnapshot apply(PathProbeApplyUpdate update) {
    final current = _current();
    final profileId = current.profile?.id ?? '';
    return update.applyTo(
      current,
      currentOwner: profileId.isEmpty ? null : _currentOwner(profileId),
    );
  }

  RuntimeEvidenceOwner? _currentOwner(String profileId) =>
      currentRuntimeEvidenceOwner(
        profileId: profileId,
        tunnelStatus: _currentTunnelStatus(),
      );
}

bool _workspaceMatchesProbeProfile(
  ProfileWorkspaceSnapshot workspace,
  String profileId,
) {
  final runtimeProfileId = workspace.runtimeConfig?.profileId ?? '';
  return workspace.profile?.id == profileId &&
      (runtimeProfileId.isEmpty || runtimeProfileId == profileId);
}

bool _pathProbeResultMatchesProfile(
  PathProbeResultView result,
  String profileId,
) =>
    result.profileId.isEmpty || result.profileId == profileId;

bool _runtimeConfigMatchesProfile(
  RuntimeConfigView runtimeConfig,
  String profileId,
) =>
    runtimeConfig.profileId.isEmpty || runtimeConfig.profileId == profileId;

bool _pathProbeVersionTransitionAllowed({
  required RuntimeConfigView start,
  required RuntimeConfigView loaded,
  required bool recordSamples,
  required PathProbeResultView result,
}) {
  if (result.recordSamples != recordSamples ||
      (result.samplesRecorded && !recordSamples) ||
      start.selectorOverrides.controlRevision !=
          loaded.selectorOverrides.controlRevision ||
      !loaded.stateVersion.covers(start.stateVersion)) {
    return false;
  }
  // Live observations can commit during a probe. The editable configuration
  // revision and exact tunnel owner keep the measured paths bound to the run.
  if (start.configurationRevision.isNotEmpty ||
      loaded.configurationRevision.isNotEmpty) {
    return start.hasSameConfiguration(loaded);
  }
  if (!result.samplesRecorded) {
    return start.stateVersion == loaded.stateVersion;
  }
  return loaded.stateVersion.generation == start.stateVersion.generation + 1;
}

bool _workspaceCanAcceptProbeResult({
  required ProfileWorkspaceSnapshot current,
  required String profileId,
  required CoreStateVersionView start,
  required RuntimeConfigView loaded,
}) {
  final currentConfig = current.runtimeConfig;
  return _workspaceMatchesProbeProfile(current, profileId) &&
      currentConfig != null &&
      pathProbeWorkspaceVersionMatches(
        start: start,
        loaded: loaded,
        current: currentConfig,
      );
}
