import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_record_selection_state.dart';
import 'package:netpilot/profile/profile_workflow_coordinator.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('saves profile content and reloads runtime/profile list once', () async {
    final calls = <String>[];
    final profileList = _profileList(
      profileIds: const ['old', 'saved'],
      activeProfileId: 'saved',
    );
    final coordinator = _coordinator(
      calls: calls,
      profileList: profileList,
      saveProfileResult: 'saved',
      runtimeConfig: _runtimeConfig('balanced', profileId: 'saved'),
    );

    final result = await coordinator.saveProfileContent(
      content: 'rules: []',
      sourceName: 'saved.yaml',
      nextTabIndex: 3,
    );

    expect(calls, [
      'saveProfile:saved.yaml:rules: []',
      'listProfiles',
      'profileDetail:saved:${_contentSha(_fixtureContent('saved'))}',
      'runtimeConfig:saved:preview=true',
      'listProfiles',
    ]);
    expect(result.profile.id, 'saved');
    expect(result.update.workspace.profile?.id, 'saved');
    expect(result.update.workspace.profiles, same(profileList.profiles));
    expect(result.update.workspace.runtimeConfig?.runtimePolicy.strategy,
        'balanced');
    expect(result.update.nextTabIndex, 3);
  });

  test('save workflow has no legacy app-state persistence branch', () async {
    final calls = <String>[];
    final coordinator = _coordinator(
      calls: calls,
      profileList: _profileList(profileIds: const ['saved']),
      saveProfileResult: 'saved',
      runtimeConfig: _runtimeConfig('manual_order', profileId: 'saved'),
    );

    await coordinator.saveProfileContent(
      content: 'rules: []',
      sourceName: 'saved.yaml',
      nextTabIndex: null,
    );

    expect(calls, [
      'saveProfile:saved.yaml:rules: []',
      'listProfiles',
      'profileDetail:saved:${_contentSha(_fixtureContent('saved'))}',
      'runtimeConfig:saved:preview=true',
      'listProfiles',
    ]);
  });

  test('post-commit save retry hydrates reads without reissuing mutation',
      () async {
    final calls = <String>[];
    var mutationCalls = 0;
    var listCalls = 0;
    final refreshFailure = StateError('authoritative refresh failed');
    final recovery = ProfileMutationRecoveryCoordinator();
    final commit = _profileCommit(
      'saved',
      common.Operation.OPERATION_SAVE_PROFILE,
    );
    final coordinator = ProfileWorkflowCoordinator(
      current: () => const ProfileWorkspaceSnapshot.empty(),
      saveProfile: (
        content, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) async {
        expect(profileId, isNull);
        mutationCalls += 1;
        calls.add('saveProfile:$sourceName:$content');
        return commit;
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        calls.add('listProfiles');
        listCalls += 1;
        if (listCalls == 1) {
          throw refreshFailure;
        }
        return _profileList(profileIds: const ['saved']);
      },
      loadProfileDetail: _profileDetailLoader(calls),
      loadProfileContent: _unusedProfileContentLoader,
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        calls.add('runtimeConfig:$profileId:preview=$preview');
        return _runtimeConfig('unused', profileId: profileId);
      },
      mutationRecovery: recovery,
    );

    await expectLater(
      coordinator.saveProfileContent(
        content: 'rules: []',
        sourceName: 'saved.yaml',
        nextTabIndex: null,
      ),
      throwsA(
        isA<ProfilePostCommitHydrationException>()
            .having((error) => error.profileId, 'profileId', 'saved')
            .having((error) => error.cause, 'cause', same(refreshFailure)),
      ),
    );

    expect(
      recovery.pending,
      isA<CommittedNeedsHydration>()
          .having((state) => state.profileId, 'profileId', 'saved')
          .having((state) => state.commit, 'commit', same(commit))
          .having((state) => state.stage, 'stage', 'listProfiles'),
    );

    final result = await coordinator.saveProfileContent(
      content: 'rules: []',
      sourceName: 'saved.yaml',
      nextTabIndex: null,
    );

    expect(result.profile.id, 'saved');
    expect(recovery.pending, isNull);
    expect(mutationCalls, 1);
    expect(calls, [
      'saveProfile:saved.yaml:rules: []',
      'listProfiles',
      'listProfiles',
      'profileDetail:saved:${_contentSha(_fixtureContent('saved'))}',
      'runtimeConfig:saved:preview=true',
      'listProfiles',
    ]);
  });

  test('ambiguous save resumes the same handle before read hydration',
      () async {
    final handle = _mutationHandle(
      operation: common.Operation.OPERATION_SAVE_PROFILE,
    );
    final resumeHandles = <NetPilotMutationHandle?>[];
    var businessEffects = 0;
    final recovery = ProfileMutationRecoveryCoordinator();
    final coordinator = ProfileWorkflowCoordinator(
      current: () => const ProfileWorkspaceSnapshot.empty(),
      saveProfile: (
        content, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) async {
        expect(profileId, isNull);
        resumeHandles.add(resumeHandle);
        if (resumeHandle == null) {
          businessEffects += 1;
          throw NetPilotMutationPendingException(
            handle: handle,
            message: 'outcome unknown',
          );
        }
        expect(resumeHandle, same(handle));
        return _profileCommit(
          'saved',
          common.Operation.OPERATION_SAVE_PROFILE,
          handle: handle,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        return _profileList(profileIds: const ['saved']);
      },
      loadProfileDetail: _profileDetailLoader(),
      loadProfileContent: _unusedProfileContentLoader,
      loadRuntimeConfig: (profileId, {bool preview = false}) async =>
          _runtimeConfig('resumed', profileId: profileId),
      mutationRecovery: recovery,
    );

    await expectLater(
      coordinator.saveProfileContent(
        content: 'rules: []',
        sourceName: 'saved.yaml',
        nextTabIndex: 1,
      ),
      throwsA(isA<NetPilotMutationPendingException>()),
    );

    expect(
      recovery.pending,
      isA<ProfileMutationNeedsResume>().having(
        (state) => state.handle,
        'handle',
        same(handle),
      ),
    );
    final result = await coordinator.saveProfileContent(
      content: 'rules: []',
      sourceName: 'saved.yaml',
      nextTabIndex: 1,
    );

    expect(result.profile.id, 'saved');
    expect(resumeHandles, [null, same(handle)]);
    expect(businessEffects, 1);
    expect(recovery.pending, isNull);
  });

  test('save hydration requires exactly one authoritative summary', () async {
    final coordinator = _coordinator(
      calls: <String>[],
      profileList: _profileList(profileIds: const ['other']),
      saveProfileResult: 'saved',
      runtimeConfig: _runtimeConfig('unused'),
    );

    await expectLater(
      coordinator.saveProfileContent(
        content: 'rules: []',
        sourceName: 'saved.yaml',
        nextTabIndex: null,
      ),
      throwsA(
        isA<ProfilePostCommitHydrationException>().having(
          (error) => error.cause,
          'cause',
          isA<StateError>().having(
            (error) => error.message,
            'message',
            contains('0 summaries for saved'),
          ),
        ),
      ),
    );
  });

  test('bound editor updates the same stable profile identity', () async {
    final calls = <String>[];
    final profileList = _profileList(profileIds: const ['stable']);
    final coordinator = ProfileWorkflowCoordinator(
      current: () => ProfileWorkspaceSnapshot(
        profile: _profile('stable'),
        catalog: profileList,
        runtimeConfig: _runtimeConfig('old'),
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
        editorBinding: ProfileEditorBinding(profileId: 'stable'),
      ),
      saveProfile: (
        content, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) async {
        calls.add('saveProfile:$profileId:$sourceName:$content');
        expect(resumeHandle, isNull);
        expect(
          expectedProfileContentSha256,
          _profile('stable').contentSha256,
        );
        return _profileCommit(
          'stable',
          common.Operation.OPERATION_SAVE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        calls.add('listProfiles');
        return profileList;
      },
      loadProfileDetail: _profileDetailLoader(calls),
      loadProfileContent: _unusedProfileContentLoader,
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        calls.add('runtimeConfig:$profileId:preview=$preview');
        return _runtimeConfig('updated', profileId: profileId);
      },
      mutationRecovery: ProfileMutationRecoveryCoordinator(),
    );

    final result = await coordinator.saveProfileContent(
      content: 'rules: [MATCH,DIRECT]',
      sourceName: 'stable.yaml',
      nextTabIndex: null,
    );

    expect(calls, [
      'saveProfile:stable:stable.yaml:rules: [MATCH,DIRECT]',
      'listProfiles',
      'profileDetail:stable:${_contentSha(_fixtureContent('stable'))}',
      'runtimeConfig:stable:preview=true',
      'listProfiles',
    ]);
    expect(result.profile.id, 'stable');
    expect(result.update.workspace.editorBinding?.profileId, 'stable');
  });

  test('bound save routes an exact policy reconcile through recovery identity',
      () async {
    final calls = <String>[];
    final profileList = _profileList(profileIds: const ['stable']);
    final decision =
        RoutingPolicyReconcileDecisionView.acknowledgeCustomNeedsAttention(
      expectedCurrentPolicySha256:
          'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
    );
    final coordinator = ProfileWorkflowCoordinator(
      current: () => ProfileWorkspaceSnapshot(
        profile: _profile('stable'),
        catalog: profileList,
        runtimeConfig: _runtimeConfig('old'),
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
        editorBinding: ProfileEditorBinding(profileId: 'stable'),
      ),
      saveProfile: (
        _, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) async =>
          throw StateError('ordinary save must not drop the reconcile'),
      saveProfileWithRoutingPolicyReconcile: (
        content, {
        required sourceName,
        required profileId,
        required expectedProfileContentSha256,
        required routingPolicyReconcile,
        resumeHandle,
      }) async {
        expect(profileId, 'stable');
        expect(expectedProfileContentSha256, _profile('stable').contentSha256);
        expect(routingPolicyReconcile, same(decision));
        expect(resumeHandle, isNull);
        calls.add('saveWithReconcile:$profileId:$sourceName:$content');
        return _profileCommit(
          'stable',
          common.Operation.OPERATION_SAVE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        calls.add('listProfiles');
        return profileList;
      },
      loadProfileDetail: _profileDetailLoader(calls),
      loadProfileContent: _unusedProfileContentLoader,
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        calls.add('runtimeConfig:$profileId:preview=$preview');
        return _runtimeConfig('updated', profileId: profileId);
      },
      mutationRecovery: ProfileMutationRecoveryCoordinator(),
    );

    await coordinator.saveProfileContent(
      content: 'rules: [MATCH,DIRECT]',
      sourceName: 'stable.yaml',
      nextTabIndex: null,
      routingPolicyReconcile: decision,
    );

    expect(calls.first,
        'saveWithReconcile:stable:stable.yaml:rules: [MATCH,DIRECT]');
    expect(calls.where((call) => call == 'listProfiles'), hasLength(2));
  });

  test('inline import creates a copy even when the editor is bound', () async {
    final calls = <String>[];
    final profileList = _profileList(
      profileIds: const ['stable', 'copy'],
      activeProfileId: 'copy',
    );
    final coordinator = ProfileWorkflowCoordinator(
      current: () => ProfileWorkspaceSnapshot(
        profile: _profile('stable'),
        catalog: profileList,
        runtimeConfig: _runtimeConfig('old'),
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
        editorBinding: ProfileEditorBinding(profileId: 'stable'),
      ),
      saveProfile: (
        content, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) async {
        calls.add('saveProfile:$profileId:$sourceName:$content');
        expect(profileId, isNull);
        expect(expectedProfileContentSha256, isNull);
        expect(resumeHandle, isNull);
        return _profileCommit(
          'copy',
          common.Operation.OPERATION_SAVE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        calls.add('listProfiles');
        return profileList;
      },
      loadProfileDetail: _profileDetailLoader(calls),
      loadProfileContent: _unusedProfileContentLoader,
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        calls.add('runtimeConfig:$profileId:preview=$preview');
        return _runtimeConfig('copied', profileId: profileId);
      },
      mutationRecovery: ProfileMutationRecoveryCoordinator(),
    );

    final result = await coordinator.importProfileContentAsCopy(
      content: 'rules: [MATCH,DIRECT]',
      sourceName: 'copy.yaml',
      nextTabIndex: 3,
    );

    expect(calls, [
      'saveProfile:null:copy.yaml:rules: [MATCH,DIRECT]',
      'listProfiles',
      'profileDetail:copy:${_contentSha(_fixtureContent('copy'))}',
      'runtimeConfig:copy:preview=true',
      'listProfiles',
    ]);
    expect(result.profile.id, 'copy');
    expect(result.update.workspace.editorBinding?.profileId, 'copy');
    expect(result.update.nextTabIndex, 3);
  });

  test('staged save hydrates content inside the bounded read window', () async {
    final calls = <String>[];
    final profileList = _profileList(profileIds: const ['staged']);
    final coordinator = ProfileWorkflowCoordinator(
      current: () => const ProfileWorkspaceSnapshot.empty(),
      saveProfile: (
        content, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) async =>
          throw StateError('inline save must not be called'),
      saveStagedProfile: (
        contentLease, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) async {
        calls.add('saveStaged:$sourceName:${contentLease.opaqueToken}');
        expect(profileId, isNull);
        expect(expectedProfileContentSha256, isNull);
        expect(resumeHandle, isNull);
        return _profileCommit(
          'staged',
          common.Operation.OPERATION_SAVE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        calls.add('listProfiles');
        return profileList;
      },
      loadProfileDetail: _profileDetailLoader(calls),
      loadProfileContent: (
        profileId, {
        required expectedContentSha256,
      }) async {
        calls.add('profileContent:$profileId');
        final content = _fixtureContent(profileId);
        return ProfileContentView(
          profileId: profileId,
          contentSha256: _contentSha(content),
          contentSizeBytes: utf8.encode(content).length,
          content: content,
          stateVersion: _stateVersion(),
        );
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        calls.add('runtimeConfig:$profileId:preview=$preview');
        return _runtimeConfig('staged', profileId: profileId);
      },
      mutationRecovery: ProfileMutationRecoveryCoordinator(),
    );
    const stagedContent = 'content for staged';

    final result = await coordinator.saveStagedProfileContent(
      contentLease: ProfileContentLeaseView(
        opaqueToken: 'lease-1',
        descriptor: ProfileContentDescriptorView(
          contentSizeBytes: utf8.encode(stagedContent).length,
          contentSha256: _contentSha(stagedContent),
        ),
        createdUnixMs: 1,
        expiresUnixMs: 2,
      ),
      sourceName: 'staged.yaml',
      nextTabIndex: 3,
    );

    expect(calls, [
      'saveStaged:staged.yaml:lease-1',
      'listProfiles',
      'profileDetail:staged:${_contentSha('content for staged')}',
      'profileContent:staged',
      'runtimeConfig:staged:preview=true',
      'listProfiles',
    ]);
    expect(result.profile.id, 'staged');
    expect(result.update.editorContent, stagedContent);
  });

  test('closing catalog retry does not reissue the committed save', () async {
    final recovery = ProfileMutationRecoveryCoordinator();
    var mutationCalls = 0;
    var listCalls = 0;
    var runtimeCalls = 0;
    final generationOne = _profileList(
      profileIds: const ['saved'],
      generation: 1,
    );
    final generationTwo = _profileList(
      profileIds: const ['saved'],
      generation: 2,
    );
    final coordinator = ProfileWorkflowCoordinator(
      current: () => const ProfileWorkspaceSnapshot.empty(),
      saveProfile: (
        content, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) async {
        mutationCalls += 1;
        return _profileCommit(
          'saved',
          common.Operation.OPERATION_SAVE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        listCalls += 1;
        return switch (listCalls) {
          1 => generationOne,
          2 || 3 || 4 => generationTwo,
          _ => throw StateError('unexpected catalog read'),
        };
      },
      loadProfileDetail: _profileDetailLoader(),
      loadProfileContent: _unusedProfileContentLoader,
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        runtimeCalls += 1;
        return _runtimeConfig(
          'balanced',
          profileId: profileId,
          generation: runtimeCalls,
        );
      },
      mutationRecovery: recovery,
    );

    await expectLater(
      coordinator.saveProfileContent(
        content: 'rules: []',
        sourceName: 'saved.yaml',
        nextTabIndex: null,
      ),
      throwsA(
        isA<ProfilePostCommitHydrationException>()
            .having((error) => error.stage, 'stage', 'closingCatalog')
            .having(
              (error) => error.cause.toString(),
              'cause',
              contains('changed after the runtime read'),
            ),
      ),
    );
    expect(recovery.pending, isA<CommittedNeedsHydration>());

    final result = await coordinator.saveProfileContent(
      content: 'rules: []',
      sourceName: 'saved.yaml',
      nextTabIndex: null,
    );

    expect(result.stateVersion, _stateVersion(generation: 2));
    expect(mutationCalls, 1);
    expect(runtimeCalls, 2);
    expect(listCalls, 4);
    expect(recovery.pending, isNull);
  });

  test('save mutation identity distinguishes create from bound update', () {
    final create = ProfileMutationIntent.save(
      content: 'rules: []',
      sourceName: 'profile.yaml',
      nextTabIndex: null,
    );
    final update = ProfileMutationIntent.save(
      content: 'rules: []',
      sourceName: 'profile.yaml',
      profileId: 'stable',
      nextTabIndex: null,
    );

    expect(create.profileId, isEmpty);
    expect(update.profileId, 'stable');
    expect(create, isNot(update));
    expect(create.contentDigest, isNot(update.contentDigest));
    expect(create.toString(), 'save(profile.yaml)');
    expect(update.toString(), 'save(stable)');
  });

  test('hydrates summary with preview runtime and optional profile list',
      () async {
    final calls = <String>[];
    final profileList = _profileList(
      profileIds: const ['a', 'b'],
      activeProfileId: 'b',
    );
    final coordinator = _coordinator(
      calls: calls,
      profileList: profileList,
      runtimeConfig: _runtimeConfig('latency_first', profileId: 'b'),
    );

    final update = await coordinator.activateProfileSummary(
      profileList.profiles.last,
      profileList: profileList,
    );

    expect(calls, [
      'profileDetail:b:${_contentSha('content for b')}',
      'profileContent:b:${_contentSha('content for b')}',
      'runtimeConfig:b:preview=true',
      'listProfiles',
    ]);
    expect(update.workspace.profile?.id, 'b');
    expect(update.workspace.profiles, same(profileList.profiles));
    expect(update.workspace.runtimeConfig?.runtimePolicy.strategy,
        'latency_first');
    expect(update.editorContent, 'content for b');
  });

  test('post-commit hydration rejects a catalog below the commit fence',
      () async {
    final recovery = ProfileMutationRecoveryCoordinator();
    final stale = _profileList(
      profileIds: const ['saved'],
      generation: 1,
    );
    final coordinator = ProfileWorkflowCoordinator(
      current: () => const ProfileWorkspaceSnapshot.empty(),
      saveProfile: (
        content, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) async =>
          _profileCommit(
        'saved',
        common.Operation.OPERATION_SAVE_PROFILE,
        generation: 2,
      ),
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion(generation: 2));
        return stale;
      },
      loadProfileDetail: _profileDetailLoader(),
      loadProfileContent: _unusedProfileContentLoader,
      loadRuntimeConfig: (profileId, {bool preview = false}) async =>
          _runtimeConfig('unused'),
      mutationRecovery: recovery,
    );

    await expectLater(
      coordinator.saveProfileContent(
        content: 'rules: []',
        sourceName: 'saved.yaml',
        nextTabIndex: null,
      ),
      throwsA(
        isA<ProfilePostCommitHydrationException>()
            .having((error) => error.stage, 'stage', 'listProfiles')
            .having(
              (error) => error.cause,
              'cause',
              isA<StateError>().having(
                (error) => error.message,
                'message',
                contains('does not cover committed state version'),
              ),
            ),
      ),
    );
    expect(
      (recovery.pending as CommittedNeedsHydration).commit.stateVersion,
      _stateVersion(generation: 2),
    );
  });

  test('applies immediate summary action without runtime lookup', () async {
    final calls = <String>[];
    final emptyList = ProfileListView.fromJson(const {
      'state_version': {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 1
      },
      'profiles': []
    });
    final coordinator = _coordinator(
      calls: calls,
      profileList: emptyList,
      runtimeConfig: _runtimeConfig('unused'),
    );
    final plan = deletedProfileSummaryActionPlan(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('old'),
        catalog: _profileList(
          profileIds: const ['old'],
          activeProfileId: 'old',
        ),
        runtimeConfig: _runtimeConfig('old'),
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
      ),
      profileList: emptyList,
    );

    final update = await coordinator.applySummaryActionPlan(plan);

    expect(calls, isEmpty);
    expect(update?.workspace.profile, isNull);
    expect(update?.workspace.profiles, isEmpty);
  });

  test('summary action hydration branch uses runtime and profile list',
      () async {
    final calls = <String>[];
    final profileList = _profileList(
      profileIds: const ['a', 'b'],
      activeProfileId: 'b',
    );
    final coordinator = _coordinator(
      calls: calls,
      profileList: profileList,
      runtimeConfig: _runtimeConfig('bandwidth_first', profileId: 'b'),
    );
    final currentCatalog = _profileList(
      profileIds: const ['a'],
      activeProfileId: 'a',
    );
    final plan = deletedProfileSummaryActionPlan(
      current: ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: currentCatalog,
        runtimeConfig: _runtimeConfig('old', profileId: 'a'),
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
      ),
      profileList: profileList,
    );

    final update = await coordinator.applySummaryActionPlan(
      plan,
      profileList: profileList,
    );

    expect(calls, [
      'profileDetail:b:${_contentSha('content for b')}',
      'profileContent:b:${_contentSha('content for b')}',
      'runtimeConfig:b:preview=true',
      'listProfiles',
    ]);
    expect(update?.workspace.profile?.id, 'b');
    expect(update?.workspace.runtimeConfig?.runtimePolicy.strategy,
        'bandwidth_first');
  });
}

ProfileWorkflowCoordinator _coordinator({
  required List<String> calls,
  required ProfileListView profileList,
  required RuntimeConfigView runtimeConfig,
  String? saveProfileResult,
}) {
  return ProfileWorkflowCoordinator(
    current: () => ProfileWorkspaceSnapshot(
      profile: _profile('current'),
      catalog: _profileList(
        profileIds: const ['current'],
        activeProfileId: 'current',
      ),
      runtimeConfig: _runtimeConfig('current'),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    ),
    saveProfile: (
      content, {
      required sourceName,
      profileId,
      expectedProfileContentSha256,
      resumeHandle,
    }) async {
      expect(resumeHandle, isNull);
      expect(profileId, isNull);
      calls.add('saveProfile:$sourceName:$content');
      return _profileCommit(
        saveProfileResult ?? 'saved',
        common.Operation.OPERATION_SAVE_PROFILE,
      );
    },
    loadRuntimeConfig: (profileId, {bool preview = false}) async {
      calls.add('runtimeConfig:$profileId:preview=$preview');
      return runtimeConfig;
    },
    loadProfileDetail: _profileDetailLoader(calls),
    loadProfileContent: (
      profileId, {
      required expectedContentSha256,
    }) async {
      calls.add('profileContent:$profileId:$expectedContentSha256');
      final content = _fixtureContent(profileId);
      return ProfileContentView(
        profileId: profileId,
        contentSha256: _contentSha(content),
        contentSizeBytes: utf8.encode(content).length,
        content: content,
        stateVersion: _stateVersion(),
      );
    },
    listProfiles: ({minimumStateVersion}) async {
      expect(minimumStateVersion, _stateVersion());
      calls.add('listProfiles');
      return profileList;
    },
    mutationRecovery: ProfileMutationRecoveryCoordinator(),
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

String _fixtureContent(String id) => switch (id) {
      'saved' => 'rules: []',
      'stable' || 'copy' => 'rules: [MATCH,DIRECT]',
      _ => 'content for $id',
    };

ProfileListView _profileList({
  required List<String> profileIds,
  String activeProfileId = '',
  int generation = 1,
}) {
  return ProfileListView.fromJson({
    'state_version': {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': generation,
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
          'imported_at': 1,
          'updated_at': 1,
          'content_size_bytes': utf8.encode(_fixtureContent(id)).length,
          'content_sha256': _contentSha(_fixtureContent(id)),
          'node_count': 0,
          'proxy_group_count': 0,
          'rule_count': 0,
          'warning_count': 0,
          'active': id ==
              (activeProfileId.isEmpty ? profileIds.first : activeProfileId),
        },
    ],
  });
}

ProfileView _profile(String id, {String? sourceName}) {
  final content = _fixtureContent(id);
  return ProfileView(
    id: id,
    sourceName: sourceName ?? '$id.yaml',
    engine: 'mihomo',
    configHash: 'profile-$id',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
    contentSizeBytes: utf8.encode(content).length,
    contentSha256: _contentSha(content),
  );
}

RuntimeConfigView _runtimeConfig(
  String strategy, {
  String profileId = '',
  int generation = 1,
}) {
  return RuntimeConfigView.fromJson({
    if (profileId.isNotEmpty) 'profile_id': profileId,
    'state_version': {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': generation,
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

ProfileDetailLoader _profileDetailLoader([List<String>? calls]) {
  return (
    profileId, {
    required expectedContentSha256,
    minimumStateVersion,
  }) async {
    calls?.add('profileDetail:$profileId:$expectedContentSha256');
    return ProfileDetailView(
      profile: _profile(profileId),
      updatedAt: 1,
      stateVersion: minimumStateVersion ?? _stateVersion(),
    );
  };
}

Future<ProfileContentView> _unusedProfileContentLoader(
  String profileId, {
  required String expectedContentSha256,
}) {
  throw StateError('profile content loader must not be called');
}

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

String _contentSha(String content) =>
    'sha256:${sha256.convert(utf8.encode(content))}';
