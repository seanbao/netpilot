import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_import_coordinator.dart';
import 'package:netpilot/profile/profile_import_state.dart';

void main() {
  test('pickFileDraft picks a file and normalizes source name', () async {
    final calls = <String>[];
    final coordinator = ProfileImportCoordinator(
      inlineSourceName: 'test-inline',
      pickProfileFile: () async {
        calls.add('pick');
        return const PickedProfileView(
          sourceName: ' home.yaml ',
          contentLease: _lease,
        );
      },
      importProfile: (_) async {
        throw StateError('not used');
      },
      listProfiles: _emptyProfileList,
    );

    final draft = await coordinator.pickFileDraft(nextTabIndex: 2);

    expect(calls, const ['pick']);
    expect(draft?.content, isNull);
    expect(draft?.contentLease, same(_lease));
    expect(draft?.sourceName, 'home.yaml');
    expect(draft?.nextTabIndex, 2);
  });

  test('pickFileDraft falls back to inline source name', () async {
    final coordinator = ProfileImportCoordinator(
      inlineSourceName: 'test-inline',
      pickProfileFile: () async {
        return const PickedProfileView(
          sourceName: '   ',
          contentLease: _lease,
        );
      },
      importProfile: (_) async {
        throw StateError('not used');
      },
      listProfiles: _emptyProfileList,
    );

    final draft = await coordinator.pickFileDraft(nextTabIndex: 0);

    expect(draft?.sourceName, 'test-inline');
    expect(draft?.content, isNull);
    expect(draft?.contentLease, same(_lease));
  });

  test('pickFileDraft returns null when the user cancels selection', () async {
    final coordinator = ProfileImportCoordinator(
      inlineSourceName: 'test-inline',
      pickProfileFile: () async => null,
      importProfile: (_) async {
        throw StateError('not used');
      },
      listProfiles: _emptyProfileList,
    );

    expect(
      await coordinator.pickFileDraft(nextTabIndex: 0),
      isNull,
    );
  });

  test('preview imports the complete typed draft', () async {
    final calls = <String>[];
    final coordinator = ProfileImportCoordinator(
      inlineSourceName: 'test-inline',
      pickProfileFile: () async {
        throw StateError('not used');
      },
      importProfile: (draft) async {
        calls.add('import:${draft.sourceName}:${draft.content}');
        return _profile(id: 'preview', sourceName: draft.sourceName);
      },
      listProfiles: () async {
        calls.add('list');
        return _profileList();
      },
    );
    final draft = ProfileImportDraft(
      content: 'proxies: []',
      sourceName: 'home.yaml',
      nextTabIndex: 1,
    );

    final result = await coordinator.preview(draft);

    expect(calls, const ['import:home.yaml:proxies: []', 'list']);
    expect(result.draft, same(draft));
    expect(result.profile.id, 'preview');
    expect(result.profile.sourceName, 'home.yaml');
    expect(result.hasExactContentMatch, isFalse);
  });

  test('preview detects an exact hash and byte-size duplicate', () async {
    final result = await _previewWithExisting(
      existing: _profile(
        id: 'existing',
        sourceName: 'saved.yaml',
        contentSha256: _shaA,
        contentSizeBytes: 12,
      ),
      importedContentSha256: _shaA,
      importedContentSizeBytes: 12,
    );

    expect(result.hasExactContentMatch, isTrue);
    expect(
      result.exactContentMatches.single.sourceName,
      'saved.yaml',
    );
  });

  test('preview result snapshots exact matches across confirmation', () {
    final source = <ProfileSummaryView>[
      _profileList(
        profiles: [
          _profile(id: 'existing', sourceName: 'saved.yaml'),
        ],
      ).profiles.single,
    ];
    final result = _previewResult(source);

    source.clear();

    expect(result.exactContentMatches.single.sourceName, 'saved.yaml');
  });

  test('preview result exposes immutable exact matches', () {
    final result = _previewResult(
      <ProfileSummaryView>[
        _profileList(
          profiles: [
            _profile(id: 'existing', sourceName: 'saved.yaml'),
          ],
        ).profiles.single,
      ],
    );

    expect(
      () => result.exactContentMatches.clear(),
      throwsUnsupportedError,
    );
  });

  test('preview catalog owner rejects a later catalog generation', () async {
    var generation = 1;
    final coordinator = ProfileImportCoordinator(
      inlineSourceName: 'test-inline',
      pickProfileFile: () async {
        throw StateError('not used');
      },
      importProfile: (draft) async =>
          _profile(id: 'preview', sourceName: draft.sourceName),
      listProfiles: () async => _profileList(generation: generation),
    );
    final preview = await coordinator.preview(
      ProfileImportDraft(
        content: 'proxies: []',
        sourceName: 'imported.yaml',
        nextTabIndex: 0,
      ),
    );

    generation = 2;

    expect(
      await coordinator.catalogOwnerIsCurrent(preview.catalogOwner),
      isFalse,
    );
  });

  test('preview catalog owner includes the active profile identity', () {
    final owner = ProfileImportCatalogOwner.capture(
      _profileList(activeProfileId: 'profile-a'),
    );

    expect(
      owner.matches(_profileList(activeProfileId: 'profile-b')),
      isFalse,
    );
  });

  test('preview does not match the same hash with a different size', () async {
    final result = await _previewWithExisting(
      existing: _profile(
        id: 'existing',
        sourceName: 'saved.yaml',
        contentSha256: _shaA,
        contentSizeBytes: 13,
      ),
      importedContentSha256: _shaA,
      importedContentSizeBytes: 12,
    );

    expect(result.hasExactContentMatch, isFalse);
  });

  test('preview does not match the same size with a different hash', () async {
    final result = await _previewWithExisting(
      existing: _profile(
        id: 'existing',
        sourceName: 'saved.yaml',
        contentSha256: _shaB,
        contentSizeBytes: 12,
      ),
      importedContentSha256: _shaA,
      importedContentSizeBytes: 12,
    );

    expect(result.hasExactContentMatch, isFalse);
  });
}

Future<ProfileImportPreviewResult> _previewWithExisting({
  required ProfileView existing,
  required String importedContentSha256,
  required int importedContentSizeBytes,
}) {
  final coordinator = ProfileImportCoordinator(
    inlineSourceName: 'test-inline',
    pickProfileFile: () async {
      throw StateError('not used');
    },
    importProfile: (draft) async => _profile(
      id: 'preview',
      sourceName: draft.sourceName,
      contentSha256: importedContentSha256,
      contentSizeBytes: importedContentSizeBytes,
    ),
    listProfiles: () async => _profileList(profiles: [existing]),
  );
  return coordinator.preview(
    ProfileImportDraft(
      content: 'proxies: []',
      sourceName: 'imported.yaml',
      nextTabIndex: 0,
    ),
  );
}

ProfileImportPreviewResult _previewResult(
  List<ProfileSummaryView> exactContentMatches,
) {
  return ProfileImportPreviewResult(
    draft: ProfileImportDraft(
      content: 'proxies: []',
      sourceName: 'imported.yaml',
      nextTabIndex: 0,
    ),
    profile: _profile(id: 'preview', sourceName: 'imported.yaml'),
    catalogOwner: ProfileImportCatalogOwner.capture(_profileList()),
    exactContentMatches: exactContentMatches,
  );
}

Future<ProfileListView> _emptyProfileList() async => _profileList();

ProfileListView _profileList({
  List<ProfileView> profiles = const [],
  String activeProfileId = '',
  int generation = 1,
}) {
  return ProfileListView(
    activeProfileId: activeProfileId,
    profiles: [
      for (final profile in profiles)
        ProfileSummaryView(
          id: profile.id,
          sourceName: profile.sourceName,
          engine: profile.engine,
          configHash: profile.configHash,
          importedAt: 1,
          updatedAt: 1,
          contentSizeBytes: profile.contentSizeBytes,
          contentSha256: profile.contentSha256,
          nodeCount: profile.nodes.length,
          proxyGroupCount: profile.proxyGroups.length,
          ruleCount: profile.rules.length,
          warningCount: profile.warnings.length,
          active: false,
        ),
    ],
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    ),
  );
}

const _lease = ProfileContentLeaseView(
  opaqueToken: 'lease-token',
  descriptor: ProfileContentDescriptorView(
    contentSizeBytes: 9,
    contentSha256:
        'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
  ),
  createdUnixMs: 1735689600000,
  expiresUnixMs: 1735689900000,
);

ProfileView _profile({
  required String id,
  required String sourceName,
  String contentSha256 = _shaA,
  int contentSizeBytes = 12,
}) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': sourceName,
    'config_hash': 'hash-$id',
    'content_sha256': contentSha256,
    'content_size_bytes': contentSizeBytes,
  });
}

const _shaA =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _shaB =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
