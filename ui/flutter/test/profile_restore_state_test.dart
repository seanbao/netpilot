import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_restore_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('restore plan uses typed preferences and the durable active profile',
      () {
    final list = _profileList(
      profileIds: const ['a', 'b'],
      activeProfileId: 'b',
    );
    final plan = profileRestorePlan(
      current: const ProfileWorkspaceSnapshot.empty(),
      preferences: const UiPreferencesView(
        language: 'zh',
        smartRouting: false,
        generation: 7,
        quickSettingsHintAcknowledged: true,
      ),
      profileList: list,
    );

    expect(plan.workspace.profiles, same(list.profiles));
    expect(plan.workspace.profile, isNull);
    expect(plan.smartRouting, isFalse);
    expect(plan.quickSettingsHintAcknowledged, isTrue);
    expect(plan.activeSummary?.id, 'b');
    expect(plan.catalogStateVersion, list.stateVersion);
    expect(plan.hydrationTarget?.profileId, 'b');
    expect(
      plan.hydrationTarget?.catalogStateVersion,
      list.stateVersion,
    );
    expect(
      plan.matchesHydrationTarget(plan.hydrationTarget!),
      isTrue,
    );
  });

  test('restore plan has no active summary when profile list is empty', () {
    final plan = profileRestorePlan(
      current: const ProfileWorkspaceSnapshot.empty(),
      preferences: const UiPreferencesView(
        language: 'en',
        smartRouting: true,
        generation: 3,
      ),
      profileList: ProfileListView.fromJson(const {
        'state_version': {
          'lineage': 's1:11111111111111111111111111111111',
          'generation': 1
        },
        'profiles': []
      }),
    );

    expect(plan.smartRouting, isTrue);
    expect(plan.workspace.profiles, isEmpty);
    expect(plan.activeSummary, isNull);
    expect(plan.hydrationTarget, isNull);
  });

  test(
      'saved catalog without active identity does not select its first summary',
      () {
    final profileList = ProfileListView.fromJson({
      'state_version': const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 1,
      },
      'active_profile_id': '',
      'profiles': [
        for (final id in const ['a', 'b'])
          {
            'id': id,
            'source_name': '$id.yaml',
            'engine': 'mihomo',
            'config_hash': 'profile-$id',
            'active': false,
          },
      ],
    });

    final plan = profileRestorePlan(
      current: const ProfileWorkspaceSnapshot.empty(),
      preferences: const UiPreferencesView(
        language: 'en',
        smartRouting: true,
        generation: 3,
      ),
      profileList: profileList,
    );

    expect(plan.workspace.profiles, hasLength(2));
    expect(plan.activeSummary, isNull);
    expect(plan.hydrationTarget, isNull);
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
          'active': id == activeProfileId,
        },
    ],
  });
}
