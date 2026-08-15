import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_action_state.dart';
import 'package:netpilot/profile/profile_content_action_coordinator.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_import_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('allows actions to continue when profile content exists', () {
    const coordinator = ProfileContentActionCoordinator();
    const current = UiOperationState.idle();
    final update = coordinator.requireContent(
      content: 'mixed-port: 7890',
      currentOperation: current,
    );

    expect(update.shouldContinue, isTrue);
    expect(update.operation, same(current));
    expect(update.profileAction, isNull);
    expect(update.nextTabIndex, isNull);
    expect(update.dismissNotice, isFalse);
  });

  test('blocks empty profile content and opens config tab', () {
    const coordinator = ProfileContentActionCoordinator();
    final update = coordinator.requireContent(
      content: '   ',
      currentOperation: const UiOperationState.idle(),
    );

    expect(update.shouldContinue, isFalse);
    expect(update.operation.error?.kind, UiMessageKind.profileTextRequired);
    expect(update.operation.notice, isNull);
    expect(update.nextTabIndex, configTabIndex);
    expect(update.profileAction, isNull);
  });

  test('load sample clears compile preview and schedules notice dismissal', () {
    const coordinator = ProfileContentActionCoordinator();
    final profileList = _profileList(profileIds: const ['profile-a']);
    final runtimeConfig = _runtimeConfig();
    final update = coordinator.loadSample(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('profile-a'),
        catalog: profileList,
        runtimeConfig: runtimeConfig,
        compiledPreview: _compiledPreview(),
        pathProbeResult: _probeResult(),
      ),
      currentOperation: const UiOperationState.idle(),
      content: 'mixed-port: 7890',
    );

    final profileAction = update.profileAction;
    expect(update.shouldContinue, isTrue);
    expect(update.dismissNotice, isTrue);
    expect(update.operation.notice?.kind, UiMessageKind.sampleProfileLoaded);
    expect(update.operation.error, isNull);
    expect(profileAction, isNotNull);
    expect(profileAction?.editorContent, 'mixed-port: 7890');
    expect(profileAction?.nextTabIndex, isNull);
    expect(profileAction?.workspace.profile?.id, 'profile-a');
    expect(profileAction?.workspace.runtimeConfig, same(runtimeConfig));
    expect(profileAction?.workspace.compiledPreview.hasPreview, isFalse);
    expect(profileAction?.workspace.pathProbeResult?.url, 'https://probe');
  });

  test('save editor owner applies one exact bound result', () {
    const content = 'mixed-port: 7891';
    final owner = _saveEditorOwner(content: content, generation: 5);
    final result = _boundSaveResult(content);

    final reconciled = owner.reconcile(
      savedProfile: result.profile,
      savedStateVersion: result.stateVersion,
      update: result.update,
      currentProfileActionGeneration: 5,
    );

    expect(reconciled, same(result.update));
  });

  test('save editor owner keeps later typing bound to the committed profile',
      () {
    const content = 'mixed-port: 7891';
    final owner = _saveEditorOwner(content: content, generation: 7);
    final result = _boundSaveResult(content);

    final reconciled = owner.reconcile(
      savedProfile: result.profile,
      savedStateVersion: result.stateVersion,
      update: result.update,
      currentProfileActionGeneration: 7,
    );

    expect(reconciled.workspace.editorBinding?.profileId, 'profile-a');
    expect(reconciled.editorContent, isNull);
  });

  test('save editor owner detaches after a later profile action', () {
    const content = 'mixed-port: 7891';
    final owner = _saveEditorOwner(content: content, generation: 11);
    final result = _boundSaveResult(content);

    final reconciled = owner.reconcile(
      savedProfile: result.profile,
      savedStateVersion: result.stateVersion,
      update: result.update,
      currentProfileActionGeneration: 12,
    );

    expect(reconciled.workspace.profile, same(result.profile));
    expect(reconciled.workspace.catalogActiveProfileId, 'profile-a');
    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
  });

  test('save editor owner rejects a result for different submitted bytes', () {
    const content = 'mixed-port: 7891';
    final owner = _saveEditorOwner(content: content, generation: 13);
    final result = _boundSaveResult('mixed-port: 7892');

    expect(
      () => owner.reconcile(
        savedProfile: result.profile,
        savedStateVersion: result.stateVersion,
        update: result.update,
        currentProfileActionGeneration: 13,
      ),
      throwsStateError,
    );
  });

  test('save editor owner only admits its exact pre-mutation request', () {
    const content = 'mixed-port: 7891';
    final owner = _saveEditorOwner(content: content, generation: 17);
    final editor = _modifiedEditor(content);

    expect(
      owner.matchesRequest(
        editor: editor,
        editorContent: content,
        sourceName: 'profile-a.yaml',
        currentProfileActionGeneration: 17,
      ),
      isTrue,
    );
    expect(
      owner.matchesRequest(
        editor: editor,
        editorContent: content,
        sourceName: 'profile-a.yaml',
        currentProfileActionGeneration: 18,
      ),
      isFalse,
    );
  });

  test('discard owner applies one unchanged bound workspace result', () async {
    const coordinator = ProfileContentActionCoordinator();
    final workspace = _boundWorkspace();
    final owner = ProfileDiscardOwner.capture(
      workspace: workspace,
      editorContent: 'newer draft',
      profileActionGeneration: 7,
    );
    ProfileActionStateUpdate? applied;

    final accepted = await coordinator.discardBoundProfileChanges(
      owner: owner,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentEditorContent: () => 'newer draft',
      currentProfileActionGeneration: () => 7,
      hydrateSavedProfile: (summary) async {
        expect(summary, same(workspace.catalog?.activeSummary));
        return ProfileActionStateUpdate(
          workspace: workspace,
          editorContent: 'saved content',
        );
      },
      applyUpdate: (update) => applied = update,
    );

    expect(accepted, isTrue);
    expect(applied?.editorContent, 'saved content');
  });

  test('discard owner rejects an editor change during hydration', () async {
    const coordinator = ProfileContentActionCoordinator();
    final workspace = _boundWorkspace();
    var editorContent = 'discarded draft';
    final owner = ProfileDiscardOwner.capture(
      workspace: workspace,
      editorContent: editorContent,
      profileActionGeneration: 11,
    );
    var applied = false;

    final accepted = await coordinator.discardBoundProfileChanges(
      owner: owner,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentEditorContent: () => editorContent,
      currentProfileActionGeneration: () => 11,
      hydrateSavedProfile: (_) async {
        editorContent = 'newer draft';
        return ProfileActionStateUpdate(
          workspace: workspace,
          editorContent: 'saved content',
        );
      },
      applyUpdate: (_) => applied = true,
    );

    expect(accepted, isFalse);
    expect(applied, isFalse);
  });

  test('discard owner rejects workspace or profile action advancement',
      () async {
    const coordinator = ProfileContentActionCoordinator();
    final workspace = _boundWorkspace();
    var currentWorkspace = workspace;
    var generation = 13;
    final owner = ProfileDiscardOwner.capture(
      workspace: workspace,
      editorContent: 'discarded draft',
      profileActionGeneration: generation,
    );
    var applied = false;

    final accepted = await coordinator.discardBoundProfileChanges(
      owner: owner,
      isActive: () => true,
      currentWorkspace: () => currentWorkspace,
      currentEditorContent: () => 'discarded draft',
      currentProfileActionGeneration: () => generation,
      hydrateSavedProfile: (_) async {
        currentWorkspace = workspace.clearCompiledPreview();
        generation += 1;
        return ProfileActionStateUpdate(
          workspace: workspace,
          editorContent: 'saved content',
        );
      },
      applyUpdate: (_) => applied = true,
    );

    expect(accepted, isFalse);
    expect(applied, isFalse);
  });
}

ProfileSaveEditorOwner _saveEditorOwner({
  required String content,
  required int generation,
}) {
  return ProfileSaveEditorOwner.capture(
    editor: _modifiedEditor(content),
    editorContent: content,
    sourceName: 'profile-a.yaml',
    profileActionGeneration: generation,
    nextTabIndex: null,
  );
}

ProfileEditorSnapshot _modifiedEditor(String content) {
  return ProfileEditorSnapshot(
    status: ProfileEditorStatus.modified,
    profileId: 'profile-a',
    baseContentSha256: 'sha256:old-content',
    contentSha256: profileEditorContentSha256(content),
  );
}

({
  ProfileView profile,
  CoreStateVersionView stateVersion,
  ProfileActionStateUpdate update,
}) _boundSaveResult(String content) {
  final contentBytes = utf8.encode(content);
  final contentSha256 = profileEditorContentSha256(content);
  final profile = ProfileView(
    id: 'profile-a',
    sourceName: 'profile-a.yaml',
    configHash: 'hash-profile-a',
    engine: 'mihomo',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
    contentSizeBytes: contentBytes.length,
    contentSha256: contentSha256,
  );
  final profileList = ProfileListView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 2,
    },
    'active_profile_id': 'profile-a',
    'profiles': [
      {
        'id': 'profile-a',
        'source_name': 'profile-a.yaml',
        'engine': 'mihomo',
        'config_hash': 'hash-profile-a',
        'imported_at': 1,
        'updated_at': 2,
        'content_size_bytes': contentBytes.length,
        'content_sha256': contentSha256,
        'node_count': 0,
        'proxy_group_count': 0,
        'rule_count': 0,
        'warning_count': 0,
        'active': true,
      },
    ],
  });
  return (
    profile: profile,
    stateVersion: profileList.stateVersion,
    update: savedProfileActionUpdate(
      current: const ProfileWorkspaceSnapshot.empty(),
      profile: profile,
      profileList: profileList,
      runtimeConfig: _runtimeConfig(),
    ),
  );
}

ProfileWorkspaceSnapshot _boundWorkspace() {
  final profileList = _profileList(profileIds: const ['profile-a']);
  return ProfileWorkspaceSnapshot(
    profile: _profile('profile-a'),
    catalog: profileList,
    runtimeConfig: _runtimeConfig(),
    compiledPreview: _compiledPreview(),
    pathProbeResult: _probeResult(),
    editorBinding: ProfileEditorBinding(profileId: 'profile-a'),
  );
}

ProfileListView _profileList({required List<String> profileIds}) {
  return ProfileListView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'active_profile_id': profileIds.first,
    'profiles': profileIds
        .map(
          (id) => {
            'id': id,
            'source_name': '$id.yaml',
            'engine': 'mihomo',
            'config_hash': 'hash-$id',
            'imported_at': 1,
            'updated_at': 1,
            'content_size_bytes': 16,
            'content_sha256': 'sha256:$id',
            'node_count': 0,
            'proxy_group_count': 0,
            'rule_count': 0,
            'warning_count': 0,
            'active': true,
          },
        )
        .toList(),
  });
}

RuntimeConfigView _runtimeConfig() {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'policy': {
      'enabled': true,
      'strategy': 'balanced',
      'candidate_paths': const [],
    },
    'rules': const [],
    'cache': const [],
    'available_paths': const [],
  });
}

ProfileView _profile(String id) => ProfileView(
      id: id,
      sourceName: '$id.yaml',
      configHash: 'hash-$id',
      engine: 'mihomo',
      nodes: const [],
      proxyGroups: const [],
      rules: const [],
      warnings: const [],
      contentSizeBytes: 16,
      contentSha256: 'sha256:$id',
    );

CompiledProfilePreview _compiledPreview() {
  return CompiledProfilePreview(
    hash: 'compiled-hash',
    config: '{}',
    warnings: [],
    runtimeRules: [],
  );
}

PathProbeResultView _probeResult() {
  return PathProbeResultView.fromJson({
    'url': 'https://probe',
    'results': const [],
  });
}
