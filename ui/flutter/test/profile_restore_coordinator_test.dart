import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';
import 'package:netpilot/profile/profile_restore_coordinator.dart';
import 'package:netpilot/profile/profile_restore_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('recovers mutations before loading typed startup state', () async {
    final calls = <String>[];
    final profileList = _profileList(
      profileIds: const ['a', 'b'],
      activeProfileId: 'b',
    );
    final coordinator = _coordinator(
      calls: calls,
      profileList: profileList,
      preferences: const UiPreferencesView(
        language: 'zh',
        smartRouting: false,
        generation: 9,
      ),
    );

    final plan = await coordinator.loadPlan();

    expect(calls, ['recoverMutations', 'loadPreferences', 'listProfiles']);
    expect(plan.workspace.profiles, same(profileList.profiles));
    expect(plan.smartRouting, isFalse);
    expect(plan.activeSummary?.id, 'b');
  });

  test('resolves active profile with a read-only runtime lookup', () async {
    final calls = <String>[];
    final summary = _summary('b', active: true);
    final profileList = ProfileListView.fromJson({
      'state_version': const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 1,
      },
      'active_profile_id': 'b',
      'profiles': [_recordJson('b', active: true)],
    });
    final coordinator = _coordinator(
      calls: calls,
      profileList: profileList,
    );
    final plan = ProfileRestorePlan(
      workspace:
          const ProfileWorkspaceSnapshot.empty().updateProfiles(profileList),
      smartRouting: true,
      activeSummary: summary,
      catalogStateVersion: profileList.stateVersion,
    );

    final update = await coordinator.resolvePlan(plan);

    expect(calls, [
      'profileDetail:b:${_contentSha('content for b')}:${profileList.stateVersion}',
      'profileContent:b:${_contentSha('content for b')}',
      'runtimeConfig:b:preview=true',
      'listProfiles',
    ]);
    expect(update?.workspace.profile?.id, 'b');
    expect(update?.workspace.profiles, same(profileList.profiles));
    expect(update?.editorContent, 'content for b');
  });

  test('returns a typed content failure without reading runtime config',
      () async {
    final calls = <String>[];
    final profileList = _profileList(
      profileIds: const ['b'],
      activeProfileId: 'b',
    );
    final coordinator = _coordinator(
      calls: calls,
      profileList: profileList,
      loadProfileContent: (
        profileId, {
        required expectedContentSha256,
      }) async {
        calls.add('profileContent:$profileId');
        throw StateError('content unavailable');
      },
    );
    final plan = profileRestorePlan(
      current: const ProfileWorkspaceSnapshot.empty(),
      preferences: const UiPreferencesView(
        language: 'zh',
        smartRouting: true,
        generation: 1,
      ),
      profileList: profileList,
    );

    final outcome = await coordinator.resolvePlanOutcome(plan);

    expect(outcome.kind, ProfileHydrationOutcomeKind.failed);
    expect(outcome.failure?.phase, ProfileHydrationPhase.content);
    expect(outcome.failure?.cause, isA<StateError>());
    expect(outcome.target?.profileId, 'b');
    expect(calls, [
      'profileDetail:b:${_contentSha('content for b')}:${profileList.stateVersion}',
      'profileContent:b',
    ]);
  });

  test('classifies restored metadata mismatch as a content failure', () async {
    final calls = <String>[];
    final profileList = _profileList(
      profileIds: const ['b'],
      activeProfileId: 'b',
    );
    final coordinator = _coordinator(
      calls: calls,
      profileList: profileList,
      loadProfileContent: (
        profileId, {
        required expectedContentSha256,
      }) async {
        calls.add('profileContent:$profileId');
        return ProfileContentView(
          profileId: profileId,
          contentSha256: _contentSha('different content'),
          contentSizeBytes: 17,
          content: 'different content',
          stateVersion: _stateVersion(),
        );
      },
    );
    final plan = profileRestorePlan(
      current: const ProfileWorkspaceSnapshot.empty(),
      preferences: const UiPreferencesView(
        language: 'zh',
        smartRouting: true,
        generation: 1,
      ),
      profileList: profileList,
    );

    final outcome = await coordinator.resolvePlanOutcome(plan);

    expect(outcome.kind, ProfileHydrationOutcomeKind.failed);
    expect(outcome.failure?.phase, ProfileHydrationPhase.content);
    expect(
      outcome.failure?.cause.toString(),
      contains('does not match catalog summary metadata'),
    );
    expect(calls, [
      'profileDetail:b:${_contentSha('content for b')}:${profileList.stateVersion}',
      'profileContent:b',
    ]);
  });

  test('returns a typed runtime failure after content hydration', () async {
    final calls = <String>[];
    final profileList = _profileList(
      profileIds: const ['b'],
      activeProfileId: 'b',
    );
    final coordinator = _coordinator(
      calls: calls,
      profileList: profileList,
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        calls.add('runtimeConfig:$profileId:preview=$preview');
        throw StateError('runtime unavailable');
      },
    );
    final plan = profileRestorePlan(
      current: const ProfileWorkspaceSnapshot.empty(),
      preferences: const UiPreferencesView(
        language: 'zh',
        smartRouting: true,
        generation: 1,
      ),
      profileList: profileList,
    );

    final outcome = await coordinator.resolvePlanOutcome(plan);

    expect(outcome.kind, ProfileHydrationOutcomeKind.failed);
    expect(outcome.failure?.phase, ProfileHydrationPhase.runtime);
    expect(outcome.failure?.cause, isA<StateError>());
    expect(calls, [
      'profileDetail:b:${_contentSha('content for b')}:${profileList.stateVersion}',
      'profileContent:b:${_contentSha('content for b')}',
      'runtimeConfig:b:preview=true',
    ]);
  });

  test('does not issue a mutation or runtime read without an active profile',
      () async {
    final calls = <String>[];
    final coordinator = _coordinator(
      calls: calls,
      profileList: ProfileListView.fromJson(const {
        'state_version': {
          'lineage': 's1:11111111111111111111111111111111',
          'generation': 1
        },
        'profiles': []
      }),
    );
    const plan = ProfileRestorePlan(
      workspace: ProfileWorkspaceSnapshot.empty(),
      smartRouting: true,
    );

    final update = await coordinator.resolvePlan(plan);

    expect(update, isNull);
    expect(calls, isEmpty);
  });

  test('closes an authoritative inactive restore window', () async {
    final calls = <String>[];
    final profileList = ProfileListView.fromJson(const {
      'state_version': {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 1,
      },
      'active_profile_id': '',
      'profiles': [],
    });
    final coordinator = _coordinator(
      calls: calls,
      profileList: profileList,
    );
    final plan = profileRestorePlan(
      current: const ProfileWorkspaceSnapshot.empty(),
      preferences: const UiPreferencesView(
        language: 'zh',
        smartRouting: true,
        generation: 1,
      ),
      profileList: profileList,
    );

    final outcome = await coordinator.resolvePlanOutcome(plan);

    expect(outcome.kind, ProfileHydrationOutcomeKind.noActiveProfile);
    expect(calls, ['listProfiles']);
  });

  test('fails closed before state reads when mutation recovery fails',
      () async {
    final calls = <String>[];
    final coordinator = _coordinator(
      calls: calls,
      profileList: _profileList(profileIds: const ['a']),
      recoverMutations: () async {
        calls.add('recoverMutations');
        throw StateError('journal unavailable');
      },
    );

    await expectLater(coordinator.loadPlan(), throwsStateError);
    expect(calls, ['recoverMutations']);
  });
}

ProfileRestoreCoordinator _coordinator({
  required List<String> calls,
  required ProfileListView profileList,
  UiPreferencesView preferences = const UiPreferencesView(
    language: 'zh',
    smartRouting: true,
    generation: 1,
  ),
  Future<void> Function()? recoverMutations,
  ProfileRestoreDetailLoader? loadProfileDetail,
  ProfileRestoreContentLoader? loadProfileContent,
  ProfileRestoreRuntimeConfigLoader? loadRuntimeConfig,
}) {
  return ProfileRestoreCoordinator(
    current: () => const ProfileWorkspaceSnapshot.empty(),
    recoverMutations: recoverMutations ??
        () async {
          calls.add('recoverMutations');
        },
    loadPreferences: () async {
      calls.add('loadPreferences');
      return preferences;
    },
    listProfiles: ({minimumStateVersion}) async {
      calls.add('listProfiles');
      return profileList;
    },
    loadProfileDetail: loadProfileDetail ??
        (
          profileId, {
          required expectedContentSha256,
          minimumStateVersion,
        }) async {
          calls.add(
            'profileDetail:$profileId:$expectedContentSha256:$minimumStateVersion',
          );
          return ProfileDetailView(
            profile: _profile(profileId),
            updatedAt: 1,
            stateVersion: _stateVersion(),
          );
        },
    loadProfileContent: loadProfileContent ??
        (
          profileId, {
          required expectedContentSha256,
        }) async {
          calls.add('profileContent:$profileId:$expectedContentSha256');
          final content = 'content for $profileId';
          return ProfileContentView(
            profileId: profileId,
            contentSha256: _contentSha(content),
            contentSizeBytes: utf8.encode(content).length,
            content: content,
            stateVersion: _stateVersion(),
          );
        },
    loadRuntimeConfig: loadRuntimeConfig ??
        (profileId, {bool preview = false}) async {
          calls.add('runtimeConfig:$profileId:preview=$preview');
          return _runtimeConfig('balanced', profileId: profileId);
        },
  );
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
        _recordJson(
          id,
          active: id ==
              (activeProfileId.isEmpty ? profileIds.first : activeProfileId),
        ),
    ],
  });
}

Map<String, Object> _recordJson(String id, {bool active = false}) {
  return {
    'id': id,
    'source_name': '$id.yaml',
    'engine': 'mihomo',
    'config_hash': 'profile-$id',
    'imported_at': 1,
    'updated_at': 1,
    'content_size_bytes': utf8.encode('content for $id').length,
    'content_sha256': _contentSha('content for $id'),
    'node_count': 0,
    'proxy_group_count': 0,
    'rule_count': 0,
    'warning_count': 0,
    'active': active,
  };
}

ProfileSummaryView _summary(String id, {bool active = false}) {
  return ProfileSummaryView.fromJson(_recordJson(id, active: active));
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
    contentSizeBytes: utf8.encode('content for $id').length,
    contentSha256: _contentSha('content for $id'),
  );
}

RuntimeConfigView _runtimeConfig(
  String strategy, {
  String profileId = '',
}) {
  return RuntimeConfigView.fromJson({
    if (profileId.isNotEmpty) 'profile_id': profileId,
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

CoreStateVersionView _stateVersion() {
  return CoreStateVersionView.fromJson(const {
    'lineage': 's1:11111111111111111111111111111111',
    'generation': 1,
  });
}

String _contentSha(String content) =>
    'sha256:${sha256.convert(utf8.encode(content))}';
