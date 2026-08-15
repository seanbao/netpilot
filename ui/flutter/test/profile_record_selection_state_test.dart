import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_record_selection_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('renaming active profile requires hydrating renamed summary', () {
    final profileList = _profileList(profileIds: const ['a', 'b']);
    final renamed = _summary('a', sourceName: 'renamed.yaml', active: true);
    final plan = renamedProfileSummaryActionPlan(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: profileList,
        runtimeConfig: _runtimeConfig('balanced'),
        compiledPreview: _compiledPreview('compiled'),
        pathProbeResult: _probeResult('https://probe.example'),
      ),
      renamed: renamed,
      profileList: profileList,
    );

    expect(plan.requiresSummaryHydration, isTrue);
    expect(plan.summaryToActivate, same(renamed));
    expect(plan.hydrateEditorContent, isFalse);
    expect(plan.immediateUpdate, isNull);
  });

  test('renaming inactive profile only refreshes profile list', () {
    final profileList = _profileList(profileIds: const ['a', 'b']);
    final runtimeConfig = _runtimeConfig('balanced');
    final compiledPreview = _compiledPreview('compiled');
    final probeResult = _probeResult('https://probe.example');
    final plan = renamedProfileSummaryActionPlan(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: null,
        runtimeConfig: runtimeConfig,
        compiledPreview: compiledPreview,
        pathProbeResult: probeResult,
      ),
      renamed: profileList.profiles.last,
      profileList: profileList,
    );

    expect(plan.requiresSummaryHydration, isFalse);
    expect(plan.summaryToActivate, isNull);
    final update = plan.immediateUpdate!;
    expect(update.workspace.profile?.id, 'a');
    expect(update.workspace.profiles, same(profileList.profiles));
    expect(update.workspace.runtimeConfig, same(runtimeConfig));
    expect(update.workspace.compiledPreview, same(compiledPreview));
    expect(update.workspace.pathProbeResult, same(probeResult));
    expect(update.editorContent, isNull);
    expect(update.nextTabIndex, isNull);
  });

  test('deleting an inactive summary does not rehydrate the active profile',
      () {
    final currentCatalog = _profileList(
      profileIds: const ['a', 'b'],
      activeProfileId: 'a',
    );
    final nextCatalog = _profileList(
      profileIds: const ['a'],
      activeProfileId: 'a',
    );
    final plan = deletedProfileSummaryActionPlan(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: currentCatalog,
        runtimeConfig: _runtimeConfig('balanced'),
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
      ),
      profileList: nextCatalog,
    );

    expect(plan.requiresSummaryHydration, isFalse);
    expect(plan.immediateUpdate?.workspace.profile?.id, 'a');
    expect(plan.immediateUpdate?.workspace.profiles, nextCatalog.profiles);
  });

  test('deleting active profile hydrates its replacement summary', () {
    final profileList = _profileList(
      profileIds: const ['b', 'c'],
      activeProfileId: 'c',
    );
    final currentCatalog = _profileList(
      profileIds: const ['a', 'b', 'c'],
      activeProfileId: 'a',
    );
    final plan = deletedProfileSummaryActionPlan(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: currentCatalog,
        runtimeConfig: _runtimeConfig('balanced'),
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
      ),
      profileList: profileList,
    );

    expect(plan.requiresSummaryHydration, isTrue);
    expect(plan.summaryToActivate?.id, 'c');
    expect(plan.immediateUpdate, isNull);
  });

  test('deleting last profile clears workspace', () {
    final currentList = _profileList(profileIds: const ['a']);
    final plan = deletedProfileSummaryActionPlan(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: currentList,
        runtimeConfig: _runtimeConfig('balanced'),
        compiledPreview: _compiledPreview('compiled'),
        pathProbeResult: _probeResult('https://probe.example'),
      ),
      profileList: ProfileListView.fromJson({
        'state_version': const {
          'lineage': 's1:11111111111111111111111111111111',
          'generation': 1,
        },
        'profiles': const []
      }),
    );

    expect(plan.requiresSummaryHydration, isFalse);
    expect(plan.summaryToActivate, isNull);
    final update = plan.immediateUpdate!;
    expect(update.workspace.profile, isNull);
    expect(update.workspace.profiles, isEmpty);
    expect(update.workspace.runtimeConfig, isNull);
    expect(update.workspace.compiledPreview.hasPreview, isFalse);
    expect(update.workspace.pathProbeResult, isNull);
    expect(update.editorContent, '');
    expect(update.nextTabIndex, 0);
  });
}

ProfileListView _profileList({
  required List<String> profileIds,
  String activeProfileId = '',
}) {
  return ProfileListView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'active_profile_id':
        activeProfileId.isEmpty ? profileIds.first : activeProfileId,
    'profiles': [
      for (final id in profileIds)
        {
          'id': id,
          'source_name': '$id.yaml',
          'engine': 'mihomo',
          'config_hash': 'profile-$id',
          'imported_at': 1,
          'updated_at': 2,
          'content_size_bytes': 'content for $id'.length,
          'content_sha256': 'sha256:$id',
          'active': id ==
              (activeProfileId.isEmpty ? profileIds.first : activeProfileId),
        },
    ],
  });
}

ProfileSummaryView _summary(
  String id, {
  required String sourceName,
  bool active = false,
}) {
  return ProfileSummaryView(
    id: id,
    sourceName: sourceName,
    engine: 'mihomo',
    configHash: 'profile-$id',
    importedAt: 1,
    updatedAt: 2,
    contentSizeBytes: 'content for $id'.length,
    contentSha256: 'sha256:$id',
    nodeCount: 0,
    proxyGroupCount: 0,
    ruleCount: 0,
    warningCount: 0,
    active: active,
  );
}

ProfileView _profile(String id) {
  return ProfileView(
    id: id,
    sourceName: '$id.yaml',
    engine: 'mihomo',
    configHash: 'profile-$id',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
    contentSizeBytes: 'content for $id'.length,
    contentSha256: 'sha256:$id',
  );
}

RuntimeConfigView _runtimeConfig(String strategy) {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'runtime_policy': {
      'enabled': true,
      'strategy': strategy,
      'candidate_paths': [
        {'type': 'direct', 'name': 'DIRECT'},
      ],
    },
  });
}

CompiledProfilePreview _compiledPreview(String hash) {
  return CompiledProfilePreview(
    hash: hash,
    config: '{}',
    warnings: const [],
    runtimeRules: const [],
  );
}

PathProbeResultView _probeResult(String url) {
  return PathProbeResultView.fromJson({
    'url': url,
    'expected': '200-599',
    'results': const [],
  });
}
