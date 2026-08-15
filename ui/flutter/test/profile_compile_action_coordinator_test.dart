import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_compile_action_coordinator.dart';
import 'package:netpilot/profile/profile_compile_coordinator.dart';
import 'package:netpilot/profile/profile_editor_state.dart';

void main() {
  test('draft snapshot carries exact editor identity without saving', () {
    const content = 'proxies: []\n';
    final snapshot = ProfileCompileDraftSnapshot.fromEditor(
      editor: ProfileEditorSnapshot(
        status: ProfileEditorStatus.newDraft,
        contentSha256: profileEditorContentSha256(content),
      ),
      content: content,
      sourceName: 'android-inline',
      smartRouting: false,
    );

    expect(snapshot.content, content);
    expect(snapshot.contentSizeBytes, content.length);
    expect(snapshot.baseProfileId, isNull);
    expect(snapshot.expectedBaseProfileContentSha256, isNull);
    expect(snapshot.smartRouting, isFalse);
  });

  test('bound draft carries the authoritative old content fence', () {
    const content = 'proxies:\n  - name: edited\n';
    final snapshot = ProfileCompileDraftSnapshot.fromEditor(
      editor: ProfileEditorSnapshot(
        status: ProfileEditorStatus.modified,
        profileId: 'profile-a',
        baseContentSha256: _oldHash,
        contentSha256: profileEditorContentSha256(content),
      ),
      content: content,
      sourceName: 'saved.yaml',
      smartRouting: true,
    );

    expect(snapshot.baseProfileId, 'profile-a');
    expect(snapshot.expectedBaseProfileContentSha256, _oldHash);
  });

  test('pure preview applies only after the exact draft remains current',
      () async {
    final snapshot = _draft();
    var previewCalls = 0;
    ProfileArtifactPreviewView? applied;
    final coordinator = ProfileCompileActionCoordinator(
      previewDraft: (_) async {
        previewCalls += 1;
        return _preview(snapshot);
      },
    );

    final result = await coordinator.preview(
      snapshot: snapshot,
      isCurrent: (_) => true,
      applyPreview: (preview, _) => applied = preview,
    );

    expect(previewCalls, 1);
    expect(result, same(applied));
    expect(result?.result.configYaml, 'mode: rule\n');
  });

  test('newer preview owns the result when the exact draft is unchanged',
      () async {
    final snapshot = _draft();
    final firstResult = Completer<ProfileArtifactPreviewView>();
    final secondResult = Completer<ProfileArtifactPreviewView>();
    var previewCalls = 0;
    final applied = <String>[];
    final coordinator = ProfileCompileActionCoordinator(
      previewDraft: (_) {
        previewCalls += 1;
        return previewCalls == 1 ? firstResult.future : secondResult.future;
      },
    );

    final first = coordinator.preview(
      snapshot: snapshot,
      isCurrent: (_) => true,
      applyPreview: (preview, _) => applied.add(preview.result.configYaml),
    );
    final second = coordinator.preview(
      snapshot: snapshot,
      isCurrent: (_) => true,
      applyPreview: (preview, _) => applied.add(preview.result.configYaml),
    );

    secondResult.complete(
      _preview(snapshot, configYaml: 'mode: newer\n'),
    );
    expect(
      (await second)?.result.configYaml,
      'mode: newer\n',
    );

    firstResult.complete(
      _preview(snapshot, configYaml: 'mode: older\n'),
    );
    expect(await first, isNull);
    expect(applied, ['mode: newer\n']);
  });

  test('newer preview suppresses an older failure for the same draft',
      () async {
    final snapshot = _draft();
    final firstResult = Completer<ProfileArtifactPreviewView>();
    final secondResult = Completer<ProfileArtifactPreviewView>();
    var previewCalls = 0;
    final applied = <String>[];
    final coordinator = ProfileCompileActionCoordinator(
      previewDraft: (_) {
        previewCalls += 1;
        return previewCalls == 1 ? firstResult.future : secondResult.future;
      },
    );

    final first = coordinator.preview(
      snapshot: snapshot,
      isCurrent: (_) => true,
      applyPreview: (preview, _) => applied.add(preview.result.configYaml),
    );
    final second = coordinator.preview(
      snapshot: snapshot,
      isCurrent: (_) => true,
      applyPreview: (preview, _) => applied.add(preview.result.configYaml),
    );

    secondResult.complete(
      _preview(snapshot, configYaml: 'mode: current\n'),
    );
    expect(
      (await second)?.result.configYaml,
      'mode: current\n',
    );

    firstResult.completeError(
      StateError('older preview failed'),
      StackTrace.current,
    );
    expect(await first, isNull);
    expect(applied, ['mode: current\n']);
  });

  test('stale draft is rejected before issuing a preview read', () async {
    final snapshot = _draft();
    var previewCalls = 0;
    final coordinator = ProfileCompileActionCoordinator(
      previewDraft: (_) async {
        previewCalls += 1;
        return _preview(snapshot);
      },
    );

    final result = await coordinator.preview(
      snapshot: snapshot,
      isCurrent: (_) => false,
      applyPreview: (_, __) => fail('stale preview must not be applied'),
    );

    expect(result, isNull);
    expect(previewCalls, 0);
  });

  test('draft changed during preview suppresses the stale result', () async {
    final snapshot = _draft();
    var current = true;
    final coordinator = ProfileCompileActionCoordinator(
      previewDraft: (_) async {
        current = false;
        return _preview(snapshot);
      },
    );

    final result = await coordinator.preview(
      snapshot: snapshot,
      isCurrent: (_) => current,
      applyPreview: (_, __) => fail('stale preview must not be applied'),
    );

    expect(result, isNull);
  });

  test('failure is surfaced only while its draft is still current', () async {
    final snapshot = _draft();
    var current = true;
    final coordinator = ProfileCompileActionCoordinator(
      previewDraft: (_) async {
        current = false;
        throw StateError('old preview failed');
      },
    );

    expect(
      await coordinator.preview(
        snapshot: snapshot,
        isCurrent: (_) => current,
        applyPreview: (_, __) {},
      ),
      isNull,
    );

    final activeFailure = ProfileCompileActionCoordinator(
      previewDraft: (_) async => throw StateError('current preview failed'),
    );
    await expectLater(
      activeFailure.preview(
        snapshot: snapshot,
        isCurrent: (_) => true,
        applyPreview: (_, __) {},
      ),
      throwsA(isA<StateError>()),
    );
  });

  test('compile coordinator fences a bound draft with one catalog snapshot',
      () async {
    final snapshot = _draft(
      baseProfileId: 'profile-a',
      expectedBaseProfileContentSha256: _oldHash,
    );
    CoreStateVersionView? requestedMinimum;
    final coordinator = ProfileCompileCoordinator(
      listProfiles: () async => _catalog(
        _summary('profile-a', contentSha256: _oldHash),
      ),
      previewProfileArtifact: (
        content, {
        required sourceName,
        required minimumStateVersion,
        required smartRouting,
        baseProfileId,
        expectedBaseProfileContentSha256,
      }) async {
        requestedMinimum = minimumStateVersion;
        expect(content, snapshot.content);
        expect(sourceName, snapshot.sourceName);
        expect(baseProfileId, 'profile-a');
        expect(expectedBaseProfileContentSha256, _oldHash);
        return _preview(snapshot, sourceStateVersion: minimumStateVersion);
      },
    );

    final result = await coordinator.previewDraft(snapshot);

    expect(requestedMinimum, _version);
    expect(result.baseProfileId, 'profile-a');
  });

  test('compile coordinator fails before preview when base changed', () async {
    final snapshot = _draft(
      baseProfileId: 'profile-a',
      expectedBaseProfileContentSha256: _oldHash,
    );
    var previewCalls = 0;
    final coordinator = ProfileCompileCoordinator(
      listProfiles: () async => _catalog(
        _summary('profile-a', contentSha256: _differentHash),
      ),
      previewProfileArtifact: (
        _, {
        required sourceName,
        required minimumStateVersion,
        required smartRouting,
        baseProfileId,
        expectedBaseProfileContentSha256,
      }) async {
        previewCalls += 1;
        return _preview(snapshot);
      },
    );

    await expectLater(
      coordinator.previewDraft(snapshot),
      throwsA(isA<StateError>()),
    );
    expect(previewCalls, 0);
  });
}

const _oldHash =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _differentHash =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
final _version = CoreStateVersionView(
  lineage: 's1:11111111111111111111111111111111',
  generation: 7,
);

ProfileCompileDraftSnapshot _draft({
  String? baseProfileId,
  String? expectedBaseProfileContentSha256,
}) {
  const content = 'proxies: []\n';
  return ProfileCompileDraftSnapshot(
    content: content,
    sourceName: 'draft.yaml',
    contentSha256: profileEditorContentSha256(content),
    smartRouting: true,
    baseProfileId: baseProfileId,
    expectedBaseProfileContentSha256: expectedBaseProfileContentSha256,
  );
}

ProfileArtifactPreviewView _preview(
  ProfileCompileDraftSnapshot snapshot, {
  CoreStateVersionView? sourceStateVersion,
  String configYaml = 'mode: rule\n',
}) =>
    ProfileArtifactPreviewView(
      contentDescriptor: ProfileContentDescriptorView(
        contentSizeBytes: snapshot.contentSizeBytes,
        contentSha256: snapshot.contentSha256,
      ),
      baseProfileId: snapshot.baseProfileId,
      sourceStateVersion: sourceStateVersion ?? _version,
      validUntilUnixSeconds: 0,
      result: CompileResultView(
        configHash:
            'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
        configYaml: configYaml,
        warnings: const [],
        runtimeRulesApplied: const [],
      ),
    );

ProfileListView _catalog(ProfileSummaryView summary) => ProfileListView(
      activeProfileId: summary.id,
      profiles: [summary],
      stateVersion: _version,
    );

ProfileSummaryView _summary(
  String id, {
  required String contentSha256,
}) =>
    ProfileSummaryView(
      id: id,
      sourceName: 'saved.yaml',
      engine: 'mihomo',
      configHash: '',
      importedAt: 1,
      updatedAt: 1,
      contentSizeBytes: 12,
      contentSha256: contentSha256,
      nodeCount: 0,
      proxyGroupCount: 0,
      ruleCount: 0,
      warningCount: 0,
      active: true,
    );
