import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_hydration_snapshot_loader.dart';

void main() {
  group('active profile bounded hydration', () {
    test('loads OP130 detail before optional OP124 content and closes OP105',
        () async {
      final calls = <String>[];
      final initial = _catalog(generation: 2);
      final loader = _loader(
        calls: calls,
        closingCatalog: initial,
        runtimeConfig: _runtimeConfig(profileId: 'target', generation: 2),
      );

      final snapshot = await loader.loadActive(
        initialCatalog: initial,
        expectedSummary: initial.activeSummary!,
        minimumStateVersion: initial.stateVersion,
        includeContent: true,
      );

      expect(snapshot.catalog, same(initial));
      expect(snapshot.summary.id, 'target');
      expect(snapshot.profile.id, 'target');
      expect(snapshot.content?.content, 'content for target');
      expect(snapshot.runtimeConfig.profileId, 'target');
      expect(calls, [
        'detail:target:${_sha('content for target')}:${initial.stateVersion}',
        'content:target:${_sha('content for target')}',
        'runtime:target:preview=true',
        'catalog:${initial.stateVersion}',
      ]);
    });

    test('skips OP124 when the caller only needs parsed detail', () async {
      final calls = <String>[];
      final initial = _catalog(generation: 2);
      final snapshot = await _loader(
        calls: calls,
        closingCatalog: initial,
        runtimeConfig: _runtimeConfig(profileId: 'target', generation: 2),
      ).loadActive(
        initialCatalog: initial,
        expectedSummary: initial.activeSummary!,
        minimumStateVersion: initial.stateVersion,
        includeContent: false,
      );

      expect(snapshot.content, isNull);
      expect(calls.where((call) => call.startsWith('content:')), isEmpty);
      expect(calls.first, startsWith('detail:target:'));
    });

    test('rejects detail metadata that does not match the OP105 summary',
        () async {
      final initial = _catalog(generation: 2);
      final detail = _detail(
        profile: _profile('target', sourceName: 'changed.yaml'),
        generation: 2,
      );

      await expectLater(
        _loader(
          closingCatalog: initial,
          detail: detail,
          runtimeConfig: _runtimeConfig(profileId: 'target', generation: 2),
        ).loadActive(
          initialCatalog: initial,
          expectedSummary: initial.activeSummary!,
          minimumStateVersion: initial.stateVersion,
          includeContent: false,
        ),
        throwsA(
          isA<ProfileHydrationSnapshotFailure>()
              .having(
                (failure) => failure.phase,
                'phase',
                ProfileHydrationSnapshotPhase.detail,
              )
              .having(
                (failure) => failure.cause.toString(),
                'cause',
                contains('does not match catalog summary metadata'),
              ),
        ),
      );
    });

    test('rejects detail older than the opening OP105 version', () async {
      final initial = _catalog(generation: 2);

      await expectLater(
        _loader(
          closingCatalog: initial,
          detail: _detail(generation: 1),
          runtimeConfig: _runtimeConfig(profileId: 'target', generation: 2),
        ).loadActive(
          initialCatalog: initial,
          expectedSummary: initial.activeSummary!,
          minimumStateVersion: initial.stateVersion,
          includeContent: false,
        ),
        throwsA(
          isA<ProfileHydrationSnapshotFailure>()
              .having(
                (failure) => failure.phase,
                'phase',
                ProfileHydrationSnapshotPhase.detail,
              )
              .having(
                (failure) => failure.cause.toString(),
                'cause',
                contains('does not cover the initial catalog'),
              ),
        ),
      );
    });

    test('rejects OP124 content older than the parsed detail', () async {
      final initial = _catalog(generation: 3);

      await expectLater(
        _loader(
          closingCatalog: initial,
          detail: _detail(generation: 3),
          contentGeneration: 2,
          runtimeConfig: _runtimeConfig(profileId: 'target', generation: 3),
        ).loadActive(
          initialCatalog: initial,
          expectedSummary: initial.activeSummary!,
          minimumStateVersion: initial.stateVersion,
          includeContent: true,
        ),
        throwsA(
          isA<ProfileHydrationSnapshotFailure>()
              .having(
                (failure) => failure.phase,
                'phase',
                ProfileHydrationSnapshotPhase.content,
              )
              .having(
                (failure) => failure.cause.toString(),
                'cause',
                contains('does not cover the parsed detail'),
              ),
        ),
      );
    });

    test('rejects a runtime response for another profile', () async {
      final initial = _catalog(generation: 2);

      await expectLater(
        _loader(
          closingCatalog: initial,
          runtimeConfig: _runtimeConfig(profileId: 'other', generation: 2),
        ).loadActive(
          initialCatalog: initial,
          expectedSummary: initial.activeSummary!,
          minimumStateVersion: initial.stateVersion,
          includeContent: true,
        ),
        throwsA(
          isA<ProfileHydrationSnapshotFailure>()
              .having(
                (failure) => failure.phase,
                'phase',
                ProfileHydrationSnapshotPhase.runtime,
              )
              .having(
                (failure) => failure.cause.toString(),
                'cause',
                contains('another profile'),
              ),
        ),
      );
    });

    for (final oldRuntime in <({String name, String lineage, int generation})>[
      (
        name: 'another lineage',
        lineage: _otherLineage,
        generation: 2,
      ),
      (
        name: 'an older generation',
        lineage: _lineage,
        generation: 1,
      ),
    ]) {
      test('rejects runtime from ${oldRuntime.name}', () async {
        final initial = _catalog(generation: 2);

        await expectLater(
          _loader(
            closingCatalog: initial,
            runtimeConfig: _runtimeConfig(
              profileId: 'target',
              lineage: oldRuntime.lineage,
              generation: oldRuntime.generation,
            ),
          ).loadActive(
            initialCatalog: initial,
            expectedSummary: initial.activeSummary!,
            minimumStateVersion: initial.stateVersion,
            includeContent: true,
          ),
          throwsA(
            isA<ProfileHydrationSnapshotFailure>()
                .having(
                  (failure) => failure.phase,
                  'phase',
                  ProfileHydrationSnapshotPhase.runtime,
                )
                .having(
                  (failure) => failure.cause.toString(),
                  'cause',
                  contains('does not cover profile hydration reads'),
                ),
          ),
        );
      });
    }

    test('rejects a closing catalog newer than the runtime read', () async {
      final initial = _catalog(generation: 2);

      await expectLater(
        _loader(
          closingCatalog: _catalog(generation: 3),
          runtimeConfig: _runtimeConfig(profileId: 'target', generation: 2),
        ).loadActive(
          initialCatalog: initial,
          expectedSummary: initial.activeSummary!,
          minimumStateVersion: initial.stateVersion,
          includeContent: true,
        ),
        throwsA(
          isA<ProfileHydrationSnapshotFailure>()
              .having(
                (failure) => failure.phase,
                'phase',
                ProfileHydrationSnapshotPhase.catalog,
              )
              .having(
                (failure) => failure.cause.toString(),
                'cause',
                contains('changed after the runtime read'),
              ),
        ),
      );
    });

    test('rejects active identity drift in the closing catalog', () async {
      final initial = _catalog(generation: 2);

      await expectLater(
        _loader(
          closingCatalog: _catalog(
            generation: 2,
            activeProfileId: 'other',
          ),
          runtimeConfig: _runtimeConfig(profileId: 'target', generation: 2),
        ).loadActive(
          initialCatalog: initial,
          expectedSummary: initial.activeSummary!,
          minimumStateVersion: initial.stateVersion,
          includeContent: true,
        ),
        throwsA(
          isA<ProfileHydrationSnapshotFailure>()
              .having(
                (failure) => failure.phase,
                'phase',
                ProfileHydrationSnapshotPhase.catalog,
              )
              .having(
                (failure) => failure.cause.toString(),
                'cause',
                contains('active identity drifted'),
              ),
        ),
      );
    });

    test('rejects any bounded summary drift in the closing catalog', () async {
      final initial = _catalog(generation: 2);

      await expectLater(
        _loader(
          closingCatalog: _catalog(
            generation: 2,
            targetNodeCount: 2,
          ),
          runtimeConfig: _runtimeConfig(profileId: 'target', generation: 2),
        ).loadActive(
          initialCatalog: initial,
          expectedSummary: initial.activeSummary!,
          minimumStateVersion: initial.stateVersion,
          includeContent: false,
        ),
        throwsA(
          isA<ProfileHydrationSnapshotFailure>()
              .having(
                (failure) => failure.phase,
                'phase',
                ProfileHydrationSnapshotPhase.catalog,
              )
              .having(
                (failure) => failure.cause.toString(),
                'cause',
                contains('summary identity drifted'),
              ),
        ),
      );
    });
  });
}

ProfileHydrationSnapshotLoader _loader({
  List<String>? calls,
  required ProfileListView closingCatalog,
  ProfileDetailView? detail,
  int contentGeneration = 2,
  required RuntimeConfigView runtimeConfig,
}) {
  return ProfileHydrationSnapshotLoader(
    listProfiles: ({minimumStateVersion}) async {
      calls?.add('catalog:$minimumStateVersion');
      return closingCatalog;
    },
    loadProfileDetail: (
      profileId, {
      required expectedContentSha256,
      minimumStateVersion,
    }) async {
      calls?.add(
        'detail:$profileId:$expectedContentSha256:$minimumStateVersion',
      );
      return detail ?? _detail(generation: 2);
    },
    loadProfileContent: (
      profileId, {
      required expectedContentSha256,
    }) async {
      calls?.add('content:$profileId:$expectedContentSha256');
      final content = 'content for $profileId';
      return ProfileContentView(
        profileId: profileId,
        contentSha256: _sha(content),
        contentSizeBytes: utf8.encode(content).length,
        content: content,
        stateVersion: _stateVersion(generation: contentGeneration),
      );
    },
    loadRuntimeConfig: (profileId, {bool preview = false}) async {
      calls?.add('runtime:$profileId:preview=$preview');
      return runtimeConfig;
    },
  );
}

ProfileListView _catalog({
  required int generation,
  String activeProfileId = 'target',
  int targetNodeCount = 1,
}) {
  return ProfileListView(
    stateVersion: _stateVersion(generation: generation),
    activeProfileId: activeProfileId,
    profiles: [
      _summary(
        'target',
        active: activeProfileId == 'target',
        nodeCount: targetNodeCount,
      ),
      _summary('other', active: activeProfileId == 'other'),
    ],
  );
}

ProfileSummaryView _summary(
  String profileId, {
  required bool active,
  int nodeCount = 1,
}) {
  final content = 'content for $profileId';
  return ProfileSummaryView(
    id: profileId,
    sourceName: '$profileId.yaml',
    engine: 'mihomo',
    configHash: 'config-$profileId',
    importedAt: 1,
    updatedAt: 2,
    contentSizeBytes: utf8.encode(content).length,
    contentSha256: _sha(content),
    nodeCount: nodeCount,
    proxyGroupCount: 0,
    ruleCount: 0,
    warningCount: 0,
    active: active,
  );
}

ProfileDetailView _detail({
  ProfileView? profile,
  required int generation,
}) {
  return ProfileDetailView(
    profile: profile ?? _profile('target'),
    updatedAt: 2,
    stateVersion: _stateVersion(generation: generation),
  );
}

ProfileView _profile(String profileId, {String? sourceName}) {
  final content = 'content for $profileId';
  return ProfileView(
    id: profileId,
    sourceName: sourceName ?? '$profileId.yaml',
    configHash: 'config-$profileId',
    engine: 'mihomo',
    nodes: [
      NodeView(displayName: 'node-a', type: 'ss', endpointHash: 'endpoint'),
    ],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
    contentSizeBytes: utf8.encode(content).length,
    contentSha256: _sha(content),
  );
}

RuntimeConfigView _runtimeConfig({
  required String profileId,
  String lineage = _lineage,
  required int generation,
}) {
  return RuntimeConfigView.fromJson({
    'profile_id': profileId,
    'state_version': {
      'lineage': lineage,
      'generation': generation,
    },
    'runtime_policy': const {
      'enabled': true,
      'strategy': 'balanced',
    },
  });
}

CoreStateVersionView _stateVersion({
  String lineage = _lineage,
  required int generation,
}) {
  return CoreStateVersionView(
    lineage: lineage,
    generation: generation,
  );
}

String _sha(String content) => 'sha256:${sha256.convert(utf8.encode(content))}';

const _lineage = 's1:11111111111111111111111111111111';
const _otherLineage = 's1:22222222222222222222222222222222';
