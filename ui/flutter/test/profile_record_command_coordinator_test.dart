import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_mutation_recovery.dart';
import 'package:netpilot/profile/profile_record_command_coordinator.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('select activates summary then refreshes profile list', () async {
    final calls = <String>[];
    final profileList = _profileList(
      profileIds: const ['a', 'b'],
      activeProfileId: 'b',
      sourceNames: const {'b': 'b-authoritative.yaml'},
      contents: const {'b': 'authoritative content for b'},
    );
    final coordinator = _coordinator(
      calls: calls,
      activateProfile: (profileId, {resumeHandle}) async {
        expect(resumeHandle, isNull);
        calls.add('activate:$profileId');
        return _profileCommit(
          profileId,
          common.Operation.OPERATION_ACTIVATE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        calls.add('list');
        return profileList;
      },
    );

    final result = await coordinator.select(_profileSummary('b'));

    expect(calls, const ['activate:b', 'list']);
    expect(result.summary.id, 'b');
    expect(result.summary.sourceName, 'b-authoritative.yaml');
    expect(
      result.summary.contentSha256,
      _contentSha('authoritative content for b'),
    );
    expect(result.profileList, same(profileList));
  });

  test('rename active profile returns activation plan with latest workspace',
      () async {
    final calls = <String>[];
    final owner = _profileMutationOwner('a');
    var current = _workspace('old', activeId: 'a');
    final profileList = _profileList(
      profileIds: const ['a', 'b'],
      sourceNames: const {'a': 'renamed-authoritative.yaml'},
      contents: const {'a': 'authoritative renamed content'},
    );
    final coordinator = _coordinator(
      calls: calls,
      current: () => current,
      renameProfile: (actualOwner, sourceName, {resumeHandle}) async {
        expect(actualOwner, same(owner));
        expect(resumeHandle, isNull);
        calls.add('rename:${actualOwner.summary.id}:$sourceName');
        return _profileCommit(
          actualOwner.summary.id,
          common.Operation.OPERATION_RENAME_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        calls.add('list');
        current = _workspace('latest', activeId: 'a');
        return profileList;
      },
    );

    final result = await coordinator.rename(
      owner: owner,
      sourceName: 'renamed.yaml',
    );

    expect(calls, const ['rename:a:renamed.yaml', 'list']);
    expect(result.profileList, same(profileList));
    expect(result.plan.requiresSummaryHydration, isTrue);
    expect(result.plan.summaryToActivate?.sourceName,
        'renamed-authoritative.yaml');
    expect(
      result.plan.summaryToActivate?.contentSha256,
      _contentSha('authoritative renamed content'),
    );
  });

  test('rename inactive profile refreshes profile list only', () async {
    final owner = _profileMutationOwner('b');
    final profileList = _profileList(profileIds: const ['a', 'b']);
    final coordinator = _coordinator(
      current: () => _workspace('current', activeId: 'a'),
      renameProfile: (actualOwner, sourceName, {resumeHandle}) async {
        expect(actualOwner, same(owner));
        expect(resumeHandle, isNull);
        return _profileCommit(
          actualOwner.summary.id,
          common.Operation.OPERATION_RENAME_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        return profileList;
      },
    );

    final result = await coordinator.rename(
      owner: owner,
      sourceName: 'b-renamed.yaml',
    );

    expect(result.plan.requiresSummaryHydration, isFalse);
    expect(result.plan.immediateUpdate?.workspace.profile?.id, 'a');
    expect(result.plan.immediateUpdate?.workspace.profiles,
        same(profileList.profiles));
  });

  test('delete activates remaining active record', () async {
    final calls = <String>[];
    final owner = _profileMutationOwner('a');
    final profileList = _profileList(
      profileIds: const ['b', 'c'],
      activeProfileId: 'c',
    );
    final coordinator = _coordinator(
      calls: calls,
      current: () => _workspace('current', activeId: 'a'),
      deleteProfile: (actualOwner, {resumeHandle}) async {
        expect(actualOwner, same(owner));
        expect(resumeHandle, isNull);
        calls.add('delete:${actualOwner.summary.id}');
        return _profileCommit(
          actualOwner.summary.id,
          common.Operation.OPERATION_DELETE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        calls.add('list');
        return profileList;
      },
    );

    final result = await coordinator.delete(owner);

    expect(calls, const ['delete:a', 'list']);
    expect(result.profileList, same(profileList));
    expect(result.plan.requiresSummaryHydration, isTrue);
    expect(result.plan.summaryToActivate?.id, 'c');
  });

  test('delete last profile returns immediate clear plan', () async {
    final owner = _profileMutationOwner('a');
    final emptyList = ProfileListView.fromJson(const {
      'state_version': {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 1
      },
      'profiles': []
    });
    final coordinator = _coordinator(
      current: () => _workspace('current', activeId: 'a'),
      deleteProfile: (actualOwner, {resumeHandle}) async {
        expect(actualOwner, same(owner));
        expect(resumeHandle, isNull);
        return _profileCommit(
          actualOwner.summary.id,
          common.Operation.OPERATION_DELETE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        return emptyList;
      },
    );

    final result = await coordinator.delete(owner);

    expect(result.profileList, same(emptyList));
    expect(result.plan.requiresSummaryHydration, isFalse);
    expect(result.plan.immediateUpdate?.workspace.profile, isNull);
  });

  test('activate post-commit retry only repeats authoritative read', () async {
    final calls = <String>[];
    var mutationCalls = 0;
    var listCalls = 0;
    final recovery = ProfileMutationRecoveryCoordinator();
    final coordinator = _coordinator(
      calls: calls,
      recovery: recovery,
      activateProfile: (profileId, {resumeHandle}) async {
        mutationCalls += 1;
        calls.add('activate:$profileId');
        return _profileCommit(
          profileId,
          common.Operation.OPERATION_ACTIVATE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        calls.add('list');
        listCalls += 1;
        if (listCalls == 1) {
          throw StateError('authoritative refresh failed');
        }
        return _profileList(
          profileIds: const ['a', 'b'],
          activeProfileId: 'b',
        );
      },
    );

    await expectLater(
      coordinator.select(_profileSummary('b')),
      throwsA(
        isA<ProfilePostCommitHydrationException>()
            .having((error) => error.profileId, 'profileId', 'b')
            .having((error) => error.stage, 'stage', 'listProfiles'),
      ),
    );

    final result = await coordinator.select(_profileSummary('b'));

    expect(result.summary.id, 'b');
    expect(mutationCalls, 1);
    expect(calls, const ['activate:b', 'list', 'list']);
    expect(recovery.pending, isA<CommittedNeedsHydration>());
  });

  test('rename post-commit retry only repeats authoritative read', () async {
    final owner = _profileMutationOwner('a');
    var mutationCalls = 0;
    var listCalls = 0;
    final recovery = ProfileMutationRecoveryCoordinator();
    final coordinator = _coordinator(
      recovery: recovery,
      current: () => _workspace('current', activeId: 'a'),
      renameProfile: (actualOwner, sourceName, {resumeHandle}) async {
        expect(actualOwner, same(owner));
        mutationCalls += 1;
        return _profileCommit(
          actualOwner.summary.id,
          common.Operation.OPERATION_RENAME_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        listCalls += 1;
        if (listCalls == 1) {
          throw StateError('rename refresh failed');
        }
        return _profileList(
          profileIds: const ['a', 'b'],
          sourceNames: const {'a': 'renamed.yaml'},
        );
      },
    );

    await expectLater(
      coordinator.rename(
        owner: owner,
        sourceName: 'renamed.yaml',
      ),
      throwsA(isA<ProfilePostCommitHydrationException>()),
    );
    expect(
      (recovery.pending as CommittedNeedsHydration).intent.catalogOwner,
      same(owner),
    );
    final result = await coordinator.rename(
      owner: owner,
      sourceName: 'renamed.yaml',
    );

    expect(result.plan.summaryToActivate?.sourceName, 'renamed.yaml');
    expect(mutationCalls, 1);
    expect(listCalls, 2);
  });

  test('delete post-commit retry only repeats authoritative read', () async {
    final owner = _profileMutationOwner('a');
    var mutationCalls = 0;
    var listCalls = 0;
    final recovery = ProfileMutationRecoveryCoordinator();
    final coordinator = _coordinator(
      recovery: recovery,
      current: () => _workspace('current', activeId: 'a'),
      deleteProfile: (actualOwner, {resumeHandle}) async {
        expect(actualOwner, same(owner));
        mutationCalls += 1;
        return _profileCommit(
          actualOwner.summary.id,
          common.Operation.OPERATION_DELETE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        listCalls += 1;
        if (listCalls == 1) {
          throw StateError('delete refresh failed');
        }
        return ProfileListView.fromJson(const {
          'state_version': {
            'lineage': 's1:11111111111111111111111111111111',
            'generation': 1
          },
          'profiles': []
        });
      },
    );

    await expectLater(
      coordinator.delete(owner),
      throwsA(isA<ProfilePostCommitHydrationException>()),
    );
    expect(
      (recovery.pending as CommittedNeedsHydration).intent.catalogOwner,
      same(owner),
    );
    final result = await coordinator.delete(owner);

    expect(result.plan.immediateUpdate?.workspace.profile, isNull);
    expect(mutationCalls, 1);
    expect(listCalls, 2);
  });

  test('pending activate recovery blocks a different mutation intent',
      () async {
    final renameOwner = _profileMutationOwner('a');
    var renameCalls = 0;
    final recovery = ProfileMutationRecoveryCoordinator();
    final coordinator = _coordinator(
      recovery: recovery,
      activateProfile: (profileId, {resumeHandle}) async => _profileCommit(
        profileId,
        common.Operation.OPERATION_ACTIVATE_PROFILE,
      ),
      renameProfile: (owner, sourceName, {resumeHandle}) async {
        renameCalls += 1;
        return _profileCommit(
          owner.summary.id,
          common.Operation.OPERATION_RENAME_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async =>
          throw StateError('refresh failed'),
    );

    await expectLater(
      coordinator.select(_profileSummary('b')),
      throwsA(isA<ProfilePostCommitHydrationException>()),
    );
    await expectLater(
      coordinator.rename(
        owner: renameOwner,
        sourceName: 'renamed.yaml',
      ),
      throwsA(
        isA<ProfileMutationRecoveryException>().having(
          (error) => error.pending.intent.operation,
          'pending operation',
          ProfileMutationOperation.activate,
        ),
      ),
    );

    expect(renameCalls, 0);
    expect(recovery.pending, isA<CommittedNeedsHydration>());
  });

  test('ambiguous activate explicitly resumes its original handle', () async {
    final handle = _mutationHandle(
      operation: common.Operation.OPERATION_ACTIVATE_PROFILE,
    );
    final resumeHandles = <NetPilotMutationHandle?>[];
    var businessEffects = 0;
    final coordinator = _coordinator(
      activateProfile: (profileId, {resumeHandle}) async {
        resumeHandles.add(resumeHandle);
        if (resumeHandle == null) {
          businessEffects += 1;
          throw NetPilotMutationPendingException(
            handle: handle,
            message: 'activate ambiguous',
          );
        }
        return _profileCommit(
          profileId,
          common.Operation.OPERATION_ACTIVATE_PROFILE,
          handle: resumeHandle,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        return _profileList(
          profileIds: const ['a', 'b'],
          activeProfileId: 'b',
        );
      },
    );

    await expectLater(
      coordinator.select(_profileSummary('b')),
      throwsA(isA<NetPilotMutationPendingException>()),
    );
    await coordinator.select(_profileSummary('b'));

    expect(resumeHandles[0], isNull);
    expect(resumeHandles[1], same(handle));
    expect(businessEffects, 1);
  });

  test('ambiguous rename explicitly resumes its original handle', () async {
    final owner = _profileMutationOwner('a');
    final handle = _mutationHandle(
      operation: common.Operation.OPERATION_RENAME_PROFILE,
    );
    final resumeHandles = <NetPilotMutationHandle?>[];
    var businessEffects = 0;
    final recovery = ProfileMutationRecoveryCoordinator();
    final coordinator = _coordinator(
      recovery: recovery,
      current: () => _workspace('current', activeId: 'a'),
      renameProfile: (actualOwner, sourceName, {resumeHandle}) async {
        expect(actualOwner, same(owner));
        resumeHandles.add(resumeHandle);
        if (resumeHandle == null) {
          businessEffects += 1;
          throw NetPilotMutationPendingException(
            handle: handle,
            message: 'rename ambiguous',
          );
        }
        return _profileCommit(
          actualOwner.summary.id,
          common.Operation.OPERATION_RENAME_PROFILE,
          handle: resumeHandle,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        return _profileList(
          profileIds: const ['a', 'b'],
          sourceNames: const {'a': 'renamed.yaml'},
        );
      },
    );

    await expectLater(
      coordinator.rename(
        owner: owner,
        sourceName: 'renamed.yaml',
      ),
      throwsA(isA<NetPilotMutationPendingException>()),
    );
    expect(
      (recovery.pending as ProfileMutationNeedsResume).intent.catalogOwner,
      same(owner),
    );
    await coordinator.rename(
      owner: owner,
      sourceName: 'renamed.yaml',
    );

    expect(resumeHandles[0], isNull);
    expect(resumeHandles[1], same(handle));
    expect(businessEffects, 1);
  });

  test('ambiguous rename cannot be resumed with changed command parameters',
      () async {
    final owner = _profileMutationOwner('a');
    final handle = _mutationHandle(
      operation: common.Operation.OPERATION_RENAME_PROFILE,
    );
    var mutationCalls = 0;
    final recovery = ProfileMutationRecoveryCoordinator();
    final coordinator = _coordinator(
      recovery: recovery,
      renameProfile: (actualOwner, sourceName, {resumeHandle}) async {
        expect(actualOwner, same(owner));
        mutationCalls += 1;
        throw NetPilotMutationPendingException(
          handle: handle,
          message: 'rename ambiguous',
        );
      },
    );

    await expectLater(
      coordinator.rename(
        owner: owner,
        sourceName: 'first.yaml',
      ),
      throwsA(isA<NetPilotMutationPendingException>()),
    );
    expect(
      (recovery.pending as ProfileMutationNeedsResume).intent.catalogOwner,
      same(owner),
    );
    await expectLater(
      coordinator.rename(
        owner: owner,
        sourceName: 'changed.yaml',
      ),
      throwsA(isA<ProfileMutationRecoveryException>()),
    );

    expect(mutationCalls, 1);
    expect(recovery.pending, isA<ProfileMutationNeedsResume>());
  });

  test('ambiguous delete explicitly resumes its original handle', () async {
    final owner = _profileMutationOwner('a');
    final handle = _mutationHandle(
      operation: common.Operation.OPERATION_DELETE_PROFILE,
    );
    final resumeHandles = <NetPilotMutationHandle?>[];
    var businessEffects = 0;
    final recovery = ProfileMutationRecoveryCoordinator();
    final coordinator = _coordinator(
      recovery: recovery,
      current: () => _workspace('current', activeId: 'a'),
      deleteProfile: (actualOwner, {resumeHandle}) async {
        expect(actualOwner, same(owner));
        resumeHandles.add(resumeHandle);
        if (resumeHandle == null) {
          businessEffects += 1;
          throw NetPilotMutationPendingException(
            handle: handle,
            message: 'delete ambiguous',
          );
        }
        return _profileCommit(
          actualOwner.summary.id,
          common.Operation.OPERATION_DELETE_PROFILE,
          handle: resumeHandle,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        return ProfileListView.fromJson(const {
          'state_version': {
            'lineage': 's1:11111111111111111111111111111111',
            'generation': 1
          },
          'profiles': []
        });
      },
    );

    await expectLater(
      coordinator.delete(owner),
      throwsA(isA<NetPilotMutationPendingException>()),
    );
    expect(
      (recovery.pending as ProfileMutationNeedsResume).intent.catalogOwner,
      same(owner),
    );
    await coordinator.delete(owner);

    expect(resumeHandles[0], isNull);
    expect(resumeHandles[1], same(handle));
    expect(businessEffects, 1);
  });
}

ProfileSummaryCommandCoordinator _coordinator({
  List<String>? calls,
  ProfileSummaryWorkspaceProvider? current,
  ProfileSummaryActivator? activateProfile,
  ProfileSummaryRenamer? renameProfile,
  ProfileSummaryDeleter? deleteProfile,
  ProfileSummaryListLoader? listProfiles,
  ProfileMutationRecoveryCoordinator? recovery,
}) {
  return ProfileSummaryCommandCoordinator(
    current: current ?? () => _workspace('default', activeId: 'a'),
    activateProfile: activateProfile ??
        (profileId, {resumeHandle}) async {
          expect(resumeHandle, isNull);
          calls?.add('activate:$profileId');
          return _profileCommit(
            profileId,
            common.Operation.OPERATION_ACTIVATE_PROFILE,
          );
        },
    renameProfile: renameProfile ??
        (owner, sourceName, {resumeHandle}) async {
          expect(resumeHandle, isNull);
          calls?.add('rename:${owner.summary.id}:$sourceName');
          return _profileCommit(
            owner.summary.id,
            common.Operation.OPERATION_RENAME_PROFILE,
          );
        },
    deleteProfile: deleteProfile ??
        (owner, {resumeHandle}) async {
          expect(resumeHandle, isNull);
          calls?.add('delete:${owner.summary.id}');
          return _profileCommit(
            owner.summary.id,
            common.Operation.OPERATION_DELETE_PROFILE,
          );
        },
    listProfiles: listProfiles ??
        ({minimumStateVersion}) async {
          expect(minimumStateVersion, _stateVersion());
          calls?.add('list');
          return _profileList(profileIds: const ['a']);
        },
    mutationRecovery: recovery ?? ProfileMutationRecoveryCoordinator(),
  );
}

NetPilotMutationHandle _mutationHandle({
  required common.Operation operation,
}) {
  const created = 1000;
  const expires = 2000;
  return NetPilotMutationHandle(
    common.MutationRef(
      logicalId: 'm1:$created:$expires:11111111111111111111111111111111',
      operation: operation,
      payloadFingerprint:
          'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      createdUnixMs: Int64(created),
      expiresUnixMs: Int64(expires),
    ),
  );
}

ProfileWorkspaceSnapshot _workspace(String label, {required String activeId}) {
  final profileList = _profileList(profileIds: const ['a', 'b']);
  final active = profileList.profiles.firstWhere(
    (summary) => summary.id == activeId,
    orElse: () => profileList.profiles.first,
  );
  return ProfileWorkspaceSnapshot(
    profile: _profileFromSummary(active),
    catalog: profileList,
    runtimeConfig: _runtimeConfig(label),
    compiledPreview: const CompiledProfilePreview.empty(),
    pathProbeResult: null,
  );
}

ProfileListView _profileList({
  required List<String> profileIds,
  String activeProfileId = '',
  Map<String, String> sourceNames = const {},
  Map<String, String> contents = const {},
}) {
  final effectiveActiveProfileId =
      activeProfileId.isEmpty && profileIds.isNotEmpty
          ? profileIds.first
          : activeProfileId;
  return ProfileListView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'active_profile_id': effectiveActiveProfileId,
    'profiles': [
      for (final id in profileIds)
        {
          'id': id,
          'source_name': sourceNames[id] ?? '$id.yaml',
          'engine': 'mihomo',
          'config_hash': 'hash-$id',
          'imported_at': 1,
          'updated_at': 2,
          'content_size_bytes':
              utf8.encode(contents[id] ?? 'content for $id').length,
          'content_sha256': _contentSha(contents[id] ?? 'content for $id'),
          'node_count': 0,
          'proxy_group_count': 0,
          'rule_count': 0,
          'warning_count': 0,
          'active': id == effectiveActiveProfileId,
        },
    ],
  });
}

ProfileSummaryView _profileSummary(
  String id, {
  String? sourceName,
  String? content,
  bool active = false,
}) {
  final effectiveContent = content ?? 'content for $id';
  return ProfileSummaryView(
    id: id,
    sourceName: sourceName ?? '$id.yaml',
    engine: 'mihomo',
    configHash: 'hash-$id',
    importedAt: 1,
    updatedAt: 2,
    contentSizeBytes: utf8.encode(effectiveContent).length,
    contentSha256: _contentSha(effectiveContent),
    nodeCount: 0,
    proxyGroupCount: 0,
    ruleCount: 0,
    warningCount: 0,
    active: active,
  );
}

ProfileCatalogMutationOwnerView _profileMutationOwner(
  String id, {
  String activeProfileId = 'a',
  String? sourceName,
  String? content,
}) {
  return ProfileCatalogMutationOwnerView(
    catalogStateVersion: _stateVersion(),
    catalogActiveProfileId: activeProfileId,
    summary: _profileSummary(
      id,
      sourceName: sourceName,
      content: content,
      active: id == activeProfileId,
    ),
  );
}

ProfileView _profileFromSummary(ProfileSummaryView summary) => ProfileView(
      id: summary.id,
      sourceName: summary.sourceName,
      engine: summary.engine,
      configHash: summary.configHash,
      nodes: const [],
      proxyGroups: const [],
      rules: const [],
      warnings: const [],
      contentSizeBytes: summary.contentSizeBytes,
      contentSha256: summary.contentSha256,
    );

RuntimeConfigView _runtimeConfig(String strategy) {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'runtime_policy': {
      'enabled': true,
      'strategy': strategy,
    },
  });
}

String _contentSha(String content) =>
    'sha256:${sha256.convert(utf8.encode(content))}';

CoreStateVersionView _stateVersion({int generation = 1}) {
  return CoreStateVersionView(
    lineage: 's1:11111111111111111111111111111111',
    generation: generation,
  );
}

ProfileMutationCommit _profileCommit(
  String profileId,
  common.Operation operation, {
  NetPilotMutationHandle? handle,
  int generation = 1,
}) {
  return ProfileMutationCommit(
    profileId: profileId,
    handle: handle ?? _mutationHandle(operation: operation),
    stateVersion: _stateVersion(generation: generation),
  );
}
