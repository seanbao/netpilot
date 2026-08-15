import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_summary_interaction_coordinator.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  const coordinator = ProfileSummaryInteractionCoordinator();

  test('current catalog owner returns the reviewed rename', () async {
    final summary = _summary(sourceName: 'before.yaml');
    final workspace = _workspace(summary);

    final result = await coordinator.reviewRename(
      current: () => workspace,
      summary: summary,
      requestName: () async => 'after.yaml',
      isActive: () => true,
    );

    expect(result?.sourceName, 'after.yaml');
    expect(
      result?.owner,
      ProfileCatalogMutationOwnerView(
        catalogStateVersion: workspace.catalog!.stateVersion,
        catalogActiveProfileId: workspace.catalog!.activeProfileId,
        summary: summary,
      ),
    );
  });

  test('forged summary never opens the rename review', () async {
    final current = _summary(sourceName: 'current.yaml');
    final forged = _summary(sourceName: 'forged.yaml');
    final workspace = _workspace(current);
    var reviewCalls = 0;

    final result = await coordinator.reviewRename(
      current: () => workspace,
      summary: forged,
      requestName: () async {
        reviewCalls += 1;
        return 'after.yaml';
      },
      isActive: () => true,
    );

    expect(result, isNull);
    expect(reviewCalls, 0);
  });

  test('catalog version advance invalidates an unchanged rename review',
      () async {
    final summary = _summary(sourceName: 'before.yaml');
    var workspace = _workspace(summary);

    final result = await coordinator.reviewRename(
      current: () => workspace,
      summary: summary,
      requestName: () async {
        workspace = _workspace(summary, generation: 2);
        return 'after.yaml';
      },
      isActive: () => true,
    );

    expect(result, isNull);
  });

  test('changed summary invalidates delete confirmation', () async {
    final summary = _summary(sourceName: 'before.yaml');
    var workspace = _workspace(summary);

    final result = await coordinator.reviewDelete(
      current: () => workspace,
      summary: summary,
      confirmDelete: () async {
        workspace = _workspace(
          _summary(sourceName: 'changed.yaml', updatedAt: 2),
          generation: 2,
        );
        return true;
      },
      isActive: () => true,
    );

    expect(result, isNull);
  });

  test('inactive owner cannot consume a delete confirmation', () async {
    final summary = _summary(sourceName: 'before.yaml');
    final workspace = _workspace(summary);

    final result = await coordinator.reviewDelete(
      current: () => workspace,
      summary: summary,
      confirmDelete: () async => true,
      isActive: () => false,
    );

    expect(result, isNull);
  });
}

ProfileWorkspaceSnapshot _workspace(
  ProfileSummaryView summary, {
  int generation = 1,
}) =>
    ProfileWorkspaceSnapshot(
      profile: null,
      catalog: ProfileListView(
        activeProfileId: summary.active ? summary.id : '',
        profiles: [summary],
        stateVersion: CoreStateVersionView(
          lineage: 's1:${'1' * 32}',
          generation: generation,
        ),
      ),
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    );

ProfileSummaryView _summary({
  required String sourceName,
  int updatedAt = 1,
}) =>
    ProfileSummaryView(
      id: 'profile-1',
      sourceName: sourceName,
      engine: 'mihomo',
      configHash: 'config-hash',
      importedAt: 1,
      updatedAt: updatedAt,
      contentSizeBytes: 12,
      contentSha256: 'sha256:${'a' * 64}',
      nodeCount: 1,
      proxyGroupCount: 1,
      ruleCount: 1,
      warningCount: 0,
      active: true,
    );
