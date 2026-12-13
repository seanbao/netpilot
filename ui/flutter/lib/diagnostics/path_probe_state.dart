import '../bridge/models.dart';
import '../profile/profile_workspace_state.dart';
import 'runtime_session_scope.dart';
import 'tunnel_lifecycle.dart';

const defaultPathProbeUrl = 'https://cp.cloudflare.com/generate_204';

class PathProbeRequestPlan {
  const PathProbeRequestPlan({
    required this.url,
    required this.timeoutMs,
    required this.expected,
    required this.recordSamples,
    this.maxPaths,
    this.runKey,
  });

  final String url;
  final int timeoutMs;
  final String expected;
  final bool recordSamples;
  final int? maxPaths;
  final String? runKey;
}

class PathProbeApplyUpdate {
  const PathProbeApplyUpdate({
    required this.profileId,
    required this.startStateVersion,
    required this.loadedRuntimeConfig,
    required this.result,
    required this.expectedOwner,
    this.accepted = true,
  });

  const PathProbeApplyUpdate.discard()
      : profileId = '',
        startStateVersion = null,
        loadedRuntimeConfig = null,
        result = null,
        expectedOwner = null,
        accepted = false;

  final String profileId;
  final CoreStateVersionView? startStateVersion;
  final RuntimeConfigView? loadedRuntimeConfig;
  final PathProbeResultView? result;
  final RuntimeEvidenceOwner? expectedOwner;
  final bool accepted;

  ProfileWorkspaceSnapshot applyTo(
    ProfileWorkspaceSnapshot current, {
    required RuntimeEvidenceOwner? currentOwner,
  }) {
    final start = startStateVersion;
    final loaded = loadedRuntimeConfig;
    final probeResult = result;
    final owner = expectedOwner;
    final currentRuntimeConfig = current.runtimeConfig;
    final currentRuntimeProfileId = currentRuntimeConfig?.profileId ?? '';
    if (!accepted ||
        start == null ||
        loaded == null ||
        probeResult == null ||
        owner == null ||
        currentOwner != owner ||
        !runtimeEvidenceProvenanceMatchesOwner(
          probeResult.provenance,
          owner,
        ) ||
        current.profile?.id != profileId ||
        currentRuntimeConfig == null ||
        (currentRuntimeProfileId.isNotEmpty &&
            currentRuntimeProfileId != profileId) ||
        !pathProbeWorkspaceVersionMatches(
          start: start,
          loaded: loaded,
          current: currentRuntimeConfig,
        )) {
      return current.clearPathProbe();
    }
    return current.applyPathProbeResult(
      pathProbeResult: probeResult,
      runtimeConfig:
          loaded.stateVersion.covers(currentRuntimeConfig.stateVersion)
              ? loaded
              : currentRuntimeConfig,
    );
  }
}

bool pathProbeWorkspaceVersionMatches({
  required CoreStateVersionView start,
  required RuntimeConfigView loaded,
  required RuntimeConfigView current,
}) {
  if (current.selectorOverrides.controlRevision !=
      loaded.selectorOverrides.controlRevision) {
    return false;
  }
  if (current.configurationRevision.isEmpty &&
      loaded.configurationRevision.isEmpty) {
    return current.stateVersion == start ||
        current.stateVersion == loaded.stateVersion;
  }
  return current.hasSameConfiguration(loaded) &&
      current.stateVersion.covers(start);
}

const PathProbeApplyUpdate discardPathProbeUpdate =
    PathProbeApplyUpdate.discard();

PathProbeRequestPlan manualPathProbeRequestPlan({
  required RuntimeConfigView? runtimeConfig,
  required String probeUrl,
  required int startedAtMicros,
}) {
  final policy = runtimeConfig?.runtimePolicy;
  return PathProbeRequestPlan(
    url: probeUrl.trim(),
    timeoutMs: policy?.probeTimeoutMs ?? defaultProbeTimeoutMs,
    expected: policy?.probeExpected ?? 'auto',
    recordSamples: true,
    runKey: manualSelfTestRunKey(startedAtMicros),
  );
}

PathProbeRequestPlan startupSelfTestProbeRequestPlan({
  required RuntimeConfigView? runtimeConfig,
  required String probeUrl,
  required int maxPaths,
}) {
  final policy = runtimeConfig?.runtimePolicy;
  return PathProbeRequestPlan(
    url: probeUrl.trim(),
    timeoutMs: startupSelfTestTimeoutMs(
      policy?.probeTimeoutMs ?? defaultProbeTimeoutMs,
    ),
    expected: policy?.probeExpected ?? 'auto',
    recordSamples: false,
    maxPaths: maxPaths,
  );
}

PathProbeApplyUpdate pathProbeApplyUpdate({
  required String profileId,
  required CoreStateVersionView startStateVersion,
  required PathProbeResultView result,
  required RuntimeConfigView runtimeConfig,
  required RuntimeEvidenceOwner expectedOwner,
}) {
  return PathProbeApplyUpdate(
    profileId: profileId,
    startStateVersion: startStateVersion,
    loadedRuntimeConfig: runtimeConfig,
    result: result,
    expectedOwner: expectedOwner,
  );
}
