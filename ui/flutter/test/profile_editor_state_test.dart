import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('empty unbound editor is distinct from a new draft', () {
    final empty = profileEditorSnapshot(
      workspace: const ProfileWorkspaceSnapshot.empty(),
      content: ' \n',
    );
    final draft = profileEditorSnapshot(
      workspace: const ProfileWorkspaceSnapshot.empty(),
      content: 'rules: []\n',
    );

    expect(empty.status, ProfileEditorStatus.empty);
    expect(empty.hasText, isFalse);
    expect(draft.status, ProfileEditorStatus.newDraft);
    expect(draft.hasUnsavedChanges, isTrue);
    expect(draft.canImportAsNew, isTrue);
  });

  test('bound editor compares current bytes with authoritative content hash',
      () {
    const content = 'rules: []\n';
    final workspace = _workspace(
      contentSha256: profileEditorContentSha256(content),
    );

    final saved = profileEditorSnapshot(
      workspace: workspace,
      content: content,
    );
    final modified = profileEditorSnapshot(
      workspace: workspace,
      content: 'rules:\n  - MATCH,DIRECT\n',
    );

    expect(saved.status, ProfileEditorStatus.saved);
    expect(saved.isSaved, isTrue);
    expect(saved.profileId, 'profile-a');
    expect(modified.status, ProfileEditorStatus.modified);
    expect(modified.canSaveBoundProfile, isTrue);
    expect(modified.isSaved, isFalse);
  });

  test('mismatched binding fails closed', () {
    final workspace = ProfileWorkspaceSnapshot(
      profile: _profile(
        id: 'profile-a',
        contentSha256: profileEditorContentSha256('rules: []'),
      ),
      catalog: null,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: 'profile-b'),
    );

    final snapshot = profileEditorSnapshot(
      workspace: workspace,
      content: 'rules: []',
    );

    expect(snapshot.status, ProfileEditorStatus.inconsistent);
    expect(snapshot.canPreview, isFalse);
    expect(snapshot.isSaved, isFalse);
  });
}

ProfileWorkspaceSnapshot _workspace({required String contentSha256}) {
  return ProfileWorkspaceSnapshot(
    profile: _profile(id: 'profile-a', contentSha256: contentSha256),
    catalog: null,
    runtimeConfig: null,
    compiledPreview: const CompiledProfilePreview.empty(),
    pathProbeResult: null,
    editorBinding: ProfileEditorBinding(profileId: 'profile-a'),
  );
}

ProfileView _profile({
  required String id,
  required String contentSha256,
}) {
  return ProfileView(
    id: id,
    sourceName: '$id.yaml',
    configHash: 'config-$id',
    engine: 'mihomo',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
    contentSizeBytes: 9,
    contentSha256: contentSha256,
  );
}
