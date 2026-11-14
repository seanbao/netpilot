import 'dart:convert';

import '../app_operation_state.dart';
import '../bridge/models.dart';
import 'profile_action_state.dart';
import 'profile_editor_state.dart';
import 'profile_import_state.dart';
import 'profile_workspace_state.dart';

typedef ProfileDiscardActiveChecker = bool Function();
typedef ProfileDiscardWorkspaceProvider = ProfileWorkspaceSnapshot Function();
typedef ProfileDiscardEditorContentProvider = String Function();
typedef ProfileDiscardGenerationProvider = int Function();
typedef ProfileDiscardHydrator = Future<ProfileActionStateUpdate> Function(
  ProfileSummaryView summary,
);
typedef ProfileDiscardUpdateApplier = void Function(
  ProfileActionStateUpdate update,
);

/// Owns one exact bound-profile save request and reconciles its late result.
///
/// Saving commits the submitted bytes to the existing Core profile. Text typed
/// while post-commit hydration is pending remains another edit of that profile.
/// A later profile action, however, owns the editor binding and must keep its
/// text as a detached draft.
final class ProfileSaveEditorOwner {
  const ProfileSaveEditorOwner._({
    required this.profileId,
    required this.expectedBaseContentSha256,
    required this.content,
    required this.contentSha256,
    required this.contentSizeBytes,
    required this.sourceName,
    required this.profileActionGeneration,
    required this.nextTabIndex,
  });

  final String profileId;
  final String expectedBaseContentSha256;
  final String content;
  final String contentSha256;
  final int contentSizeBytes;
  final String sourceName;
  final int profileActionGeneration;
  final int? nextTabIndex;

  factory ProfileSaveEditorOwner.capture({
    required ProfileEditorSnapshot editor,
    required String editorContent,
    required String sourceName,
    required int profileActionGeneration,
    required int? nextTabIndex,
  }) {
    final actualContentSha256 = profileEditorContentSha256(editorContent);
    if (!editor.canSaveBoundProfile ||
        editor.profileId.isEmpty ||
        editor.baseContentSha256.isEmpty ||
        editor.contentSha256 != actualContentSha256 ||
        editorContent.trim().isEmpty ||
        sourceName.trim().isEmpty ||
        sourceName != sourceName.trim() ||
        profileActionGeneration <= 0 ||
        (nextTabIndex != null && nextTabIndex < 0)) {
      throw StateError(
        'profile save requires one exact modified editor owner',
      );
    }
    return ProfileSaveEditorOwner._(
      profileId: editor.profileId,
      expectedBaseContentSha256: editor.baseContentSha256,
      content: editorContent,
      contentSha256: actualContentSha256,
      contentSizeBytes: utf8.encode(editorContent).length,
      sourceName: sourceName,
      profileActionGeneration: profileActionGeneration,
      nextTabIndex: nextTabIndex,
    );
  }

  bool matchesRequest({
    required ProfileEditorSnapshot editor,
    required String editorContent,
    required String sourceName,
    required int currentProfileActionGeneration,
  }) {
    return currentProfileActionGeneration == profileActionGeneration &&
        editor.canSaveBoundProfile &&
        editor.profileId == profileId &&
        editor.baseContentSha256 == expectedBaseContentSha256 &&
        editor.contentSha256 == contentSha256 &&
        editorContent == content &&
        sourceName == this.sourceName;
  }

  ProfileActionStateUpdate reconcile({
    required ProfileView savedProfile,
    required CoreStateVersionView savedStateVersion,
    required ProfileActionStateUpdate update,
    required int currentProfileActionGeneration,
  }) {
    final workspace = update.workspace;
    final revisionChanged = savedProfile.sourceName != sourceName ||
        savedProfile.contentSha256 != contentSha256 ||
        savedProfile.contentSizeBytes != contentSizeBytes;
    if (!identical(workspace.profile, savedProfile) ||
        savedProfile.id != profileId ||
        (revisionChanged && !update.hasSupersedingRevision(content)) ||
        workspace.catalogActiveProfileId != profileId ||
        workspace.editorBinding?.profileId != profileId ||
        workspace.catalogStateVersion != savedStateVersion ||
        update.editorContent != null ||
        update.nextTabIndex != nextTabIndex) {
      throw StateError(
        'profile save result does not match its exact bound request',
      );
    }
    if (currentProfileActionGeneration == profileActionGeneration) {
      return update;
    }
    return ProfileActionStateUpdate(
      workspace: workspace.detachEditorBinding(),
      nextTabIndex: update.nextTabIndex,
    );
  }
}

final class ProfileDiscardOwner {
  const ProfileDiscardOwner._({
    required this.exactWorkspace,
    required this.summary,
    required this.editorContentSha256,
    required this.profileActionGeneration,
  });

  final ProfileWorkspaceSnapshot exactWorkspace;
  final ProfileSummaryView summary;
  final String editorContentSha256;
  final int profileActionGeneration;

  factory ProfileDiscardOwner.capture({
    required ProfileWorkspaceSnapshot workspace,
    required String editorContent,
    required int profileActionGeneration,
  }) {
    final catalog = workspace.catalog;
    final profile = workspace.profile;
    final binding = workspace.editorBinding;
    final activeSummary = catalog?.activeSummary;
    if (profileActionGeneration <= 0 ||
        catalog == null ||
        profile == null ||
        catalog.activeProfileId != profile.id ||
        (binding != null && binding.profileId != profile.id) ||
        profile.contentSha256.isEmpty ||
        activeSummary == null ||
        activeSummary.id != profile.id ||
        activeSummary.contentSha256 != profile.contentSha256) {
      throw StateError(
        'profile discard requires one exact active workspace owner',
      );
    }
    return ProfileDiscardOwner._(
      exactWorkspace: workspace,
      summary: activeSummary,
      editorContentSha256: profileEditorContentSha256(editorContent),
      profileActionGeneration: profileActionGeneration,
    );
  }

  bool matches({
    required ProfileWorkspaceSnapshot workspace,
    required String editorContent,
    required int profileActionGeneration,
  }) {
    return identical(workspace, exactWorkspace) &&
        profileEditorContentSha256(editorContent) == editorContentSha256 &&
        profileActionGeneration == this.profileActionGeneration;
  }
}

class ProfileContentActionUpdate {
  const ProfileContentActionUpdate({
    required this.shouldContinue,
    required this.operation,
    this.profileAction,
    this.nextTabIndex,
    this.dismissNotice = false,
  });

  final bool shouldContinue;
  final UiOperationState operation;
  final ProfileActionStateUpdate? profileAction;
  final int? nextTabIndex;
  final bool dismissNotice;
}

class ProfileContentActionCoordinator {
  const ProfileContentActionCoordinator();

  ProfileContentActionUpdate requireContent({
    required String content,
    required UiOperationState currentOperation,
  }) {
    final update = profileTextRequirementUpdate(
      content: content,
      current: currentOperation,
    );
    return ProfileContentActionUpdate(
      shouldContinue: update.hasText,
      operation: update.operation,
      nextTabIndex: update.nextTabIndex,
    );
  }

  ProfileContentActionUpdate loadSample({
    required ProfileWorkspaceSnapshot current,
    required UiOperationState currentOperation,
    required String content,
  }) {
    return ProfileContentActionUpdate(
      shouldContinue: true,
      profileAction: sampleProfileActionUpdate(
        current: current,
        content: content,
      ),
      operation: currentOperation.showNotice(
        const UiMessage(UiMessageKind.sampleProfileLoaded),
      ),
      dismissNotice: true,
    );
  }

  Future<bool> discardBoundProfileChanges({
    required ProfileDiscardOwner owner,
    required ProfileDiscardActiveChecker isActive,
    required ProfileDiscardWorkspaceProvider currentWorkspace,
    required ProfileDiscardEditorContentProvider currentEditorContent,
    required ProfileDiscardGenerationProvider currentProfileActionGeneration,
    required ProfileDiscardHydrator hydrateSavedProfile,
    required ProfileDiscardUpdateApplier applyUpdate,
  }) async {
    bool ownerMatches() =>
        isActive() &&
        owner.matches(
          workspace: currentWorkspace(),
          editorContent: currentEditorContent(),
          profileActionGeneration: currentProfileActionGeneration(),
        );

    if (!ownerMatches()) {
      return false;
    }
    final update = await hydrateSavedProfile(owner.summary);
    if (!ownerMatches()) {
      return false;
    }
    applyUpdate(update);
    return true;
  }
}
