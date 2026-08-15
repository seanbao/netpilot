import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('target fingerprints active metadata and catalog authority', () {
    final summary = _summary(
      id: 'profile-a',
      contentSha256: 'sha256:aaaaaaaa',
      contentSizeBytes: 42,
    );
    final version = _stateVersion(generation: 7);
    final target = ProfileHydrationTarget.fromSummary(
      summary: summary,
      catalogStateVersion: version,
    );

    expect(target.profileId, 'profile-a');
    expect(target.expectedContentSha256, 'sha256:aaaaaaaa');
    expect(target.expectedContentSizeBytes, 42);
    expect(
      target.matches(summary: summary, catalogStateVersion: version),
      isTrue,
    );
    expect(
      target.matches(
        summary: summary,
        catalogStateVersion: _stateVersion(generation: 8),
      ),
      isFalse,
    );
  });

  test('failed state exposes retry only for a typed active-profile failure',
      () {
    final target = ProfileHydrationTarget.fromSummary(
      summary: _summary(
        id: 'profile-a',
        contentSha256: 'sha256:aaaaaaaa',
        contentSizeBytes: 42,
      ),
      catalogStateVersion: _stateVersion(generation: 7),
    );
    final ticket = ProfileHydrationRetryTicket(target: target, attempt: 3);
    final runtimeFailure = ProfileHydrationFailure(
      phase: ProfileHydrationPhase.runtime,
      cause: StateError('runtime unavailable'),
      stackTrace: StackTrace.current,
      target: target,
    );
    final runtimeState = ProfileHydrationState.failed(
      attempt: ticket.attempt,
      failure: runtimeFailure,
      ticket: ticket,
    );
    final catalogState = ProfileHydrationState.failed(
      attempt: 4,
      failure: ProfileHydrationFailure(
        phase: ProfileHydrationPhase.catalog,
        cause: StateError('catalog unavailable'),
        stackTrace: StackTrace.current,
      ),
    );

    expect(runtimeState.status, ProfileHydrationStatus.failed);
    expect(runtimeState.phase, ProfileHydrationPhase.runtime);
    expect(runtimeState.canRetry, isTrue);
    expect(runtimeState.ticket, ticket);
    expect(catalogState.phase, ProfileHydrationPhase.catalog);
    expect(catalogState.canRetry, isFalse);
  });

  test('retry ticket changes attempt without changing authority fingerprint',
      () {
    final target = ProfileHydrationTarget.fromSummary(
      summary: _summary(
        id: 'profile-a',
        contentSha256: 'sha256:aaaaaaaa',
        contentSizeBytes: 42,
      ),
      catalogStateVersion: _stateVersion(generation: 7),
    );
    final first = ProfileHydrationRetryTicket(target: target, attempt: 1);
    final second = first.nextAttempt(2);

    expect(second.target, first.target);
    expect(second.attempt, 2);
    expect(second, isNot(first));
  });

  test('a stale OP130 conflict requires a full restore instead of retry', () {
    final target = ProfileHydrationTarget.fromSummary(
      summary: _summary(
        id: 'profile-a',
        contentSha256: 'sha256:aaaaaaaa',
        contentSizeBytes: 42,
      ),
      catalogStateVersion: _stateVersion(generation: 7),
    );
    final conflict = ProfileHydrationFailure(
      phase: ProfileHydrationPhase.detail,
      cause: const NetPilotControlV1Exception(
        'profile summary changed',
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        retryable: true,
      ),
      stackTrace: StackTrace.current,
      target: target,
    );
    final unavailable = ProfileHydrationFailure(
      phase: ProfileHydrationPhase.detail,
      cause: StateError('temporarily unavailable'),
      stackTrace: StackTrace.current,
      target: target,
    );

    expect(conflict.retryable, isFalse);
    expect(unavailable.retryable, isTrue);
  });

  test('same hydration ID and hash is stale after catalog version changes', () {
    final summary = _summary(
      id: 'profile-a',
      contentSha256: 'sha256:aaaaaaaa',
      contentSizeBytes: 42,
    );
    final target = ProfileHydrationTarget.fromSummary(
      summary: summary,
      catalogStateVersion: _stateVersion(generation: 7),
    );
    final catalog = ProfileListView(
      activeProfileId: 'profile-a',
      profiles: [summary],
      stateVersion: _stateVersion(generation: 8),
    );
    final workspace = ProfileWorkspaceSnapshot(
      profile: null,
      catalog: catalog,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    );

    expect(
      profileHydrationTargetMatchesWorkspace(
        target: target,
        workspace: workspace,
      ),
      isFalse,
    );
  });
}

ProfileSummaryView _summary({
  required String id,
  required String contentSha256,
  required int contentSizeBytes,
}) {
  return ProfileSummaryView(
    id: id,
    sourceName: '$id.yaml',
    engine: 'mihomo',
    configHash: 'config-$id',
    importedAt: 1,
    updatedAt: 2,
    contentSha256: contentSha256,
    contentSizeBytes: contentSizeBytes,
    nodeCount: 0,
    proxyGroupCount: 0,
    ruleCount: 0,
    warningCount: 0,
    active: true,
  );
}

CoreStateVersionView _stateVersion({required int generation}) {
  return CoreStateVersionView.fromJson({
    'lineage': 's1:11111111111111111111111111111111',
    'generation': generation,
  });
}
