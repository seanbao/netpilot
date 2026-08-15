import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_action_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('preserved import update keeps result authority without navigation', () {
    const workspace = ProfileWorkspaceSnapshot.empty();
    const result = ProfileActionStateUpdate(
      workspace: workspace,
      editorContent: 'imported content',
      nextTabIndex: 0,
    );

    final update = profileImportPreserveTabUpdate(result: result);

    expect(update.workspace, same(workspace));
    expect(update.editorContent, 'imported content');
    expect(update.nextTabIndex, isNull);
  });

  test('saved profile update activates profile without duplicate persistence',
      () {
    final oldProbe = _probeResult('https://old.example');
    final profileList = _profileList(
      profileIds: const ['a', 'b'],
      activeProfileId: 'b',
    );
    final profile = _profile('b');
    final update = savedProfileActionUpdate(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: profileList,
        runtimeConfig: _runtimeConfig('old'),
        compiledPreview: _compiledPreview('old-preview'),
        pathProbeResult: oldProbe,
      ),
      profile: profile,
      profileList: profileList,
      runtimeConfig: _runtimeConfig('balanced'),
      nextTabIndex: 3,
    );

    expect(update.workspace.profile?.id, 'b');
    expect(update.workspace.profiles, same(profileList.profiles));
    expect(update.workspace.runtimeConfig?.runtimePolicy.strategy, 'balanced');
    expect(update.workspace.compiledPreview.hasPreview, isFalse);
    expect(update.workspace.pathProbeResult, isNull);
    expect(update.workspace.catalogStateVersion, isNotNull);
    expect(update.workspace.catalogActiveProfileId, 'b');
    expect(update.workspace.editorBinding?.profileId, 'b');
    expect(update.editorContent, isNull);
    expect(update.nextTabIndex, 3);
  });

  test(
      'profile summary update sets editor content and can refresh profile list',
      () {
    final currentList = _profileList(profileIds: const ['a']);
    final nextList = _profileList(profileIds: const ['b', 'c']);
    final summary = nextList.profiles.first;
    const editorContent = 'content for b';
    final update = profileSummaryActionUpdate(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: currentList,
        runtimeConfig: _runtimeConfig('old'),
        compiledPreview: _compiledPreview('old-preview'),
        pathProbeResult: _probeResult('https://old.example'),
      ),
      summary: summary,
      profile: _profile('b'),
      editorContent: editorContent,
      runtimeConfig: _runtimeConfig('manual_order'),
      profileList: nextList,
    );

    expect(update.workspace.profile?.id, 'b');
    expect(update.workspace.profiles, same(nextList.profiles));
    expect(
        update.workspace.runtimeConfig?.runtimePolicy.strategy, 'manual_order');
    expect(update.workspace.compiledPreview.hasPreview, isFalse);
    expect(update.workspace.pathProbeResult, isNull);
    expect(update.workspace.catalogStateVersion, isNotNull);
    expect(update.workspace.catalogActiveProfileId, 'b');
    expect(update.workspace.editorBinding?.profileId, 'b');
    expect(update.editorContent, editorContent);
  });

  test('clear profile update resets workspace, editor, and tab', () {
    final profileList = _profileList(profileIds: const ['a']);
    final update = clearProfileActionUpdate(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: profileList,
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

    expect(update.workspace.profile, isNull);
    expect(update.workspace.profiles, isEmpty);
    expect(update.workspace.runtimeConfig, isNull);
    expect(update.workspace.compiledPreview.hasPreview, isFalse);
    expect(update.workspace.pathProbeResult, isNull);
    expect(update.workspace.catalogStateVersion, isNotNull);
    expect(update.workspace.catalogActiveProfileId, isEmpty);
    expect(update.editorContent, '');
    expect(update.nextTabIndex, 0);
  });

  test('sample profile update changes editor and clears compile preview only',
      () {
    final profileList = _profileList(profileIds: const ['a']);
    final runtimeConfig = _runtimeConfig('balanced');
    final probeResult = _probeResult('https://probe.example');
    final update = sampleProfileActionUpdate(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: profileList,
        runtimeConfig: runtimeConfig,
        compiledPreview: _compiledPreview('compiled'),
        pathProbeResult: probeResult,
        editorBinding: ProfileEditorBinding(profileId: 'a'),
      ),
      content: 'mixed-port: 7890',
    );

    expect(update.workspace.profile?.id, 'a');
    expect(update.workspace.profiles, same(profileList.profiles));
    expect(update.workspace.runtimeConfig, same(runtimeConfig));
    expect(update.workspace.compiledPreview.hasPreview, isFalse);
    expect(update.workspace.pathProbeResult, same(probeResult));
    expect(update.workspace.editorBinding, isNull);
    expect(update.editorContent, 'mixed-port: 7890');
    expect(update.nextTabIndex, isNull);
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

ProfileView _profile(String id) {
  return ProfileView(
    id: id,
    sourceName: '$id.yaml',
    configHash: 'profile-$id',
    engine: 'mihomo',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
    contentSizeBytes: 'content for $id'.length,
    contentSha256: 'sha256:$id',
  );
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
    'results': [
      {
        'path': {'type': 'direct', 'name': 'DIRECT'},
        'tag': 'direct',
        'ok': true,
        'delay_ms': 20,
      },
    ],
  });
}
