import '../bridge/models.dart';
import 'profile_action_state.dart';
import 'profile_editor_state.dart';
import 'profile_mutation_recovery.dart';
import 'profile_record_command_coordinator.dart';
import 'profile_record_selection_state.dart';
import 'profile_summary_interaction_coordinator.dart';
import 'profile_workspace_state.dart';

typedef ProfileSummaryActiveChecker = bool Function();
typedef ProfileSummaryUpdateApplier = void Function(
  ProfileActionStateUpdate update,
);

typedef ProfileSummarySelectCommand = Future<ProfileSummaryActivationResult>
    Function(
  ProfileSummaryView summary,
);

typedef ProfileSummaryRenameCommand = Future<ProfileSummaryActionPlanResult>
    Function({
  required ProfileCatalogMutationOwnerView owner,
  required String sourceName,
});

typedef ProfileSummaryDeleteCommand = Future<ProfileSummaryActionPlanResult>
    Function(
  ProfileCatalogMutationOwnerView owner,
);

typedef ProfileSummaryHydrateCommand = Future<ProfileActionStateUpdate>
    Function(
  ProfileSummaryView summary, {
  ProfileListView? profileList,
  bool includeContent,
});

typedef ProfileSummaryApplyPlanCommand = Future<ProfileActionStateUpdate?>
    Function(
  ProfileSummaryActionPlan plan, {
  ProfileListView? profileList,
});

enum _ProfileSummaryMutationKind {
  rename,
  delete,
}

/// Owns the local editor while a committed rename/delete result hydrates.
///
/// Profile catalog mutations remain authoritative after COMMIT. Their late
/// projection must not, however, bind or erase a detached draft created by a
/// later profile action. Renaming keeps ordinary typing bound to the same
/// surviving profile. Deleting the bound profile only owns text that has not
/// changed since the user confirmed deletion.
final class ProfileSummaryMutationUiOwner {
  const ProfileSummaryMutationUiOwner._({
    required this.targetOwner,
    required this.editorProfileId,
    required this.editorContentSha256,
    required this.profileActionGeneration,
    required this.expectedRenamedSourceName,
    required _ProfileSummaryMutationKind kind,
  }) : _kind = kind;

  final ProfileCatalogMutationOwnerView targetOwner;
  final String editorProfileId;
  final String editorContentSha256;
  final int profileActionGeneration;
  final String? expectedRenamedSourceName;
  final _ProfileSummaryMutationKind _kind;

  factory ProfileSummaryMutationUiOwner.rename({
    required ProfileWorkspaceSnapshot workspace,
    required ProfileCatalogMutationOwnerView targetOwner,
    required String sourceName,
    required ProfileEditorSnapshot editor,
    required String editorContent,
    required int profileActionGeneration,
  }) {
    if (sourceName.trim().isEmpty ||
        sourceName != sourceName.trim() ||
        sourceName == targetOwner.summary.sourceName) {
      throw StateError(
        'profile rename owner requires one changed canonical source name',
      );
    }
    return _capture(
      workspace: workspace,
      targetOwner: targetOwner,
      editor: editor,
      editorContent: editorContent,
      profileActionGeneration: profileActionGeneration,
      expectedRenamedSourceName: sourceName,
      kind: _ProfileSummaryMutationKind.rename,
    );
  }

  factory ProfileSummaryMutationUiOwner.delete({
    required ProfileWorkspaceSnapshot workspace,
    required ProfileCatalogMutationOwnerView targetOwner,
    required ProfileEditorSnapshot editor,
    required String editorContent,
    required int profileActionGeneration,
  }) =>
      _capture(
        workspace: workspace,
        targetOwner: targetOwner,
        editor: editor,
        editorContent: editorContent,
        profileActionGeneration: profileActionGeneration,
        expectedRenamedSourceName: null,
        kind: _ProfileSummaryMutationKind.delete,
      );

  static ProfileSummaryMutationUiOwner _capture({
    required ProfileWorkspaceSnapshot workspace,
    required ProfileCatalogMutationOwnerView targetOwner,
    required ProfileEditorSnapshot editor,
    required String editorContent,
    required int profileActionGeneration,
    required String? expectedRenamedSourceName,
    required _ProfileSummaryMutationKind kind,
  }) {
    final editorBindingId = workspace.editorBinding?.profileId ?? '';
    if (!profileCatalogMutationOwnerMatches(targetOwner, workspace) ||
        profileActionGeneration <= 0 ||
        editor.status == ProfileEditorStatus.inconsistent ||
        editor.contentSha256 != profileEditorContentSha256(editorContent) ||
        editor.profileId != editorBindingId ||
        (editorBindingId.isNotEmpty &&
            workspace.profile?.id != editorBindingId)) {
      throw StateError(
        'profile summary mutation requires one exact editor owner',
      );
    }
    return ProfileSummaryMutationUiOwner._(
      targetOwner: targetOwner,
      editorProfileId: editorBindingId,
      editorContentSha256: editor.contentSha256,
      profileActionGeneration: profileActionGeneration,
      expectedRenamedSourceName: expectedRenamedSourceName,
      kind: kind,
    );
  }

  ProfileActionStateUpdate reconcileRename({
    required ProfileActionStateUpdate update,
    required ProfileEditorSnapshot currentEditor,
    required String currentEditorContent,
    required int currentProfileActionGeneration,
  }) {
    if (_kind != _ProfileSummaryMutationKind.rename ||
        expectedRenamedSourceName == null) {
      throw StateError('delete owner cannot reconcile a profile rename');
    }
    _requireCurrentEditorSnapshot(currentEditor, currentEditorContent);
    final catalog = _requireResultCatalog(update);
    final renamed = _singleSummary(catalog, targetOwner.summary.id);
    if (renamed == null ||
        !_matchesRenamedTarget(
          targetOwner.summary,
          renamed,
          expectedRenamedSourceName!,
        ) ||
        update.editorContent != null ||
        update.nextTabIndex != null) {
      throw StateError(
        'profile rename result does not match its exact target',
      );
    }

    if (!_sameLocalEditorOwner(
          currentEditor,
          currentProfileActionGeneration,
        ) ||
        editorProfileId.isEmpty ||
        update.workspace.editorBinding?.profileId != editorProfileId) {
      return _authoritativeWorkspaceOnly(update);
    }
    return update;
  }

  ProfileActionStateUpdate reconcileDelete({
    required ProfileActionStateUpdate update,
    required ProfileEditorSnapshot currentEditor,
    required String currentEditorContent,
    required int currentProfileActionGeneration,
  }) {
    if (_kind != _ProfileSummaryMutationKind.delete ||
        expectedRenamedSourceName != null) {
      throw StateError('rename owner cannot reconcile a profile delete');
    }
    _requireCurrentEditorSnapshot(currentEditor, currentEditorContent);
    final catalog = _requireResultCatalog(update);
    if (_singleSummary(catalog, targetOwner.summary.id) != null ||
        (update.nextTabIndex != null && update.nextTabIndex != 0)) {
      throw StateError(
        'profile delete result still contains its exact target',
      );
    }

    if (!_sameLocalEditorOwner(
          currentEditor,
          currentProfileActionGeneration,
        ) ||
        editorProfileId.isEmpty) {
      return _authoritativeWorkspaceOnly(update);
    }

    if (editorProfileId == targetOwner.summary.id) {
      if (currentEditor.contentSha256 != editorContentSha256) {
        return _authoritativeWorkspaceOnly(update);
      }
      return update;
    }

    if (update.workspace.editorBinding?.profileId != editorProfileId ||
        update.editorContent != null ||
        update.nextTabIndex != null) {
      return _authoritativeWorkspaceOnly(update);
    }
    return update;
  }

  ProfileListView _requireResultCatalog(ProfileActionStateUpdate update) {
    final catalog = update.workspace.catalog;
    if (catalog == null ||
        !catalog.stateVersion.covers(targetOwner.catalogStateVersion)) {
      throw StateError(
        'profile summary mutation result has no covering catalog',
      );
    }
    return catalog;
  }

  void _requireCurrentEditorSnapshot(
    ProfileEditorSnapshot editor,
    String editorContent,
  ) {
    if (editor.status == ProfileEditorStatus.inconsistent ||
        editor.contentSha256 != profileEditorContentSha256(editorContent)) {
      throw StateError(
        'profile summary mutation received an inconsistent current editor',
      );
    }
  }

  bool _sameLocalEditorOwner(
    ProfileEditorSnapshot editor,
    int currentProfileActionGeneration,
  ) =>
      currentProfileActionGeneration == profileActionGeneration &&
      editor.profileId == editorProfileId;

  static ProfileActionStateUpdate _authoritativeWorkspaceOnly(
    ProfileActionStateUpdate update,
  ) =>
      ProfileActionStateUpdate(
        workspace: update.workspace.detachEditorBinding(),
      );

  static ProfileSummaryView? _singleSummary(
    ProfileListView catalog,
    String profileId,
  ) {
    ProfileSummaryView? match;
    for (final summary in catalog.profiles) {
      if (summary.id != profileId) {
        continue;
      }
      if (match != null) {
        return null;
      }
      match = summary;
    }
    return match;
  }

  static bool _matchesRenamedTarget(
    ProfileSummaryView before,
    ProfileSummaryView after,
    String expectedSourceName,
  ) =>
      after.id == before.id &&
      after.sourceName == expectedSourceName &&
      after.engine == before.engine &&
      after.configHash == before.configHash &&
      after.importedAt == before.importedAt &&
      after.contentSizeBytes == before.contentSizeBytes &&
      after.contentSha256 == before.contentSha256 &&
      after.nodeCount == before.nodeCount &&
      after.proxyGroupCount == before.proxyGroupCount &&
      after.ruleCount == before.ruleCount &&
      after.warningCount == before.warningCount;
}

/// Reconciles one committed profile selection with the editor state that was
/// visible when the user requested it.
///
/// Profile selection must still publish its authoritative active profile after
/// COMMIT. If a later local editor action took ownership while hydration was
/// pending, its text is kept as a detached draft instead of being rebound to
/// the newly selected profile.
final class ProfileSelectionUiOwner {
  const ProfileSelectionUiOwner._({
    required this.targetProfileId,
    required this.editorContentSha256,
    required this.profileActionGeneration,
  });

  final String targetProfileId;
  final String editorContentSha256;
  final int profileActionGeneration;

  factory ProfileSelectionUiOwner.capture({
    required ProfileSummaryView target,
    required ProfileEditorSnapshot editor,
    required String editorContent,
    required int profileActionGeneration,
  }) {
    if (target.id.isEmpty ||
        profileActionGeneration <= 0 ||
        editor.contentSha256 != profileEditorContentSha256(editorContent) ||
        editor.hasUnsavedChanges ||
        editor.status == ProfileEditorStatus.inconsistent) {
      throw StateError(
        'profile selection requires one settled editor UI owner',
      );
    }
    return ProfileSelectionUiOwner._(
      targetProfileId: target.id,
      editorContentSha256: editor.contentSha256,
      profileActionGeneration: profileActionGeneration,
    );
  }

  ProfileActionStateUpdate reconcile({
    required ProfileActionStateUpdate update,
    required String currentEditorContent,
    required int currentProfileActionGeneration,
  }) {
    final workspace = update.workspace;
    if (workspace.profile?.id != targetProfileId ||
        workspace.catalogActiveProfileId != targetProfileId ||
        workspace.editorBinding?.profileId != targetProfileId ||
        update.editorContent == null) {
      throw StateError(
        'profile selection result does not activate its exact target',
      );
    }
    final ownerIsCurrent = currentProfileActionGeneration ==
            profileActionGeneration &&
        profileEditorContentSha256(currentEditorContent) == editorContentSha256;
    if (ownerIsCurrent) {
      return update;
    }
    return ProfileActionStateUpdate(
      workspace: workspace.detachEditorBinding(),
      nextTabIndex: update.nextTabIndex,
    );
  }
}

class ProfileSummaryActionCoordinator {
  ProfileSummaryActionCoordinator({
    required ProfileSummarySelectCommand selectSummary,
    required ProfileSummaryRenameCommand renameSummary,
    required ProfileSummaryDeleteCommand deleteSummary,
    required ProfileSummaryHydrateCommand hydrateSummary,
    required ProfileSummaryApplyPlanCommand applySummaryPlan,
    required ProfileMutationRecoveryCoordinator mutationRecovery,
  })  : _selectSummary = selectSummary,
        _renameSummary = renameSummary,
        _deleteSummary = deleteSummary,
        _hydrateSummary = hydrateSummary,
        _applySummaryPlan = applySummaryPlan,
        _mutationRecovery = mutationRecovery;

  final ProfileSummarySelectCommand _selectSummary;
  final ProfileSummaryRenameCommand _renameSummary;
  final ProfileSummaryDeleteCommand _deleteSummary;
  final ProfileSummaryHydrateCommand _hydrateSummary;
  final ProfileSummaryApplyPlanCommand _applySummaryPlan;
  final ProfileMutationRecoveryCoordinator _mutationRecovery;

  ProfileMutationRecoveryState? get pendingMutationRecovery =>
      _mutationRecovery.pending;

  Future<void> select(
    ProfileSummaryView summary, {
    required ProfileSummaryActiveChecker isActive,
    required ProfileSummaryUpdateApplier applyUpdate,
  }) async {
    final intent = ProfileMutationIntent.activate(summary.id);
    final result = await _selectSummary(summary);
    _mutationRecovery.requireCommitted(intent);
    if (!isActive()) {
      // The owner disappeared after COMMIT. Keep the state fail-closed; a
      // surviving owner may retry the same intent, while a rebuilt Home owner
      // performs its normal authoritative startup restore.
      return;
    }
    late final ProfileActionStateUpdate update;
    try {
      update = await _hydrateSummary(
        result.summary,
        profileList: result.profileList,
      );
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'runtimeConfig',
        error: error,
        stackTrace: stackTrace,
      );
    }
    if (!isActive()) {
      // Do not call complete until the authoritative projection is applied.
      return;
    }
    _applyUpdateAndComplete(intent, update, applyUpdate);
  }

  Future<void> rename({
    required ProfileCatalogMutationOwnerView owner,
    required String sourceName,
    required ProfileSummaryActiveChecker isActive,
    required ProfileSummaryUpdateApplier applyUpdate,
  }) async {
    final intent = ProfileMutationIntent.rename(
      owner,
      sourceName,
    );
    final result = await _renameSummary(
      owner: owner,
      sourceName: sourceName,
    );
    _mutationRecovery.requireCommitted(intent);
    await _applyPlanResult(
      intent,
      result,
      isActive: isActive,
      applyUpdate: applyUpdate,
    );
  }

  Future<void> delete(
    ProfileCatalogMutationOwnerView owner, {
    required ProfileSummaryActiveChecker isActive,
    required ProfileSummaryUpdateApplier applyUpdate,
  }) async {
    final intent = ProfileMutationIntent.delete(owner);
    final result = await _deleteSummary(owner);
    _mutationRecovery.requireCommitted(intent);
    await _applyPlanResult(
      intent,
      result,
      isActive: isActive,
      applyUpdate: applyUpdate,
    );
  }

  Future<void> _applyPlanResult(
    ProfileMutationIntent intent,
    ProfileSummaryActionPlanResult result, {
    required ProfileSummaryActiveChecker isActive,
    required ProfileSummaryUpdateApplier applyUpdate,
  }) async {
    if (!isActive()) {
      // Preserve committed recovery instead of silently dropping the plan.
      return;
    }
    late final ProfileActionStateUpdate? update;
    try {
      update = await _applySummaryPlan(
        result.plan,
        profileList: result.profileList,
      );
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'applyActionPlan',
        error: error,
        stackTrace: stackTrace,
      );
    }
    if (!isActive()) {
      // The plan exists, but it has not been applied to a live owner yet.
      return;
    }
    if (update != null) {
      _applyUpdateAndComplete(intent, update, applyUpdate);
      return;
    }
    _mutationRecovery.complete(intent);
  }

  void _applyUpdateAndComplete(
    ProfileMutationIntent intent,
    ProfileActionStateUpdate update,
    ProfileSummaryUpdateApplier applyUpdate,
  ) {
    try {
      applyUpdate(update);
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'applyState',
        error: error,
        stackTrace: stackTrace,
      );
    }
    _mutationRecovery.complete(intent);
  }
}
