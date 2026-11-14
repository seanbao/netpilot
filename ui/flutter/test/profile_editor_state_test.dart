import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test(
      'status checks defer SHA-256 and each snapshot hashes its UTF-8 text once',
      () {
    const base = 'rules: []\n';
    const edit = 'rules: [修改]\n';
    const baseHash =
        'sha256:e0dfa70eb69d47fe9cb2be8a4fcd53e74cf7fe26fcbb1f06912b57a9c028e4e0';
    const editHash =
        'sha256:b6edb02cf84b140b1b71f7aeda408fc35f5157f451ac846cac88d21e04ef42d9';
    final workspace = _workspace(contentSha256: baseHash);
    final hashed = <String>[];
    final bound = BoundProfileEditorContent('profile-a', base);
    final other = BoundProfileEditorContent('profile-a', edit);
    ProfileEditorSnapshot snapshot(ProfileWorkspaceSnapshot owner, String text,
            {bool useOtherRevision = false}) =>
        profileEditorSnapshot(
          workspace: owner,
          content: text,
          boundContent: useOtherRevision ? other : bound,
          hashContent: (value) {
            hashed.add(value);
            return profileEditorContentSha256(value);
          },
        );

    final empty = snapshot(const ProfileWorkspaceSnapshot.empty(), ' \n');
    final draft = snapshot(const ProfileWorkspaceSnapshot.empty(), edit);
    final inconsistent = snapshot(_workspace(contentSha256: ''), edit);
    final modified = snapshot(workspace, edit);
    final reverted = snapshot(workspace, base);
    expect(empty.status, ProfileEditorStatus.empty);
    expect(draft.canImportAsNew, isTrue);
    expect(inconsistent.status, ProfileEditorStatus.inconsistent);
    expect(inconsistent.canPreview, isFalse);
    expect(modified.canSaveBoundProfile, isTrue);
    expect(modified.hasUnsavedChanges, isTrue);
    expect(reverted.isSaved, isTrue);
    expect(reverted.contentSha256, baseHash);
    expect(hashed, isEmpty);
    for (final deferred in [draft, inconsistent, modified]) {
      expect(deferred.contentSha256, editHash);
      expect(deferred.contentSha256, editHash);
    }
    expect(empty.contentSha256,
        'sha256:e16f1596201850fd4a63680b27f603cb64e67176159be3d8ed78a4403fdb1700');
    expect(hashed, [edit, edit, edit, ' \n']);

    hashed.clear();
    final staleBase = snapshot(workspace, base, useOtherRevision: true);
    expect(staleBase.isSaved, isTrue);
    expect(hashed, [base]);
    expect(staleBase.contentSha256, baseHash);
    expect(hashed, [base]);
  });

  test('typing and reverting a 512 KiB bound YAML needs no editor digest', () {
    final base = '#'.padRight(512 * 1024, 'x');
    final digest = profileEditorContentSha256(base);
    final workspace = _workspace(contentSha256: digest);
    final bound = BoundProfileEditorContent('profile-a', base);
    for (final suffix in ['a', 'ab', 'abc', '']) {
      final snapshot = profileEditorSnapshot(
        workspace: workspace,
        content: base + suffix,
        boundContent: bound,
        hashContent: (_) => fail('status-only edit hashed the profile'),
      );
      expect(snapshot.canPreview, isTrue);
      expect(snapshot.canImportAsNew, isFalse);
      expect(snapshot.hasUnsavedChanges, suffix.isNotEmpty);
      expect(snapshot.canSaveBoundProfile, suffix.isNotEmpty);
      if (suffix.isEmpty) {
        expect(snapshot.status, ProfileEditorStatus.saved);
        expect(snapshot.contentSha256, same(digest));
      }
    }
  });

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
