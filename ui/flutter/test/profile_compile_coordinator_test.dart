import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_compile_action_coordinator.dart';
import 'package:netpilot/profile/profile_compile_coordinator.dart';
import 'package:netpilot/profile/profile_editor_state.dart';

void main() {
  test('new draft preview uses the complete catalog version without a base',
      () async {
    final draft = _draft();
    final events = <String>[];
    final coordinator = ProfileCompileCoordinator(
      listProfiles: () async {
        events.add('list');
        return _catalog();
      },
      previewProfileArtifact: (
        content, {
        required sourceName,
        required minimumStateVersion,
        required smartRouting,
        baseProfileId,
        expectedBaseProfileContentSha256,
      }) async {
        events.add('preview');
        expect(minimumStateVersion, _version);
        expect(baseProfileId, isNull);
        expect(expectedBaseProfileContentSha256, isNull);
        expect(smartRouting, isFalse);
        return _preview(draft);
      },
    );

    final result = await coordinator.previewDraft(draft);

    expect(events, ['list', 'preview']);
    expect(result.contentDescriptor.contentSha256, draft.contentSha256);
  });

  test('preview response with another content identity is rejected', () async {
    final draft = _draft();
    final coordinator = ProfileCompileCoordinator(
      listProfiles: () async => _catalog(),
      previewProfileArtifact: (
        _, {
        required sourceName,
        required minimumStateVersion,
        required smartRouting,
        baseProfileId,
        expectedBaseProfileContentSha256,
      }) async {
        return ProfileArtifactPreviewView(
          contentDescriptor: const ProfileContentDescriptorView(
            contentSizeBytes: 1,
            contentSha256:
                'sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
          ),
          baseProfileId: null,
          sourceStateVersion: _version,
          validUntilUnixSeconds: 0,
          result: _result(),
        );
      },
    );

    await expectLater(
      coordinator.previewDraft(draft),
      throwsA(isA<StateError>()),
    );
  });

  test('preview response older than the catalog is rejected', () async {
    final draft = _draft();
    final coordinator = ProfileCompileCoordinator(
      listProfiles: () async => _catalog(),
      previewProfileArtifact: (
        _, {
        required sourceName,
        required minimumStateVersion,
        required smartRouting,
        baseProfileId,
        expectedBaseProfileContentSha256,
      }) async {
        return _preview(
          draft,
          sourceStateVersion: CoreStateVersionView(
            lineage: _version.lineage,
            generation: _version.generation - 1,
          ),
        );
      },
    );

    await expectLater(
      coordinator.previewDraft(draft),
      throwsA(isA<StateError>()),
    );
  });
}

final _version = CoreStateVersionView(
  lineage: 's1:11111111111111111111111111111111',
  generation: 8,
);

ProfileCompileDraftSnapshot _draft() {
  const content = 'proxies: []\n';
  return ProfileCompileDraftSnapshot(
    content: content,
    sourceName: 'draft.yaml',
    contentSha256: profileEditorContentSha256(content),
    smartRouting: false,
  );
}

ProfileListView _catalog() => ProfileListView(
      activeProfileId: '',
      profiles: const [],
      stateVersion: _version,
    );

ProfileArtifactPreviewView _preview(
  ProfileCompileDraftSnapshot draft, {
  CoreStateVersionView? sourceStateVersion,
}) =>
    ProfileArtifactPreviewView(
      contentDescriptor: ProfileContentDescriptorView(
        contentSizeBytes: draft.contentSizeBytes,
        contentSha256: draft.contentSha256,
      ),
      baseProfileId: null,
      sourceStateVersion: sourceStateVersion ?? _version,
      validUntilUnixSeconds: 0,
      result: _result(),
    );

CompileResultView _result() => CompileResultView(
      configHash:
          'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
      configYaml: 'mode: rule\n',
      warnings: const [],
      runtimeRulesApplied: const [],
    );
