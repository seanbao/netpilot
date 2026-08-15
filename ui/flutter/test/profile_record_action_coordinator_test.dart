import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_action_state.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_record_action_coordinator.dart';
import 'package:netpilot/profile/profile_record_command_coordinator.dart';
import 'package:netpilot/profile/profile_record_selection_state.dart';
import 'package:netpilot/profile/profile_workflow_coordinator.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('selection UI owner applies an unchanged hydrated editor', () {
    const initialContent = 'content for a';
    final owner = ProfileSelectionUiOwner.capture(
      target: _summary('b'),
      editor: ProfileEditorSnapshot(
        status: ProfileEditorStatus.saved,
        profileId: 'a',
        baseContentSha256: _contentSha256,
        contentSha256: profileEditorContentSha256(initialContent),
      ),
      editorContent: initialContent,
      profileActionGeneration: 7,
    );
    final update = _selectionUpdate('b');

    final reconciled = owner.reconcile(
      update: update,
      currentEditorContent: initialContent,
      currentProfileActionGeneration: 7,
    );

    expect(reconciled, same(update));
  });

  test('selection UI owner keeps later text as one detached draft', () {
    const initialContent = 'content for a';
    final owner = ProfileSelectionUiOwner.capture(
      target: _summary('b'),
      editor: ProfileEditorSnapshot(
        status: ProfileEditorStatus.saved,
        profileId: 'a',
        baseContentSha256: _contentSha256,
        contentSha256: profileEditorContentSha256(initialContent),
      ),
      editorContent: initialContent,
      profileActionGeneration: 11,
    );

    final reconciled = owner.reconcile(
      update: _selectionUpdate('b'),
      currentEditorContent: 'newer local draft',
      currentProfileActionGeneration: 11,
    );

    expect(reconciled.workspace.profile?.id, 'b');
    expect(reconciled.workspace.catalogActiveProfileId, 'b');
    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
  });

  test('selection UI owner detaches after another profile action', () {
    const initialContent = 'content for a';
    final owner = ProfileSelectionUiOwner.capture(
      target: _summary('b'),
      editor: ProfileEditorSnapshot(
        status: ProfileEditorStatus.saved,
        profileId: 'a',
        baseContentSha256: _contentSha256,
        contentSha256: profileEditorContentSha256(initialContent),
      ),
      editorContent: initialContent,
      profileActionGeneration: 13,
    );

    final reconciled = owner.reconcile(
      update: _selectionUpdate('b'),
      currentEditorContent: initialContent,
      currentProfileActionGeneration: 14,
    );

    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
  });

  test('rename mutation owner keeps ordinary typing bound', () {
    const originalContent = 'content for a';
    const newerContent = 'newer content for a';
    final workspace = _editorWorkspace();
    final owner = ProfileSummaryMutationUiOwner.rename(
      workspace: workspace,
      targetOwner: _workspaceOwner(workspace, 'a'),
      sourceName: 'renamed.yaml',
      editor: _boundEditor(originalContent),
      editorContent: originalContent,
      profileActionGeneration: 17,
    );
    final update = _renamedMutationUpdate();

    final reconciled = owner.reconcileRename(
      update: update,
      currentEditor: _boundEditor(
        newerContent,
        status: ProfileEditorStatus.modified,
      ),
      currentEditorContent: newerContent,
      currentProfileActionGeneration: 17,
    );

    expect(reconciled, same(update));
    expect(reconciled.workspace.editorBinding?.profileId, 'a');
    expect(reconciled.editorContent, isNull);
  });

  test('rename mutation owner keeps a later action detached', () {
    const originalContent = 'content for a';
    const laterDraft = 'later detached draft';
    final workspace = _editorWorkspace();
    final owner = ProfileSummaryMutationUiOwner.rename(
      workspace: workspace,
      targetOwner: _workspaceOwner(workspace, 'a'),
      sourceName: 'renamed.yaml',
      editor: _boundEditor(originalContent),
      editorContent: originalContent,
      profileActionGeneration: 19,
    );

    final reconciled = owner.reconcileRename(
      update: _renamedMutationUpdate(),
      currentEditor: _detachedEditor(laterDraft),
      currentEditorContent: laterDraft,
      currentProfileActionGeneration: 20,
    );

    expect(reconciled.workspace.profile?.sourceName, 'renamed.yaml');
    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
    expect(reconciled.nextTabIndex, isNull);
  });

  test('delete mutation owner applies an unchanged bound editor result', () {
    const originalContent = 'content for a';
    final workspace = _editorWorkspace();
    final owner = ProfileSummaryMutationUiOwner.delete(
      workspace: workspace,
      targetOwner: _workspaceOwner(workspace, 'a'),
      editor: _boundEditor(originalContent),
      editorContent: originalContent,
      profileActionGeneration: 23,
    );
    final update = _deletedMutationUpdate();

    final reconciled = owner.reconcileDelete(
      update: update,
      currentEditor: _boundEditor(originalContent),
      currentEditorContent: originalContent,
      currentProfileActionGeneration: 23,
    );

    expect(reconciled, same(update));
    expect(reconciled.editorContent, '');
    expect(reconciled.nextTabIndex, 0);
  });

  test('delete mutation owner keeps later typing as a detached draft', () {
    const originalContent = 'content for a';
    const laterDraft = 'later text for deleted a';
    final workspace = _editorWorkspace();
    final owner = ProfileSummaryMutationUiOwner.delete(
      workspace: workspace,
      targetOwner: _workspaceOwner(workspace, 'a'),
      editor: _boundEditor(originalContent),
      editorContent: originalContent,
      profileActionGeneration: 29,
    );

    final reconciled = owner.reconcileDelete(
      update: _deletedMutationUpdate(),
      currentEditor: _boundEditor(
        laterDraft,
        status: ProfileEditorStatus.modified,
      ),
      currentEditorContent: laterDraft,
      currentProfileActionGeneration: 29,
    );

    expect(reconciled.workspace.profile, isNull);
    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
    expect(reconciled.nextTabIndex, isNull);
  });

  test('delete mutation owner preserves an existing detached draft', () {
    const draft = 'detached draft before delete';
    final workspace = _editorWorkspace().detachEditorBinding();
    final owner = ProfileSummaryMutationUiOwner.delete(
      workspace: workspace,
      targetOwner: _workspaceOwner(workspace, 'a'),
      editor: _detachedEditor(draft),
      editorContent: draft,
      profileActionGeneration: 31,
    );

    final reconciled = owner.reconcileDelete(
      update: _deletedMutationUpdate(),
      currentEditor: _detachedEditor(draft),
      currentEditorContent: draft,
      currentProfileActionGeneration: 31,
    );

    expect(reconciled.workspace.profile, isNull);
    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
    expect(reconciled.nextTabIndex, isNull);
  });

  test('delete mutation owner keeps edits bound to an unaffected profile', () {
    const originalContent = 'content for a';
    const laterDraft = 'later text for surviving a';
    final workspace = _editorWorkspace(profileIds: const ['a', 'b']);
    final owner = ProfileSummaryMutationUiOwner.delete(
      workspace: workspace,
      targetOwner: _workspaceOwner(workspace, 'b'),
      editor: _boundEditor(originalContent),
      editorContent: originalContent,
      profileActionGeneration: 35,
    );
    final update = _inactiveDeletedMutationUpdate();

    final reconciled = owner.reconcileDelete(
      update: update,
      currentEditor: _boundEditor(
        laterDraft,
        status: ProfileEditorStatus.modified,
      ),
      currentEditorContent: laterDraft,
      currentProfileActionGeneration: 35,
    );

    expect(reconciled, same(update));
    expect(reconciled.workspace.profile?.id, 'a');
    expect(reconciled.workspace.editorBinding?.profileId, 'a');
    expect(reconciled.editorContent, isNull);
  });

  test('rename mutation owner rejects a different content identity', () {
    const originalContent = 'content for a';
    final workspace = _editorWorkspace();
    final owner = ProfileSummaryMutationUiOwner.rename(
      workspace: workspace,
      targetOwner: _workspaceOwner(workspace, 'a'),
      sourceName: 'renamed.yaml',
      editor: _boundEditor(originalContent),
      editorContent: originalContent,
      profileActionGeneration: 37,
    );

    expect(
      () => owner.reconcileRename(
        update: _renamedMutationUpdate(
          contentSha256:
              'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
        ),
        currentEditor: _boundEditor(originalContent),
        currentEditorContent: originalContent,
        currentProfileActionGeneration: 37,
      ),
      throwsStateError,
    );
  });

  test('select hydrates selected summary and applies update', () async {
    final calls = <String>[];
    final profileList = _profileList(const ['a', 'b'], activeId: 'b');
    final update = _update('b');
    final coordinator = _coordinator(
      calls: calls,
      selectSummary: (summary) async {
        calls.add('select:${summary.id}');
        return ProfileSummaryActivationResult(
          summary: _summary('b', sourceName: 'b-active.yaml'),
          profileList: profileList,
        );
      },
      hydrateSummary: (summary, {profileList, includeContent = true}) async {
        calls.add(
          'hydrate:${summary.id}:list=${profileList?.profiles.length}:content=$includeContent',
        );
        return update;
      },
    );
    ProfileActionStateUpdate? applied;

    await coordinator.select(
      _summary('b'),
      isActive: () => true,
      applyUpdate: (value) => applied = value,
    );

    expect(calls, const ['select:b', 'hydrate:b:list=2:content=true']);
    expect(applied, same(update));
  });

  test('rename applies returned summary action plan', () async {
    final calls = <String>[];
    final profileList = _profileList(const ['a', 'b']);
    final owner = _catalogOwner(profileList, 'a');
    final plan = ProfileSummaryActionPlan.apply(_update('renamed'));
    final coordinator = _coordinator(
      calls: calls,
      renameSummary: ({required owner, required sourceName}) async {
        calls.add('rename:${owner.summary.id}:$sourceName');
        return ProfileSummaryActionPlanResult(
          plan: plan,
          profileList: profileList,
        );
      },
      applySummaryPlan: (plan, {profileList}) async {
        calls.add(
          'applyPlan:list=${profileList?.profiles.length}',
        );
        return plan.immediateUpdate;
      },
    );
    ProfileActionStateUpdate? applied;

    await coordinator.rename(
      owner: owner,
      sourceName: 'renamed.yaml',
      isActive: () => true,
      applyUpdate: (value) => applied = value,
    );

    expect(calls, const ['rename:a:renamed.yaml', 'applyPlan:list=2']);
    expect(applied?.workspace.profile?.id, 'renamed');
  });

  test('delete does not apply when plan has no update', () async {
    final calls = <String>[];
    final profileList = _profileList(const ['a']);
    final owner = _catalogOwner(profileList, 'a');
    final coordinator = _coordinator(
      calls: calls,
      deleteSummary: (owner) async {
        calls.add('delete:${owner.summary.id}');
        return ProfileSummaryActionPlanResult(
          plan: const ProfileSummaryActionPlan.apply(null),
          profileList: profileList,
        );
      },
      applySummaryPlan: (plan, {profileList}) async {
        calls.add('applyPlan');
        return null;
      },
    );
    var applyCount = 0;

    await coordinator.delete(
      owner,
      isActive: () => true,
      applyUpdate: (_) => applyCount++,
    );

    expect(calls, const ['delete:a', 'applyPlan']);
    expect(applyCount, 0);
  });

  test('skips activation when page deactivates after select command', () async {
    final calls = <String>[];
    var active = true;
    final recovery = ProfileMutationRecoveryCoordinator();
    final coordinator = _coordinator(
      calls: calls,
      recovery: recovery,
      selectSummary: (summary) async {
        calls.add('select:${summary.id}');
        active = false;
        return ProfileSummaryActivationResult(
          summary: summary,
          profileList: _profileList(const ['a']),
        );
      },
      hydrateSummary: (summary, {profileList, includeContent = true}) async {
        calls.add('hydrate:${summary.id}');
        return _update(summary.id);
      },
    );
    var applyCount = 0;

    await coordinator.select(
      _summary('a'),
      isActive: () => active,
      applyUpdate: (_) => applyCount++,
    );

    expect(calls, const ['select:a']);
    expect(applyCount, 0);
    expect(recovery.pending, isA<CommittedNeedsHydration>());
  });

  test('skips applying update when page deactivates after workflow', () async {
    final calls = <String>[];
    var active = true;
    final recovery = ProfileMutationRecoveryCoordinator();
    final profileList = _profileList(const ['a']);
    final owner = _catalogOwner(profileList, 'a');
    final coordinator = _coordinator(
      calls: calls,
      recovery: recovery,
      deleteSummary: (owner) async {
        calls.add('delete:${owner.summary.id}');
        return ProfileSummaryActionPlanResult(
          plan: ProfileSummaryActionPlan.apply(_update('deleted')),
          profileList: profileList,
        );
      },
      applySummaryPlan: (plan, {profileList}) async {
        calls.add('applyPlan');
        active = false;
        return plan.immediateUpdate;
      },
    );
    var applyCount = 0;

    await coordinator.delete(
      owner,
      isActive: () => active,
      applyUpdate: (_) => applyCount++,
    );

    expect(calls, const ['delete:a', 'applyPlan']);
    expect(applyCount, 0);
    expect(recovery.pending, isA<CommittedNeedsHydration>());
  });

  test('skips plan workflow when page deactivates after rename command',
      () async {
    final calls = <String>[];
    var active = true;
    final recovery = ProfileMutationRecoveryCoordinator();
    final profileList = _profileList(const ['a']);
    final owner = _catalogOwner(profileList, 'a');
    final coordinator = _coordinator(
      calls: calls,
      recovery: recovery,
      renameSummary: ({required owner, required sourceName}) async {
        calls.add('rename:${owner.summary.id}:$sourceName');
        active = false;
        return ProfileSummaryActionPlanResult(
          plan: ProfileSummaryActionPlan.apply(_update('renamed')),
          profileList: profileList,
        );
      },
      applySummaryPlan: (plan, {profileList}) async {
        calls.add('applyPlan');
        return plan.immediateUpdate;
      },
    );

    await coordinator.rename(
      owner: owner,
      sourceName: 'renamed.yaml',
      isActive: () => active,
      applyUpdate: (_) {},
    );

    expect(calls, const ['rename:a:renamed.yaml']);
    expect(recovery.pending, isA<CommittedNeedsHydration>());
  });

  test('different catalog owner cannot reuse pending rename recovery intent',
      () {
    final recovery = ProfileMutationRecoveryCoordinator();
    final originalOwner = _catalogOwner(
      _profileList(const ['a'], generation: 1),
      'a',
    );
    final laterOwner = _catalogOwner(
      _profileList(const ['a'], generation: 2),
      'a',
    );
    final originalIntent = ProfileMutationIntent.rename(
      originalOwner,
      'renamed.yaml',
    );
    final attemptedIntent = ProfileMutationIntent.rename(
      laterOwner,
      'renamed.yaml',
    );
    final handle = _profileCommit(
      'a',
      common.Operation.OPERATION_RENAME_PROFILE,
    ).handle;

    expect(originalOwner, isNot(laterOwner));
    expect(originalIntent, isNot(attemptedIntent));
    recovery.claim(originalIntent);
    recovery.mutationNeedsResume(
      originalIntent,
      NetPilotMutationPendingException(
        handle: handle,
        message: 'terminal outcome is unknown',
      ),
    );

    expect(
      () => recovery.claim(attemptedIntent),
      throwsA(
        isA<ProfileMutationRecoveryException>()
            .having(
              (error) => error.pending.intent,
              'pending intent',
              originalIntent,
            )
            .having(
              (error) => error.attempted,
              'attempted intent',
              attemptedIntent,
            ),
      ),
    );
    expect(recovery.pending?.intent, originalIntent);
  });

  test('select runtime hydration retry never repeats activate mutation',
      () async {
    final recovery = ProfileMutationRecoveryCoordinator();
    var mutationCalls = 0;
    var listCalls = 0;
    var runtimeCalls = 0;
    final profileList = _profileList(const ['a', 'b'], activeId: 'b');
    final command = ProfileSummaryCommandCoordinator(
      current: () => const ProfileWorkspaceSnapshot.empty(),
      activateProfile: (profileId, {resumeHandle}) async {
        mutationCalls += 1;
        return _profileCommit(
          profileId,
          common.Operation.OPERATION_ACTIVATE_PROFILE,
        );
      },
      renameProfile: (owner, sourceName, {resumeHandle}) async =>
          _profileCommit(
        owner.summary.id,
        common.Operation.OPERATION_RENAME_PROFILE,
      ),
      deleteProfile: (owner, {resumeHandle}) async => _profileCommit(
        owner.summary.id,
        common.Operation.OPERATION_DELETE_PROFILE,
      ),
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        listCalls += 1;
        return profileList;
      },
      mutationRecovery: recovery,
    );
    final workflow = ProfileWorkflowCoordinator(
      current: () => const ProfileWorkspaceSnapshot.empty(),
      saveProfile: (
        content, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) async =>
          _profileCommit(
        'unused',
        common.Operation.OPERATION_SAVE_PROFILE,
      ),
      loadProfileDetail: (
        profileId, {
        required expectedContentSha256,
        minimumStateVersion,
      }) async =>
          ProfileDetailView(
        profile: _profile(profileId),
        updatedAt: 1,
        stateVersion: _stateVersion(),
      ),
      loadProfileContent: (
        profileId, {
        required expectedContentSha256,
      }) async =>
          ProfileContentView(
        profileId: profileId,
        contentSha256: expectedContentSha256,
        contentSizeBytes: 'content for $profileId'.length,
        content: 'content for $profileId',
        stateVersion: _stateVersion(),
      ),
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        runtimeCalls += 1;
        if (runtimeCalls == 1) {
          throw StateError('runtime read failed');
        }
        return _runtimeConfig('recovered', profileId: profileId);
      },
      listProfiles: ({minimumStateVersion}) async => profileList,
      mutationRecovery: recovery,
    );
    final coordinator = ProfileSummaryActionCoordinator(
      selectSummary: command.select,
      renameSummary: command.rename,
      deleteSummary: command.delete,
      hydrateSummary: workflow.activateProfileSummary,
      applySummaryPlan: workflow.applySummaryActionPlan,
      mutationRecovery: recovery,
    );
    ProfileActionStateUpdate? applied;

    await expectLater(
      coordinator.select(
        _summary('b'),
        isActive: () => true,
        applyUpdate: (value) => applied = value,
      ),
      throwsA(
        isA<ProfilePostCommitHydrationException>().having(
          (error) => error.stage,
          'stage',
          'runtimeConfig',
        ),
      ),
    );
    await coordinator.select(
      _summary('b'),
      isActive: () => true,
      applyUpdate: (value) => applied = value,
    );

    expect(mutationCalls, 1);
    expect(listCalls, 2);
    expect(runtimeCalls, 2);
    expect(applied?.workspace.profile?.id, 'b');
    expect(recovery.pending, isNull);
  });

  test('rename apply-plan retry never repeats rename mutation', () async {
    final recovery = ProfileMutationRecoveryCoordinator();
    var mutationCalls = 0;
    var listCalls = 0;
    var planCalls = 0;
    final profileList = _profileList(const ['a', 'b'], activeId: 'a');
    final owner = _catalogOwner(profileList, 'a');
    final command = ProfileSummaryCommandCoordinator(
      current: () => ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: profileList,
        runtimeConfig: null,
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
      ),
      activateProfile: (profileId, {resumeHandle}) async => _profileCommit(
        profileId,
        common.Operation.OPERATION_ACTIVATE_PROFILE,
      ),
      renameProfile: (owner, sourceName, {resumeHandle}) async {
        mutationCalls += 1;
        return _profileCommit(
          owner.summary.id,
          common.Operation.OPERATION_RENAME_PROFILE,
        );
      },
      deleteProfile: (owner, {resumeHandle}) async => _profileCommit(
        owner.summary.id,
        common.Operation.OPERATION_DELETE_PROFILE,
      ),
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        listCalls += 1;
        return profileList;
      },
      mutationRecovery: recovery,
    );
    final coordinator = ProfileSummaryActionCoordinator(
      selectSummary: command.select,
      renameSummary: command.rename,
      deleteSummary: command.delete,
      hydrateSummary: (
        summary, {
        profileList,
        includeContent = true,
      }) async =>
          _update('unused'),
      applySummaryPlan: (plan, {profileList}) async {
        planCalls += 1;
        if (planCalls == 1) {
          throw StateError('plan failed');
        }
        return _update('a');
      },
      mutationRecovery: recovery,
    );
    ProfileActionStateUpdate? applied;

    Future<void> rename() => coordinator.rename(
          owner: owner,
          sourceName: 'renamed.yaml',
          isActive: () => true,
          applyUpdate: (value) => applied = value,
        );

    await expectLater(
      rename(),
      throwsA(
        isA<ProfilePostCommitHydrationException>().having(
          (error) => error.stage,
          'stage',
          'applyActionPlan',
        ),
      ),
    );
    await rename();

    expect(mutationCalls, 1);
    expect(listCalls, 2);
    expect(planCalls, 2);
    expect(applied?.workspace.profile?.id, 'a');
    expect(recovery.pending, isNull);
  });

  test('delete apply-plan retry never repeats delete mutation', () async {
    final recovery = ProfileMutationRecoveryCoordinator();
    var mutationCalls = 0;
    var listCalls = 0;
    var planCalls = 0;
    final emptyList = ProfileListView.fromJson(const {
      'state_version': {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 1
      },
      'profiles': []
    });
    final currentList = _profileList(const ['a'], activeId: 'a');
    final owner = _catalogOwner(currentList, 'a');
    final command = ProfileSummaryCommandCoordinator(
      current: () => ProfileWorkspaceSnapshot(
        profile: _profile('a'),
        catalog: currentList,
        runtimeConfig: null,
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
      ),
      activateProfile: (profileId, {resumeHandle}) async => _profileCommit(
        profileId,
        common.Operation.OPERATION_ACTIVATE_PROFILE,
      ),
      renameProfile: (owner, sourceName, {resumeHandle}) async =>
          _profileCommit(
        owner.summary.id,
        common.Operation.OPERATION_RENAME_PROFILE,
      ),
      deleteProfile: (owner, {resumeHandle}) async {
        mutationCalls += 1;
        return _profileCommit(
          owner.summary.id,
          common.Operation.OPERATION_DELETE_PROFILE,
        );
      },
      listProfiles: ({minimumStateVersion}) async {
        expect(minimumStateVersion, _stateVersion());
        listCalls += 1;
        return emptyList;
      },
      mutationRecovery: recovery,
    );
    final coordinator = ProfileSummaryActionCoordinator(
      selectSummary: command.select,
      renameSummary: command.rename,
      deleteSummary: command.delete,
      hydrateSummary: (
        summary, {
        profileList,
        includeContent = true,
      }) async =>
          _update('unused'),
      applySummaryPlan: (plan, {profileList}) async {
        planCalls += 1;
        if (planCalls == 1) {
          throw StateError('delete plan failed');
        }
        return plan.immediateUpdate;
      },
      mutationRecovery: recovery,
    );
    ProfileActionStateUpdate? applied;

    Future<void> delete() => coordinator.delete(
          owner,
          isActive: () => true,
          applyUpdate: (value) => applied = value,
        );

    await expectLater(
      delete(),
      throwsA(isA<ProfilePostCommitHydrationException>()),
    );
    await delete();

    expect(mutationCalls, 1);
    expect(listCalls, 2);
    expect(planCalls, 2);
    expect(applied?.workspace.profile, isNull);
    expect(recovery.pending, isNull);
  });
}

ProfileSummaryActionCoordinator _coordinator({
  List<String>? calls,
  ProfileSummarySelectCommand? selectSummary,
  ProfileSummaryRenameCommand? renameSummary,
  ProfileSummaryDeleteCommand? deleteSummary,
  ProfileSummaryHydrateCommand? hydrateSummary,
  ProfileSummaryApplyPlanCommand? applySummaryPlan,
  ProfileMutationRecoveryCoordinator? recovery,
}) {
  final mutationRecovery = recovery ?? ProfileMutationRecoveryCoordinator();
  final select = selectSummary ??
      (summary) async {
        calls?.add('select:${summary.id}');
        return ProfileSummaryActivationResult(
          summary: summary,
          profileList: _profileList([summary.id]),
        );
      };
  final rename = renameSummary ??
      ({required owner, required sourceName}) async {
        calls?.add('rename:${owner.summary.id}:$sourceName');
        return ProfileSummaryActionPlanResult(
          plan: ProfileSummaryActionPlan.apply(_update(owner.summary.id)),
          profileList: _profileList([owner.summary.id]),
        );
      };
  final delete = deleteSummary ??
      (owner) async {
        calls?.add('delete:${owner.summary.id}');
        return ProfileSummaryActionPlanResult(
          plan: ProfileSummaryActionPlan.apply(_update(owner.summary.id)),
          profileList: _profileList([owner.summary.id]),
        );
      };
  return ProfileSummaryActionCoordinator(
    selectSummary: (summary) {
      _ensureCommitted(
        mutationRecovery,
        ProfileMutationIntent.activate(summary.id),
        summary.id,
      );
      return select(summary);
    },
    renameSummary: ({required owner, required sourceName}) {
      _ensureCommitted(
        mutationRecovery,
        ProfileMutationIntent.rename(owner, sourceName),
        owner.summary.id,
      );
      return rename(owner: owner, sourceName: sourceName);
    },
    deleteSummary: (owner) {
      _ensureCommitted(
        mutationRecovery,
        ProfileMutationIntent.delete(owner),
        owner.summary.id,
      );
      return delete(owner);
    },
    hydrateSummary: hydrateSummary ??
        (summary, {profileList, includeContent = true}) async {
          calls?.add('hydrate:${summary.id}');
          return _update(summary.id);
        },
    applySummaryPlan: applySummaryPlan ??
        (plan, {profileList}) async {
          calls?.add('applyPlan');
          return plan.immediateUpdate;
        },
    mutationRecovery: mutationRecovery,
  );
}

void _ensureCommitted(
  ProfileMutationRecoveryCoordinator recovery,
  ProfileMutationIntent intent,
  String profileId,
) {
  if (recovery.pending == null) {
    recovery.claim(intent);
    final operation = switch (intent.operation) {
      ProfileMutationOperation.save => common.Operation.OPERATION_SAVE_PROFILE,
      ProfileMutationOperation.activate =>
        common.Operation.OPERATION_ACTIVATE_PROFILE,
      ProfileMutationOperation.rename =>
        common.Operation.OPERATION_RENAME_PROFILE,
      ProfileMutationOperation.delete =>
        common.Operation.OPERATION_DELETE_PROFILE,
    };
    recovery.mutationCommitted(
      intent,
      _profileCommit(profileId, operation),
    );
    return;
  }
  recovery.requireCommitted(intent);
}

ProfileActionStateUpdate _update(String id) {
  final catalog = _profileList([id], activeId: id);
  return ProfileActionStateUpdate(
    workspace: ProfileWorkspaceSnapshot(
      profile: _profile(id),
      catalog: catalog,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    ),
    editorContent: 'content for $id',
  );
}

ProfileActionStateUpdate _selectionUpdate(String id) {
  final catalog = _profileList([id], activeId: id);
  return ProfileActionStateUpdate(
    workspace: ProfileWorkspaceSnapshot(
      profile: _profile(id),
      catalog: catalog,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: id),
    ),
    editorContent: 'content for $id',
  );
}

ProfileWorkspaceSnapshot _editorWorkspace({
  List<String> profileIds = const ['a'],
}) {
  final catalog = _profileList(profileIds, activeId: 'a');
  return ProfileWorkspaceSnapshot(
    profile: _profile('a'),
    catalog: catalog,
    runtimeConfig: null,
    compiledPreview: const CompiledProfilePreview.empty(),
    pathProbeResult: null,
    editorBinding: ProfileEditorBinding(profileId: 'a'),
  );
}

ProfileEditorSnapshot _boundEditor(
  String content, {
  ProfileEditorStatus status = ProfileEditorStatus.saved,
}) =>
    ProfileEditorSnapshot(
      status: status,
      profileId: 'a',
      baseContentSha256: _contentSha256,
      contentSha256: profileEditorContentSha256(content),
    );

ProfileEditorSnapshot _detachedEditor(String content) => ProfileEditorSnapshot(
      status: ProfileEditorStatus.newDraft,
      contentSha256: profileEditorContentSha256(content),
    );

ProfileActionStateUpdate _renamedMutationUpdate({
  String contentSha256 = _contentSha256,
}) {
  final catalog = ProfileListView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 2,
    },
    'active_profile_id': 'a',
    'profiles': [
      {
        'id': 'a',
        'source_name': 'renamed.yaml',
        'engine': 'mihomo',
        'config_hash': 'hash-a',
        'imported_at': 1,
        'updated_at': 2,
        'content_size_bytes': 'content for a'.length,
        'content_sha256': contentSha256,
        'node_count': 0,
        'proxy_group_count': 0,
        'rule_count': 0,
        'warning_count': 0,
        'active': true,
      },
    ],
  });
  return ProfileActionStateUpdate(
    workspace: ProfileWorkspaceSnapshot(
      profile: ProfileView(
        id: 'a',
        sourceName: 'renamed.yaml',
        engine: 'mihomo',
        configHash: 'hash-a',
        nodes: const [],
        proxyGroups: const [],
        rules: const [],
        warnings: const [],
        contentSizeBytes: 'content for a'.length,
        contentSha256: contentSha256,
      ),
      catalog: catalog,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: 'a'),
    ),
  );
}

ProfileActionStateUpdate _deletedMutationUpdate() {
  final catalog = ProfileListView.fromJson(const {
    'state_version': {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 2,
    },
    'profiles': [],
  });
  return ProfileActionStateUpdate(
    workspace: ProfileWorkspaceSnapshot(
      profile: null,
      catalog: catalog,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: null,
    ),
    editorContent: '',
    nextTabIndex: 0,
  );
}

ProfileActionStateUpdate _inactiveDeletedMutationUpdate() {
  final catalog = ProfileListView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 2,
    },
    'active_profile_id': 'a',
    'profiles': [
      {
        'id': 'a',
        'source_name': 'a.yaml',
        'engine': 'mihomo',
        'config_hash': 'hash-a',
        'imported_at': 1,
        'updated_at': 1,
        'content_size_bytes': 'content for a'.length,
        'content_sha256': _contentSha256,
        'node_count': 0,
        'proxy_group_count': 0,
        'rule_count': 0,
        'warning_count': 0,
        'active': true,
      },
    ],
  });
  return ProfileActionStateUpdate(
    workspace: ProfileWorkspaceSnapshot(
      profile: _profile('a'),
      catalog: catalog,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: 'a'),
    ),
  );
}

ProfileListView _profileList(
  List<String> profileIds, {
  String activeId = '',
  int generation = 1,
}) {
  return ProfileListView.fromJson({
    'state_version': {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': generation,
    },
    'active_profile_id': activeId.isEmpty ? profileIds.first : activeId,
    'profiles': [
      for (final id in profileIds)
        {
          'id': id,
          'source_name': '$id.yaml',
          'engine': 'mihomo',
          'config_hash': 'hash-$id',
          'imported_at': 1,
          'updated_at': 1,
          'content_size_bytes': 'content for $id'.length,
          'content_sha256': _contentSha256,
          'node_count': 0,
          'proxy_group_count': 0,
          'rule_count': 0,
          'warning_count': 0,
          'active': id == (activeId.isEmpty ? profileIds.first : activeId),
        },
    ],
  });
}

ProfileCatalogMutationOwnerView _workspaceOwner(
  ProfileWorkspaceSnapshot workspace,
  String profileId,
) {
  final catalog = workspace.catalog;
  if (catalog == null) {
    throw StateError('test workspace has no profile catalog');
  }
  return _catalogOwner(catalog, profileId);
}

ProfileCatalogMutationOwnerView _catalogOwner(
  ProfileListView catalog,
  String profileId,
) {
  final summary = catalog.profiles.singleWhere(
    (candidate) => candidate.id == profileId,
  );
  return ProfileCatalogMutationOwnerView(
    catalogStateVersion: catalog.stateVersion,
    catalogActiveProfileId: catalog.activeProfileId,
    summary: summary,
  );
}

ProfileSummaryView _summary(
  String id, {
  String? sourceName,
  bool active = false,
}) {
  return ProfileSummaryView(
    id: id,
    sourceName: sourceName ?? '$id.yaml',
    engine: 'mihomo',
    configHash: 'hash-$id',
    importedAt: 1,
    updatedAt: 1,
    contentSizeBytes: 'content for $id'.length,
    contentSha256: _contentSha256,
    nodeCount: 0,
    proxyGroupCount: 0,
    ruleCount: 0,
    warningCount: 0,
    active: active,
  );
}

ProfileView _profile(String id) {
  return ProfileView(
    id: id,
    sourceName: '$id.yaml',
    engine: 'mihomo',
    configHash: 'hash-$id',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
    contentSizeBytes: 'content for $id'.length,
    contentSha256: _contentSha256,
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
    },
  });
}

CoreStateVersionView _stateVersion() {
  return CoreStateVersionView.fromJson(const {
    'lineage': 's1:11111111111111111111111111111111',
    'generation': 1,
  });
}

ProfileMutationCommit _profileCommit(
  String profileId,
  common.Operation operation,
) {
  const created = 1000;
  const expires = 2000;
  return ProfileMutationCommit(
    profileId: profileId,
    handle: NetPilotMutationHandle(
      common.MutationRef(
        logicalId: 'm1:$created:$expires:11111111111111111111111111111111',
        operation: operation,
        payloadFingerprint:
            'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        createdUnixMs: Int64(created),
        expiresUnixMs: Int64(expires),
      ),
    ),
    stateVersion: _stateVersion(),
  );
}

const _contentSha256 =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
